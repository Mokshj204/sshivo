//go:build linux

package secmem

import "golang.org/x/sys/unix"

// Harden applies process-wide protections and returns what it did.
// PR_SET_DUMPABLE=0 stops core dumps and blocks same-user ptrace and
// /proc/<pid>/mem reads (root can still read).
func Harden() []string {
	if unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0) == nil {
		return []string{"core dumps and same-user memory reads disabled"}
	}
	return nil
}
