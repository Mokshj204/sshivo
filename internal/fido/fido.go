// Package fido talks to FIDO2 security keys (YubiKey etc.) through Yubico's
// libfido2. On Windows the library is embedded in the executable and loaded at
// run time, so no C compiler or separate install is needed. Other platforms
// get a stub that reports the feature as unavailable.
package fido

import (
	"errors"
	"fmt"
)

// Algorithms understood by MakeCredential.
const (
	AlgEd25519 = "ed25519"
	AlgECDSA   = "ecdsa" // ES256 / NIST P-256
)

// Authenticator-data flag bits (as used in SSH signatures).
const (
	FlagUserPresent  = 0x01
	FlagUserVerified = 0x04
)

// ErrUnsupported means this build/platform has no FIDO2 support.
var ErrUnsupported = errors.New("security keys are only supported on Windows builds for now")

// ErrCancelled is returned when the operation was cancelled.
var ErrCancelled = errors.New("cancelled")

// Device describes one authenticator that can be opened.
type Device struct {
	Path         string `json:"path"`
	Product      string `json:"product"`
	Manufacturer string `json:"manufacturer"`
}

// Credential is the result of enrolling a new key.
type Credential struct {
	Handle    []byte // credential id (the "key handle" in OpenSSH terms)
	PublicKey []byte // raw: 32 bytes for Ed25519, 64 bytes X||Y for P-256
	Alg       string
	Flags     byte
}

// Assertion is the result of one signing operation.
type Assertion struct {
	Signature []byte // Ed25519: 64 raw bytes. ECDSA: DER.
	Flags     byte
	Counter   uint32
}

// Error wraps a libfido2 status code.
type Error struct {
	Code int
	Msg  string
}

func (e *Error) Error() string { return fmt.Sprintf("%s (code 0x%x)", e.Msg, e.Code&0xff) }

// NeedsPIN reports that the device wants a PIN before doing this.
func (e *Error) NeedsPIN() bool { return e.Code == 0x36 }

// BadPIN reports that a PIN was supplied but rejected.
func (e *Error) BadPIN() bool { return e.Code == 0x31 || e.Code == 0x33 }

// PINBlocked reports that the PIN is locked out.
func (e *Error) PINBlocked() bool { return e.Code == 0x32 || e.Code == 0x34 }

// NoCredential reports that this device does not know the credential.
func (e *Error) NoCredential() bool { return e.Code == 0x2e }

// Cancelled reports a user/host cancellation.
func (e *Error) Cancelled() bool { return e.Code == 0x2d }

// Unsupported reports that the device cannot do the requested algorithm/option.
func (e *Error) Unsupported() bool { return e.Code == 0x26 || e.Code == 0x2b || e.Code == 0x2c }
