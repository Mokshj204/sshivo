// Package secmem keeps small secrets (the vault's data key) out of Go's heap.
//
// The bytes live in memory obtained straight from the operating system, are
// locked so they never reach the pagefile/swap, and (on Windows) are encrypted
// by the OS while idle, so a memory dump taken between uses contains only
// ciphertext. It does not protect against code running inside the process or
// against a debugger-level attacker who catches the key mid-use.
package secmem

import "runtime"

// Wipe overwrites b with zeros.
func Wipe(b []byte) {
	clear(b)
	runtime.KeepAlive(b)
}
