// Package ui is PCI's tray menu, process picker and settings window,
// built with Fyne. The process picker is the only code that calls
// latch.Attach.
package ui

import (
	"fmt"
	"log"
	"path/filepath"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/driver/desktop"

	"pci/internal/config"
	"pci/internal/latch"
	"pci/internal/procs"
	"pci/internal/server"
)

// Deps is what the UI drives.
type Deps struct {
	Version string
	Latch   *latch.Latch
	Store   *config.Store
	Server  *server.Server
	Source  procs.Source
	Icons   *procs.Icons
}

// UI owns the Fyne app.
type UI struct {
	Deps
	app  fyne.App
	desk desktop.App

	menu       *fyne.Menu
	statusItem *fyne.MenuItem
	grpcItem   *fyne.MenuItem
	attachItem *fyne.MenuItem
	detachItem *fyne.MenuItem
	lastMenu   string
	lastIcon   fyne.Resource

	picker   *picker
	settings fyne.Window
}

// Run builds the tray and blocks until Quit.
func Run(d Deps) {
	a := app.NewWithID("io.github.codemann8.pci")
	u := newUI(a, d)
	if u.desk == nil {
		log.Printf("ui: this platform has no system tray; PCI cannot run")
		return
	}

	d.Latch.OnChange(func(latch.Status) { fyne.Do(u.refresh) })
	go func() {
		// The countdown text and the gRPC line change without a latch event.
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for range t.C {
			fyne.Do(u.refresh)
		}
	}()
	a.Lifecycle().SetOnStarted(func() { u.refresh() })
	a.Run()
}

// newUI builds the menu. desk is nil when the app has no system tray
// (for example Fyne's test app).
func newUI(a fyne.App, d Deps) *UI {
	a.SetIcon(appIcon)
	u := &UI{Deps: d, app: a}
	if desk, ok := a.(desktop.App); ok {
		u.desk = desk
	}
	u.buildMenu()
	return u
}

func (u *UI) buildMenu() {
	u.statusItem = fyne.NewMenuItem("Not attached", nil)
	u.statusItem.Disabled = true
	u.grpcItem = fyne.NewMenuItem("gRPC: starting", nil)
	u.grpcItem.Disabled = true
	u.attachItem = fyne.NewMenuItem("Attach to process…", u.showPicker)
	u.detachItem = fyne.NewMenuItem("Detach", func() {
		log.Printf("ui: user detached")
		u.Latch.Detach()
	})
	settings := fyne.NewMenuItem("Settings…", u.showSettings)
	quit := fyne.NewMenuItem("Quit", func() { u.app.Quit() })
	quit.IsQuit = true

	u.menu = fyne.NewMenu("PCI",
		u.statusItem,
		u.grpcItem,
		fyne.NewMenuItemSeparator(),
		u.attachItem,
		u.detachItem,
		fyne.NewMenuItemSeparator(),
		settings,
		fyne.NewMenuItemSeparator(),
		quit,
	)
	u.refresh()
}

// refresh updates the tray. It runs on the Fyne thread and only rebuilds
// the native menu when its text changed, so an open menu is not reset
// every second.
func (u *UI) refresh() {
	st := u.Latch.Status()
	u.statusItem.Label = statusText(st, time.Now())
	if addr, err := u.Server.Addr(); addr != "" {
		u.grpcItem.Label = "gRPC: " + addr
	} else if err != nil {
		u.grpcItem.Label = "gRPC: not listening (" + shortErr(err) + ")"
	} else {
		u.grpcItem.Label = "gRPC: not listening"
	}
	u.detachItem.Disabled = st.State == latch.Detached

	if u.desk == nil {
		return
	}
	key := fmt.Sprintf("%s|%s|%v", u.statusItem.Label, u.grpcItem.Label, u.detachItem.Disabled)
	if key != u.lastMenu {
		u.lastMenu = key
		u.desk.SetSystemTrayMenu(u.menu)
	}
	icon := trayIdle
	switch st.State {
	case latch.Attached:
		icon = trayAttached
	case latch.Waiting:
		icon = trayWaiting
	}
	if icon != u.lastIcon {
		u.lastIcon = icon
		u.desk.SetSystemTrayIcon(icon)
	}
}

func statusText(st latch.Status, now time.Time) string {
	switch st.State {
	case latch.Attached:
		return fmt.Sprintf("Attached to %s (pid %d)", st.Target.Name, st.Target.PID)
	case latch.Waiting:
		return fmt.Sprintf("Waiting for %s to restart (%s left)", st.Target.Name, countdown(st.Remaining(now)))
	default:
		return "Not attached"
	}
}

// countdown is whole minutes, rounded up, so the menu text changes at most
// once a minute until the last minute.
func countdown(d time.Duration) string {
	if d <= 0 {
		return "0 min"
	}
	if d < time.Minute {
		return "under 1 min"
	}
	return fmt.Sprintf("%d min", int((d+time.Minute-1)/time.Minute))
}

func shortErr(err error) string {
	s := err.Error()
	if len(s) > 60 {
		s = s[:60] + "…"
	}
	return s
}

func baseName(path string) string { return filepath.Base(path) }
