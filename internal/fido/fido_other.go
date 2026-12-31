//go:build !windows

package fido

import "context"

// SetDir is a no-op on this platform.
func SetDir(string) {}

// Available reports whether libfido2 could be loaded.
func Available() error { return ErrUnsupported }

// Devices lists connected authenticators.
func Devices() ([]Device, error) { return nil, ErrUnsupported }

// MakeCredential enrolls a new credential.
func MakeCredential(ctx context.Context, dev, alg, application, user string, resident bool, pin string) (*Credential, error) {
	return nil, ErrUnsupported
}

// Assert signs a 32-byte client-data hash with an existing credential.
func Assert(ctx context.Context, dev, application string, handle, hash []byte, pin string) (*Assertion, error) {
	return nil, ErrUnsupported
}

// CancelActive aborts the operation currently waiting for a touch.
func CancelActive() {}
