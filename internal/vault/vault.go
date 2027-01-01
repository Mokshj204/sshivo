// Package vault keeps secrets (passwords, private keys, cloud credentials) in a
// single file.
//
// Format v2:
//   - A random 256-bit data key (DEK) encrypts the vault.
//   - The DEK is stored "wrapped" in one or more slots. The password slot is
//     unlocked by the master password (Argon2id). An optional recovery slot is
//     unlocked by a random recovery code kept on a USB stick or on paper.
//   - Every secret inside the vault is also sealed on its own, so plaintext
//     secrets exist in memory only while they are being used.
//   - While the vault is unlocked the DEK lives in locked, OS-encrypted memory
//     (see internal/secmem), not in the Go heap.
package vault

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/hkdf"

	"sshivo/internal/paths"
	"sshivo/internal/secmem"
)

var (
	ErrLocked      = errors.New("vault is locked")
	ErrBadSecret   = errors.New("wrong master password")
	ErrBadRecovery = errors.New("that recovery key does not open this vault")
	ErrNoVault     = errors.New("no vault has been created yet")
	ErrOldFormat   = errors.New("this vault was made by an older test version of SSHivo and cannot be opened. Reset the vault to start again")
)

const (
	keyringUser  = "vault-key"
	dekSize      = 32
	slotPassword = "password"
	slotRecovery = "recovery"
)

// Key is a private key (or a hardware-key handle). The secret fields are byte
// slices so they can be wiped; call Wipe when you are done with a Key you got
// from Vault.Key.
type Key struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"` // ed25519, rsa, ecdsa, ...
	PrivatePEM  []byte `json:"-"`
	Passphrase  []byte `json:"-"`
	PublicKey   string `json:"publicKey"`
	Fingerprint string `json:"fingerprint"`
	Created     int64  `json:"created"`
	// SK is set for hardware-backed (FIDO2) keys. Such a key has no private
	// half here: the secret never leaves the security key.
	SK *SKData `json:"sk,omitempty"`
}

// Wipe overwrites the secret fields.
func (k *Key) Wipe() {
	secmem.Wipe(k.PrivatePEM)
	secmem.Wipe(k.Passphrase)
	k.PrivatePEM, k.Passphrase = nil, nil
}

// SKData is what is needed to ask a security key to sign.
type SKData struct {
	Alg         string `json:"alg"` // ed25519 | ecdsa
	Application string `json:"application"`
	Handle      []byte `json:"handle"`
	Flags       byte   `json:"flags"`
}

// KeyInfo is the safe-to-show view of a key (never carries the private half).
type KeyInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	PublicKey   string `json:"publicKey"`
	Fingerprint string `json:"fingerprint"`
	Encrypted   bool   `json:"encrypted"`
	Created     int64  `json:"created"`
	Hardware    bool   `json:"hardware"`
}

// storedKey is a key as kept inside the vault: metadata in clear, secrets sealed.
type storedKey struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Type        string  `json:"type"`
	PublicKey   string  `json:"publicKey"`
	Fingerprint string  `json:"fingerprint"`
	Created     int64   `json:"created"`
	SK          *SKData `json:"sk,omitempty"`
	PEM         string  `json:"pem,omitempty"`
	Pass        string  `json:"pass,omitempty"`
}

type contents struct {
	Passwords map[string]string `json:"passwords"` // hostID -> sealed
	Keys      []storedKey       `json:"keys"`
	Cloud     map[string]string `json:"cloud"` // provider -> sealed JSON
}

type slot struct {
	Type    string `json:"type"`
	Nonce   string `json:"nonce"`
	Wrapped string `json:"wrapped"`
}

type file struct {
	V     int    `json:"v"`
	ID    string `json:"id"`
	KDF   string `json:"kdf"`
	Time  uint32 `json:"t"`
	Mem   uint32 `json:"m"`
	Par   uint8  `json:"p"`
	Salt  string `json:"salt"`
	Slots []slot `json:"slots"`
	Nonce string `json:"nonce"`
	CT    string `json:"ct"`
}

type Vault struct {
	mu   sync.Mutex
	path string
	hdr  file
	dek  *secmem.Buf // nil while locked
	c    contents
}

