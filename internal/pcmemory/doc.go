// Package pcmemory reads and writes the memory of another process.
//
// It is copied from the PC memory code of a fork of SNI (services/pcmemory,
// MIT licensed; SNI is https://github.com/alttpo/sni, see
// LICENSE.SNI) with two changes: the gRPC service moved to package server,
// where every call goes through the user's latch, and the allowlist file
// was removed (see allow.go). The per-OS readers are unchanged:
// ReadProcessMemory/WriteProcessMemory on Windows, process_vm_readv/writev
// on Linux, and mach_vm_read_overwrite/mach_vm_write on macOS.
package pcmemory
