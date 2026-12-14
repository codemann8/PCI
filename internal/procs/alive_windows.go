//go:build windows

package procs

import "golang.org/x/sys/windows"

// processRunning uses the exit code. A pid whose process has exited can
// still be opened while any handle to it is open, including PCI's own
// reader session, so a successful OpenProcess alone is not enough.
func processRunning(pid uint32) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil || h == 0 {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}
