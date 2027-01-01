package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Automatic checks are at least this far apart, which makes two a day.
const autoEvery = 12 * time.Hour

// maxTries is how often an update installs itself before the user has to do it.
const maxTries = 2

// State is remembered between starts, in update.json.
type State struct {
	LastAuto  time.Time `json:"lastAuto"`  // last automatic check; manual ones do not count
	LastCheck time.Time `json:"lastCheck"` // last check of any kind, for display

	// A downloaded update that is waiting to be installed.
	Version string `json:"version,omitempty"`
	File    string `json:"file,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
	Notes   string `json:"notes,omitempty"`
	URL     string `json:"url,omitempty"`
	Tries   int    `json:"tries,omitempty"`
}

// LoadState reads the state; a missing or damaged file is an empty one.
func LoadState(path string) (s State) {
	if b, err := os.ReadFile(path); err == nil { //nolint:gosec // our own folder
		if json.Unmarshal(b, &s) != nil {
			return State{}
		}
	}
	return s
}

// Save writes the state.
func (s State) Save(path string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// AutoDue reports whether an automatic check is allowed now.
func (s State) AutoDue(now time.Time) bool {
	return s.LastAuto.IsZero() || now.Sub(s.LastAuto) >= autoEvery ||
		s.LastAuto.Sub(now) > autoEvery // the clock was wrong before
}

// Ready reports whether a newer version than current is waiting to be installed.
func (s State) Ready(current string) bool { return s.File != "" && Newer(s.Version, current) }

// GaveUp reports whether installing it failed too often to try again unasked.
func (s State) GaveUp() bool { return s.Tries >= maxTries }

// ClearDownload forgets the waiting update and deletes the downloads in dir.
func (s *State) ClearDownload(dir string) {
	s.Version, s.File, s.SHA256, s.Notes, s.URL, s.Tries = "", "", "", "", "", 0
	old, _ := filepath.Glob(filepath.Join(dir, "sshivo-v*"))
	for _, f := range old {
		_ = os.Remove(f)
	}
}
