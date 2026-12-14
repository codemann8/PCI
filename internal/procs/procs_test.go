package procs

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"testing"

	"pci/internal/config"
	"pci/internal/latch"
	"pci/internal/pcmemory"
)

type fakeSource struct {
	procs []pcmemory.Process
	paths map[uint32]string
}

func (f fakeSource) List(exe string, _ bool) ([]pcmemory.Process, error) {
	var out []pcmemory.Process
	for _, p := range f.procs {
		if exe == "" || latch.SameName(p.Executable, exe) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f fakeSource) ImagePath(pid uint32) (string, error) { return f.paths[pid], nil }

func TestSortRecentFirst(t *testing.T) {
	list := []Info{
		{PID: 1, Name: "zeta", Path: "/a/zeta"},
		{PID: 2, Name: "alpha", Path: "/a/alpha", HasWindow: true},
		{PID: 3, Name: "game", Path: "/g/game"},
		{PID: 4, Name: "older", Path: "/g/older"},
		{PID: 5, Name: "beta", Path: "/a/beta"},
	}
	recent := []config.Recent{{Path: "/g/game"}, {Path: "/g/older"}, {Path: "/not/running"}}
	got := SortForPicker(list, recent)
	order := []uint32{3, 4, 2, 5, 1}
	for i, pid := range order {
		if got[i].PID != pid {
			t.Fatalf("position %d: got %d want %d (%+v)", i, got[i].PID, pid, got)
		}
	}
	if !got[0].Recent || !got[1].Recent || got[2].Recent {
		t.Fatalf("recent flags %+v", got)
	}
}

func TestFilter(t *testing.T) {
	list := []Info{{PID: 10, Name: "Ship.exe", Path: "C:/Games/Ship.exe"}, {PID: 22, Name: "notepad.exe", Path: "C:/x/notepad.exe", Title: "notes"}}
	if got := Filter(list, "games"); len(got) != 1 || got[0].PID != 10 {
		t.Fatalf("%+v", got)
	}
	if got := Filter(list, "NOTES"); len(got) != 1 || got[0].PID != 22 {
		t.Fatalf("%+v", got)
	}
	if got := Filter(list, ""); len(got) != 2 {
		t.Fatal("empty filter")
	}
}

func TestListSkipsUnknownPaths(t *testing.T) {
	src := fakeSource{
		procs: []pcmemory.Process{{PID: 1, Executable: "a"}, {PID: 2, Executable: "b"}},
		paths: map[uint32]string{1: "/x/a"},
	}
	got, err := List(src)
	if err != nil || len(got) != 1 || got[0].Path != "/x/a" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestICNS(t *testing.T) {
	png128 := append(append([]byte{}, pngMagic...), []byte("one-two-eight")...)
	png256 := append(append([]byte{}, pngMagic...), []byte("two-five-six")...)
	chunk := func(kind string, body []byte) []byte {
		b := make([]byte, 8)
		copy(b, kind)
		binary.BigEndian.PutUint32(b[4:], uint32(8+len(body)))
		return append(b, body...)
	}
	body := append(chunk("ic07", png128), chunk("ic08", png256)...)
	body = append(body, chunk("is32", []byte("legacy"))...)
	file := append([]byte("icns\x00\x00\x00\x00"), body...)
	binary.BigEndian.PutUint32(file[4:], uint32(len(file)))
	if got := icnsPNG(file); !bytes.Equal(got, png256) {
		t.Fatalf("got %q", got)
	}
	if icnsPNG([]byte("nope")) != nil {
		t.Fatal("bad file")
	}
}

func TestBundleAndPlist(t *testing.T) {
	if got := appBundle("/Applications/Game.app/Contents/MacOS/Game"); got != filepath.FromSlash("/Applications/Game.app") {
		t.Fatalf("bundle %q", got)
	}
	if appBundle("/usr/local/bin/game") != "" {
		t.Fatal("not a bundle")
	}
	plist := []byte("<dict><key>CFBundleIconFile</key>\n\t<string>AppIcon</string></dict>")
	if got := bundleIconFile(plist); got != "AppIcon.icns" {
		t.Fatalf("plist %q", got)
	}
}

func TestDesktopEntry(t *testing.T) {
	e := parseDesktop([]byte("[Desktop Entry]\nName=Ship\nExec=env FOO=1 \"/opt/ship/ship.x86_64\" %U\nIcon=ship\n[Desktop Action x]\nIcon=other\n"))
	if e.Icon != "ship" || execProgram(e.Exec) != "/opt/ship/ship.x86_64" {
		t.Fatalf("%+v", e)
	}
	if !desktopMatches(e, "/opt/ship/ship.x86_64") || desktopMatches(e, "/opt/ship/other") {
		t.Fatal("match")
	}
}