func New() *Vault { return &Vault{path: paths.File("vault.json")} }

func (v *Vault) Exists() bool {
	_, err := os.Stat(v.path)
	return err == nil
}

func (v *Vault) Unlocked() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.dek != nil
}

// ID is the vault's random identifier (stored in clear; used to match recovery files).
func (v *Vault) ID() string {
	h, err := v.readHeader()
	if err != nil {
		return ""
	}
	return h.ID
}

// ---- crypto helpers ----

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func unb64(s string) []byte {
	b, _ := base64.StdEncoding.DecodeString(s)
	return b
}

func randBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("sshivo: no system randomness: " + err.Error())
	}
	return b
}

func passwordKEK(master string, h file) []byte {
	return argon2.IDKey([]byte(master), unb64(h.Salt), h.Time, h.Mem, h.Par, chacha20poly1305.KeySize)
}

func recoveryKEK(r []byte) []byte {
	out := make([]byte, chacha20poly1305.KeySize)
	rd := hkdf.New(sha256.New, r, nil, []byte("sshivo recovery key v1"))
	_, _ = io.ReadFull(rd, out)
	return out
}

func slotAAD(id, typ string) []byte { return []byte("sshivo-slot:" + typ + ":" + id) }

func wrap(kek, dek []byte, id, typ string) (slot, error) {
	aead, err := chacha20poly1305.NewX(kek)
	if err != nil {
		return slot{}, err
	}
	nonce := randBytes(aead.NonceSize())
	return slot{Type: typ, Nonce: b64(nonce), Wrapped: b64(aead.Seal(nil, nonce, dek, slotAAD(id, typ)))}, nil
}

func unwrap(kek []byte, s slot, id string) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(kek)
	if err != nil {
		return nil, err
	}
	return aead.Open(nil, unb64(s.Nonce), unb64(s.Wrapped), slotAAD(id, s.Type))
}

func (h *file) slot(typ string) (int, bool) {
	for i, s := range h.Slots {
		if s.Type == typ {
			return i, true
		}
	}
	return -1, false
}

func (h *file) setSlot(s slot) {
	if i, ok := h.slot(s.Type); ok {
		h.Slots[i] = s
		return
	}
	h.Slots = append(h.Slots, s)
}

// withDEK runs fn with the data key. Caller must hold v.mu and the vault must be unlocked.
func (v *Vault) withDEK(fn func(dek []byte) error) error {
	if v.dek == nil {
		return ErrLocked
	}
	return v.dek.Use(func(k []byte) error { return fn(k[:dekSize]) })
}

func sealField(dek []byte, aad string, plain []byte) (string, error) {
	aead, err := chacha20poly1305.NewX(dek)
	if err != nil {
		return "", err
	}
	nonce := randBytes(aead.NonceSize())
	return b64(append(nonce, aead.Seal(nil, nonce, plain, []byte(aad))...)), nil
}

func openField(dek []byte, aad, s string) ([]byte, error) {
	raw := unb64(s)
	aead, err := chacha20poly1305.NewX(dek)
	if err != nil {
		return nil, err
	}
	if len(raw) < aead.NonceSize() {
		return nil, errors.New("damaged vault entry")
	}
	return aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], []byte(aad))
}

func (v *Vault) fieldAAD(kind, id string) string {
	return "sshivo-field:" + v.hdr.ID + ":" + kind + ":" + id
}

// sealedFile is a file outside vault.json that only this vault can open.
type sealedFile struct {
	V     int    `json:"v"`
	Vault string `json:"vault"`
	Data  string `json:"data"`
}

// ErrOtherVault means that a file was encrypted by a vault that has since been replaced.
var ErrOtherVault = errors.New("it belongs to a different vault")

// SealFile encrypts a file with the vault's data key. kind keeps one file from being swapped for another.
func (v *Vault) SealFile(kind string, plain []byte) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	f := sealedFile{V: 1, Vault: v.hdr.ID}
	err := v.withDEK(func(dek []byte) (err error) {
		f.Data, err = sealField(dek, v.fieldAAD("file", kind), plain)
		return err
	})
	if err != nil {
		return nil, err
	}
	return json.Marshal(f)
}

