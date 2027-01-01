package sshx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"sshivo/internal/model"
	"sshivo/internal/paths"
	"sshivo/internal/secmem"
)

// ErrCancelled is returned when the user dismisses a prompt.
var ErrCancelled = errors.New("cancelled")

// authMethods builds the ordered list of authentication methods for a host.
// The returned cleanup must be called when the connection attempt is over.
func (e *Env) authMethods(ctx context.Context, sid string, h model.Host) ([]ssh.AuthMethod, func(), error) {
	var methods []ssh.AuthMethod
	var closers []io.Closer
	cleanup := func() {
		for _, c := range closers {
			c.Close()
		}
	}

	mode := h.Auth
	if mode == "" {
		mode = "auto"
	}
	wantKey := mode == "auto" || mode == "key"
	wantAgent := mode == "auto" || mode == "agent"
	wantPass := mode == "auto" || mode == "password"
	wantKI := mode == "auto" || mode == "interactive"

	if wantKey {
		signers, err := e.explicitSigners(ctx, sid, h)
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		if len(signers) > 0 {
			methods = append(methods, ssh.PublicKeys(signers...))
		}
	}
	if wantAgent {
		if conn, err := dialAgent(); err == nil {
			closers = append(closers, conn)
			methods = append(methods, ssh.PublicKeysCallback(agent.NewClient(conn).Signers))
		}
	}
	if mode == "auto" {
		if signers := defaultSigners(); len(signers) > 0 {
			methods = append(methods, ssh.PublicKeys(signers...))
		}
	}
	if wantPass {
		methods = append(methods, e.passwordMethod(ctx, sid, h))
	}
	if wantKI {
		methods = append(methods, e.interactiveMethod(ctx, sid, h))
	}
	if len(methods) == 0 {
		cleanup()
		return nil, nil, errors.New("no authentication method available for this host")
	}
	return methods, cleanup, nil
}

// explicitSigners loads the key the host is configured with (vault or file).
func (e *Env) explicitSigners(ctx context.Context, sid string, h model.Host) ([]ssh.Signer, error) {
	var pemBytes []byte
	var passphrase []byte
	var name string

	switch {
	case h.KeyID != "":
		if !e.Vault.Unlocked() {
			return nil, errors.New("the vault is locked - unlock it to use the saved key")
		}
		k, ok := e.Vault.Key(h.KeyID)
		if !ok {
			return nil, errors.New("the key assigned to this host no longer exists")
		}
		if k.SK != nil {
			sg, err := e.SKSigner(ctx, sid, h.Label, k)
			if err != nil {
				return nil, err
			}
			return []ssh.Signer{sg}, nil
		}
		defer k.Wipe() // pemBytes/passphrase alias k's buffers; wiped when this function returns
		pemBytes, passphrase, name = k.PrivatePEM, k.Passphrase, k.Name
	case h.KeyPath != "":
		p := expandHome(h.KeyPath)
		b, err := paths.ReadSmall(p, paths.MaxKeyFile)
		if err != nil {
			return nil, fmt.Errorf("cannot read key file: %w", err)
		}
		pemBytes, name = b, filepath.Base(p)
		if k, isSK, err := ParseSKKeyFile(name, b); isSK {
			if err != nil {
				return nil, err
			}
			sg, err := e.SKSigner(ctx, sid, h.Label, k)
			if err != nil {
				return nil, err
			}
			return []ssh.Signer{sg}, nil
		}
	default:
		return nil, nil
	}

	signer, err := ssh.ParsePrivateKey(pemBytes)
	if err == nil {
		return []ssh.Signer{signer}, nil
	}
	if _, ok := errors.AsType[*ssh.PassphraseMissingError](err); !ok {
		return nil, fmt.Errorf("invalid key %q: %w", name, err)
	}

	try := func(pw string) (ssh.Signer, error) { return ssh.ParsePrivateKeyWithPassphrase(pemBytes, []byte(pw)) }
	if len(passphrase) > 0 {
		if s, err := try(string(passphrase)); err == nil {
			return []ssh.Signer{s}, nil
		}
	}
	for attempt := range 3 {
		msg := "Enter the passphrase to unlock this key."
		if attempt > 0 {
			msg = "Wrong passphrase, try again."
		}
		ans, err := e.Prompt(ctx, Prompt{
			SessionID: sid, Kind: "passphrase", Title: "Key passphrase", Message: msg,
			Host: h.Label, Fields: []Field{{Label: name, Secret: true}},
		})
		if err != nil {
			return nil, err
		}
		if !ans.OK || len(ans.Values) == 0 {
			return nil, ErrCancelled
		}
		if s, err := try(ans.Values[0]); err == nil {
			return []ssh.Signer{s}, nil
		}
	}
	return nil, errors.New("wrong key passphrase")
}

