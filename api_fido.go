package main

import (
	"context"
	"errors"
	"strings"

	"sshivo/internal/fido"
	"sshivo/internal/vault"
)

// SecurityKeyStatus says whether FIDO2 support loaded and which authenticators
// are connected right now.
type SecurityKeyStatus struct {
	Available bool          `json:"available"`
	Error     string        `json:"error,omitempty"`
	Devices   []fido.Device `json:"devices"`
}

func (a *App) SecurityKeyStatus() SecurityKeyStatus {
	st := SecurityKeyStatus{Devices: []fido.Device{}}
	if err := fido.Available(); err != nil {
		st.Error = err.Error()
		return st
	}
	st.Available = true
	if ds, err := fido.Devices(); err == nil && ds != nil {
		st.Devices = ds
	} else if err != nil {
		st.Error = err.Error()
	}
	return st
}

// GenerateSecurityKey creates a new key on a connected FIDO2 token and stores
// its handle in the vault. alg: ed25519 | ecdsa.
func (a *App) GenerateSecurityKey(name, alg string, resident bool, application string) (vault.KeyInfo, error) {
	a.touch()
	if strings.TrimSpace(name) == "" {
		return vault.KeyInfo{}, errors.New("give the key a name")
	}
	if !a.vault.Unlocked() {
		return vault.KeyInfo{}, errors.New("unlock the vault first")
	}
	k, err := a.env.EnrollSecurityKey(context.Background(), name, alg, resident, application)
	if err != nil {
		return vault.KeyInfo{}, err
	}
	if err := a.vault.AddKey(k); err != nil {
		return vault.KeyInfo{}, err
	}
	return infoOf(k), nil
}

// CancelSecurityKey aborts a pending "touch your key" wait.
func (a *App) CancelSecurityKey() { fido.CancelActive() }
