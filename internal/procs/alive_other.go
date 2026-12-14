//go:build !windows && !linux

package procs

import (
	"errors"
	"syscall"
)

// processRunning sends signal 0. EPERM still means the pid exists.
func processRunning(pid uint32) bool {
	err := syscall.Kill(int(pid), 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
