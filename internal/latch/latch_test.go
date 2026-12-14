package latch

import (
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeFinder struct {
	mu      sync.Mutex
	running map[uint32]Target
}

func (f *fakeFinder) start(t Target) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.running == nil {
		f.running = map[uint32]Target{}
	}
	f.running[t.PID] = t
}

func (f *fakeFinder) stop(pid uint32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.running, pid)
}

func (f *fakeFinder) Alive(t Target) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.running[t.PID]
	return ok && SamePath(r.Path, t.Path)
}

func (f *fakeFinder) Find(path, name string) (Target, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.running {
		if SamePath(r.Path, path) && SameName(r.Name, name) {
			return r, true
		}
	}
	return Target{}, false
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

var game = Target{PID: 100, Name: "Game.exe", Path: "/games/ship/Game.exe"}

func setup(window time.Duration) (*Latch, *fakeFinder, *clock) {
	f := &fakeFinder{}
	c := &clock{t: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)}
	l := New(f, window)
	l.SetClock(c.now)
	return l, f, c
}

func TestRefusedBeforeAttach(t *testing.T) {
	l, _, _ := setup(10 * time.Minute)
	if _, err := l.Authorize(0, false); !errors.Is(err, ErrNotAttached) {
		t.Fatalf("read before attach: %v", err)
	}
	if _, err := l.Authorize(123, true); !errors.Is(err, ErrNotAttached) {
		t.Fatalf("write before attach: %v", err)
	}
}

func TestAttachAllowsReadsOnly(t *testing.T) {
	l, f, _ := setup(10 * time.Minute)
	f.start(game)
	l.Attach(game)

	pid, err := l.Authorize(0, false)
	if err != nil || pid != game.PID {
		t.Fatalf("read pid 0: %d %v", pid, err)
	}
	if pid, err = l.Authorize(game.PID, false); err != nil || pid != game.PID {
		t.Fatalf("read own pid: %d %v", pid, err)
	}
	if _, err = l.Authorize(4, false); !errors.Is(err, ErrWrongProcess) {
		t.Fatalf("other pid: %v", err)
	}
	if _, err = l.Authorize(0, true); err != nil {
		t.Fatalf("write once attached: %v", err)
	}
	if _, err = l.Authorize(4, true); !errors.Is(err, ErrWrongProcess) {
		t.Fatalf("write to other pid: %v", err)
	}
	l.Detach()
	if _, err = l.Authorize(0, false); !errors.Is(err, ErrNotAttached) {
		t.Fatalf("after detach: %v", err)
	}
}

func TestReattachWithinWindow(t *testing.T) {
	l, f, c := setup(10 * time.Minute)
	f.start(game)
	l.Attach(game)

	var states []State
	l.OnChange(func(s Status) { states = append(states, s.State) })

	f.stop(game.PID)
	l.Poll()
	st := l.Status()
	if st.State != Waiting || st.Target.Path != game.Path || st.Target.PID != 0 {
		t.Fatalf("after exit: %+v", st)
	}
	if got := st.Remaining(c.now()); got != 10*time.Minute {
		t.Fatalf("remaining %v", got)
	}
	if _, err := l.Authorize(0, false); !errors.Is(err, ErrWaiting) {
		t.Fatalf("read while waiting: %v", err)
	}

	// A process with the same name in another folder is ignored.
	f.start(Target{PID: 200, Name: "Game.exe", Path: "/elsewhere/Game.exe"})
	// So is a different file in the same folder.
	f.start(Target{PID: 201, Name: "Launcher.exe", Path: "/games/ship/Launcher.exe"})
	c.advance(9 * time.Minute)
	l.Poll()
	if l.Status().State != Waiting {
		t.Fatalf("attached to the wrong process: %+v", l.Status())
	}

	f.start(Target{PID: 300, Name: "Game.exe", Path: "/games/ship/Game.exe"})
	c.advance(30 * time.Second)
	l.Poll()
	st = l.Status()
	if st.State != Attached || st.Target.PID != 300 {
		t.Fatalf("did not reattach: %+v", st)
	}
	if pid, err := l.Authorize(0, false); err != nil || pid != 300 {
		t.Fatalf("read after reattach: %d %v", pid, err)
	}
	want := []State{Waiting, Attached}
	if len(states) != len(want) || states[0] != want[0] || states[1] != want[1] {
		t.Fatalf("change events %v", states)
	}
}

func TestReattachTimesOut(t *testing.T) {
	l, f, c := setup(5 * time.Minute)
	f.start(game)
	l.Attach(game)
	f.stop(game.PID)
	l.Poll()

	c.advance(5*time.Minute - time.Second)
	l.Poll()
	if l.Status().State != Waiting {
		t.Fatalf("gave up early: %+v", l.Status())
	}
	c.advance(time.Second)
	l.Poll()
	if st := l.Status(); st.State != Detached || st.Target != (Target{}) {
		t.Fatalf("did not drop latch: %+v", st)
	}
	// The game comes back too late. PCI must not latch on by itself.
	f.start(Target{PID: 400, Name: game.Name, Path: game.Path})
	l.Poll()
	if l.Status().State != Detached {
		t.Fatalf("reattached after timeout: %+v", l.Status())
	}
}

func TestZeroWindowDetachesImmediately(t *testing.T) {
	l, f, _ := setup(0)
	f.start(game)
	l.Attach(game)
	f.stop(game.PID)
	l.ProcessGone(game.PID)
	if l.Status().State != Detached {
		t.Fatalf("%+v", l.Status())
	}
}

func TestWindowChangeWhileWaiting(t *testing.T) {
	l, f, c := setup(10 * time.Minute)
	f.start(game)
	l.Attach(game)
	f.stop(game.PID)
	l.Poll()
	c.advance(3 * time.Minute)
	l.SetReattachWindow(2 * time.Minute)
	l.Poll()
	if l.Status().State != Detached {
		t.Fatalf("shorter window did not expire: %+v", l.Status())
	}
}

func TestDetachWhileWaiting(t *testing.T) {
	l, f, _ := setup(10 * time.Minute)
	f.start(game)
	l.Attach(game)
	f.stop(game.PID)
	l.Poll()
	l.Detach()
	f.start(game)
	l.Poll()
	if l.Status().State != Detached {
		t.Fatalf("reattached after user detach: %+v", l.Status())
	}
}