// OpenFile decrypts what SealFile returned.
func (v *Vault) OpenFile(kind string, sealed []byte) (plain []byte, err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	var f sealedFile
	if err := json.Unmarshal(sealed, &f); err != nil || f.V != 1 {
		return nil, errors.New("the file is damaged")
	}
	if v.dek == nil {
		return nil, ErrLocked
	}
	if f.Vault != v.hdr.ID {
		return nil, ErrOtherVault
	}
	err = v.withDEK(func(dek []byte) (err error) {
		plain, err = openField(dek, v.fieldAAD("file", kind), f.Data)
		return err
	})
	if err != nil {
		return nil, errors.New("the file is damaged or was changed")
	}
	return plain, nil
}

// ---- persistence ----

func (v *Vault) readHeader() (file, error) {
	b, err := os.ReadFile(v.path)
	if err != nil {
		return file{}, ErrNoVault
	}
	var h file
	if err := json.Unmarshal(b, &h); err != nil {
		return file{}, err
	}
	if h.V != 2 {
		return file{}, ErrOldFormat
	}
	return h, nil
}

// save writes the file. Caller holds v.mu and the vault is unlocked.
func (v *Vault) save() error {
	plain, err := json.Marshal(v.c)
	if err != nil {
		return err
	}
	defer secmem.Wipe(plain)
	err = v.withDEK(func(dek []byte) error {
		aead, err := chacha20poly1305.NewX(dek)
		if err != nil {
			return err
		}
		nonce := randBytes(aead.NonceSize())
		ct := aead.Seal(nil, nonce, plain, []byte("sshivo-vault-v2:"+v.hdr.ID))
		v.hdr.Nonce, v.hdr.CT = b64(nonce), b64(ct)
		return nil
	})
	if err != nil {
		return err
	}
	out, err := json.MarshalIndent(v.hdr, "", " ")
	if err != nil {
		return err
	}
	tmp := v.path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, v.path)
}

// adopt takes a DEK (copied into protected memory) and decrypts the contents.
func (v *Vault) adopt(h file, dek []byte) error {
	aead, err := chacha20poly1305.NewX(dek)
	if err != nil {
		return err
	}
	plain, err := aead.Open(nil, unb64(h.Nonce), unb64(h.CT), []byte("sshivo-vault-v2:"+h.ID))
	if err != nil {
		return errors.New("vault file is damaged")
	}
	defer secmem.Wipe(plain)
	var c contents
	if err := json.Unmarshal(plain, &c); err != nil {
		return err
	}
	if c.Passwords == nil {
		c.Passwords = map[string]string{}
	}
	if c.Cloud == nil {
		c.Cloud = map[string]string{}
	}
	buf := secmem.New(dekSize)
	_ = buf.Use(func(k []byte) error { copy(k, dek); return nil })
	if v.dek != nil {
		v.dek.Free()
	}
	v.hdr, v.c, v.dek = h, c, buf
	return nil
}

// ---- lifecycle ----

func (v *Vault) Create(master string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.Exists() {
		return errors.New("a vault already exists")
	}
	if len(master) < 8 {
		return errors.New("master password must be at least 8 characters")
	}
	h := file{V: 2, ID: b64(randBytes(12)), KDF: "argon2id", Time: 3, Mem: 64 * 1024, Par: 4, Salt: b64(randBytes(16))}
	dek := randBytes(dekSize)
	defer secmem.Wipe(dek)
	kek := passwordKEK(master, h)
	defer secmem.Wipe(kek)
	s, err := wrap(kek, dek, h.ID, slotPassword)
	if err != nil {
		return err
	}
	h.Slots = []slot{s}
	v.hdr = h
	v.c = contents{Passwords: map[string]string{}, Cloud: map[string]string{}}
	buf := secmem.New(dekSize)
	_ = buf.Use(func(k []byte) error { copy(k, dek); return nil })
	v.dek = buf
	if err := v.save(); err != nil {
		v.dek.Free()
		v.dek = nil
		return err
	}
	return nil
}

