//go:build !windows && !linux

package secmem

// Harden has no process-wide protection on this platform.
func Harden() []string { return nil }
