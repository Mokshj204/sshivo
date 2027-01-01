package backup

import (
	"bytes"
	"errors"
	"testing"

	"sshivo/internal/model"
	"sshivo/internal/vault"
)

func sample() Payload {
	return Payload{
		Data:       model.Data{Hosts: []model.Host{{ID: "h1", Address: "srv.example.com"}}, Groups: []model.Group{{ID: "g1", Name: "Work"}}},
		KnownHosts: "srv ssh-ed25519 AAAA\n",
		Secrets: vault.Secrets{
			Keys:      []vault.SecretKey{{Key: vault.Key{ID: "k1", Name: "main"}, PEM: []byte("PRIVATE-PART"), Pass: []byte("phrase")}},
			Passwords: map[string][]byte{"h1": []byte("hunter2-long")},
			Cloud:     map[string]map[string]string{"aws": {"secretKey": "cloudsecret"}},
		},
	}
}

func TestRoundTrip(t *testing.T) {
	b, err := Seal("long enough", sample())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"srv.example.com", "Work", "PRIVATE-PART", "hunter2", "cloudsecret", "main"} {
		if bytes.Contains(b, []byte(s)) {
			t.Errorf("%q can be read in the file", s)
		}
	}
	p, err := Open("long enough", b)
	if err != nil {
		t.Fatal(err)
	}
	k := p.Secrets.Keys[0]
	if p.Data.Hosts[0].Address != "srv.example.com" || p.Data.Groups[0].Name != "Work" || k.ID != "k1" ||
		string(k.PEM) != "PRIVATE-PART" || string(k.Pass) != "phrase" || string(p.Secrets.Passwords["h1"]) != "hunter2-long" ||
		p.Secrets.Cloud["aws"]["secretKey"] != "cloudsecret" || p.Created == 0 {
		t.Errorf("came back as %+v", p)
	}
}

func TestBadFilesAndPasswords(t *testing.T) {
	b, err := Seal("long enough", sample())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open("wrong password", b); !errors.Is(err, ErrBadPassword) {
		t.Errorf("wrong password: %v", err)
	}
	changed := bytes.Replace(b, []byte(`"data":"`), []byte(`"data":"AAAA`), 1)
	if _, err := Open("long enough", changed); !errors.Is(err, ErrBadPassword) {
		t.Errorf("changed file: %v", err)
	}
	if _, err := Seal("short", sample()); err == nil {
		t.Error("accepted a short password")
	}
	for _, s := range []string{"", "{}", "[]", "hello", `{"format":"sshivo-export-9"}`, `{"hosts":5}`} {
		if _, err := Open("long enough", []byte(s)); !errors.Is(err, ErrNotExport) {
			t.Errorf("%q: %v", s, err)
		}
	}
	if _, err := Open("long enough", []byte(`{"format":"sshivo-export-1","nonce":"AA=="}`)); !errors.Is(err, ErrNotExport) {
		t.Errorf("broken nonce: %v", err)
	}
}

func TestPlainDataFile(t *testing.T) {
	file := []byte(`{"hosts":[{"id":"h","address":"a"}],"groups":[{"id":"g","name":"G"}],"snippets":null}`)
	if enc, err := Encrypted(file); enc || err != nil {
		t.Fatal(enc, err)
	}
	p, err := Open("", file)
	if err != nil || len(p.Data.Hosts) != 1 || p.Data.Hosts[0].Address != "a" || len(p.Data.Groups) != 1 || !p.Secrets.Empty() {
		t.Errorf("%+v, %v", p, err)
	}
}
