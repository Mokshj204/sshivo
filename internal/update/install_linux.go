package update

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// CanInstall reports whether this copy can update itself, and why not.
func CanInstall() (bool, string) {
	exe, err := target()
	if err != nil {
		return false, err.Error()
	}
	if unix.Access(filepath.Dir(exe), unix.W_OK) != nil {
		return false, "SSHivo may not write to " + filepath.Dir(exe) + ", so it cannot update itself."
	}
	return true, ""
}

func target() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// Install replaces the program with the one from the verified archive.
func Install(file string, relaunch bool) error {
	exe, err := target()
	if err != nil {
		return err
	}
	if err := replaceBinary(file, exe); err != nil {
		return err
	}
	if relaunch {
		return exec.Command(exe).Start() //nolint:gosec // our own program
	}
	return nil
}

func replaceBinary(archive, exe string) error {
	f, err := os.Open(archive) //nolint:gosec // verified just before
	if err != nil {
		return err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	for tr := tar.NewReader(zr); ; {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return errors.New("the update does not contain the program")
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeReg && path.Base(h.Name) == "sshivo" {
			return swapIn(io.LimitReader(tr, maxFileBytes), exe)
		}
	}
}

// swapIn writes next to the program and renames, so that there is always a complete one.
func swapIn(r io.Reader, exe string) error {
	tmp := exe + ".new"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755) //nolint:gosec // a program has to be executable
	if err != nil {
		return err
	}
	_, err = io.Copy(out, r)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, exe)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}
