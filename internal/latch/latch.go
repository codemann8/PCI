// Package latch holds the one process PCI is attached to.
//
// The latch is the security boundary of PCI. Only the tray UI holds a
// *Latch and can call Attach. The gRPC service sees the narrower Gate
// interface, which can ask whether a request is allowed but can never
// choose or change the target process.
package latch

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// State is what the latch is doing.
type State int

const (
	// Detached means no process is selected. Every memory request is refused.
	Detached State = iota
	// Attached means a process was chosen by the user and is running.
	Attached
	// Waiting means the chosen process exited and PCI is looking for a new
	// process with the same executable path and name until Deadline.
	Waiting
)

func (s State) String() string {
	switch s {
	case Attached:
		return "attached"
	case Waiting:
		return "waiting"
	default:
		return "detached"
	}
}

// Target is one process. PID is 0 while waiting to reattach.
type Target struct {
	PID  uint32
	Name string // file name, such as "Game.exe"
	Path string // full path to the executable
}

// Status is a snapshot of the latch.
type Status struct {
	State    State
	Target   Target
	Deadline time.Time // set while Waiting
	Window   time.Duration
}

// Remaining is the time left to reattach, or 0.
func (s Status) Remaining(now time.Time) time.Duration {
	if s.State != Waiting {
		return 0
	}
	left := s.Deadline.Sub(now)
	if left < 0 {
		return 0
	}
	return left
}

// Finder looks at running processes. The real one lives in package procs;
// tests use a fake.
type Finder interface {
	// Alive reports whether t.PID is still running the executable t.Path.
	Alive(t Target) bool
	// Find returns a running process whose executable has this full path
	// and this file name.
	Find(path, name string) (Target, bool)
}

// Errors returned by Authorize. The server maps them to gRPC status codes.
var (
	ErrNotAttached  = errors.New("PCI is not attached to a process; choose one with \"Attach to process...\" in the PCI tray menu")
	ErrWaiting      = errors.New("the attached process exited; PCI is waiting for it to start again")
	ErrWrongProcess = errors.New("pid is not the process the user attached PCI to")
)

// Gate is what the gRPC service may use. It cannot attach or detach.
type Gate interface {
	Status() Status
	// Authorize checks one request. pid 0 means "the attached process".
	// write is true for Write; writes need only an attached process.
	// It returns the pid to use.
	Authorize(pid uint32, write bool) (uint32, error)
	// ProcessGone tells the latch that a read found the process dead, so
	// it can move to Waiting without waiting for the next poll.
	ProcessGone(pid uint32)
}

// Latch is safe for concurrent use.
type Latch struct {
	mu        sync.Mutex
	finder    Finder
	now       func() time.Time
	st        Status
	listeners []func(Status)
}

// New returns a detached latch. window is how long to wait for a closed
// process to come back.
func New(finder Finder, window time.Duration) *Latch {
	return &Latch{finder: finder, now: time.Now, st: Status{State: Detached, Window: window}}
}

// SetClock replaces time.Now. For tests.
func (l *Latch) SetClock(now func() time.Time) {
	l.mu.Lock()
	l.now = now
	l.mu.Unlock()
}

// OnChange registers fn. It is called after every state change, outside
// the lock, from whichever goroutine made the change.
func (l *Latch) OnChange(fn func(Status)) {
	l.mu.Lock()
	l.listeners = append(l.listeners, fn)
	l.mu.Unlock()
}

func (l *Latch) Status() Status {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.st
}

// Attach latches onto t. Only the process picker calls this, after the
// user clicked Attach. That click is the user's approval.
func (l *Latch) Attach(t Target) {
	l.update(func(st *Status) {
		st.State = Attached
		st.Target = t
		st.Deadline = time.Time{}
	})
}

// Detach drops the latch. The user must pick a process again.
func (l *Latch) Detach() {
	l.update(func(st *Status) {
		st.State = Detached
		st.Target = Target{}
		st.Deadline = time.Time{}
	})
}

// SetReattachWindow changes the window. A wait already running keeps
// its start time and gets the new length.
func (l *Latch) SetReattachWindow(d time.Duration) {
	if d < 0 {
		d = 0
	}
	l.update(func(st *Status) {
		if st.State == Waiting {
			started := st.Deadline.Add(-st.Window)
			st.Deadline = started.Add(d)
		}
		st.Window = d
	})
}

func (l *Latch) Authorize(pid uint32, write bool) (uint32, error) {
	l.mu.Lock()
	st := l.st
	l.mu.Unlock()
	switch st.State {
	case Detached:
		return 0, ErrNotAttached
	case Waiting:
		return 0, ErrWaiting
	}
	if pid != 0 && pid != st.Target.PID {
		return 0, ErrWrongProcess
	}
	// Reads and writes are both allowed once a process is attached.
	return st.Target.PID, nil
}

func (l *Latch) ProcessGone(pid uint32) {
	l.mu.Lock()
	attached := l.st.State == Attached && l.st.Target.PID == pid
	l.mu.Unlock()
	if attached {
		l.Poll()
	}
}

// Poll checks the process once. Call it every second or two.
func (l *Latch) Poll() {
	l.mu.Lock()
	st := l.st
	now := l.now()
	l.mu.Unlock()

	switch st.State {
	case Attached:
		if l.finder.Alive(st.Target) {
			return
		}
		l.update(func(cur *Status) {
			if cur.State != Attached || cur.Target != st.Target {
				return // the user changed something meanwhile
			}
			if cur.Window <= 0 {
				cur.State = Detached
				cur.Target = Target{}
				return
			}
			cur.State = Waiting
			cur.Target.PID = 0
			cur.Deadline = now.Add(cur.Window)
		})
	case Waiting:
		if !now.Before(st.Deadline) {
			l.update(func(cur *Status) {
				if cur.State != Waiting || cur.Target != st.Target {
					return
				}
				cur.State = Detached
				cur.Target = Target{}
				cur.Deadline = time.Time{}
			})
			return
		}
		found, ok := l.finder.Find(st.Target.Path, st.Target.Name)
		if !ok || found.PID == 0 || !SamePath(found.Path, st.Target.Path) || !SameName(found.Name, st.Target.Name) {
			return
		}
		l.update(func(cur *Status) {
			if cur.State != Waiting || cur.Target.Path != st.Target.Path {
				return
			}
			cur.State = Attached
			cur.Target = Target{PID: found.PID, Name: st.Target.Name, Path: st.Target.Path}
			cur.Deadline = time.Time{}
		})
	}
}

// Run polls until stop is closed.
func (l *Latch) Run(interval time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			l.Poll()
		}
	}
}

func (l *Latch) update(fn func(*Status)) {
	l.mu.Lock()
	before := l.st
	fn(&l.st)
	after := l.st
	listeners := append([]func(Status){}, l.listeners...)
	l.mu.Unlock()
	if before == after {
		return
	}
	for _, fn := range listeners {
		fn(after)
	}
}

// foldPaths is true where file names compare without case.
var foldPaths = runtime.GOOS == "windows" || runtime.GOOS == "darwin"

// SamePath compares two executable paths the way the OS does.
func SamePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	a = filepath.Clean(strings.TrimPrefix(a, "\\\\?\\"))
	b = filepath.Clean(strings.TrimPrefix(b, "\\\\?\\"))
	if foldPaths {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// SameName compares two executable file names.
func SameName(a, b string) bool {
	if foldPaths {
		return strings.EqualFold(a, b)
	}
	return a == b
}
