// Package store persists settings as JSON, and hosts, groups, snippets and known hosts either as plain
// files or, once there is a vault, encrypted in library.enc (see library.go).
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"sync"
	"time"

	"sshivo/internal/model"
	"sshivo/internal/paths"
)

type Store struct {
	mu       sync.RWMutex
	data     model.Data
	settings model.Settings

	crypt       Cryptor // nil without a vault
	locked      bool
	known       string // trusted host keys, known_hosts format
	knownLoaded bool
	used        map[string]model.Host // jump hosts in use, for reconnecting while locked
}

func NewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, b)
}

// Open loads the settings and, when there is no vault, the library from its plain files.
func Open(hasVault bool) *Store {
	s := &Store{settings: model.DefaultSettings(), used: map[string]model.Host{}}
	if b, err := os.ReadFile(paths.File("settings.json")); err == nil {
		_ = json.Unmarshal(b, &s.settings) // missing keys keep their defaults
	}
	if hasVault {
		s.locked = true
		return s
	}
	if b, err := os.ReadFile(plainPath()); err == nil {
		_ = json.Unmarshal(b, &s.data)
	}
	if b, err := os.ReadFile(knownPath()); err == nil {
		s.known = string(b)
	}
	s.knownLoaded = true
	return s
}

// ---- settings ----

func (s *Store) Settings() model.Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

func (s *Store) SetSettings(v model.Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = v
	return writeJSON(paths.File("settings.json"), s.settings)
}

// ---- hosts ----

func (s *Store) Data() model.Data {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d := s.data
	d.Hosts = append([]model.Host{}, d.Hosts...)
	d.Groups = append([]model.Group{}, d.Groups...)
	d.Snippets = append([]model.Snippet{}, d.Snippets...)
	return d
}

func (s *Store) Host(id string) (model.Host, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, h := range s.data.Hosts {
		if h.ID == id {
			return h, true
		}
	}
	return model.Host{}, false
}

// JumpHost is Host for a server on the way to another one. It still answers while locked when that
// server was used before, so that open connections can reconnect.
func (s *Store) JumpHost(id string) (model.Host, bool) {
	h, ok := s.Host(id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if ok {
		s.used[id] = h
		return h, true
	}
	if s.locked {
		h, ok = s.used[id]
	}
	return h, ok
}

func normalizeHost(h *model.Host) {
	if h.Kind == "" {
		h.Kind = "ssh"
	}
	if h.Kind == "ssh" && h.Port == 0 {
		h.Port = 22
	}
	if h.Auth == "" {
		h.Auth = "auto"
	}
	if h.Label == "" {
		h.Label = h.Address
	}
	for i := range h.Forwards {
		if h.Forwards[i].ID == "" {
			h.Forwards[i].ID = NewID()
		}
	}
}

func (s *Store) SaveHost(h model.Host) (model.Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return h, ErrLocked
	}
	normalizeHost(&h)
	if h.ID == "" {
		h.ID = NewID()
		h.Created = time.Now().Unix()
		s.data.Hosts = append(s.data.Hosts, h)
	} else {
		found := false
		for i := range s.data.Hosts {
			if s.data.Hosts[i].ID == h.ID {
				if h.Created == 0 {
					h.Created = s.data.Hosts[i].Created
				}
				s.data.Hosts[i] = h
				found = true
			}
		}
		if !found {
			s.data.Hosts = append(s.data.Hosts, h)
		}
	}
	return h, s.save()
}

func (s *Store) SaveHosts(hs []model.Host) ([]model.Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return hs, ErrLocked
	}
	for i := range hs {
		normalizeHost(&hs[i])
		if hs[i].ID == "" {
			hs[i].ID = NewID()
			hs[i].Created = time.Now().Unix()
		}
		if at := slices.IndexFunc(s.data.Hosts, func(h model.Host) bool { return h.ID == hs[i].ID }); at >= 0 {
			s.data.Hosts[at] = hs[i]
		} else {
			s.data.Hosts = append(s.data.Hosts, hs[i])
		}
	}
	return hs, s.save()
}

func (s *Store) DeleteHost(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return ErrLocked
	}
	out := s.data.Hosts[:0]
	for _, h := range s.data.Hosts {
		if h.ID == id {
			continue
		}
		if h.JumpHostID == id {
			h.JumpHostID = ""
		}
		out = append(out, h)
	}
	s.data.Hosts = out
	return s.save()
}

func (s *Store) Touch(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return
	}
	for i := range s.data.Hosts {
		if s.data.Hosts[i].ID == id {
			s.data.Hosts[i].LastUsed = time.Now().Unix()
		}
	}
	_ = s.save()
}

// ---- groups ----

func (s *Store) SaveGroup(g model.Group) (model.Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return g, ErrLocked
	}
	if g.ID == "" {
		g.ID = NewID()
		s.data.Groups = append(s.data.Groups, g)
	} else {
		found := false
		for i := range s.data.Groups {
			if s.data.Groups[i].ID == g.ID {
				s.data.Groups[i] = g
				found = true
			}
		}
		if !found {
			s.data.Groups = append(s.data.Groups, g)
		}
	}
	return g, s.save()
}

// DeleteGroup removes a group; its hosts and child groups move up one level.
func (s *Store) DeleteGroup(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return ErrLocked
	}
	parent := ""
	for _, g := range s.data.Groups {
		if g.ID == id {
			parent = g.ParentID
		}
	}
	out := s.data.Groups[:0]
	for _, g := range s.data.Groups {
		if g.ID == id {
			continue
		}
		if g.ParentID == id {
			g.ParentID = parent
		}
		out = append(out, g)
	}
	s.data.Groups = out
	for i := range s.data.Hosts {
		if s.data.Hosts[i].GroupID == id {
			s.data.Hosts[i].GroupID = parent
		}
	}
	return s.save()
}

// ---- snippets ----

func (s *Store) SaveSnippet(sn model.Snippet) (model.Snippet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return sn, ErrLocked
	}
	if sn.ID == "" {
		sn.ID = NewID()
		s.data.Snippets = append(s.data.Snippets, sn)
	} else {
		found := false
		for i := range s.data.Snippets {
			if s.data.Snippets[i].ID == sn.ID {
				s.data.Snippets[i] = sn
				found = true
			}
		}
		if !found {
			s.data.Snippets = append(s.data.Snippets, sn)
		}
	}
	return sn, s.save()
}

func (s *Store) DeleteSnippet(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return ErrLocked
	}
	out := s.data.Snippets[:0]
	for _, sn := range s.data.Snippets {
		if sn.ID != id {
			out = append(out, sn)
		}
	}
	s.data.Snippets = out
	return s.save()
}
