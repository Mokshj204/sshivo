// Package sshx implements SSH terminals, jump hosts, port forwarding and SFTP.
package sshx

import (
	"context"
	"sync"
	"time"

	"sshivo/internal/store"
	"sshivo/internal/vault"
)

// Field is one input in an interactive prompt.
type Field struct {
	Label  string `json:"label"`
	Secret bool   `json:"secret"`
}

// Prompt asks the user something and blocks the connection until answered.
type Prompt struct {
	ID          string   `json:"id"`
	SessionID   string   `json:"sessionId"`
	Kind        string   `json:"kind"` // hostkey | hostkey-changed | password | passphrase | keyboard-interactive
	Title       string   `json:"title"`
	Message     string   `json:"message"`
	Host        string   `json:"host"`
	KeyType     string   `json:"keyType"`
	Fingerprint string   `json:"fingerprint"`
	OldPrints   []string `json:"oldFingerprints"`
	Fields      []Field  `json:"fields"`
	CanSave     bool     `json:"canSave"`
}

type Answer struct {
	OK     bool     `json:"ok"`
	Values []string `json:"values"`
	Save   bool     `json:"save"`
}

// Env bundles what the SSH code needs from the rest of the app.
type Env struct {
	Store  *store.Store
	Vault  *vault.Vault
	Prompt func(ctx context.Context, p Prompt) (Answer, error)
	Emit   func(event string, data any)

	poolMu sync.Mutex
	pool   map[string]*pooled

	patience time.Duration // extra time for a slow server to answer a keepalive; 0 means 30 s
}
