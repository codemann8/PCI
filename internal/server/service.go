// Package server is PCI's gRPC server. It serves the Processes and
// ProcessMemory services from protos/pci/pci.proto, so any client built
// from that file can talk to PCI. Every call goes through latch.Gate: no
// request can choose, change, attach, or detach the target process.
package server

import (
	"context"
	"errors"
	"net"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	"pci/internal/latch"
	"pci/internal/pcmemory"
	pcipb "pci/protos/pci"
)

// Memory is the part of pcmemory.Reader the service uses. Tests use a fake.
type Memory interface {
	List(executable string, windowsOnly bool) ([]pcmemory.Process, error)
	Read(pid uint32, ops []pcmemory.Op) (pcmemory.Outcome, error)
	Write(pid uint32, ops []pcmemory.WriteOp) (pcmemory.Outcome, error)
	Modules(pid uint32) (pcmemory.ModuleSet, error)
	ImagePath(pid uint32) (string, error)
}

// Service implements the Processes and ProcessMemory services.
type Service struct {
	pcipb.UnimplementedProcessesServer
	pcipb.UnimplementedProcessMemoryServer
	gate latch.Gate
	mem  Memory
}

// NewService wraps mem. gate is the read-only view of the user's latch.
func NewService(gate latch.Gate, mem Memory) *Service {
	return &Service{gate: gate, mem: mem}
}

// ListProcesses never lists other processes. It returns the attached
// process when it matches the request, and an empty list otherwise, so a
// client that polls for its game just sees "not running" until the user
// attaches PCI to it.
func (s *Service) ListProcesses(ctx context.Context, req *pcipb.ListProcessesRequest) (*pcipb.ListProcessesResponse, error) {
	if err := localOnly(ctx); err != nil {
		return nil, err
	}
	rsp := &pcipb.ListProcessesResponse{}
	st := s.gate.Status()
	if st.State != latch.Attached {
		return rsp, nil
	}
	found, err := s.mem.List(st.Target.Name, req.GetWindowsOnly())
	if err != nil {
		return nil, readerError(err)
	}
	for _, p := range found {
		if p.PID != st.Target.PID {
			continue
		}
		if !matchesFilter(p.Executable, req.GetExecutable()) {
			continue
		}
		rsp.Processes = append(rsp.Processes, &pcipb.ProcessInfo{
			Pid: p.PID, Executable: p.Executable, HasWindow: p.HasWindow, WindowTitle: p.WindowTitle,
		})
	}
	return rsp, nil
}

func (s *Service) ListModules(ctx context.Context, req *pcipb.ListModulesRequest) (*pcipb.ListModulesResponse, error) {
	pid, err := s.allow(ctx, req.GetPid(), false)
	if err != nil {
		return nil, err
	}
	set, err := s.mem.Modules(pid)
	if err != nil {
		return nil, readerError(err)
	}
	if !set.Alive {
		s.gate.ProcessGone(pid)
	}
	rsp := &pcipb.ListModulesResponse{Alive: set.Alive, Is_64Bit: set.Is64, MainModule: set.MainModule}
	for name, base := range set.Modules {
		rsp.Modules = append(rsp.Modules, &pcipb.ModuleInfo{Name: name, Base: base})
	}
	return rsp, nil
}

