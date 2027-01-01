// Package backup reads and writes export files: everything SSHivo knows, in one file that is encrypted
// with a password of its own, so that it can be opened on another computer.
package backup

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"

	"sshivo/internal/model"
	"sshivo/internal/secmem"
	"sshivo/internal/vault"
)

// Ext is the extension of export files.
const Ext = ".sshivo"

// MaxBytes is more than any real export needs.
const MaxBytes = 64 << 20

// MinPassword is the shortest password an export may have.
const MinPassword = 8

const format = "sshivo-export-1"

var (
	ErrBadPassword = errors.New("wrong password, or the file is damaged")
	ErrNotExport   = errors.New("that is not an SSHivo export")
)

// Payload is the content of an export.
type Payload struct {
	Created    int64             `json:"created"`
	Data       model.Data        `json:"data"`
	KnownHosts string            `json:"knownHosts"`
	Settings   *model.Settings   `json:"settings,omitempty"`
	Themes     map[string]string `json:"themes"` // name -> JSON text
	Secrets    vault.Secrets     `json:"secrets"`
}

// Wipe overwrites the secrets.
func (p *Payload) Wipe() { p.Secrets.Wipe() }

// envelope is the file. The cost of the key derivation is fixed by the format: reading it from the
// file would let a prepared file use up all memory.
type envelope struct {
	Format string `json:"format"`
	Salt   []byte `json:"salt"`
	Nonce  []byte `json:"nonce"`
	Data   []byte `json:"data"`
}

func key(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 3, 64*1024, 4, chacha20poly1305.KeySize)
}

// Seal encrypts an export.
func Seal(password string, p Payload) ([]byte, error) {
	if len(password) < MinPassword {
		return nil, errors.New("use at least 8 characters")
	}
	p.Created = time.Now().Unix()
	plain, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	defer secmem.Wipe(plain)
	e := envelope{Format: format, Salt: make([]byte, 16), Nonce: make([]byte, chacha20poly1305.NonceSizeX)}
	for _, b := range [][]byte{e.Salt, e.Nonce} {
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
	}
	k := key(password, e.Salt)
	defer secmem.Wipe(k)
	aead, err := chacha20poly1305.NewX(k)
	if err != nil {
		return nil, err
	}
	e.Data = aead.Seal(nil, e.Nonce, plain, []byte(format))
	return json.Marshal(e)
}

// Encrypted reports whether the file needs a password. A data.json copied from SSHivo's data folder
// does not.
func Encrypted(file []byte) (bool, error) {
	var e envelope
	if json.Unmarshal(file, &e) == nil && e.Format == format {
		return true, nil
	}
	if _, err := plainData(file); err != nil {
		return false, err
	}
	return false, nil
}

func plainData(file []byte) (model.Data, error) {
	var d struct {
		model.Data
		Hosts *[]model.Host `json:"hosts"`
	}
	if err := json.Unmarshal(file, &d); err != nil || d.Hosts == nil {
		return model.Data{}, ErrNotExport
	}
	d.Data.Hosts = *d.Hosts
	return d.Data, nil
}

// Open decrypts an export, or reads a plain data.json.
func Open(password string, file []byte) (p Payload, err error) {
	enc, err := Encrypted(file)
	if err != nil {
		return p, err
	}
	if !enc {
		p.Data, err = plainData(file)
		return p, err
	}
	var e envelope
	if err := json.Unmarshal(file, &e); err != nil || len(e.Nonce) != chacha20poly1305.NonceSizeX {
		return p, ErrNotExport
	}
	k := key(password, e.Salt)
	defer secmem.Wipe(k)
	aead, err := chacha20poly1305.NewX(k)
	if err != nil {
		return p, err
	}
	plain, err := aead.Open(nil, e.Nonce, e.Data, []byte(format))
	if err != nil {
		return p, ErrBadPassword
	}
	defer secmem.Wipe(plain)
	return p, json.Unmarshal(plain, &p)
}
