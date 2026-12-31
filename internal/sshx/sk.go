package sshx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"sshivo/internal/fido"
	"sshivo/internal/store"
	"sshivo/internal/vault"
)

// OpenSSH "security key" (FIDO2) support: the private key lives on the
// hardware token and signing needs a touch. The public key types are
// sk-ssh-ed25519@openssh.com and sk-ecdsa-sha2-nistp256@openssh.com.

const (
	skEd25519 = "sk-ssh-ed25519@openssh.com"
	skECDSA   = "sk-ecdsa-sha2-nistp256@openssh.com"
)

// FidoEvent tells the UI that we are waiting on (or finished waiting on) a key.
type FidoEvent struct {
	Active  bool   `json:"active"`
	Message string `json:"message"`
}

func appendString(b, s []byte) []byte {
	b = binary.BigEndian.AppendUint32(b, uint32(len(s)))
	return append(b, s...)
}

// skPublicKey builds the SSH public key for a credential.
func skPublicKey(alg, application string, raw []byte) (ssh.PublicKey, error) {
	var w []byte
	switch alg {
	case fido.AlgEd25519:
		if len(raw) != 32 {
			return nil, errors.New("bad Ed25519 public key length")
		}
		w = appendString(w, []byte(skEd25519))
		w = appendString(w, raw)
	case fido.AlgECDSA:
		if len(raw) != 64 {
			return nil, errors.New("bad P-256 public key length")
		}
		q := append([]byte{0x04}, raw...)
		w = appendString(w, []byte(skECDSA))
		w = appendString(w, []byte("nistp256"))
		w = appendString(w, q)
	default:
		return nil, fmt.Errorf("unknown security key type %q", alg)
	}
	w = appendString(w, []byte(application))
	return ssh.ParsePublicKey(w)
}

// skAlg maps a stored key to the fido algorithm name.
func skAlgOf(typ string) string {
	if typ == skECDSA {
		return fido.AlgECDSA
	}
	return fido.AlgEd25519
}

// vaultKeyFromSK describes a security-key credential as a vault.Key.
func vaultKeyFromSK(name string, pub ssh.PublicKey, alg, application string, handle []byte, flags byte) vault.Key {
	typ := "sk-ed25519"
	if alg == fido.AlgECDSA {
		typ = "sk-ecdsa"
	}
	return vault.Key{
		ID: store.NewID(), Name: name, Type: typ,
		PublicKey:   strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))),
		Fingerprint: ssh.FingerprintSHA256(pub),
		Created:     time.Now().Unix(),
		SK:          &vault.SKData{Alg: alg, Application: application, Handle: handle, Flags: flags},
	}
}

// skSigner signs with a security key.
type skSigner struct {
	env         *Env
	ctx         context.Context
	sid         string
	host        string
	pub         ssh.PublicKey
	alg         string
	application string
	handle      []byte
	pin         string
}

// SKSigner returns an ssh.Signer backed by the key's hardware token.
func (e *Env) SKSigner(ctx context.Context, sid, host string, k vault.Key) (ssh.Signer, error) {
	if k.SK == nil {
		return nil, errors.New("not a security key")
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(k.PublicKey))
	if err != nil {
		return nil, fmt.Errorf("stored security key is damaged: %w", err)
	}
	return &skSigner{env: e, ctx: ctx, sid: sid, host: host, pub: pub,
		alg: k.SK.Alg, application: k.SK.Application, handle: k.SK.Handle}, nil
}

func (s *skSigner) PublicKey() ssh.PublicKey { return s.pub }

func (s *skSigner) Sign(_ io.Reader, data []byte) (*ssh.Signature, error) {
	return s.SignWithAlgorithm(nil, data, "")
}

func (s *skSigner) SignWithAlgorithm(_ io.Reader, data []byte, _ string) (*ssh.Signature, error) {
	hash := sha256.Sum256(data)
	ctx, cancel := context.WithTimeout(s.ctx, 90*time.Second)
	defer cancel()

	s.env.emit("fido:wait", FidoEvent{Active: true, Message: "Touch your security key to sign in to " + s.host})
	defer s.env.emit("fido:wait", FidoEvent{Active: false})

	var a *fido.Assertion
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		a, err = fido.Assert(ctx, "", s.application, s.handle, hash[:], s.pin)
		var fe *fido.Error
		if err == nil || !errors.As(err, &fe) || !(fe.NeedsPIN() || fe.BadPIN()) {
			break
		}
		pin, perr := s.askPIN(ctx, fe.BadPIN())
		if perr != nil {
			return nil, perr
		}
		s.pin = pin
	}
	if err != nil {
		return nil, friendlyFidoErr(err)
	}
	return skSignature(s.pub.Type(), s.alg, a)
}

