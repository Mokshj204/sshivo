package vault

import "sshivo/internal/secmem"

// Secrets is everything a vault protects, decrypted. It exists only while exporting and importing.
type Secrets struct {
	Keys      []SecretKey                  `json:"keys"`
	Passwords map[string][]byte            `json:"passwords"` // by host id
	Cloud     map[string]map[string]string `json:"cloud"`
}

// SecretKey is a Key that does not leave its secret fields out when it is encoded.
type SecretKey struct {
	Key

	PEM  []byte `json:"pem"`
	Pass []byte `json:"pass"`
}

// Wipe overwrites the secrets that can be overwritten.
func (s *Secrets) Wipe() {
	for i := range s.Keys {
		secmem.Wipe(s.Keys[i].PEM)
		secmem.Wipe(s.Keys[i].Pass)
	}
	for _, p := range s.Passwords {
		secmem.Wipe(p)
	}
}

// Empty reports whether there is nothing in it.
func (s *Secrets) Empty() bool { return len(s.Keys)+len(s.Passwords)+len(s.Cloud) == 0 }

// Export decrypts everything. The caller wipes the result.
func (v *Vault) Export() (Secrets, error) {
	if !v.Unlocked() {
		return Secrets{}, ErrLocked
	}
	out := Secrets{Passwords: map[string][]byte{}, Cloud: map[string]map[string]string{}}
	for _, info := range v.Keys() {
		k, ok := v.Key(info.ID)
		if !ok {
			out.Wipe()
			return Secrets{}, ErrLocked
		}
		out.Keys = append(out.Keys, SecretKey{Key: k, PEM: k.PrivatePEM, Pass: k.Passphrase})
	}
	v.mu.Lock()
	var hosts, providers []string
	for id := range v.c.Passwords {
		hosts = append(hosts, id)
	}
	for p := range v.c.Cloud {
		providers = append(providers, p)
	}
	v.mu.Unlock()
	for _, id := range hosts {
		if pw, ok := v.Password(id); ok {
			out.Passwords[id] = pw
		}
	}
	for _, p := range providers {
		if c := v.Cloud(p); len(c) > 0 {
			out.Cloud[p] = c
		}
	}
	return out, nil
}

// Import adds what the vault does not have yet, and returns how many keys and passwords were new.
func (v *Vault) Import(s Secrets) (keys, passwords int, err error) {
	have := map[string]bool{}
	for _, k := range v.Keys() {
		have[k.ID] = true
	}
	for _, k := range s.Keys {
		if k.ID == "" || have[k.ID] {
			continue
		}
		full := k.Key
		full.PrivatePEM = append([]byte(nil), k.PEM...) // AddKey wipes what it is given
		full.Passphrase = append([]byte(nil), k.Pass...)
		if err := v.AddKey(full); err != nil {
			return keys, passwords, err
		}
		have[k.ID] = true
		keys++
	}
	for id, pw := range s.Passwords {
		if v.HasPassword(id) {
			continue
		}
		if err := v.SetPassword(id, pw); err != nil {
			return keys, passwords, err
		}
		passwords++
	}
	for p, c := range s.Cloud {
		if len(v.Cloud(p)) > 0 {
			continue
		}
		if err := v.SetCloud(p, c); err != nil {
			return keys, passwords, err
		}
	}
	return keys, passwords, nil
}
