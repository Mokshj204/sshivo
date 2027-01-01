package sshx

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"sshivo/internal/model"
	"sshivo/internal/paths"
	"sshivo/internal/vault"
)

func makeKey(t *testing.T, kind, passphrase string) (vault.Key, ssh.PublicKey, string) {
	t.Helper()
	k, err := GenerateKey(kind, 0, "test key", passphrase)
	if err != nil {
		t.Fatal(err)
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(k.PublicKey))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "id")
	if err := os.WriteFile(file, k.PrivatePEM, 0o600); err != nil {
		t.Fatal(err)
	}
	return k, pub, file
}

func TestKeyFileLogin(t *testing.T) {
	for _, kind := range []string{"ed25519", "ecdsa", "rsa"} {
		t.Run(kind, func(t *testing.T) {
			_, pub, file := makeKey(t, kind, "")
			srv := startFull(t, serverOpts{key: pub})
			e, _ := newTestEnv(t)
			h := srv.host("key-"+kind, "key")
			h.KeyPath = file
			msg, err := e.TestConnection(testCtx(t), h)
			if err != nil || !strings.HasPrefix(msg, "Connected in ") {
				t.Fatalf("%q, %v", msg, err)
			}
		})
	}
}

func TestWrongKeyIsRefused(t *testing.T) {
	_, pub, _ := makeKey(t, "ed25519", "")
	_, _, other := makeKey(t, "ed25519", "")
	srv := startFull(t, serverOpts{key: pub})
	e, _ := newTestEnv(t)
	h := srv.host("wrongkey", "key")
	h.KeyPath = other
	if _, err := e.TestConnection(testCtx(t), h); err == nil {
		t.Fatal("a key the server does not know was accepted")
	}
	if n := srv.loginCount(); n != 0 {
		t.Fatalf("%d logins, want 0", n)
	}
}

func TestMissingKeyFileIsExplained(t *testing.T) {
	srv := startFull(t, serverOpts{password: "pw"})
	e, _ := newTestEnv(t)
	h := srv.host("nofile", "key")
	h.KeyPath = filepath.Join(t.TempDir(), "nope")
	if _, err := e.TestConnection(testCtx(t), h); err == nil || !strings.Contains(err.Error(), "cannot read key file") {
		t.Fatalf("got %v", err)
	}
}

func TestEncryptedKeyAsksForPassphrase(t *testing.T) {
	_, pub, file := makeKey(t, "ed25519", "open sesame")
	srv := startFull(t, serverOpts{key: pub})
	e, _ := newTestEnv(t)
	h := srv.host("enckey", "key")
	h.KeyPath = file

	tries := 0
	log := answer(e, func(p Prompt) Answer {
		if p.Kind != "passphrase" {
			return Answer{OK: true}
		}
		if len(p.Fields) != 1 || !p.Fields[0].Secret {
			t.Errorf("the passphrase field is not hidden: %+v", p.Fields)
		}
		tries++
		if tries == 1 {
			return Answer{OK: true, Values: []string{"wrong"}}
		}
		return Answer{OK: true, Values: []string{"open sesame"}}
	})
	if _, err := e.TestConnection(testCtx(t), h); err != nil {
		t.Fatal(err)
	}
	if n := log.count("passphrase"); n != 2 {
		t.Fatalf("asked %d times, want 2 (wrong, then right)", n)
	}

	answer(e, func(Prompt) Answer { return Answer{OK: false} })
	if _, err := e.TestConnection(testCtx(t), h); !errors.Is(err, ErrCancelled) {
		t.Fatalf("cancelling the passphrase gave %v", err)
	}
}

