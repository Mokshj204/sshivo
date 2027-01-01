package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// CanInstall reports whether this copy can update itself, and why not.
func CanInstall() (bool, string) {
	exe, err := os.Executable()
	if err != nil {
		return false, err.Error()
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "unins000.exe")); err != nil {
		return false, "This copy was not set up by the installer, so it cannot update itself."
	}
	return true, ""
}

// Install starts the verified setup file, which waits until Sshivo has closed. Call it while quitting.
func Install(file string, relaunch bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return exec.Command(file, setupArgs(exe, os.Getenv("LOCALAPPDATA"), relaunch)...).Start() //nolint:gosec // verified just before
}

func setupArgs(exe, localAppData string, relaunch bool) []string {
	args := []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/UPDATE=1"}
	// Stay the kind of installation it is: one for all users asks for permission.
	if rel, err := filepath.Rel(localAppData, exe); localAppData != "" && err == nil && filepath.IsLocal(rel) {
		args = append(args, "/CURRENTUSER")
	} else if inProgramFiles(exe) {
		args = append(args, "/ALLUSERS")
	}
	if relaunch {
		args = append(args, "/RELAUNCH=1")
	}
	return args
}

func inProgramFiles(exe string) bool {
	for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
		if dir := os.Getenv(v); dir != "" && strings.HasPrefix(strings.ToLower(exe), strings.ToLower(dir)+`\`) {
			return true
		}
	}
	return false
}
