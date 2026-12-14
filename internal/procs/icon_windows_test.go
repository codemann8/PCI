//go:build windows

package procs

import (
	"bytes"
	"image/png"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"pci/internal/pcmemory"
)

func TestNotepadIcon(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	iconThreadInit()
	windir, err := windows.GetWindowsDirectory()
	if err != nil {
		t.Fatal(err)
	}
	data := loadIcon(filepath.Join(windir, "notepad.exe"))
	if !bytes.HasPrefix(data, pngMagic) {
		t.Fatalf("no PNG (%d bytes)", len(data))
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() < 16 || b.Dy() < 16 {
		t.Fatalf("icon size %v", b)
	}
}

func TestListRealProcesses(t *testing.T) {
	r := pcmemory.NewReader()
	defer r.Close()
	list, err := List(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) == 0 {
		t.Fatal("no processes")
	}
	windir, _ := windows.GetWindowsDirectory()
	for _, p := range list {
		if strings.HasPrefix(strings.ToLower(p.Path), strings.ToLower(windir)+"\\") {
			t.Fatalf("OS process listed: %s", p.Path)
		}
	}
	t.Logf("%d processes", len(list))
}
