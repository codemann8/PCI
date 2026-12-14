package server

import "strings"

// matchesFilter is the executable filter from SNI's PC protocol: empty matches anything, a
// name ending in .exe also matches the name without it, otherwise the
// whole file name must match, ignoring case.
func matchesFilter(exe, filter string) bool {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return true
	}
	exe = strings.ToLower(exe)
	filter = strings.ToLower(filter)
	if exe == filter {
		return true
	}
	if strings.HasSuffix(filter, ".exe") {
		return strings.TrimSuffix(exe, ".exe") == strings.TrimSuffix(filter, ".exe")
	}
	return false
}
