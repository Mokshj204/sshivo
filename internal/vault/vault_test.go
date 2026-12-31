package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestVault(t *testing.T) *Vault {
	t.Helper()
	return &Vault{path: filepath.Join(t.TempDir(), "vault.json")}
}

func TestCreateUnlockWrongPassword(t *testing.T) {
	v := newTestVault(t)
	if err := v.Create("correct horse"); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	if v.Unlocked() {
		t.Fatal("still unlocked after Lock")
	}
	if err := v.Unlock("wrong password"); !errors.Is(err, ErrBadSecret) {
		t.Fatalf("want ErrBadSecret, got %v", err)
	}
	if err := v.Unlock("correct horse"); err != nil {
		t.Fatal(err)
	}
	if !v.Unlocked() {
		t.Fatal("not unlocked")
	}
}

func TestShortMasterRejected(t *testing.T) {
	if err := newTestVault(t).Create("short"); err == nil {
		t.Fatal("expected error for short master password")
	}
}

func TestSecretsRoundTripAndNeverOnDiskInClear(t *testing.T) {
	v := newTestVault(t)
	if err := v.Create("correct horse"); err != nil {
		t.Fatal(err)
	}
	const pw = "hunter2-very-secret"
	const pem = "-----BEGIN OPENSSH PRIVATE KEY-----\nTOPSECRETKEYBYTES\n-----END OPENSSH PRIVATE KEY-----\n"
	if err := v.SetPassword("host1", []byte(pw)); err != nil {
		t.Fatal(err)
	}
	if err := v.AddKey(Key{ID: "k1", Name: "mine", Type: "ssh-ed25519", PrivatePEM: []byte(pem), Passphrase: []byte("keypass-secret"), PublicKey: "ssh-ed25519 AAAA", Fingerprint: "SHA256:x"}); err != nil {
		t.Fatal(err)
	}
	if err := v.SetCloud("digitalocean", map[string]string{"token": "do-token-secret"}); err != nil {
		t.Fatal(err)
	}

	raw, _ := os.ReadFile(v.path)
	for _, needle := range []string{pw, "TOPSECRETKEYBYTES", "keypass-secret", "do-token-secret", "digitalocean", "mine"} {
		if bytes.Contains(raw, []byte(needle)) {
			t.Fatalf("vault file contains %q in clear", needle)
		}
	}

	v.Lock()
	if err := v.Unlock("correct horse"); err != nil {
		t.Fatal(err)
	}
	got, ok := v.Password("host1")
	if !ok || string(got) != pw {
		t.Fatalf("password round trip failed: %q %v", got, ok)
	}
	k, ok := v.Key("k1")
	if !ok || string(k.PrivatePEM) != pem || string(k.Passphrase) != "keypass-secret" {
		t.Fatalf("key round trip failed: %+v", k)
	}
	k.Wipe()
	if k.PrivatePEM != nil || k.Passphrase != nil {
		t.Fatal("Wipe left secrets behind")
	}
	if c := v.Cloud("digitalocean"); c["token"] != "do-token-secret" {
		t.Fatalf("cloud round trip failed: %v", c)
	}
	infos := v.Keys()
	if len(infos) != 1 || !infos[0].Encrypted || infos[0].Hardware {
		t.Fatalf("bad KeyInfo: %+v", infos)
	}
}

func TestSetPasswordEmptyDeletes(t *testing.T) {
	v := newTestVault(t)
	_ = v.Create("correct horse")
	_ = v.SetPassword("h", []byte("x"))
	if !v.HasPassword("h") {
		t.Fatal("password missing")
	}
	_ = v.SetPassword("h", nil)
	if v.HasPassword("h") {
		t.Fatal("password not deleted")
	}
}

func TestLockedVaultRefusesWork(t *testing.T) {
	v := newTestVault(t)
	_ = v.Create("correct horse")
	v.Lock()
	if err := v.SetPassword("h", []byte("x")); !errors.Is(err, ErrLocked) {
		t.Fatalf("want ErrLocked, got %v", err)
	}
	if _, ok := v.Password("h"); ok {
		t.Fatal("password readable while locked")
	}
	if _, err := v.AddRecovery(); !errors.Is(err, ErrLocked) {
		t.Fatalf("want ErrLocked, got %v", err)
	}
}

func TestChangePassword(t *testing.T) {
	v := newTestVault(t)
	_ = v.Create("correct horse")
	_ = v.SetPassword("h", []byte("secret"))
	if err := v.ChangePassword("not the password", "another long one"); !errors.Is(err, ErrBadSecret) {
		t.Fatalf("want ErrBadSecret, got %v", err)
	}
	if err := v.ChangePassword("correct horse", "another long one"); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	if err := v.Unlock("correct horse"); !errors.Is(err, ErrBadSecret) {
		t.Fatal("old password still works")
	}
	if err := v.Unlock("another long one"); err != nil {
		t.Fatal(err)
	}
	if p, _ := v.Password("h"); string(p) != "secret" {
		t.Fatal("data lost after password change")
	}
}

