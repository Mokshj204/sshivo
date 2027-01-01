package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"sshivo/internal/model"
	"sshivo/internal/paths"
)

// ErrLocked means that hosts, groups, snippets and known hosts are inside the locked vault.
var ErrLocked = errors.New("unlock the vault first: your hosts are encrypted in it")

// ErrLeftover is a warning: see Unlock.
var ErrLeftover = errors.New("your hosts are encrypted in the vault now, but an old unencrypted file is still in the data folder")

// Cryptor encrypts the library. The vault implements it with its data key.
type Cryptor interface {
	SealFile(kind string, plain []byte) ([]byte, error)
	OpenFile(kind string, sealed []byte) ([]byte, error)
}

// library is what library.enc holds: everything that tells which servers the user has.
type library struct {
	Data       model.Data `json:"data"`
	KnownHosts string     `json:"knownHosts"`
}

const libraryKind = "library"

func encPath() string   { return paths.File("library.enc") }
func plainPath() string { return paths.File("data.json") }
func knownPath() string { return paths.File("known_hosts") }

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) //nolint:gosec // our own data folder
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// Lock forgets the library. Only what open connections need to reconnect stays in memory: the
// known hosts, and the jump hosts that were used.
func (s *Store) Lock() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = model.Data{}
	s.crypt, s.locked = nil, true
}

// Locked reports whether the library is out of reach.
func (s *Store) Locked() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.locked
}

// Unlock loads the library with the vault's key. Hosts that are still in the unencrypted files (from
// before there was a vault) are moved into it, and those files are deleted once that has worked.
// After ErrLeftover the library is open and complete, but an unencrypted file is still there.
func (s *Store) Unlock(c Cryptor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var lib library
	if b, err := os.ReadFile(encPath()); err == nil {
		if lib, err = openLibrary(c, b); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	moved := false
	var damaged error
	if b, err := os.ReadFile(plainPath()); err == nil {
		var old model.Data
		if err := json.Unmarshal(b, &old); err == nil {
			mergeData(&lib.Data, old)
			moved = true
		} else {
			damaged = fmt.Errorf("%w: data.json is damaged and was left as it is", ErrLeftover)
		}
	}
	if b, err := os.ReadFile(knownPath()); err == nil {
		lib.KnownHosts = mergeLines(lib.KnownHosts, string(b))
		moved = true
	}
	if moved || !exists(encPath()) {
		if err := saveLibrary(c, lib); err != nil {
			return err
		}
		// Read it back before the only other copy goes.
		b, err := os.ReadFile(encPath())
		if err != nil {
			return err
		}
		if _, err := openLibrary(c, b); err != nil {
			return err
		}
	}
	s.data, s.known, s.knownLoaded = lib.Data, lib.KnownHosts, true
	s.crypt, s.locked = c, false
	if damaged != nil {
		return damaged
	}
	for _, p := range []string{plainPath(), knownPath()} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("%w: %w", ErrLeftover, err)
		}
	}
	return nil
}

// Detach goes back to unencrypted files, before the vault is deleted. While locked there is nothing to
// keep: without the key the library cannot be read, so it is removed.
func (s *Store) Detach() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.crypt == nil && !s.locked {
		return nil
	}
	if s.locked {
		s.data, s.known = model.Data{}, ""
	} else {
		if err := writeJSON(plainPath(), s.data); err != nil {
			return err
		}
		if err := writeAtomic(knownPath(), []byte(s.known)); err != nil {
			return err
		}
	}
	if err := os.Remove(encPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	s.crypt, s.locked, s.knownLoaded = nil, false, true
	return nil
}

// SetAside keeps a library that belongs to a vault that no longer exists, so that a new vault does not
// overwrite it.
func SetAside() error {
	if !exists(encPath()) {
		return nil
	}
	return os.Rename(encPath(), encPath()+"."+time.Now().Format("20060102-150405")+".bak")
}

func openLibrary(c Cryptor, b []byte) (library, error) {
	var lib library
	plain, err := c.OpenFile(libraryKind, b)
	if err != nil {
		return lib, fmt.Errorf("your hosts could not be decrypted (%w). To start with an empty list, move library.enc out of the data folder", err)
	}
	defer clear(plain)
	return lib, json.Unmarshal(plain, &lib)
}

