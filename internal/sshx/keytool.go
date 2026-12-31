package sshx

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"sshivo/internal/model"
	"sshivo/internal/store"
	"sshivo/internal/vault"
)

func describe(name string, signer ssh.Signer, privPEM, passphrase, comment string) vault.Key {
	pub := signer.PublicKey()
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
	if comment != "" {
		line += " " + comment
	}
	return vault.Key{
		ID: store.NewID(), Name: name, Type: pub.Type(),
		PrivatePEM: []byte(privPEM), Passphrase: []byte(passphrase),
		PublicKey: line, Fingerprint: ssh.FingerprintSHA256(pub),
		Created: time.Now().Unix(),
	}
}

// GenerateKey makes a new key pair. kind: ed25519 | rsa | ecdsa.
func GenerateKey(kind string, bits int, name, passphrase string) (vault.Key, error) {
	var priv any
	var err error
	switch kind {
	case "ed25519", "":
		_, priv, err = ed25519.GenerateKey(rand.Reader)
	case "rsa":
		if bits < 2048 {
			bits = 3072
		}
		priv, err = rsa.GenerateKey(rand.Reader, bits)
	case "ecdsa":
		curve := elliptic.P256()
		switch bits {
		case 384:
			curve = elliptic.P384()
		case 521:
			curve = elliptic.P521()
		}
		priv, err = ecdsa.GenerateKey(curve, rand.Reader)
	default:
		return vault.Key{}, errors.New("unknown key type")
	}
	if err != nil {
		return vault.Key{}, err
	}
	var block *pem.Block
	if passphrase != "" {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(priv, name, []byte(passphrase))
	} else {
		block, err = ssh.MarshalPrivateKey(priv, name)
	}
	if err != nil {
		return vault.Key{}, err
	}
	pemText := string(pem.EncodeToMemory(block))
	var signer ssh.Signer
	if passphrase != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(pemText), []byte(passphrase))
	} else {
		signer, err = ssh.ParsePrivateKey([]byte(pemText))
	}
	if err != nil {
		return vault.Key{}, err
	}
	return describe(name, signer, pemText, passphrase, name), nil
}

// ParseKey validates a pasted/loaded private key and describes it.
func ParseKey(name, pemText, passphrase string) (vault.Key, error) {
	pemText = strings.TrimSpace(pemText) + "\n"
	signer, err := ssh.ParsePrivateKey([]byte(pemText))
	var missing *ssh.PassphraseMissingError
	if errors.As(err, &missing) {
		if passphrase == "" {
			return vault.Key{}, errors.New("this key is protected - enter its passphrase")
		}
		signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(pemText), []byte(passphrase))
		if err != nil {
			return vault.Key{}, errors.New("wrong passphrase")
		}
	} else if err != nil {
		return vault.Key{}, fmt.Errorf("not a valid OpenSSH/PEM private key: %w", err)
	}
	return describe(name, signer, pemText, passphrase, ""), nil
}

// DeployKey appends a public key to the host's ~/.ssh/authorized_keys.
func (e *Env) DeployKey(ctx context.Context, h model.Host, publicKey string) error {
	publicKey = strings.TrimSpace(publicKey)
	if publicKey == "" || strings.ContainsAny(publicKey, "'\n\r") {
		return errors.New("invalid public key")
	}
	if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(publicKey)); err != nil {
		return errors.New("that is not a valid public key")
	}
	conn, err := e.Dial(ctx, "deploy:"+h.ID, h)
	if err != nil {
		return err
	}
	defer conn.Close()
	sess, err := conn.Client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()
	k := "'" + publicKey + "'"
	cmd := "umask 077; mkdir -p ~/.ssh && touch ~/.ssh/authorized_keys && " +
		"(grep -qxF " + k + " ~/.ssh/authorized_keys || printf '%s\\n' " + k + " >> ~/.ssh/authorized_keys)"
	if out, err := sess.CombinedOutput(cmd); err != nil {
		return fmt.Errorf("could not install the key: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// TestConnection connects, authenticates and disconnects.
func (e *Env) TestConnection(ctx context.Context, h model.Host) (string, error) {
	start := time.Now()
	conn, err := e.Dial(ctx, "test:"+h.ID, h)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	return "Connected in " + strconv.Itoa(int(time.Since(start).Milliseconds())) + " ms - " + strings.TrimSpace(string(conn.Client.ServerVersion())), nil
}

var _ = os.Getenv