func (s *skSigner) askPIN(ctx context.Context, wrong bool) (string, error) {
	msg := "Enter the PIN of your security key."
	if wrong {
		msg = "Wrong PIN, try again."
	}
	s.env.emit("fido:wait", FidoEvent{Active: false})
	ans, err := s.env.Prompt(ctx, Prompt{
		SessionID: s.sid, Kind: "passphrase", Title: "Security key PIN", Message: msg,
		Host: s.host, Fields: []Field{{Label: "PIN", Secret: true}},
	})
	if err != nil {
		return "", err
	}
	if !ans.OK || len(ans.Values) == 0 || ans.Values[0] == "" {
		return "", ErrCancelled
	}
	s.env.emit("fido:wait", FidoEvent{Active: true, Message: "Touch your security key to sign in to " + s.host})
	return ans.Values[0], nil
}

func (e *Env) emit(event string, data any) {
	if e.Emit != nil {
		e.Emit(event, data)
	}
}

func friendlyFidoErr(err error) error {
	if errors.Is(err, fido.ErrCancelled) || errors.Is(err, context.Canceled) {
		return ErrCancelled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("timed out waiting for the security key")
	}
	var fe *fido.Error
	if errors.As(err, &fe) {
		switch {
		case fe.NoCredential():
			return errors.New("the connected security key does not hold this key. Plug in the right one")
		case fe.PINBlocked():
			return errors.New("the security key PIN is blocked")
		case fe.BadPIN():
			return errors.New("wrong security key PIN")
		}
	}
	return err
}

// skSignature converts a libfido2 assertion to an SSH signature.
func skSignature(format, alg string, a *fido.Assertion) (*ssh.Signature, error) {
	rest := []byte{a.Flags}
	rest = binary.BigEndian.AppendUint32(rest, a.Counter)
	sig := &ssh.Signature{Format: format, Rest: rest}
	switch alg {
	case fido.AlgEd25519:
		if len(a.Signature) != 64 {
			return nil, fmt.Errorf("security key returned a %d-byte signature, expected 64", len(a.Signature))
		}
		sig.Blob = a.Signature
	case fido.AlgECDSA:
		var rs struct{ R, S *big.Int }
		if rest, err := asn1.Unmarshal(a.Signature, &rs); err != nil || len(rest) != 0 {
			return nil, errors.New("security key returned an unreadable ECDSA signature")
		}
		sig.Blob = ssh.Marshal(struct{ R, S *big.Int }{rs.R, rs.S})
	default:
		return nil, errors.New("unknown security key type")
	}
	return sig, nil
}

// EnrollSecurityKey creates a new credential on a connected security key and
// returns it as a vault key (nothing is stored here).
func (e *Env) EnrollSecurityKey(ctx context.Context, name, alg string, resident bool, application string) (vault.Key, error) {
	if alg == "" {
		alg = fido.AlgEd25519
	}
	if application == "" {
		application = "ssh:"
	}
	if !strings.HasPrefix(application, "ssh:") {
		return vault.Key{}, errors.New(`the application must start with "ssh:"`)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	e.emit("fido:wait", FidoEvent{Active: true, Message: "Touch your security key to create the key"})
	defer e.emit("fido:wait", FidoEvent{Active: false})

	pin := ""
	var cred *fido.Credential
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		cred, err = fido.MakeCredential(ctx, "", alg, application, "openssh", resident, pin)
		var fe *fido.Error
		if err == nil || !errors.As(err, &fe) || !(fe.NeedsPIN() || fe.BadPIN()) {
			break
		}
		msg := "Enter the PIN of your security key."
		if fe.BadPIN() {
			msg = "Wrong PIN, try again."
		}
		e.emit("fido:wait", FidoEvent{Active: false})
		ans, perr := e.Prompt(ctx, Prompt{
			Kind: "passphrase", Title: "Security key PIN", Message: msg,
			Fields: []Field{{Label: "PIN", Secret: true}},
		})
		if perr != nil {
			return vault.Key{}, perr
		}
		if !ans.OK || len(ans.Values) == 0 || ans.Values[0] == "" {
			return vault.Key{}, ErrCancelled
		}
		pin = ans.Values[0]
		e.emit("fido:wait", FidoEvent{Active: true, Message: "Touch your security key to create the key"})
	}
	if err != nil {
		var fe *fido.Error
		if errors.As(err, &fe) && fe.Unsupported() && alg == fido.AlgEd25519 {
			return vault.Key{}, errors.New("this security key does not support Ed25519. Choose ECDSA (P-256) instead")
		}
		return vault.Key{}, friendlyFidoErr(err)
	}
	pub, err := skPublicKey(alg, application, cred.PublicKey)
	if err != nil {
		return vault.Key{}, err
	}
	return vaultKeyFromSK(name, pub, alg, application, cred.Handle, cred.Flags), nil
}