func saveLibrary(c Cryptor, lib library) error {
	plain, err := json.Marshal(lib)
	if err != nil {
		return err
	}
	defer clear(plain)
	sealed, err := c.SealFile(libraryKind, plain)
	if err != nil {
		return err
	}
	return writeAtomic(encPath(), sealed)
}

// save writes the library where it belongs. s.mu must be held.
func (s *Store) save() error {
	switch {
	case s.locked:
		return ErrLocked
	case s.crypt != nil:
		return saveLibrary(s.crypt, library{s.data, s.known})
	}
	return writeJSON(plainPath(), s.data)
}

// mergeData adds what dst does not have yet.
func mergeData(dst *model.Data, src model.Data) {
	dst.Hosts = mergeByID(dst.Hosts, src.Hosts, func(h model.Host) string { return h.ID })
	dst.Groups = mergeByID(dst.Groups, src.Groups, func(g model.Group) string { return g.ID })
	dst.Snippets = mergeByID(dst.Snippets, src.Snippets, func(s model.Snippet) string { return s.ID })
}

func mergeByID[T any](dst, src []T, id func(T) string) []T {
	have := map[string]bool{}
	for _, v := range dst {
		have[id(v)] = true
	}
	for _, v := range src {
		if !have[id(v)] {
			dst = append(dst, v)
		}
	}
	return dst
}

func mergeLines(a, b string) string {
	have := map[string]bool{}
	var out []string
	for line := range strings.SplitSeq(a+"\n"+b, "\n") {
		if line = strings.TrimSpace(line); line != "" && !have[line] {
			have[line] = true
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}

// ---- known hosts ----

// KnownHosts returns the trusted host keys in OpenSSH's known_hosts format. ok is false when they are
// in the vault and it has not been unlocked since the start: then nothing can be verified.
func (s *Store) KnownHosts() (text string, ok bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.known, s.knownLoaded
}

// EditKnownHosts changes the trusted host keys.
func (s *Store) EditKnownHosts(edit func(string) string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return ErrLocked
	}
	old := s.known
	s.known = edit(old)
	var err error
	if s.crypt != nil {
		err = s.save()
	} else {
		err = writeAtomic(knownPath(), []byte(s.known))
	}
	if err != nil {
		s.known = old
	}
	return err
}

// Import adds hosts, groups, snippets and trusted keys that are not there yet. It returns how many of
// each were new.
func (s *Store) Import(d model.Data, known string) (hosts, groups, snippets int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return 0, 0, 0, ErrLocked
	}
	old, oldKnown := s.data, s.known
	merged := model.Data{Hosts: slices.Clone(old.Hosts), Groups: slices.Clone(old.Groups), Snippets: slices.Clone(old.Snippets)}
	for i := range d.Hosts {
		normalizeHost(&d.Hosts[i])
	}
	mergeData(&merged, d)
	s.data, s.known = merged, mergeKnown(oldKnown, known)
	err = s.save()
	if err == nil && s.crypt == nil && s.known != oldKnown {
		err = writeAtomic(knownPath(), []byte(s.known))
	}
	if err != nil {
		s.data, s.known = old, oldKnown
		return 0, 0, 0, err
	}
	return len(merged.Hosts) - len(old.Hosts), len(merged.Groups) - len(old.Groups), len(merged.Snippets) - len(old.Snippets), nil
}

// mergeKnown adds trusted keys, but never a second key of the same kind for a server that has one:
// an import must not make SSHivo accept a different key than the one it trusts now.
func mergeKnown(have, add string) string {
	seen := map[string]bool{}
	id := func(line string) (string, bool) {
		f := strings.Fields(line)
		if len(f) < 3 || strings.HasPrefix(f[0], "#") {
			return "", false
		}
		if strings.HasPrefix(f[0], "@") {
			return line, true
		}
		return f[0] + " " + f[1], true
	}
	for line := range strings.SplitSeq(have, "\n") {
		if k, ok := id(line); ok {
			seen[k] = true
		}
	}
	var fresh []string
	for line := range strings.SplitSeq(add, "\n") {
		if k, ok := id(line); ok && !seen[k] {
			seen[k] = true
			fresh = append(fresh, line)
		}
	}
	return mergeLines(have, strings.Join(fresh, "\n"))
}
