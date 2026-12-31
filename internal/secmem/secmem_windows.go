//go:build windows

package secmem

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	crypt32   = windows.NewLazySystemDLL("crypt32.dll")
	pProtect  = crypt32.NewProc("CryptProtectMemory")
	pUnprot   = crypt32.NewProc("CryptUnprotectMemory")
	sameProc  = uintptr(0) // CRYPTPROTECT_MEMORY_SAME_PROCESS
	blockSize = 16
)

// Buf is a fixed-size secret buffer.
type Buf struct {
	addr   uintptr
	mem    []byte
	sealed bool
	depth  int // nested Use calls; only the outermost one re-encrypts
	osMem  bool
	locked bool
}

// New allocates a buffer of at least n bytes (rounded up to 16).
func New(n int) *Buf {
	size := (n + blockSize - 1) / blockSize * blockSize
	b := &Buf{}
	addr, err := windows.VirtualAlloc(0, uintptr(size), windows.MEM_COMMIT|windows.MEM_RESERVE, windows.PAGE_READWRITE)
	if err != nil {
		b.mem = make([]byte, size)
		return b
	}
	b.addr, b.osMem = addr, true
	b.locked = windows.VirtualLock(addr, uintptr(size)) == nil
	p := *(*unsafe.Pointer)(unsafe.Pointer(&addr))
	b.mem = unsafe.Slice((*byte)(p), size)
	return b
}

// Locked reports whether the pages are locked out of the pagefile.
func (b *Buf) Locked() bool { return b.locked }

// Encrypted reports whether the OS encrypts the buffer while idle.
func (b *Buf) Encrypted() bool { return b.osMem }

func (b *Buf) crypt(proc *windows.LazyProc) bool {
	if !b.osMem {
		return false
	}
	r, _, _ := proc.Call(b.addr, uintptr(len(b.mem)), sameProc)
	return r != 0
}

// Use decrypts the buffer, runs fn on its bytes, then encrypts it again.
// fn must not keep the slice. The first call on a fresh buffer sees zeros.
func (b *Buf) Use(fn func(key []byte) error) error {
	if b.depth == 0 && b.sealed {
		b.crypt(pUnprot)
		b.sealed = false
	}
	b.depth++
	err := fn(b.mem)
	b.depth--
	if b.depth == 0 {
		b.sealed = b.crypt(pProtect)
	}
	return err
}

// Free wipes and releases the buffer.
func (b *Buf) Free() {
	if b == nil || b.mem == nil {
		return
	}
	clear(b.mem)
	if b.osMem {
		_ = windows.VirtualUnlock(b.addr, uintptr(len(b.mem)))
		_ = windows.VirtualFree(b.addr, 0, windows.MEM_RELEASE)
	}
	b.mem, b.addr, b.sealed = nil, 0, false
}

// Raw exposes the stored bytes without decrypting (tests only).
func (b *Buf) Raw() []byte { return b.mem }