// ---- OpenSSH sk key files ---------------------------------------------------

const opensshMagic = "openssh-key-v1\x00"

type wireReader struct {
	b   []byte
	err error
}

func (r *wireReader) u32() uint32 {
	if len(r.b) < 4 {
		r.err = io.ErrUnexpectedEOF
		return 0
	}
	v := binary.BigEndian.Uint32(r.b)
	r.b = r.b[4:]
	return v
}

func (r *wireReader) str() []byte {
	n := r.u32()
	if r.err != nil || uint64(n) > uint64(len(r.b)) {
		r.err = io.ErrUnexpectedEOF
		return nil
	}
	v := r.b[:n]
	r.b = r.b[n:]
	return v
}

func (r *wireReader) byte1() byte {
	if len(r.b) < 1 {
		r.err = io.ErrUnexpectedEOF
		return 0
	}
	v := r.b[0]
	r.b = r.b[1:]
	return v
}

// ParseSKKeyFile reads an unencrypted OpenSSH private key file that holds a
// security-key handle (what `ssh-keygen -t ed25519-sk` writes). ok is false if
// the file is some other kind of key.
func ParseSKKeyFile(name string, pemBytes []byte) (key vault.Key, ok bool, err error) {
	blk, rest := pemDecode(pemBytes)
	_ = rest
	if blk == nil || !bytes.HasPrefix(blk, []byte(opensshMagic)) {
		return vault.Key{}, false, nil
	}
	r := &wireReader{b: blk[len(opensshMagic):]}
	cipher := r.str()
	r.str() // kdf
	r.str() // kdf options
	n := r.u32()
	pubBlob := r.str()
	priv := r.str()
	if r.err != nil || n != 1 {
		return vault.Key{}, false, nil
	}
	typ := ""
	if len(pubBlob) >= 4 {
		pr := &wireReader{b: pubBlob}
		typ = string(pr.str())
	}
	if typ != skEd25519 && typ != skECDSA {
		return vault.Key{}, false, nil
	}
	if string(cipher) != "none" {
		return vault.Key{}, true, errors.New("this security key file is passphrase-protected. Remove the passphrase first: ssh-keygen -p -N \"\" -f <file>")
	}
	pr := &wireReader{b: priv}
	c1, c2 := pr.u32(), pr.u32()
	if pr.err != nil || c1 != c2 {
		return vault.Key{}, true, errors.New("damaged key file")
	}
	pr.str() // key type again
	var raw []byte
	alg := fido.AlgEd25519
	if typ == skECDSA {
		alg = fido.AlgECDSA
		pr.str() // curve
		q := pr.str()
		if len(q) != 65 || q[0] != 0x04 {
			return vault.Key{}, true, errors.New("unsupported EC point in key file")
		}
		raw = q[1:]
	} else {
		raw = append([]byte(nil), pr.str()...)
	}
	application := string(pr.str())
	flags := pr.byte1()
	handle := append([]byte(nil), pr.str()...)
	if pr.err != nil || len(handle) == 0 {
		return vault.Key{}, true, errors.New("damaged key file")
	}
	pub, err := skPublicKey(alg, application, raw)
	if err != nil {
		return vault.Key{}, true, err
	}
	return vaultKeyFromSK(name, pub, alg, application, handle, flags), true, nil
}

// pemDecode extracts the DER body of an OpenSSH private key PEM block.
func pemDecode(b []byte) ([]byte, []byte) {
	s := string(b)
	const head, foot = "-----BEGIN OPENSSH PRIVATE KEY-----", "-----END OPENSSH PRIVATE KEY-----"
	i := strings.Index(s, head)
	if i < 0 {
		return nil, nil
	}
	j := strings.Index(s[i:], foot)
	if j < 0 {
		return nil, nil
	}
	body := s[i+len(head) : i+j]
	body = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, body)
	der, err := base64Std.DecodeString(body)
	if err != nil {
		return nil, nil
	}
	return der, []byte(s[i+j+len(foot):])
}

var base64Std = base64.StdEncoding