func (v *Vault) Unlock(master string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	h, err := v.readHeader()
	if err != nil {
		return err
	}
	i, ok := h.slot(slotPassword)
	if !ok {
		return errors.New("vault has no password slot")
	}
	kek := passwordKEK(master, h)
	defer secmem.Wipe(kek)
	dek, err := unwrap(kek, h.Slots[i], h.ID)
	if err != nil {
		return ErrBadSecret
	}
	defer secmem.Wipe(dek)
	return v.adopt(h, dek)
}

func (v *Vault) lockLocked() {
	if v.dek != nil {
		v.dek.Free()
	}
	v.dek, v.c = nil, contents{}
}

func (v *Vault) Lock() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.lockLocked()
}

func (v *Vault) ChangePassword(oldPw, newPw string) error {
	if len(newPw) < 8 {
		return errors.New("master password must be at least 8 characters")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.dek == nil {
		return ErrLocked
	}
	i, ok := v.hdr.slot(slotPassword)
	if !ok {
		return errors.New("vault has no password slot")
	}
	okd := passwordKEK(oldPw, v.hdr)
	_, err := unwrap(okd, v.hdr.Slots[i], v.hdr.ID)
	secmem.Wipe(okd)
	if err != nil {
		return ErrBadSecret
	}
	return v.setPasswordLocked(newPw)
}

// setPasswordLocked replaces the password slot (new salt). Caller holds v.mu, vault unlocked.
func (v *Vault) setPasswordLocked(newPw string) error {
	v.hdr.Salt = b64(randBytes(16))
	kek := passwordKEK(newPw, v.hdr)
	defer secmem.Wipe(kek)
	var s slot
	err := v.withDEK(func(dek []byte) (err error) {
		s, err = wrap(kek, dek, v.hdr.ID, slotPassword)
		return err
	})
	if err != nil {
		return err
	}
	v.hdr.setSlot(s)
	return v.save() // never call save inside withDEK: Use() must not nest
}

// Remember stores the data key in the OS credential store so the vault can
// unlock on launch. Pass false to forget it.
func (v *Vault) Remember(on bool) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !on {
		_ = keyring.Delete(paths.AppID(), keyringUser)
		return nil
	}
	return v.withDEK(func(dek []byte) error {
		return keyring.Set(paths.AppID(), keyringUser, b64(dek))
	})
}

// AutoUnlock tries the key saved in the OS credential store.
func (v *Vault) AutoUnlock() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	h, err := v.readHeader()
	if err != nil {
		return false
	}
	s, err := keyring.Get(paths.AppID(), keyringUser)
	if err != nil {
		return false
	}
	dek := unb64(s)
	defer secmem.Wipe(dek)
	if len(dek) != dekSize {
		return false
	}
	return v.adopt(h, dek) == nil
}

// Wipe deletes the vault file entirely (used by "reset vault").
func (v *Vault) Wipe() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.lockLocked()
	_ = keyring.Delete(paths.AppID(), keyringUser)
	err := os.Remove(v.path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (v *Vault) mutate(fn func(dek []byte) error) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.dek == nil {
		return ErrLocked
	}
	if err := v.withDEK(fn); err != nil {
		return err
	}
	return v.save()
}

// ---- recovery key ----

var codeEnc = base32.StdEncoding.WithPadding(base32.NoPadding)

// FormatCode renders raw recovery bytes as XXXX-XXXX-... for people.
func formatCode(r []byte) string {
	s := codeEnc.EncodeToString(r)
	var parts []string
	for len(s) > 4 {
		parts = append(parts, s[:4])
		s = s[4:]
	}
	parts = append(parts, s)
	return strings.Join(parts, "-")
}

// ParseCode turns a typed or pasted recovery code back into bytes.
func ParseCode(code string) ([]byte, error) {
	clean := strings.ToUpper(strings.NewReplacer("-", "", " ", "", "\n", "", "\r", "", "\t", "").Replace(code))
	r, err := codeEnc.DecodeString(clean)
	if err != nil || len(r) != dekSize {
		return nil, errors.New("that is not a valid recovery code")
	}
	return r, nil
}