func TestRecoveryFlow(t *testing.T) {
	v := newTestVault(t)
	_ = v.Create("correct horse")
	_ = v.SetPassword("h", []byte("secret"))
	if v.HasRecovery() {
		t.Fatal("recovery present before creation")
	}
	code, err := v.AddRecovery()
	if err != nil {
		t.Fatal(err)
	}
	if !v.HasRecovery() {
		t.Fatal("HasRecovery false after AddRecovery")
	}
	if strings.Count(code, "-") < 10 {
		t.Fatalf("code not grouped: %s", code)
	}
	v.Lock()
	if !v.HasRecovery() {
		t.Fatal("HasRecovery must work while locked")
	}

	// Wrong code, wrong-length code.
	other := newTestVault(t)
	_ = other.Create("correct horse")
	otherCode, _ := other.AddRecovery()
	if err := v.RecoverWithCode(otherCode, "brand new master"); !errors.Is(err, ErrBadRecovery) {
		t.Fatalf("other vault's code accepted: %v", err)
	}
	if err := v.RecoverWithCode("ABCD-EFGH", "brand new master"); err == nil {
		t.Fatal("garbage code accepted")
	}
	if v.Unlocked() {
		t.Fatal("failed recovery unlocked the vault")
	}

	// Lower-case, spaces and missing dashes are fine when typed by hand.
	typed := strings.ToLower(strings.ReplaceAll(code, "-", " "))
	if err := v.RecoverWithCode(typed, "brand new master"); err != nil {
		t.Fatal(err)
	}
	if p, _ := v.Password("h"); string(p) != "secret" {
		t.Fatal("data lost through recovery")
	}
	v.Lock()
	if err := v.Unlock("correct horse"); !errors.Is(err, ErrBadSecret) {
		t.Fatal("old master still works after recovery")
	}
	if err := v.Unlock("brand new master"); err != nil {
		t.Fatal(err)
	}

	// Rotation invalidates the old code.
	code2, err := v.AddRecovery()
	if err != nil || code2 == code {
		t.Fatalf("rotation failed: %v", err)
	}
	v.Lock()
	if err := v.RecoverWithCode(code, "yet another one"); !errors.Is(err, ErrBadRecovery) {
		t.Fatalf("old code still valid after rotation: %v", err)
	}

	// Removal.
	_ = v.Unlock("brand new master")
	if err := v.RemoveRecovery(); err != nil {
		t.Fatal(err)
	}
	if v.HasRecovery() {
		t.Fatal("recovery still present")
	}
	v.Lock()
	if err := v.RecoverWithCode(code2, "yet another one"); err == nil {
		t.Fatal("recovery worked after removal")
	}
}

func TestRecoveryFileFormat(t *testing.T) {
	text := RecoveryFileText("vault-id-1", "AAAA-BBBB")
	id, code, err := ParseRecoveryFile(text)
	if err != nil || id != "vault-id-1" || code != "AAAA-BBBB" {
		t.Fatalf("round trip failed: %q %q %v", id, code, err)
	}
	if _, _, err := ParseRecoveryFile("hello world"); err == nil {
		t.Fatal("random text accepted as recovery file")
	}
	if _, _, err := ParseRecoveryFile(recoveryFileHeader + "\nvault: x\n"); err == nil {
		t.Fatal("file without code accepted")
	}
}

func TestOldFormatRejected(t *testing.T) {
	v := newTestVault(t)
	_ = os.WriteFile(v.path, []byte(`{"v":1,"salt":"x"}`), 0o600)
	if err := v.Unlock("whatever long"); !errors.Is(err, ErrOldFormat) {
		t.Fatalf("want ErrOldFormat, got %v", err)
	}
	if err := v.Wipe(); err != nil || v.Exists() {
		t.Fatalf("reset failed: %v", err)
	}
}

func TestTamperedFileDetected(t *testing.T) {
	v := newTestVault(t)
	_ = v.Create("correct horse")
	_ = v.SetPassword("h", []byte("secret"))
	v.Lock()
	b, _ := os.ReadFile(v.path)
	var f file
	_ = json.Unmarshal(b, &f)
	ct := []byte(unb64(f.CT))
	ct[len(ct)/2] ^= 0xff
	f.CT = b64(ct)
	out, _ := json.Marshal(f)
	_ = os.WriteFile(v.path, out, 0o600)
	if err := v.Unlock("correct horse"); err == nil {
		t.Fatal("tampered vault opened")
	}
}

// A secret sealed for one entry must not open as another (AAD binds the label).
func TestSealedFieldBoundToLabel(t *testing.T) {
	dek := make([]byte, dekSize)
	s, err := sealField(dek, "sshivo-field:id:pw:host1", []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := openField(dek, "sshivo-field:id:pw:host2", s); err == nil {
		t.Fatal("field opened under a different label")
	}
	if got, err := openField(dek, "sshivo-field:id:pw:host1", s); err != nil || string(got) != "secret" {
		t.Fatalf("round trip failed: %v", err)
	}
}
