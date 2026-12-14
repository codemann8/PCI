//go:build linux

package procs

import (
	"os"
	"strconv"
	"strings"
)

// processRunning is false for a missing pid and for a zombie.
func processRunning(pid uint32) bool {
	data, err := os.ReadFile("/proc/" + strconv.FormatUint(uint64(pid), 10) + "/stat")
	if err != nil {
		return false
	}
	text := string(data)
	end := strings.LastIndex(text, ")")
	if end < 0 || end+2 >= len(text) {
		return false
	}
	state := text[end+2]
	return state != 'Z' && state != 'X'
}