func TestVaultKeyAndSavedPassword(t *testing.T) {
	k, pub, _ := makeKey(t, "ed25519", "secret")
	e, _ := newTestEnv(t)
	t.Cleanup(func() { e.Vault.Lock(); _ = os.Remove(paths.File("vault.json")) })
	if err := e.Vault.Create("a long master password"); err != nil {
		t.Fatal(err)
	}
	id := k.ID
	if err := e.Vault.AddKey(k); err != nil {
		t.Fatal(err)
	}
	log := answer(e, nil) // accepts host keys, refuses to answer anything else

	srv := startFull(t, serverOpts{key: pub})
	h := srv.host("vaultkey", "key")
	h.KeyID = id
	if _, err := e.TestConnection(testCtx(t), h); err != nil {
		t.Fatalf("key from the vault: %v", err)
	}

	srv2 := startFull(t, serverOpts{password: "saved pw"})
	h2 := srv2.host("vaultpw", "password")
	if err := e.Vault.SetPassword(h2.ID, []byte("saved pw")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.TestConnection(testCtx(t), h2); err != nil {
		t.Fatalf("password from the vault: %v", err)
	}
	if n := log.count("password") + log.count("passphrase"); n != 0 {
		t.Fatalf("asked %v although everything was saved", log.kinds())
	}

	e.Vault.Lock()
	if _, err := e.TestConnection(testCtx(t), h); err == nil || !strings.Contains(err.Error(), "vault is locked") {
		t.Fatalf("locked vault gave %v", err)
	}
}

func TestPasswordIsSavedOnlyWhenAsked(t *testing.T) {
	srv := startFull(t, serverOpts{password: "pw"})
	e, _ := newTestEnv(t)
	t.Cleanup(func() { e.Vault.Lock(); _ = os.Remove(paths.File("vault.json")) })
	if err := e.Vault.Create("a long master password"); err != nil {
		t.Fatal(err)
	}
	h := srv.host("savepw", "password")
	saveHost(t, e, h)
	for _, save := range []bool{false, true} {
		answer(e, func(p Prompt) Answer { return Answer{OK: true, Values: []string{"pw"}, Save: save} })
		if _, err := e.TestConnection(testCtx(t), h); err != nil {
			t.Fatal(err)
		}
		if got := e.Vault.HasPassword(h.ID); got != save {
			t.Fatalf("save=%v but the vault has it: %v", save, got)
		}
	}
}

func TestWrongPasswordIsAskedAgain(t *testing.T) {
	srv := startFull(t, serverOpts{password: "right"})
	e, _ := newTestEnv(t)
	n := 0
	answer(e, func(p Prompt) Answer {
		if p.Kind != "password" {
			return Answer{OK: true}
		}
		n++
		if n == 1 {
			return Answer{OK: true, Values: []string{"wrong"}}
		}
		if !strings.HasPrefix(p.Message, "Authentication failed") {
			t.Errorf("the second prompt does not say the first failed: %q", p.Message)
		}
		return Answer{OK: true, Values: []string{"right"}}
	})
	if _, err := e.TestConnection(testCtx(t), srv.host("retry", "password")); err != nil || n != 2 {
		t.Fatalf("err %v after %d prompts", err, n)
	}
}

func TestKeyboardInteractive(t *testing.T) {
	srv := startFull(t, serverOpts{code: "123456"})
	e, _ := newTestEnv(t)
	log := answer(e, func(p Prompt) Answer {
		if p.Kind == "keyboard-interactive" {
			if p.Title != "Two-factor" || len(p.Fields) != 1 || p.Fields[0].Label != "Code:" || !p.Fields[0].Secret {
				t.Errorf("prompt does not match the server's question: %+v", p)
			}
			return Answer{OK: true, Values: []string{"123456"}}
		}
		return Answer{OK: true}
	})
	if _, err := e.TestConnection(testCtx(t), srv.host("2fa", "interactive")); err != nil {
		t.Fatal(err)
	}
	if log.count("keyboard-interactive") != 1 {
		t.Fatalf("prompts: %v", log.kinds())
	}
}

// A server that accepts the TCP connection and then says nothing must not block a cancelled connect.
func TestCancelStopsAHungHandshake(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	e, _ := newTestEnv(t)
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	p, _ := strconv.Atoi(port)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = e.Dial(ctx, "s", model.Host{ID: "hung", Address: "127.0.0.1", Port: p, Username: "u", Auth: "password"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v to give up", d)
	}
}

func TestHostKeyChecks(t *testing.T) {
	key1, key2 := newSigner(t), newSigner(t)
	srv := startFull(t, serverOpts{password: "pw", hostKey: key1})
	e, _ := newTestEnv(t)
	h := srv.host("hk", "password")
	connect := func(accept bool) (*promptLog, error) {
		log := answer(e, func(p Prompt) Answer {
			if p.Kind == "password" {
				return Answer{OK: true, Values: []string{"pw"}}
			}
			return Answer{OK: accept}
		})
		_, err := e.TestConnection(testCtx(t), h)
		return log, err
	}

	if log, err := connect(false); err == nil || log.count("password") != 0 {
		t.Fatalf("declined host key: err %v, prompts %v (the password must never be asked)", err, log.kinds())
	}
	log, err := connect(true)
	if err != nil || log.count("hostkey") != 1 {
		t.Fatalf("first connect: %v %v", err, log.kinds())
	}
	if got, want := log.seen[0].Fingerprint, ssh.FingerprintSHA256(key1.PublicKey()); got != want {
		t.Fatalf("showed fingerprint %s, want %s", got, want)
	}
	if log, err := connect(false); err != nil || log.count("hostkey") != 0 {
		t.Fatalf("a trusted host asked again: %v %v", err, log.kinds())
	}

	// Same address, different key: what an interception looks like.
	srv.stop()
	startFull(t, serverOpts{password: "pw", hostKey: key2, addr: srv.addr})
	log, err = connect(false)
	if err == nil || log.count("hostkey-changed") != 1 || log.count("password") != 0 {
		t.Fatalf("changed key, declined: err %v, prompts %v", err, log.kinds())
	}
	if want := ssh.FingerprintSHA256(key1.PublicKey()); len(log.seen[0].OldPrints) != 1 || log.seen[0].OldPrints[0] != want {
		t.Fatalf("old fingerprints %v, want %s", log.seen[0].OldPrints, want)
	}
	if log, err := connect(true); err != nil || log.count("hostkey-changed") != 1 {
		t.Fatalf("declining must not have saved the new key: %v %v", err, log.kinds())
	}
	if log, err := connect(false); err != nil {
		t.Fatalf("new key was not saved: %v %v", err, log.kinds())
	}

	if err := e.ForgetHost(h.Address, h.Port); err != nil {
		t.Fatal(err)
	}
	if log, err := connect(true); err != nil || log.count("hostkey") != 1 {
		t.Fatalf("after forgetting the host: %v %v", err, log.kinds())
	}
	found := false
	for _, k := range e.ListKnownHosts() {
		found = found || k.Fingerprint == ssh.FingerprintSHA256(key2.PublicKey())
	}
	if !found {
		t.Fatal("the saved key is missing from the known hosts list")
	}
}

func TestJumpHost(t *testing.T) {
	jump := startFull(t, serverOpts{password: "pw"})
	target := startFull(t, serverOpts{password: "pw"})
	e, _ := newTestEnv(t)
	j := jump.host("jump", "password")
	saveHost(t, e, j)
	h := target.host("behind", "password")
	h.JumpHostID = j.ID

	l, err := e.Acquire(testCtx(t), "s", h)
	if err != nil {
		t.Fatal(err)
	}
	jump.snapshot(func() {
		if len(jump.dialed) != 1 || jump.dialed[0] != target.addr {
			t.Errorf("the jump host was asked for %v, want %s", jump.dialed, target.addr)
		}
	})
	waitFor(t, func() bool { return target.loginCount() == 1 }, "the login on the target") // counted just after the client is in
	l.Close()

	// Losing the jump host must be noticed as losing the connection.
	l, err = e.Acquire(testCtx(t), "s", h)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	jump.dropAll()
	select {
	case <-l.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the lost jump host was not noticed")
	}
}

func TestBadJumpHosts(t *testing.T) {
	e, _ := newTestEnv(t)
	saveHost(t, e, model.Host{ID: "la", Address: "a", JumpHostID: "lb"})
	saveHost(t, e, model.Host{ID: "lb", Address: "b", JumpHostID: "la"})
	saveHost(t, e, model.Host{ID: "serial", Kind: "serial"})
	for jump, want := range map[string]string{"la": "loop", "gone": "no longer exists", "serial": "not an SSH host"} {
		_, err := e.Dial(testCtx(t), "s", model.Host{ID: "x", Address: "127.0.0.1", JumpHostID: jump})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("jump via %s: got %v, want %q", jump, err, want)
		}
	}
}
