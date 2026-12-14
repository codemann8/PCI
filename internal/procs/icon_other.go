//go:build !windows && !linux && !darwin

package procs

func iconThreadInit() {}

func loadIcon(string) []byte { return nil }