// HasRecovery reports whether a recovery slot exists. Works while locked.
func (v *Vault) HasRecovery() bool {
	h, err := v.readHeader()
	if err != nil {
		return false
	}
	_, ok := h.slot(slotRecovery)
	return ok
}

// AddRecovery creates (or replaces) the recovery key and returns its code. The
// code is shown once; SSHivo does not keep it.
func (v *Vault) AddRecovery() (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.dek == nil {
		return "", ErrLocked
	}
	r := randBytes(dekSize)
	defer secmem.Wipe(r)
	kek := recoveryKEK(r)
	defer secmem.Wipe(kek)
	var s slot
	err := v.withDEK(func(dek []byte) (err error) {
		s, err = wrap(kek, dek, v.hdr.ID, slotRecovery)
		return err
	})
	if err != nil {
		return "", err
	}
	v.hdr.setSlot(s)
	if err := v.save(); err != nil {
		return "", err
	}
	return formatCode(r), nil
}

func (v *Vault) RemoveRecovery() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.dek == nil {
		return ErrLocked
	}
	out := v.hdr.Slots[:0]
	for _, s := range v.hdr.Slots {
		if s.Type != slotRecovery {
			out = append(out, s)
		}
	}
	v.hdr.Slots = out
	return v.save()
}

// RecoverWithCode opens the vault with a recovery code and sets a new master
// password. The recovery key stays valid.
func (v *Vault) RecoverWithCode(code, newMaster string) error {
	if len(newMaster) < 8 {
		return errors.New("master password must be at least 8 characters")
	}
	r, err := ParseCode(code)
	if err != nil {
		return err
	}
	defer secmem.Wipe(r)
	v.mu.Lock()
	defer v.mu.Unlock()
	h, err := v.readHeader()
	if err != nil {
		return err
	}
	i, ok := h.slot(slotRecovery)
	if !ok {
		return errors.New("this vault has no recovery key")
	}
	kek := recoveryKEK(r)
	defer secmem.Wipe(kek)
	dek, err := unwrap(kek, h.Slots[i], h.ID)
	if err != nil {
		return ErrBadRecovery
	}
	defer secmem.Wipe(dek)
	if err := v.adopt(h, dek); err != nil {
		return err
	}
	return v.setPasswordLocked(newMaster)
}

const recoveryFileHeader = "SSHivo vault recovery key"

// RecoveryFileText is the content written to sshivo-recovery.key.
func RecoveryFileText(vaultID, code string) string {
	return recoveryFileHeader + "\n" +
		"Keep this file on a USB stick in a safe place. Anyone who has it can open your SSHivo vault.\n" +
		"vault: " + vaultID + "\n" +
		"code: " + code + "\n"
}

// ParseRecoveryFile extracts the vault id and code from a recovery file.
func ParseRecoveryFile(text string) (vaultID, code string, err error) {
	if !strings.HasPrefix(strings.TrimSpace(text), recoveryFileHeader) {
		return "", "", errors.New("that is not an SSHivo recovery file")
	}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "vault:"):
			vaultID = strings.TrimSpace(strings.TrimPrefix(line, "vault:"))
		case strings.HasPrefix(line, "code:"):
			code = strings.TrimSpace(strings.TrimPrefix(line, "code:"))
		}
	}
	if code == "" {
		return "", "", errors.New("the recovery file has no code in it")
	}
	return vaultID, code, nil
}

// ---- passwords ----

func (v *Vault) Password(hostID string) ([]byte, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.dek == nil {
		return nil, false
	}
	s, ok := v.c.Passwords[hostID]
	if !ok {
		return nil, false
	}
	var out []byte
	err := v.withDEK(func(dek []byte) error {
		var err error
		out, err = openField(dek, v.fieldAAD("pw", hostID), s)
		return err
	})
	if err != nil {
		return nil, false
	}
	return out, true
}

func (v *Vault) SetPassword(hostID string, pw []byte) error {
	return v.mutate(func(dek []byte) error {
		if len(pw) == 0 {
			delete(v.c.Passwords, hostID)
			return nil
		}
		s, err := sealField(dek, v.fieldAAD("pw", hostID), pw)
		if err != nil {
			return err
		}
		v.c.Passwords[hostID] = s
		return nil
	})
}

