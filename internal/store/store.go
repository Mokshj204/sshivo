// Package store persists hosts, groups, snippets and settings as JSON files.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"sync"
	"time"

	"sshivo/internal/model"
	"sshivo/internal/paths"
)

type Store struct {
	mu       sync.RWMutex
	data     model.Data
	settings model.Settings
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
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func Open() *Store {
	s := &Store{settings: model.DefaultSettings()}
	if b, err := os.ReadFile(paths.File("data.json")); err == nil {
		_ = json.Unmarshal(b, &s.data)
	}
	if b, err := os.ReadFile(paths.File("settings.json")); err == nil {
		_ = json.Unmarshal(b, &s.settings) // missing keys keep their defaults
	}
	return s
}

func (s *Store) saveData() error { return writeJSON(paths.File("data.json"), s.data) }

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
	return h, s.saveData()
}

func (s *Store) SaveHosts(hs []model.Host) ([]model.Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range hs {
		normalizeHost(&hs[i])
		if hs[i].ID == "" {
			hs[i].ID = NewID()
			hs[i].Created = time.Now().Unix()
		}
		s.data.Hosts = append(s.data.Hosts, hs[i])
	}
	return hs, s.saveData()
}

func (s *Store) DeleteHost(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	return s.saveData()
}

func (s *Store) Touch(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Hosts {
		if s.data.Hosts[i].ID == id {
			s.data.Hosts[i].LastUsed = time.Now().Unix()
		}
	}
	_ = s.saveData()
}

// ---- groups ----

func (s *Store) SaveGroup(g model.Group) (model.Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	return g, s.saveData()
}

// DeleteGroup removes a group; its hosts and child groups move up one level.
func (s *Store) DeleteGroup(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	return s.saveData()
}

// ---- snippets ----

func (s *Store) SaveSnippet(sn model.Snippet) (model.Snippet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	return sn, s.saveData()
}

func (s *Store) DeleteSnippet(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.Snippets[:0]
	for _, sn := range s.data.Snippets {
		if sn.ID != id {
			out = append(out, sn)
		}
	}
	s.data.Snippets = out
	return s.saveData()
}
