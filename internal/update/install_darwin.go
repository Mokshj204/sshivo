package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// CanInstall reports whether this copy can update itself, and why not.
func CanInstall() (bool, string) {
	app, err := bundle()
	if err != nil {
		return false, err.Error()
	}
	if strings.Contains(app, "/AppTranslocation/") {
		return false, "Move Sshivo to the Applications folder first, then it can update itself."
	}
	if unix.Access(filepath.Dir(app), unix.W_OK) != nil {
		return false, "Sshivo may not write to " + filepath.Dir(app) + ", so it cannot update itself."
	}
	return true, ""
}

// bundle is the .app folder this program runs from.
func bundle() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return bundleOf(exe)
}

func bundleOf(exe string) (string, error) {
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe))) // X.app/Contents/MacOS/sshivo
	if filepath.Ext(app) != ".app" {
		return "", errors.New("this copy is not an app bundle, so it cannot update itself")
	}
	return app, nil
}

// Install replaces the app with the one from the verified archive.
func Install(file string, relaunch bool) error {
	app, err := bundle()
	if err != nil {
		return err
	}
	if err := replaceBundle(file, app); err != nil {
		return err
	}
	if relaunch {
		return exec.Command("open", "-n", app).Start() //nolint:gosec // our own app
	}
	return nil
}

func replaceBundle(archive, app string) error {
	// Next to the app, because renaming only works within one disk.
	tmp, err := os.MkdirTemp(filepath.Dir(app), ".sshivo-update-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if out, err := exec.Command("ditto", "-x", "-k", archive, tmp).CombinedOutput(); err != nil { //nolint:gosec // verified just before
		return fmt.Errorf("could not unpack the update: %w %s", err, out)
	}
	found, err := filepath.Glob(filepath.Join(tmp, "*", "*.app"))
	if err != nil || len(found) != 1 {
		return errors.New("the update does not contain the app")
	}
	if out, err := exec.Command("codesign", "--verify", "--deep", "--strict", found[0]).CombinedOutput(); err != nil { //nolint:gosec // a path we made
		return fmt.Errorf("the new app is damaged: %w %s", err, out)
	}
	old := filepath.Join(tmp, "old.app")
	if err := os.Rename(app, old); err != nil {
		return err
	}
	if err := os.Rename(found[0], app); err != nil {
		return errors.Join(err, os.Rename(old, app)) // put the old one back
	}
	return nil
}