func (s *Service) Read(ctx context.Context, req *pcipb.ReadRequest) (*pcipb.ReadResponse, error) {
	pid, err := s.allow(ctx, req.GetPid(), false)
	if err != nil {
		return nil, err
	}
	if len(req.GetOps()) > pcmemory.MaxOps {
		return nil, readerError(pcmemory.ErrTooManyOps)
	}
	ops := make([]pcmemory.Op, 0, len(req.GetOps()))
	for _, op := range req.GetOps() {
		ops = append(ops, pcmemory.Op{
			Module:   op.GetModule(),
			Offset:   op.GetOffset(),
			Absolute: op.GetAbsolute(),
			Offsets:  append([]uint64(nil), op.GetPointerOffsets()...),
			Size:     int(op.GetSize()),
		})
	}
	out, err := s.mem.Read(pid, ops)
	if err != nil {
		return nil, readerError(err)
	}
	if !out.Alive {
		s.gate.ProcessGone(pid)
	}
	rsp := &pcipb.ReadResponse{Alive: out.Alive, Is_64Bit: out.Is64, MainModule: out.MainModule}
	for _, hit := range out.Hits {
		rsp.Hits = append(rsp.Hits, &pcipb.ReadHit{Ok: hit.OK, Data: hit.Data})
	}
	return rsp, nil
}

func (s *Service) Write(ctx context.Context, req *pcipb.WriteRequest) (*pcipb.WriteResponse, error) {
	pid, err := s.allow(ctx, req.GetPid(), true)
	if err != nil {
		return nil, err
	}
	if len(req.GetOps()) > pcmemory.MaxOps {
		return nil, readerError(pcmemory.ErrTooManyOps)
	}
	ops := make([]pcmemory.WriteOp, 0, len(req.GetOps()))
	for _, op := range req.GetOps() {
		ops = append(ops, pcmemory.WriteOp{
			Module:   op.GetModule(),
			Offset:   op.GetOffset(),
			Absolute: op.GetAbsolute(),
			Offsets:  append([]uint64(nil), op.GetPointerOffsets()...),
			Data:     append([]byte(nil), op.GetData()...),
		})
	}
	out, err := s.mem.Write(pid, ops)
	if err != nil {
		return nil, readerError(err)
	}
	if !out.Alive {
		s.gate.ProcessGone(pid)
	}
	rsp := &pcipb.WriteResponse{Alive: out.Alive, Is_64Bit: out.Is64, MainModule: out.MainModule}
	for _, hit := range out.Hits {
		rsp.Hits = append(rsp.Hits, &pcipb.WriteHit{Ok: hit.OK})
	}
	return rsp, nil
}

func (s *Service) QueryImage(ctx context.Context, req *pcipb.QueryImageRequest) (*pcipb.QueryImageResponse, error) {
	pid, err := s.allow(ctx, req.GetPid(), false)
	if err != nil {
		return nil, err
	}
	path, err := s.mem.ImagePath(pid)
	if err != nil {
		return nil, readerError(err)
	}
	if path == "" {
		return &pcipb.QueryImageResponse{}, nil
	}
	return &pcipb.QueryImageResponse{Found: true, FilePath: path}, nil
}

func (s *Service) allow(ctx context.Context, pid uint32, write bool) (uint32, error) {
	if err := localOnly(ctx); err != nil {
		return 0, err
	}
	use, err := s.gate.Authorize(pid, write)
	switch {
	case err == nil:
		return use, nil
	case errors.Is(err, latch.ErrNotAttached), errors.Is(err, latch.ErrWaiting):
		return 0, status.Error(codes.FailedPrecondition, err.Error())
	default:
		return 0, status.Error(codes.PermissionDenied, err.Error())
	}
}

// localOnly refuses callers that are not on this computer. The listener
// is bound to 127.0.0.1 as well; this is a second check.
func localOnly(ctx context.Context) error {
	caller, ok := peer.FromContext(ctx)
	if !ok || caller.Addr == nil {
		return status.Error(codes.PermissionDenied, "PCI only accepts local clients")
	}
	host, _, err := net.SplitHostPort(caller.Addr.String())
	if err != nil {
		host = caller.Addr.String()
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return status.Error(codes.PermissionDenied, "PCI only accepts local clients")
	}
	return nil
}

func readerError(err error) error {
	if errors.Is(err, pcmemory.ErrUnsupported) {
		return status.Error(codes.Unimplemented, err.Error())
	}
	if errors.Is(err, pcmemory.ErrTooManyOps) {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return status.Error(codes.Internal, err.Error())
}
