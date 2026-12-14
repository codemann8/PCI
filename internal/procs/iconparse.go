package procs

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var pngMagic = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// icnsPNG returns the best PNG inside an Apple .icns file, preferring
// 256 px, then 128, 512, 64, 32. Old non-PNG entries are skipped.
func icnsPNG(data []byte) []byte {
	if len(data) < 8 || string(data[:4]) != "icns" {
		return nil
	}
	pref := map[string]int{"ic08": 1, "ic14": 2, "ic07": 3, "ic13": 4, "ic09": 5, "ic12": 6, "icp6": 7, "ic11": 8, "icp5": 9}
	var best []byte
	bestRank := 1 << 30
	data = data[8:]
	for len(data) >= 8 {
		kind := string(data[:4])
		n := int(binary.BigEndian.Uint32(data[4:8]))
		if n < 8 || n > len(data) {
			break
		}
		body := data[8:n]
		data = data[n:]
		r, ok := pref[kind]
		if !ok || !bytes.HasPrefix(body, pngMagic) {
			continue
		}
		if r < bestRank {
			best, bestRank = body, r
		}
	}
	return best
}

// appBundle returns the outermost .app folder that contains path.
func appBundle(path string) string {
	clean := filepath.ToSlash(path)
	i := strings.Index(strings.ToLower(clean), ".app/")
	if i < 0 {
		return ""
	}
	return filepath.FromSlash(clean[:i+4])
}

var plistIcon = regexp.MustCompile(`<key>CFBundleIconFile</key>\s*<string>([^<]+)</string>`)

// bundleIconFile reads CFBundleIconFile from an XML Info.plist. Binary
// plists are not parsed; the caller falls back to the .icns files.
func bundleIconFile(plist []byte) string {
	m := plistIcon.FindSubmatch(plist)
	if m == nil {
		return ""
	}
	name := strings.TrimSpace(string(m[1]))
	if name != "" && !strings.HasSuffix(strings.ToLower(name), ".icns") {
		name += ".icns"
	}
	return name
}

// desktopEntry is the part of a .desktop file used to find an icon.
type desktopEntry struct {
	Exec    string
	TryExec string
	Icon    string
}

func parseDesktop(data []byte) desktopEntry {
	var e desktopEntry
	in := false
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			in = line == "[Desktop Entry]"
			continue
		}
		if !in {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Exec":
			e.Exec = strings.TrimSpace(value)
		case "TryExec":
			e.TryExec = strings.TrimSpace(value)
		case "Icon":
			e.Icon = strings.TrimSpace(value)
		}
	}
	return e
}

// execProgram is the program in an Exec line, without "env VAR=x" and quotes.
func execProgram(exec string) string {
	fields := strings.Fields(exec)
	for len(fields) > 0 {
		f := strings.Trim(fields[0], "\"'")
		if f == "env" || strings.Contains(f, "=") {
			fields = fields[1:]
			continue
		}
		return f
	}
	return ""
}

// desktopMatches reports whether the entry launches the executable at path.
func desktopMatches(e desktopEntry, path string) bool {
	base := filepath.Base(path)
	for _, prog := range []string{e.TryExec, execProgram(e.Exec)} {
		if prog == "" {
			continue
		}
		if prog == path || filepath.Base(prog) == base {
			return true
		}
	}
	return false
}

// themeIconPNG finds a PNG for an icon name under the given icon roots.
func themeIconPNG(name string, roots []string) []byte {
	if name == "" {
		return nil
	}
	if filepath.IsAbs(name) {
		if data, err := os.ReadFile(name); err == nil && bytes.HasPrefix(data, pngMagic) {
			return data
		}
		return nil
	}
	sizes := []string{"256x256", "128x128", "96x96", "64x64", "48x48", "32x32"}
	for _, root := range roots {
		for _, theme := range []string{"hicolor"} {
			for _, size := range sizes {
				p := filepath.Join(root, theme, size, "apps", name+".png")
				if data, err := os.ReadFile(p); err == nil {
					return data
				}
			}
		}
		if data, err := os.ReadFile(filepath.Join(root, name+".png")); err == nil {
			return data
		}
	}
	return nil
}