// defaultSigners tries ~/.ssh keys that need no passphrase. Encrypted ones are
// skipped so a plain "auto" connect never nags about keys the user did not pick.
func defaultSigners() []ssh.Signer {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var out []ssh.Signer
	for _, n := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
		b, err := paths.ReadSmall(filepath.Join(home, ".ssh", n), paths.MaxKeyFile)
		if err != nil {
			continue
		}
		if s, err := ssh.ParsePrivateKey(b); err == nil {
			out = append(out, s)
		}
	}
	return out
}

func (e *Env) passwordMethod(ctx context.Context, sid string, h model.Host) ssh.AuthMethod {
	tries := 0
	return ssh.RetryableAuthMethod(ssh.PasswordCallback(func() (string, error) {
		tries++
		if tries == 1 && h.ID != "" && e.Vault.Unlocked() {
			if pw, ok := e.Vault.Password(h.ID); ok && len(pw) > 0 {
				s := string(pw)
				secmem.Wipe(pw)
				return s, nil
			}
		}
		msg := fmt.Sprintf("Password for %s@%s", h.Username, h.Address)
		if tries > 1 {
			msg = "Authentication failed. " + msg
		}
		ans, err := e.Prompt(ctx, Prompt{
			SessionID: sid, Kind: "password", Title: "Password required", Message: msg,
			Host: h.Label, Fields: []Field{{Label: "Password", Secret: true}},
			CanSave: e.savedHost(h.ID),
		})
		if err != nil {
			return "", err
		}
		if !ans.OK || len(ans.Values) == 0 {
			return "", ErrCancelled
		}
		if ans.Save && e.savedHost(h.ID) && e.Vault.Unlocked() {
			_ = e.Vault.SetPassword(h.ID, []byte(ans.Values[0]))
		}
		return ans.Values[0], nil
	}), 3)
}

func (e *Env) interactiveMethod(ctx context.Context, sid string, h model.Host) ssh.AuthMethod {
	return ssh.RetryableAuthMethod(ssh.KeyboardInteractive(func(name, instruction string, questions []string, echos []bool) ([]string, error) {
		if len(questions) == 0 {
			return nil, nil
		}
		fields := make([]Field, len(questions))
		for i, q := range questions {
			fields[i] = Field{Label: strings.TrimSpace(q), Secret: i < len(echos) && !echos[i]}
		}
		title := name
		if title == "" {
			title = "Verification required"
		}
		ans, err := e.Prompt(ctx, Prompt{
			SessionID: sid, Kind: "keyboard-interactive", Title: title,
			Message: instruction, Host: h.Label, Fields: fields,
		})
		if err != nil {
			return nil, err
		}
		if !ans.OK {
			return nil, ErrCancelled
		}
		return ans.Values, nil
	}), 3)
}

func expandHome(p string) string {
	if after, ok := strings.CutPrefix(p, "~"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(after, string(filepath.Separator)))
		}
	}
	return p
}

// savedHost reports whether id is a host in the user's list (quick-connect
// targets are not, so there is nowhere to store a password for them).
func (e *Env) savedHost(id string) bool {
	if id == "" {
		return false
	}
	_, ok := e.Store.Host(id)
	return ok
}

// ExpandHome resolves a leading ~ to the user's home directory.
func ExpandHome(p string) string { return expandHome(p) }
