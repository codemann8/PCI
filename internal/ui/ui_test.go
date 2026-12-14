package ui

import (
	"os"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"pci/internal/config"
	"pci/internal/latch"
	"pci/internal/pcmemory"
	"pci/internal/procs"
	"pci/internal/server"
)

// fakeSource lists one "game": this test's parent process, so the
// picker's liveness check sees a real running pid.
type fakeSource struct{ pid uint32 }

func (f fakeSource) List(string, bool) ([]pcmemory.Process, error) {
	return []pcmemory.Process{
		{PID: f.pid, Executable: "Game.exe", HasWindow: true, WindowTitle: "The Game"},
		{PID: 999999, Executable: "Other.exe"},
	}, nil
}

func (f fakeSource) ImagePath(pid uint32) (string, error) {
	switch pid {
	case f.pid:
		return "/games/Game.exe", nil
	case 999999:
		return "/apps/Other.exe", nil
	}
	return "", nil
}

func TestPickerAttachIsTheOnlyLatch(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

	src := fakeSource{pid: uint32(os.Getppid())}
	store, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_ = store.AddRecent("/apps/Other.exe", "Other.exe", time.Now())
	l := latch.New(procs.Finder{Src: src}, time.Minute)
	srv := server.New(server.NewService(l, nil))
	u := newUI(a, Deps{Version: "test", Latch: l, Store: store, Server: srv, Source: src, Icons: procs.NewIcons()})

	fyne.DoAndWait(u.showPicker)
	p := u.picker
	deadline := time.Now().Add(5 * time.Second)
	for {
		var n int
		fyne.DoAndWait(func() { n = len(p.all) })
		if n == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("picker did not load, %d rows", n)
		}
		time.Sleep(20 * time.Millisecond)
	}

	fyne.DoAndWait(func() {
		// Recent first even though it has no window.
		if p.shown[0].Name != "Other.exe" || !p.shown[0].Recent {
			t.Errorf("order %+v", p.shown)
		}
		row := p.list.CreateItem()
		p.list.UpdateItem(1, row)
		text := row.(*fyne.Container).Objects[0].(*fyne.Container)
		if got := text.Objects[0].(*widget.Label).Text; got != "Game.exe  -  The Game" {
			t.Errorf("row label %q", got)
		}
		if _, ok := row.(*fyne.Container).Objects[1].(*fyne.Container).Objects[0].(*canvas.Image); !ok {
			t.Error("no icon image")
		}

		if l.Status().State != latch.Detached {
			t.Error("attached before the click")
		}
		p.filter.SetText("game.exe")
		if len(p.shown) != 1 {
			t.Fatalf("filter %+v", p.shown)
		}
		p.list.Select(0)
		test.Tap(p.attach)
	})

	st := l.Status()
	if st.State != latch.Attached || st.Target.PID != src.pid || st.Target.Path != "/games/Game.exe" {
		t.Fatalf("after attach %+v", st)
	}
	if rec := store.Get().Recent; len(rec) != 2 || rec[0].Path != "/games/Game.exe" {
		t.Fatalf("recent %+v", rec)
	}
	if text := statusText(st, time.Now()); text == "" {
		t.Fatal("status text")
	}
	fyne.DoAndWait(u.showSettings)
	if u.settings == nil {
		t.Fatal("settings window")
	}
}

func TestStatusText(t *testing.T) {
	now := time.Now()
	st := latch.Status{State: latch.Waiting, Target: latch.Target{Name: "Game.exe"}, Deadline: now.Add(9*time.Minute + time.Second)}
	if got := statusText(st, now); got != "Waiting for Game.exe to restart (10 min left)" {
		t.Fatal(got)
	}
	st.Deadline = now.Add(30 * time.Second)
	if got := statusText(st, now); got != "Waiting for Game.exe to restart (under 1 min left)" {
		t.Fatal(got)
	}
}
