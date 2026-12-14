//go:build darwin

package procs

import (
	"os"
	"path/filepath"
)

func iconThreadInit() {}

// loadIcon reads the .icns of the .app bundle that contains path. Only
// XML Info.plist files are parsed; otherwise the first .icns in
// Contents/Resources is used. Executables outside a bundle get nil.
// Untested: written on Windows without a Mac to try it on.
func loadIcon(path string) []byte {
	bundle := appBundle(path)
	if bundle == "" {
		return nil
	}
	res := filepath.Join(bundle, "Contents", "Resources")
	var candidates []string
	if plist, err := os.ReadFile(filepath.Join(bundle, "Contents", "Info.plist")); err == nil {
		if name := bundleIconFile(plist); name != "" {
			candidates = append(candidates, filepath.Join(res, name))
		}
	}
	more, _ := filepath.Glob(filepath.Join(res, "*.icns"))
	candidates = append(candidates, more...)
	for _, c := range candidates {
		data, err := os.ReadFile(c)
		if err != nil {
			continue
		}
		if png := icnsPNG(data); png != nil {
			return png
		}
	}
	return nil
}
