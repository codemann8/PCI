//go:build linux

package procs

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

func iconThreadInit() {}

// loadIcon looks for a .desktop file that launches this executable and
// returns its PNG icon from the hicolor theme or pixmaps. SVG-only icons
// and games started through a launcher (for example Steam) get nil, and
// the picker shows a generic icon.
func loadIcon(path string) []byte {
	for _, e := range desktopEntries() {
		if desktopMatches(e, path) {
			if png := themeIconPNG(e.Icon, iconRoots()); png != nil {
				return png
			}
		}
	}
	return nil
}

var (
	desktopMu   sync.Mutex
	desktopList []desktopEntry
	desktopAt   time.Time
)

func dataDirs() []string {
	var dirs []string
	home, _ := os.UserHomeDir()
	if v := os.Getenv("XDG_DATA_HOME"); v != "" {
		dirs = append(dirs, v)
	} else if home != "" {
		dirs = append(dirs, filepath.Join(home, ".local", "share"))
	}
	sys := os.Getenv("XDG_DATA_DIRS")
	if sys == "" {
		sys = "/usr/local/share:/usr/share"
	}
	dirs = append(dirs, strings.Split(sys, ":")...)
	dirs = append(dirs, "/var/lib/flatpak/exports/share")
	if home != "" {
		dirs = append(dirs, filepath.Join(home, ".local", "share", "flatpak", "exports", "share"))
	}
	return dirs
}

func iconRoots() []string {
	var roots []string
	for _, d := range dataDirs() {
		roots = append(roots, filepath.Join(d, "icons"))
	}
	return append(roots, "/usr/share/pixmaps")
}

func desktopEntries() []desktopEntry {
	desktopMu.Lock()
	defer desktopMu.Unlock()
	if desktopList != nil && time.Since(desktopAt) < time.Minute {
		return desktopList
	}
	list := []desktopEntry{}
	for _, d := range dataDirs() {
		files, _ := filepath.Glob(filepath.Join(d, "applications", "*.desktop"))
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			if e := parseDesktop(data); e.Icon != "" {
				list = append(list, e)
			}
		}
	}
	desktopList, desktopAt = list, time.Now()
	return list
}
