package update

import (
	"slices"
	"testing"
)

func TestSetupArguments(t *testing.T) {
	t.Setenv("ProgramFiles", `C:\Program Files`)
	const local = `C:\Users\me\AppData\Local`
	user := setupArgs(local+`\Programs\SSHivo\sshivo.exe`, local, true)
	all := setupArgs(`C:\Program Files\SSHivo\sshivo.exe`, local, false)
	if !slices.Contains(user, "/CURRENTUSER") || slices.Contains(user, "/ALLUSERS") || !slices.Contains(user, "/RELAUNCH=1") {
		t.Errorf("for one user: %v", user)
	}
	if !slices.Contains(all, "/ALLUSERS") || slices.Contains(all, "/CURRENTUSER") || slices.Contains(all, "/RELAUNCH=1") {
		t.Errorf("for all users: %v", all)
	}
	if ok, why := CanInstall(); ok || why == "" {
		t.Error("the test program claims to be installed")
	}
}
