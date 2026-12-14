//go:build windows

package pcmemory

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsDirectoryIsRefused(t *testing.T) {
	windir, err := windows.GetWindowsDirectory()
	if err != nil || windir == "" {
		t.Fatal(err)
	}
	cmd := filepath.Join(windir, "System32", "cmd.exe")
	if windowsPathAllowed(cmd) {
		t.Fatalf("allowed %s", cmd)
	}
	cased := strings.ToLower(cmd)
	if windowsPathAllowed(cased) {
		t.Fatalf("allowed %s", cased)
	}
	prefixed := "\\\\?\\" + cmd
	if windowsPathAllowed(prefixed) {
		t.Fatalf("allowed %s", prefixed)
	}
	if windowsPathAllowed("") {
		t.Fatal("empty path was allowed")
	}
}

// PCI has no allowlist file: the user's Attach click is the approval, so
// a game outside the Windows directory may be opened.
func TestGameOutsideWindowsIsAllowed(t *testing.T) {
	windir, err := windows.GetWindowsDirectory()
	if err != nil || windir == "" {
		t.Fatal(err)
	}
	if !windowsPathAllowed(filepath.Join(windir+".old", "cmd.exe")) {
		t.Fatalf("sibling of %s was refused", windir)
	}
	game := filepath.Join(t.TempDir(), "Ship.exe")
	if !windowsPathAllowed(game) {
		t.Fatalf("%s was refused", game)
	}
}
