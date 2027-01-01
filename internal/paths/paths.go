// Package paths resolves where SSHivo keeps its files.
package paths

import (
	"os"
	"path/filepath"
	"sync"
)

var (
	once sync.Once
	root string
)

// Root returns the data directory. Order: $SSHIVO_HOME, a "sshivo-data"
// folder beside the executable (portable mode), then the user config dir
// (see AppID: development builds use their own folder there).
func Root() string {
	once.Do(func() {
		if v := os.Getenv("SSHIVO_HOME"); v != "" {
			root = v
		} else if exe, err := os.Executable(); err == nil {
			p := filepath.Join(filepath.Dir(exe), "sshivo-data")
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				root = p
			}
		}
		if root == "" {
			base, err := os.UserConfigDir()
			if err != nil {
				base = "."
			}
			root = filepath.Join(base, AppID())
		}
		_ = os.MkdirAll(root, 0o700)
	})
	return root
}

func sub(name string) string {
	p := filepath.Join(Root(), name)
	_ = os.MkdirAll(p, 0o700)
	return p
}

func Themes() string { return sub("themes") }
func Fonts() string  { return sub("fonts") }
func Logs() string   { return sub("logs") }
func File(name string) string {
	return filepath.Join(Root(), name)
}
