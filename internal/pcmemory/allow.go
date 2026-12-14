package pcmemory

// allowlistAllows replaces the pc-whitelist.txt allowlist file. In PCI the user's
// click on Attach in the process picker is the approval, and the latch
// (package latch) refuses every pid except the one the user chose, so
// there is no allowlist file. Operating-system executables are still
// refused by the per-OS checks in sensitive_*.go, so they never appear
// in the picker and cannot be opened.
func allowlistAllows(string) bool { return true }
