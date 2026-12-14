package server

import (
	"context"
	"fmt"
	"log"
	"net"
	"strconv"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	pcipb "pci/protos/pci"
)

// Server owns the listener. It always binds 127.0.0.1.
type Server struct {
	svc  *Service
	mu   sync.Mutex
	grpc *grpc.Server
	addr string
	err  error
}

// New returns a stopped server.
func New(svc *Service) *Server { return &Server{svc: svc} }

// Start listens on 127.0.0.1:port, stopping any earlier listener first.
func (s *Server) Start(port int) error {
	s.Stop()
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	lis, err := net.Listen("tcp", addr)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.err = fmt.Errorf("cannot listen on %s: %w", addr, err)
		s.addr = ""
		log.Printf("grpc: %v", s.err)
		return s.err
	}
	g := grpc.NewServer(
		grpc.ChainUnaryInterceptor(logErrors),
		grpc.MaxRecvMsgSize(16*1024*1024),
	)
	pcipb.RegisterProcessesServer(g, s.svc)
	pcipb.RegisterProcessMemoryServer(g, s.svc)
	reflection.Register(g)
	s.grpc, s.addr, s.err = g, addr, nil
	log.Printf("grpc: listening on %s", addr)
	go func() {
		if err := g.Serve(lis); err != nil {
			log.Printf("grpc: serve %s: %v", addr, err)
		}
	}()
	return nil
}

// Stop closes the listener and open calls.
func (s *Server) Stop() {
	s.mu.Lock()
	g := s.grpc
	s.grpc, s.addr = nil, ""
	s.mu.Unlock()
	if g == nil {
		return
	}
	done := make(chan struct{})
	go func() { g.GracefulStop(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		g.Stop()
	}
}

// Addr is the listening address, or "" with the last error.
func (s *Server) Addr() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addr, s.err
}

func logErrors(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	start := time.Now()
	rsp, err := handler(ctx, req)
	if err != nil {
		log.Printf("%s: %v (%s)", info.FullMethod, err, time.Since(start))
	}
	return rsp, err
}
