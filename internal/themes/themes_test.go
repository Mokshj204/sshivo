package themes

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sshivo/internal/paths"
)

// paths caches its root on first use, so one data directory serves all tests.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "sshivo-themes-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("SSHIVO_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// fresh returns a manager with an empty themes folder.
func fresh(t *testing.T) *Manager {
	t.Helper()
	if err := os.RemoveAll(paths.Themes()); err != nil {
		t.Fatal(err)
	}
	return New()
}

// complete reports what a resolved theme is missing.
func complete(th Theme) (missing []string) {
	for _, k := range colorKeys {
		if !hexRe.MatchString(th.Colors[k]) {
			missing = append(missing, k)
		}
	}
	tm := th.Terminal
	for _, v := range append([]string{tm.Background, tm.Foreground, tm.Cursor, tm.CursorAccent, tm.Selection}, tm.ANSI...) {
		if !hexRe.MatchString(v) {
			missing = append(missing, "terminal colour "+v)
		}
	}
	if len(tm.ANSI) != 16 {
		missing = append(missing, "ansi")
	}
	return
}

func TestBundledThemesAreValidAndComplete(t *testing.T) {
	m := fresh(t)
	m.InstallSamples()
	entries, err := samples.ReadDir("samples")
	if err != nil || len(entries) == 0 {
		t.Fatal(len(entries), err)
	}
	for _, e := range entries {
		th, err := m.Get(strings.TrimSuffix(e.Name(), ".json"))
		if err != nil {
			t.Errorf("%s: %v", e.Name(), err)
			continue
		}
		if miss := complete(th); miss != nil {
			t.Errorf("%s: missing or bad %v", e.Name(), miss)
		}
	}
	for _, base := range []string{"", "dark", "light"} {
		if th, err := m.Get(base); err != nil || complete(th) != nil {
			t.Errorf("built-in %q: %v %v", base, err, complete(th))
		}
	}
}

func TestSamplesRespectTheUsersFolder(t *testing.T) {
	m := fresh(t)
	m.InstallSamples()
	edited, deleted := filepath.Join(paths.Themes(), "Nord.json"), filepath.Join(paths.Themes(), "Gruvbox.json")
	if err := os.WriteFile(edited, []byte(`{"base":"light"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(deleted); err != nil {
		t.Fatal(err)
	}
	m.InstallSamples()
	if b, _ := os.ReadFile(edited); string(b) != `{"base":"light"}` {
		t.Error("an edited theme was overwritten")
	}
	if _, err := os.Stat(deleted); err == nil {
		t.Error("a deleted theme came back")
	}
}

func TestThemesInheritFromTheirBase(t *testing.T) {
	m := fresh(t)
	if err := m.Save("mine", `{"base":"light","colors":{"accent":"#112233","panel":"#445566"}}`); err != nil {
		t.Fatal(err)
	}
	th, err := m.Get("mine")
	if err != nil {
		t.Fatal(err)
	}
	if th.Colors["accent"] != "#112233" || th.Colors["text"] != lightColors["text"] {
		t.Errorf("colours: %v", th.Colors)
	}
	if th.Terminal.Background != "#445566" || th.Terminal.Cursor != "#112233" || th.Terminal.ANSI[1] != lightANSI[1] {
		t.Errorf("terminal: %+v", th.Terminal)
	}
}

func TestBadThemesAreRejected(t *testing.T) {
	m := fresh(t)
	for name, raw := range map[string]string{
		"not JSON":       `{`,
		"base":           `{"base":"blue"}`,
		"unknown colour": `{"colors":{"akcent":"#112233"}}`,
		"colour value":   `{"colors":{"accent":"red;background:url(http://x)"}}`,
		"short colour":   `{"colors":{"accent":"#abc"}}`,
		"terminal":       `{"terminal":{"cursor":"blue"}}`,
		"ansi count":     `{"terminal":{"ansi":["#112233"]}}`,
		"font size":      `{"fonts":{"uiSize":500}}`,
		"too large":      `{"base":"dark"}` + strings.Repeat(" ", maxThemeBytes),
	} {
		if err := m.Save("bad", raw); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := os.Stat(filepath.Join(paths.Themes(), "bad.json")); err == nil {
		t.Error("a rejected theme was written")
	}
}

func TestNamesCannotLeaveTheirFolder(t *testing.T) {
	m := fresh(t)
	outside := filepath.Join(paths.Root(), "data.json")
	if err := os.WriteFile(outside, []byte(`{"base":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"../data", "..\\data", "/etc/passwd", ".hidden", "a/b", "C:x", strings.Repeat("a", 65), " "} {
		if _, err := m.Get(n); err == nil {
			t.Errorf("read theme %q", n)
		}
		if err := m.Save(n, "{}"); err == nil {
			t.Errorf("saved theme %q", n)
		}
		if err := m.Delete(n); err == nil {
			t.Errorf("deleted theme %q", n)
		}
		if f, ok := OpenFont(n); ok {
			f.Close()
			t.Errorf("font %q opened %s", n, f.Name())
		}
	}
	if _, ok := OpenFont("../data.json"); ok {
		t.Error("the font server can reach data.json")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Error("data.json was deleted")
	}
}

func TestFontNames(t *testing.T) {
	for _, f := range []string{"My Font-BoldItalic.ttf", "Plain.otf", "X-Light.woff2", "Semi-Custom.ttf", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(paths.Fonts(), f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := map[string]FontFile{}
	for _, f := range New().Fonts() {
		got[f.File] = f
	}
	for _, want := range []FontFile{
		{"My Font-BoldItalic.ttf", "My Font", 700, "italic"},
		{"Plain.otf", "Plain", 400, "normal"},
		{"X-Light.woff2", "X", 300, "normal"},
		{"Semi-Custom.ttf", "Semi-Custom", 400, "normal"},
	} {
		if got[want.File] != want {
			t.Errorf("got %+v, want %+v", got[want.File], want)
		}
	}
	if len(got) != 4 {
		t.Errorf("%d fonts, want 4 (the text file is not one)", len(got))
	}
	f, ok := OpenFont("Plain.otf")
	if !ok {
		t.Fatal("a font in the folder did not open")
	}
	defer f.Close()
	if b, err := io.ReadAll(f); string(b) != "x" {
		t.Errorf("read %q, %v", b, err)
	}
}