func (v *Vault) HasPassword(hostID string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.dek == nil {
		return false
	}
	_, ok := v.c.Passwords[hostID]
	return ok
}

// ---- keys ----

func (v *Vault) Keys() []KeyInfo {
	v.mu.Lock()
	defer v.mu.Unlock()
	out := []KeyInfo{}
	for _, k := range v.c.Keys {
		out = append(out, KeyInfo{k.ID, k.Name, k.Type, k.PublicKey, k.Fingerprint, k.Pass != "", k.Created, k.SK != nil})
	}
	return out
}

// Key returns a copy of a key with its secrets decrypted. Call Wipe on it when done.
func (v *Vault) Key(id string) (Key, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.dek == nil {
		return Key{}, false
	}
	for _, sk := range v.c.Keys {
		if sk.ID != id {
			continue
		}
		k := Key{ID: sk.ID, Name: sk.Name, Type: sk.Type, PublicKey: sk.PublicKey, Fingerprint: sk.Fingerprint, Created: sk.Created, SK: sk.SK}
		err := v.withDEK(func(dek []byte) error {
			var err error
			if sk.PEM != "" {
				if k.PrivatePEM, err = openField(dek, v.fieldAAD("key-pem", sk.ID), sk.PEM); err != nil {
					return err
				}
			}
			if sk.Pass != "" {
				if k.Passphrase, err = openField(dek, v.fieldAAD("key-pass", sk.ID), sk.Pass); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			k.Wipe()
			return Key{}, false
		}
		return k, true
	}
	return Key{}, false
}

// AddKey stores a key. The secret fields of k are wiped after they are sealed.
func (v *Vault) AddKey(k Key) error {
	defer k.Wipe()
	return v.mutate(func(dek []byte) error {
		sk := storedKey{ID: k.ID, Name: k.Name, Type: k.Type, PublicKey: k.PublicKey, Fingerprint: k.Fingerprint, Created: k.Created, SK: k.SK}
		var err error
		if len(k.PrivatePEM) > 0 {
			if sk.PEM, err = sealField(dek, v.fieldAAD("key-pem", k.ID), k.PrivatePEM); err != nil {
				return err
			}
		}
		if len(k.Passphrase) > 0 {
			if sk.Pass, err = sealField(dek, v.fieldAAD("key-pass", k.ID), k.Passphrase); err != nil {
				return err
			}
		}
		v.c.Keys = append(v.c.Keys, sk)
		return nil
	})
}

func (v *Vault) DeleteKey(id string) error {
	return v.mutate(func([]byte) error {
		out := v.c.Keys[:0]
		for _, k := range v.c.Keys {
			if k.ID != id {
				out = append(out, k)
			}
		}
		v.c.Keys = out
		return nil
	})
}

func (v *Vault) RenameKey(id, name string) error {
	return v.mutate(func([]byte) error {
		for i := range v.c.Keys {
			if v.c.Keys[i].ID == id {
				v.c.Keys[i].Name = name
			}
		}
		return nil
	})
}

// ---- cloud credentials ----

func (v *Vault) Cloud(provider string) map[string]string {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.dek == nil {
		return nil
	}
	s, ok := v.c.Cloud[provider]
	if !ok {
		return map[string]string{}
	}
	m := map[string]string{}
	_ = v.withDEK(func(dek []byte) error {
		raw, err := openField(dek, v.fieldAAD("cloud", provider), s)
		if err != nil {
			return err
		}
		defer secmem.Wipe(raw)
		return json.Unmarshal(raw, &m)
	})
	return m
}

func (v *Vault) SetCloud(provider string, creds map[string]string) error {
	return v.mutate(func(dek []byte) error {
		if len(creds) == 0 {
			delete(v.c.Cloud, provider)
			return nil
		}
		raw, err := json.Marshal(creds)
		if err != nil {
			return err
		}
		defer secmem.Wipe(raw)
		s, err := sealField(dek, v.fieldAAD("cloud", provider), raw)
		if err != nil {
			return fmt.Errorf("seal cloud credentials: %w", err)
		}
		v.c.Cloud[provider] = s
		return nil
	})
}
