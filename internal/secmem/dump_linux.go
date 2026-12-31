//go:build linux

package secmem

import "golang.org/x/sys/unix"

func dontDump(b []byte) { _ = unix.Madvise(b, unix.MADV_DONTDUMP) }
