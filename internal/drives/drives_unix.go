//go:build !windows

package drives

import (
	"os"
	"os/user"
	"path/filepath"
)

// Removable lists mounted drives under the usual removable-media mount points.
// Unix has no reliable "removable" flag without extra tools, so this lists what
// the desktop has mounted for the user.
func Removable() []Drive {
	var roots []string
	if u, err := user.Current(); err == nil {
		roots = append(roots, filepath.Join("/media", u.Username), filepath.Join("/run/media", u.Username))
	}
	roots = append(roots, "/Volumes")
	var out []Drive
	for _, r := range roots {
		entries, err := os.ReadDir(r)
		if err != nil {
			continue
		}
		for _, e := range entries {
			p := filepath.Join(r, e.Name())
			// Skip symlinks: on macOS /Volumes lists the boot volume as a link to /.
			if fi, err := os.Lstat(p); err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
				continue
			}
			out = append(out, Drive{Path: p, Name: e.Name()})
		}
	}
	return out
}
