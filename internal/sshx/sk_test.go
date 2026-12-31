package sshx

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/binary"
	"math/big"
	"testing"

	"golang.org/x/crypto/ssh"

	"sshivo/internal/fido"
)

// authData builds the FIDO authenticator data a token would sign over.
func authData(application string, flags byte, counter uint32) []byte {
	h := sha256.Sum256([]byte(application))
	b := append([]byte(nil), h[:]...)
	b = append(b, flags)
	return binary.BigEndian.AppendUint32(b, counter)
}

func TestSKEd25519(t *testing.T) {
	pubRaw, priv, _ := ed25519.GenerateKey(rand.Reader)
	pub, err := skPublicKey(fido.AlgEd25519, "ssh:", pubRaw)
	if err != nil {
		t.Fatal(err)
	}
	if pub.Type() != skEd25519 {
		t.Fatalf("type %s", pub.Type())
	}
	data := []byte("session-data-to-sign")
	hash := sha256.Sum256(data)
	ad := authData("ssh:", 0x01, 7)
	signed := append(append([]byte(nil), ad...), hash[:]...)
	a := &fido.Assertion{Signature: ed25519.Sign(priv, signed), Flags: 0x01, Counter: 7}
	sig, err := skSignature(pub.Type(), fido.AlgEd25519, a)
	if err != nil {
		t.Fatal(err)
	}
	if err := pub.Verify(data, sig); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := pub.Verify([]byte("other"), sig); err == nil {
		t.Fatal("verified wrong data")
	}
}

func TestSKECDSA(t *testing.T) {
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	raw := make([]byte, 64)
	k.X.FillBytes(raw[:32])
	k.Y.FillBytes(raw[32:])
	pub, err := skPublicKey(fido.AlgECDSA, "ssh:", raw)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("hello ecdsa")
	hash := sha256.Sum256(data)
	signedHash := sha256.Sum256(append(authData("ssh:", 0x05, 99), hash[:]...))
	r, s, _ := ecdsa.Sign(rand.Reader, k, signedHash[:])
	der, _ := asn1.Marshal(struct{ R, S *big.Int }{r, s})
	sig, err := skSignature(pub.Type(), fido.AlgECDSA, &fido.Assertion{Signature: der, Flags: 0x05, Counter: 99})
	if err != nil {
		t.Fatal(err)
	}
	if err := pub.Verify(data, sig); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

// buildSKFile writes the same bytes `ssh-keygen -t ed25519-sk` would.
func buildSKFile(pubRaw, handle []byte, application string, flags byte) []byte {
	var pubBlob []byte
	pubBlob = appendString(pubBlob, []byte(skEd25519))
	pubBlob = appendString(pubBlob, pubRaw)
	pubBlob = appendString(pubBlob, []byte(application))

	var priv []byte
	priv = binary.BigEndian.AppendUint32(priv, 0xdeadbeef)
	priv = binary.BigEndian.AppendUint32(priv, 0xdeadbeef)
	priv = appendString(priv, []byte(skEd25519))
	priv = appendString(priv, pubRaw)
	priv = appendString(priv, []byte(application))
	priv = append(priv, flags)
	priv = appendString(priv, handle)
	priv = appendString(priv, nil) // reserved
	priv = appendString(priv, []byte("comment"))
	for i := byte(1); len(priv)%8 != 0; i++ {
		priv = append(priv, i)
	}

	var b []byte
	b = append(b, opensshMagic...)
	b = appendString(b, []byte("none"))
	b = appendString(b, []byte("none"))
	b = appendString(b, nil)
	b = binary.BigEndian.AppendUint32(b, 1)
	b = appendString(b, pubBlob)
	b = appendString(b, priv)

	enc := base64Std.EncodeToString(b)
	var out bytes.Buffer
	out.WriteString("-----BEGIN OPENSSH PRIVATE KEY-----\n")
	for len(enc) > 70 {
		out.WriteString(enc[:70] + "\n")
		enc = enc[70:]
	}
	out.WriteString(enc + "\n-----END OPENSSH PRIVATE KEY-----\n")
	return out.Bytes()
}

func TestParseSKKeyFile(t *testing.T) {
	pubRaw, _, _ := ed25519.GenerateKey(rand.Reader)
	handle := bytes.Repeat([]byte{0xAB}, 64)
	file := buildSKFile(pubRaw, handle, "ssh:", 0x21)

	k, isSK, err := ParseSKKeyFile("mykey", file)
	if err != nil || !isSK {
		t.Fatalf("isSK=%v err=%v", isSK, err)
	}
	if k.SK == nil || !bytes.Equal(k.SK.Handle, handle) || k.SK.Flags != 0x21 || k.SK.Application != "ssh:" {
		t.Fatalf("bad key data: %+v", k.SK)
	}
	want, _ := skPublicKey(fido.AlgEd25519, "ssh:", pubRaw)
	if k.Fingerprint != ssh.FingerprintSHA256(want) {
		t.Fatal("fingerprint mismatch")
	}
	// A normal key must not be treated as a security key.
	_, isSK, _ = ParseSKKeyFile("x", []byte("not a key"))
	if isSK {
		t.Fatal("garbage reported as sk key")
	}
	g, _ := GenerateKey("ed25519", 0, "plain", "")
	if _, isSK, _ := ParseSKKeyFile("plain", []byte(g.PrivatePEM)); isSK {
		t.Fatal("ordinary ed25519 key reported as sk key")
	}
}
