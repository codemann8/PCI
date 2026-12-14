package server

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	"pci/internal/latch"
	"pci/internal/pcmemory"
	pcipb "pci/protos/pci"
)

type fakeMem struct {
	alive  bool
	reads  []uint32
	writes []uint32
}

func (f *fakeMem) List(exe string, _ bool) ([]pcmemory.Process, error) {
	return []pcmemory.Process{{PID: 7, Executable: "Game.exe", HasWindow: true}, {PID: 8, Executable: "Game.exe"}}, nil
}
func (f *fakeMem) Read(pid uint32, ops []pcmemory.Op) (pcmemory.Outcome, error) {
	f.reads = append(f.reads, pid)
	if !f.alive {
		return pcmemory.Outcome{}, nil
	}
	hits := make([]pcmemory.Hit, len(ops))
	for i, op := range ops {
		hits[i] = pcmemory.Hit{OK: true, Data: make([]byte, op.Size)}
	}
	return pcmemory.Outcome{Alive: true, Is64: true, MainModule: "Game.exe", Hits: hits}, nil
}
func (f *fakeMem) Write(pid uint32, ops []pcmemory.WriteOp) (pcmemory.Outcome, error) {
	f.writes = append(f.writes, pid)
	hits := make([]pcmemory.Hit, len(ops))
	for i := range hits {
		hits[i].OK = true
	}
	return pcmemory.Outcome{Alive: true, Is64: true, MainModule: "Game.exe", Hits: hits}, nil
}
func (f *fakeMem) Modules(pid uint32) (pcmemory.ModuleSet, error) {
	return pcmemory.ModuleSet{Alive: true, Is64: true, MainModule: "Game.exe", Modules: map[string]uint64{"Game.exe": 0x400000}}, nil
}
func (f *fakeMem) ImagePath(pid uint32) (string, error) { return "/games/Game.exe", nil }

type finder struct{ alive bool }

func (f *finder) Alive(latch.Target) bool                  { return f.alive }
func (f *finder) Find(string, string) (latch.Target, bool) { return latch.Target{}, false }

func local() context.Context {
	return peer.NewContext(context.Background(), &peer.Peer{Addr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 5000}})
}

func code(err error) codes.Code { return status.Code(err) }

var game = latch.Target{PID: 7, Name: "Game.exe", Path: "/games/Game.exe"}

func TestRefusedBeforeAttach(t *testing.T) {
	mem := &fakeMem{alive: true}
	l := latch.New(&finder{alive: true}, 10*time.Minute)
	s := NewService(l, mem)
	ctx := local()

	if _, err := s.Read(ctx, &pcipb.ReadRequest{Pid: 7, Ops: []*pcipb.ReadOp{{Size: 4}}}); code(err) != codes.FailedPrecondition {
		t.Fatalf("read: %v", err)
	}
	if _, err := s.Write(ctx, &pcipb.WriteRequest{Pid: 7, Ops: []*pcipb.WriteOp{{Data: []byte{1}}}}); code(err) != codes.FailedPrecondition {
		t.Fatalf("write: %v", err)
	}
	if _, err := s.ListModules(ctx, &pcipb.ListModulesRequest{Pid: 7}); code(err) != codes.FailedPrecondition {
		t.Fatalf("modules: %v", err)
	}
	if _, err := s.QueryImage(ctx, &pcipb.QueryImageRequest{Pid: 7}); code(err) != codes.FailedPrecondition {
		t.Fatalf("image: %v", err)
	}
	rsp, err := s.ListProcesses(ctx, &pcipb.ListProcessesRequest{})
	if err != nil || len(rsp.GetProcesses()) != 0 {
		t.Fatalf("list before attach must be empty: %v %v", rsp, err)
	}
	if len(mem.reads)+len(mem.writes) != 0 {
		t.Fatal("memory was touched before attach")
	}
}

