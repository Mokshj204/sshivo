//go:build linux || darwin || freebsd

package secmem

import "golang.org/x/sys/unix"

// Buf is a fixed-size secret buffer. On Unix it is anonymous memory locked into
// RAM (and excluded from core dumps on Linux). There is no OS-level memory
// encryption equivalent, so it is not encrypted while idle.
type Buf struct {
	mem    []byte
	mapped bool
	locked bool
}

func New(n int) *Buf {
	size := (n + 15) / 16 * 16
	b := &Buf{}
	m, err := unix.Mmap(-1, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_ANON|unix.MAP_PRIVATE)
	if err != nil {
		b.mem = make([]byte, size)
		return b
	}
	b.mem, b.mapped = m, true
	b.locked = unix.Mlock(m) == nil
	dontDump(m)
	return b
}

func (b *Buf) Locked() bool    { return b.locked }
func (b *Buf) Encrypted() bool { return false }

func (b *Buf) Use(fn func(key []byte) error) error { return fn(b.mem) }

func (b *Buf) Free() {
	if b == nil || b.mem == nil {
		return
	}
	clear(b.mem)
	if b.mapped {
		if b.locked {
			_ = unix.Munlock(b.mem)
		}
		_ = unix.Munmap(b.mem)
	}
	b.mem = nil
}

func (b *Buf) Raw() []byte { return b.mem }
