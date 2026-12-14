// Package procs lists running processes for the picker, finds a process
// again after it restarts, and loads executable icons.
package procs

import (
	"os"
	"sort"
	"strings"

	"pci/internal/config"
	"pci/internal/latch"
	"pci/internal/pcmemory"
)

// Source is the part of pcmemory.Reader that procs needs.
type Source interface {
	List(executable string, windowsOnly bool) ([]pcmemory.Process, error)
	ImagePath(pid uint32) (string, error)
}

// Info is one row in the picker.
type Info struct {
	PID       uint32
	Name      string
	Path      string
	Title     string
	HasWindow bool
	Recent    bool
}

// List returns processes that have a known executable path. The reader
// already leaves out operating-system executables. PCI itself is left out.
func List(src Source) ([]Info, error) {
	found, err := src.List("", false)
	if err != nil {
		return nil, err
	}
	self := uint32(os.Getpid())
	out := make([]Info, 0, len(found))
	for _, p := range found {
		if p.PID == self {
			continue
		}
		path, _ := src.ImagePath(p.PID)
		if path == "" {
			continue
		}
		out = append(out, Info{PID: p.PID, Name: p.Executable, Path: path, Title: p.WindowTitle, HasWindow: p.HasWindow})
	}
	return out, nil
}

// SortForPicker puts processes the user attached to before at the top, in
// the order of the recent list, then processes with a window, then the
// rest, each group by name.
func SortForPicker(list []Info, recent []config.Recent) []Info {
	rank := func(p Info) int {
		for i, r := range recent {
			if latch.SamePath(r.Path, p.Path) {
				return i
			}
		}
		return -1
	}
	out := append([]Info(nil), list...)
	ranks := make(map[int]int, len(out))
	for i := range out {
		ranks[i] = rank(out[i])
		out[i].Recent = ranks[i] >= 0
	}
	idx := make([]int, len(out))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		pa, pb := out[idx[a]], out[idx[b]]
		ra, rb := ranks[idx[a]], ranks[idx[b]]
		if (ra >= 0) != (rb >= 0) {
			return ra >= 0
		}
		if ra >= 0 && ra != rb {
			return ra < rb
		}
		if pa.HasWindow != pb.HasWindow {
			return pa.HasWindow
		}
		na, nb := strings.ToLower(pa.Name), strings.ToLower(pb.Name)
		if na != nb {
			return na < nb
		}
		return pa.PID < pb.PID
	})
	sorted := make([]Info, len(out))
	for i, j := range idx {
		sorted[i] = out[j]
	}
	return sorted
}

// Filter keeps rows whose name, path, window title or pid contain query.
func Filter(list []Info, query string) []Info {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return list
	}
	var out []Info
	for _, p := range list {
		hay := strings.ToLower(p.Name + "\x00" + p.Path + "\x00" + p.Title + "\x00" + uitoa(p.PID))
		if strings.Contains(hay, query) {
			out = append(out, p)
		}
	}
	return out
}

func uitoa(v uint32) string {
	if v == 0 {
		return "0"
	}
	var b [10]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}

// Finder implements latch.Finder over the real process list.
type Finder struct {
	Src Source
}

// Alive reports whether t.PID is still running and still runs t.Path.
func (f Finder) Alive(t latch.Target) bool {
	if t.PID == 0 || !processRunning(t.PID) {
		return false
	}
	path, _ := f.Src.ImagePath(t.PID)
	return latch.SamePath(path, t.Path)
}

// Find returns a running process with exactly this path and file name.
func (f Finder) Find(path, name string) (latch.Target, bool) {
	found, err := f.Src.List(name, false)
	if err != nil {
		return latch.Target{}, false
	}
	for _, p := range found {
		if !latch.SameName(p.Executable, name) || !processRunning(p.PID) {
			continue
		}
		got, _ := f.Src.ImagePath(p.PID)
		if latch.SamePath(got, path) {
			return latch.Target{PID: p.PID, Name: p.Executable, Path: got}, true
		}
	}
	return latch.Target{}, false
}
