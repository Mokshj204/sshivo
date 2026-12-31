//go:build darwin || freebsd

package secmem

func dontDump([]byte) {}
