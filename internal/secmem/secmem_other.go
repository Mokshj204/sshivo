//go:build !windows && !linux && !darwin && !freebsd

package secmem

// Buf falls back to ordinary memory (still wiped on Free) on platforms without
// a locking implementation.
type Buf struct{ mem []byte }

func New(n int) *Buf                               { return &Buf{mem: make([]byte, (n+15)/16*16)} }
func (b *Buf) Locked() bool                        { return false }
func (b *Buf) Encrypted() bool                     { return false }
func (b *Buf) Use(fn func(key []byte) error) error { return fn(b.mem) }
func (b *Buf) Free() {
	if b != nil {
		clear(b.mem)
		b.mem = nil
	}
}
func (b *Buf) Raw() []byte { return b.mem }
