package sshx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"sshivo/internal/model"
)

func TestGenerateAndParseKeys(t *testing.T) {
	for _, c := range []struct {
		kind string
		bits int
		typ  string
	}{
		{"", 0, ssh.KeyAlgoED25519}, {"rsa", 2048, ssh.KeyAlgoRSA},
		{"ecdsa", 0, ssh.KeyAlgoECDSA256}, {"ecdsa", 384, ssh.KeyAlgoECDSA384}, {"ecdsa", 521, ssh.KeyAlgoECDSA521},
	} {
		k, err := GenerateKey(c.kind, c.bits, "me@pc", "")
		if err != nil {
			t.Fatalf("%s %d: %v", c.kind, c.bits, err)
		}
		if k.Type != c.typ || !strings.HasPrefix(k.PublicKey, c.typ+" ") || !strings.HasSuffix(k.PublicKey, " me@pc") {
			t.Errorf("%s %d: type %s, public key %q", c.kind, c.bits, k.Type, k.PublicKey)
		}
		// People paste keys with stray blank lines and Windows line endings.
		pasted := "\r\n" + strings.ReplaceAll(string(k.PrivatePEM), "\n", "\r\n") + "\r\n"
		p, err := ParseKey("again", pasted, "")
		if err != nil || p.Fingerprint != k.Fingerprint {
			t.Errorf("%s %d: parsing it back gave %q, %v", c.kind, c.bits, p.Fingerprint, err)
		}
	}
	if _, err := GenerateKey("dsa", 0, "x", ""); err == nil {
		t.Error("an unknown key type was accepted")
	}
}

func TestSmallRSAKeysAreNotMade(t *testing.T) {
	k, err := GenerateKey("rsa", 1024, "x", "")
	if err != nil {
		t.Fatal(err)
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(k.PublicKey))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(pub.Marshal()); n < 256 {
		t.Fatalf("the public key is only %d bytes, so the RSA key is too small", n)
	}
}

func TestProtectedKeyParsing(t *testing.T) {
	k, err := GenerateKey("ed25519", 0, "x", "pass")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(k.PrivatePEM), "pass") {
		t.Fatal("the passphrase is in the key file")
	}
	for pass, want := range map[string]string{"": "enter its passphrase", "nope": "wrong passphrase"} {
		if _, err := ParseKey("x", string(k.PrivatePEM), pass); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("passphrase %q: %v", pass, err)
		}
	}
	if _, err := ParseKey("x", string(k.PrivatePEM), "pass"); err != nil {
		t.Error(err)
	}
	if _, err := ParseKey("x", "hello", ""); err == nil {
		t.Error("text that is not a key was accepted")
	}
}

func TestDeployKey(t *testing.T) {
	srv := startFull(t, serverOpts{password: "pw"})
	e, _ := newTestEnv(t)
	h := srv.host("deploy", "password")
	k, err := GenerateKey("ed25519", 0, "me@pc", "")
	if err != nil {
		t.Fatal(err)
	}
	// The key ends up inside a shell command, so anything odd must stop before connecting.
	for _, bad := range []string{"", "not a key", k.PublicKey + "'; reboot; '", k.PublicKey + "\nssh-ed25519 AAAA"} {
		if err := e.DeployKey(testCtx(t), h, bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if n := srv.loginCount(); n != 0 {
		t.Fatalf("connected %d times for keys that are not valid", n)
	}
	if err := e.DeployKey(testCtx(t), h, k.PublicKey+"\n"); err != nil {
		t.Fatal(err)
	}
	srv.snapshot(func() {
		if len(srv.execs) != 1 || strings.Count(srv.execs[0], "'"+k.PublicKey+"'") != 2 || !strings.Contains(srv.execs[0], "umask 077") {
			t.Errorf("ran %q", srv.execs)
		}
	})
}

func TestScpCommand(t *testing.T) {
	e, _ := newTestEnv(t)
	saveHost(t, e, model.Host{ID: "scpjump", Address: "gate", Port: 2200, Username: "j"})
	dir := t.TempDir()
	file := filepath.Join(dir, "a b.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	plain := e.ScpCommand(model.Host{Address: "srv", Port: 22}, []string{file}, "")
	if want := "scp " + shQuote(file) + " " + shQuote("srv:~/"); plain != want {
		t.Errorf("got  %s\nwant %s", plain, want)
	}
	full := e.ScpCommand(model.Host{Address: "srv", Port: 2222, Username: "u", KeyPath: "k", JumpHostID: "scpjump"}, []string{dir}, "/var/www/")
	if want := "scp -r -P 2222 -i " + shQuote("k") + " -J j@gate:2200 " + shQuote(dir) + " " + shQuote("u@srv:/var/www/"); full != want {
		t.Errorf("got  %s\nwant %s", full, want)
	}
}

func TestImportLinksJumpHostsAndSkipsPatterns(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config")
	cfg := "Host *\n  ServerAliveInterval 15\n\nHost gate\n  HostName gate.example.com\n  Port 2200\n\n" +
		"Host inner other\n  HostName %h.example.com\n  User me\n  ProxyJump gate\n  ForwardAgent yes\n"
	if err := os.WriteFile(file, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	hs, err := ImportSSHConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(hs) != 3 {
		t.Fatalf("got %d hosts, want gate, inner and other", len(hs))
	}
	gate, inner := hs[0], hs[1]
	if gate.Port != 2200 || gate.KeepAlive != 15 {
		t.Errorf("gate: port %d, keepalive %d", gate.Port, gate.KeepAlive)
	}
	if inner.Address != "inner.example.com" || inner.Username != "me" || inner.JumpHostID != gate.ID || !inner.AgentForward || inner.Port != 22 {
		t.Errorf("inner: %+v", inner)
	}
	if hs[2].Address != "other.example.com" {
		t.Errorf("other: %q", hs[2].Address)
	}
}
