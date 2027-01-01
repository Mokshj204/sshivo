package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func makeApp(t *testing.T, dir, marker string) string {
	t.Helper()
	app := filepath.Join(dir, "Sshivo.app")
	macos := filepath.Join(app, "Contents", "MacOS")
	if err := os.MkdirAll(macos, 0o750); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleExecutable</key><string>sshivo</string><key>CFBundleIdentifier</key><string>test.sshivo</string></dict></plist>`
	for name, text := range map[string]string{"Info.plist": plist, "MacOS/sshivo": "#!/bin/sh\necho " + marker + "\n"} {
		if err := os.WriteFile(filepath.Join(app, "Contents", name), []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("codesign", "--force", "--deep", "--sign", "-", app).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	return app
}

func TestReplaceBundle(t *testing.T) {
	root := t.TempDir()
	pack := filepath.Join(root, "sshivo-v0.2.0-macos-universal")
	makeApp(t, pack, "new")
	archive := filepath.Join(root, "u.zip")
	if out, err := exec.Command("ditto", "-c", "-k", "--keepParent", pack, archive).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	apps := filepath.Join(root, "Applications")
	app := makeApp(t, apps, "old")
	run := func() string {
		out, _ := exec.Command(filepath.Join(app, "Contents", "MacOS", "sshivo")).Output()
		return string(out)
	}
	if err := replaceBundle(archive, app); err != nil {
		t.Fatal(err)
	}
	if run() != "new\n" {
		t.Errorf("runs %q", run())
	}
	if left, _ := os.ReadDir(apps); len(left) != 1 {
		t.Errorf("left behind: %v", left)
	}
	if err := os.WriteFile(archive, []byte("rubbish"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := replaceBundle(archive, app); err == nil || run() != "new\n" {
		t.Errorf("a broken archive: %v, runs %q", err, run())
	}
	if got, err := bundleOf(filepath.Join(app, "Contents", "MacOS", "sshivo")); got != app || err != nil {
		t.Errorf("bundle %q, %v", got, err)
	}
}