func TestAttachedReadsAndWrites(t *testing.T) {
	mem := &fakeMem{alive: true}
	l := latch.New(&finder{alive: true}, 10*time.Minute)
	l.Attach(game)
	s := NewService(l, mem)
	ctx := local()

	rsp, err := s.Read(ctx, &pcipb.ReadRequest{Pid: 0, Ops: []*pcipb.ReadOp{{Size: 4}, {Size: 2}}})
	if err != nil || !rsp.GetAlive() || len(rsp.GetHits()) != 2 || len(rsp.GetHits()[0].GetData()) != 4 {
		t.Fatalf("read: %v %v", rsp, err)
	}
	if mem.reads[0] != 7 {
		t.Fatalf("pid 0 should mean the attached pid, got %d", mem.reads[0])
	}
	if _, err := s.Read(ctx, &pcipb.ReadRequest{Pid: 99, Ops: []*pcipb.ReadOp{{Size: 4}}}); code(err) != codes.PermissionDenied {
		t.Fatalf("other pid: %v", err)
	}
	w, err := s.Write(ctx, &pcipb.WriteRequest{Pid: 7, Ops: []*pcipb.WriteOp{{Data: []byte{1}}}})
	if err != nil || !w.GetHits()[0].GetOk() || len(mem.writes) != 1 || mem.writes[0] != 7 {
		t.Fatalf("write once attached: %v %v %v", w, err, mem.writes)
	}
	if _, err := s.Write(ctx, &pcipb.WriteRequest{Pid: 99, Ops: []*pcipb.WriteOp{{Data: []byte{1}}}}); code(err) != codes.PermissionDenied {
		t.Fatalf("write to other pid: %v", err)
	}
	if len(mem.writes) != 1 {
		t.Fatal("write to another pid reached memory")
	}

	list, err := s.ListProcesses(ctx, &pcipb.ListProcessesRequest{Executable: "game"})
	if err != nil || len(list.GetProcesses()) != 0 {
		t.Fatalf("filter without .exe should not match: %v", list)
	}
	list, err = s.ListProcesses(ctx, &pcipb.ListProcessesRequest{Executable: "Game.exe"})
	if err != nil || len(list.GetProcesses()) != 1 || list.GetProcesses()[0].GetPid() != 7 {
		t.Fatalf("list should hold only the attached pid: %v %v", list, err)
	}
}

func TestDeadProcessMovesToWaiting(t *testing.T) {
	mem := &fakeMem{alive: true}
	f := &finder{alive: true}
	l := latch.New(f, 10*time.Minute)
	l.Attach(game)
	s := NewService(l, mem)

	mem.alive, f.alive = false, false
	rsp, err := s.Read(local(), &pcipb.ReadRequest{Ops: []*pcipb.ReadOp{{Size: 4}}})
	if err != nil || rsp.GetAlive() {
		t.Fatalf("%v %v", rsp, err)
	}
	if l.Status().State != latch.Waiting {
		t.Fatalf("state %v", l.Status().State)
	}
	if _, err := s.Read(local(), &pcipb.ReadRequest{Ops: []*pcipb.ReadOp{{Size: 4}}}); code(err) != codes.FailedPrecondition {
		t.Fatalf("read while waiting: %v", err)
	}
}

func TestRemoteRefused(t *testing.T) {
	l := latch.New(&finder{alive: true}, time.Minute)
	l.Attach(game)
	s := NewService(l, &fakeMem{alive: true})
	ctx := peer.NewContext(context.Background(), &peer.Peer{Addr: &net.TCPAddr{IP: net.IPv4(192, 168, 1, 5), Port: 1}})
	if _, err := s.Read(ctx, &pcipb.ReadRequest{Ops: []*pcipb.ReadOp{{Size: 1}}}); code(err) != codes.PermissionDenied {
		t.Fatalf("%v", err)
	}
}

// TestOverTheWire runs a real listener on a free loopback port and makes
// the call the way a client app does.
func TestOverTheWire(t *testing.T) {
	l := latch.New(&finder{alive: true}, time.Minute)
	srv := New(NewService(l, &fakeMem{alive: true}))
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	probe.Close()
	if err := srv.Start(port); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	addr, _ := srv.Addr()

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := pcipb.NewProcessMemoryClient(conn)
	procs := pcipb.NewProcessesClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := client.Read(ctx, &pcipb.ReadRequest{Ops: []*pcipb.ReadOp{{Size: 1}}}); code(err) != codes.FailedPrecondition {
		t.Fatalf("before attach: %v", err)
	}
	if list, err := procs.ListProcesses(ctx, &pcipb.ListProcessesRequest{}); err != nil || len(list.GetProcesses()) != 0 {
		t.Fatalf("list before attach: %v %v", list, err)
	}
	l.Attach(game)
	rsp, err := client.Read(ctx, &pcipb.ReadRequest{Ops: []*pcipb.ReadOp{{Size: 1}}})
	if err != nil || !rsp.GetAlive() {
		t.Fatalf("after attach: %v %v", rsp, err)
	}
}
