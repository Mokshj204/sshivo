// Package themes loads user themes (one JSON file each) and fonts from the
// config directory. The format follows Spotifast's: a "base" plus optional
// "colors" overrides, extended with a "terminal" palette and a "fonts" block.
package themes

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"

	"sshivo/internal/paths"
)

//go:embed samples/*.json
var samples embed.FS

const (
	maxThemeBytes = 64 << 10
	maxThemeFiles = 128
	maxFontBytes  = 32 << 20
	maxFontFiles  = 64
)

var colorKeys = []string{
	"window", "panel", "surface", "surface_hover", "surface_active", "outline",
	"text", "secondary", "dim", "accent", "accent_hover", "on_accent",
	"danger", "warning", "success", "overlay", "shadow", "tint",
}

var hexRe = regexp.MustCompile(`^#([0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _.\-]{0,63}$`)

type Terminal struct {
	Background   string   `json:"background"`
	Foreground   string   `json:"foreground"`
	Cursor       string   `json:"cursor"`
	CursorAccent string   `json:"cursorAccent"`
	Selection    string   `json:"selection"`
	ANSI         []string `json:"ansi"` // 16 entries: 8 normal then 8 bright
}

type Fonts struct {
	UI           string `json:"ui"`
	Terminal     string `json:"terminal"`
	UISize       int    `json:"uiSize"`
	TerminalSize int    `json:"terminalSize"`
}

// Theme is both the on-disk format and the resolved form sent to the UI.
type Theme struct {
	Name     string            `json:"name,omitempty"`
	Base     string            `json:"base"`
	Colors   map[string]string `json:"colors"`
	Terminal Terminal          `json:"terminal"`
	Fonts    Fonts             `json:"fonts"`
}

type Info struct {
	Name  string `json:"name"`
	Base  string `json:"base"`
	Error string `json:"error"`
}

type FontFile struct {
	File   string `json:"file"`
	Family string `json:"family"`
	Weight int    `json:"weight"`
	Style  string `json:"style"`
}

var darkColors = map[string]string{
	"window": "#1b1a1f", "panel": "#141317", "surface": "#26242b", "surface_hover": "#2f2d36",
	"surface_active": "#3a3742", "outline": "#3d3a46", "text": "#ece7e1", "secondary": "#b7b0a8",
	"dim": "#7d7770", "accent": "#ff9e64", "accent_hover": "#ffb27f", "on_accent": "#1b1a1f",
	"danger": "#f7768e", "warning": "#e0af68", "success": "#9ece6a", "overlay": "#000000b0",
	"shadow": "#00000080", "tint": "#00000000",
}

var lightColors = map[string]string{
	"window": "#f6f3ee", "panel": "#ebe6de", "surface": "#ffffff", "surface_hover": "#f0ebe3",
	"surface_active": "#e4ddd1", "outline": "#d6cfc2", "text": "#2b2823", "secondary": "#5d574d",
	"dim": "#8d8679", "accent": "#c2410c", "accent_hover": "#ea580c", "on_accent": "#ffffff",
	"danger": "#c9304a", "warning": "#a16207", "success": "#3f7d20", "overlay": "#00000066",
	"shadow": "#00000030", "tint": "#00000000",
}

var darkANSI = []string{"#2b2930", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff", "#c0b9b0",
	"#58545e", "#ff8fa3", "#b5e07f", "#f0c27a", "#94b4ff", "#cdb0ff", "#9ae0ff", "#ece7e1"}
var lightANSI = []string{"#2b2823", "#c9304a", "#3f7d20", "#a16207", "#2563eb", "#7e3ac1", "#0e7490", "#8d8679",
	"#5d574d", "#e0405c", "#52a02a", "#c27c0e", "#3b82f6", "#9d57e0", "#0891b2", "#b8b1a4"}

type Manager struct{}

func New() *Manager { return &Manager{} }

// ---- validation ----

func validate(t *Theme) error {
	if t.Base == "" {
		t.Base = "dark"
	}
	if t.Base != "dark" && t.Base != "light" {
		return fmt.Errorf(`"base" must be "dark" or "light"`)
	}
	known := map[string]bool{}
	for _, k := range colorKeys {
		known[k] = true
	}
	for k, v := range t.Colors {
		if !known[k] {
			return fmt.Errorf("unknown colour key %q", k)
		}
		if !hexRe.MatchString(v) {
			return fmt.Errorf("colour %q must be #RRGGBB or #RRGGBBAA, got %q", k, v)
		}
	}
	chk := func(label, v string) error {
		if v != "" && !hexRe.MatchString(v) {
			return fmt.Errorf("terminal.%s must be #RRGGBB or #RRGGBBAA", label)
		}
		return nil
	}
	for l, v := range map[string]string{"background": t.Terminal.Background, "foreground": t.Terminal.Foreground,
		"cursor": t.Terminal.Cursor, "cursorAccent": t.Terminal.CursorAccent, "selection": t.Terminal.Selection} {
		if err := chk(l, v); err != nil {
			return err
		}
	}
	if n := len(t.Terminal.ANSI); n != 0 && n != 16 {
		return fmt.Errorf("terminal.ansi needs exactly 16 colours, got %d", n)
	}
	for i, v := range t.Terminal.ANSI {
		if !hexRe.MatchString(v) {
			return fmt.Errorf("terminal.ansi[%d] must be #RRGGBB", i)
		}
	}
	if t.Fonts.UISize < 0 || t.Fonts.UISize > 40 || t.Fonts.TerminalSize < 0 || t.Fonts.TerminalSize > 60 {
		return errors.New("font sizes are out of range")
	}
	return nil
}

func parse(b []byte) (*Theme, error) {
	if len(b) > maxThemeBytes {
		return nil, errors.New("theme file is larger than 64 KiB")
	}
	var t Theme
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if err := validate(&t); err != nil {
		return nil, err
	}
	return &t, nil
}

// resolve fills every omitted value from the base palette.
func resolve(t *Theme) Theme {
	base := darkColors
	ansi := darkANSI
	if t.Base == "light" {
		base, ansi = lightColors, lightANSI
	}
	out := Theme{Name: t.Name, Base: t.Base, Colors: map[string]string{}, Fonts: t.Fonts, Terminal: t.Terminal}
	maps.Copy(out.Colors, base)
	maps.Copy(out.Colors, t.Colors)
	if out.Terminal.Background == "" {
		out.Terminal.Background = out.Colors["panel"]
	}
	if out.Terminal.Foreground == "" {
		out.Terminal.Foreground = out.Colors["text"]
	}
	if out.Terminal.Cursor == "" {
		out.Terminal.Cursor = out.Colors["accent"]
	}
	if out.Terminal.CursorAccent == "" {
		out.Terminal.CursorAccent = out.Terminal.Background
	}
	if out.Terminal.Selection == "" {
		a := out.Colors["accent"]
		if len(a) == 7 {
			a += "55"
		}
		out.Terminal.Selection = a
	}
	if len(out.Terminal.ANSI) != 16 {
		out.Terminal.ANSI = append([]string{}, ansi...)
	}
	return out
}

// ---- themes ----

func safeName(name string) (string, error) {
	name = strings.TrimSuffix(name, ".json")
	if !nameRe.MatchString(name) {
		return "", errors.New("theme names may use letters, digits, spaces, - _ . (max 64 chars)")
	}
	return name, nil
}

// inFolder runs fn with access to one folder only: even a link inside it cannot lead out.
func inFolder(dir string, fn func(*os.Root) error) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return fn(root)
}

func readTheme(name string) (b []byte, err error) {
	err = inFolder(paths.Themes(), func(r *os.Root) error { b, err = r.ReadFile(name + ".json"); return err })
	return b, err
}

// InstallSamples copies the bundled themes into the themes folder once.
func (m *Manager) InstallSamples() {
	dir := paths.Themes()
	marker := filepath.Join(dir, ".installed-themes")
	seen := map[string]bool{}
	if b, err := paths.ReadSmall(marker, 1<<20); err == nil {
		for l := range strings.SplitSeq(string(b), "\n") {
			seen[strings.TrimSpace(l)] = true
		}
	}
	entries, _ := samples.ReadDir("samples")
	changed := false
	for _, e := range entries {
		if seen[e.Name()] {
			continue
		}
		b, err := samples.ReadFile("samples/" + e.Name())
		if err != nil {
			continue
		}
		dst := filepath.Join(dir, e.Name())
		if _, err := os.Stat(dst); err != nil { // never overwrite a user's file
			_ = os.WriteFile(dst, b, 0o600)
		}
		seen[e.Name()] = true
		changed = true
	}
	if changed {
		var names []string
		for n := range seen {
			if n != "" {
				names = append(names, n)
			}
		}
		sort.Strings(names)
		_ = os.WriteFile(marker, []byte(strings.Join(names, "\n")), 0o600)
	}
}

func (m *Manager) List() []Info {
	entries, err := os.ReadDir(paths.Themes())
	out := []Info{}
	if err != nil {
		return out
	}
	count := 0
	for _, e := range entries {
		if count >= maxThemeFiles {
			break
		}
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			continue
		}
		count++
		name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		info := Info{Name: name, Base: "dark"}
		b, err := os.ReadFile(filepath.Join(paths.Themes(), e.Name()))
		if err == nil {
			var t *Theme
			if t, err = parse(b); err == nil {
				info.Base = t.Base
			}
		}
		if err != nil {
			info.Error = err.Error()
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// Get returns the fully resolved theme. An unknown name yields the base dark palette.
func (m *Manager) Get(name string) (Theme, error) {
	if name == "" || name == "dark" {
		t := Theme{Base: "dark", Name: "dark"}
		return resolve(&t), nil
	}
	if name == "light" {
		t := Theme{Base: "light", Name: "light"}
		return resolve(&t), nil
	}
	n, err := safeName(name)
	if err != nil {
		return Theme{}, err
	}
	b, err := readTheme(n)
	if err != nil {
		return Theme{}, err
	}
	t, err := parse(b)
	if err != nil {
		return Theme{}, err
	}
	t.Name = n
	return resolve(t), nil
}

// Raw returns the file text for the editor.
func (m *Manager) Raw(name string) (string, error) {
	n, err := safeName(name)
	if err != nil {
		return "", err
	}
	b, err := readTheme(n)
	return string(b), err
}

func (m *Manager) Save(name, raw string) error {
	n, err := safeName(name)
	if err != nil {
		return err
	}
	if _, err := parse([]byte(raw)); err != nil {
		return err
	}
	if len(m.List()) >= maxThemeFiles {
		if _, err := os.Stat(filepath.Join(paths.Themes(), n+".json")); err != nil {
			return errors.New("the themes folder is full (128 files)")
		}
	}
	return inFolder(paths.Themes(), func(r *os.Root) error { return r.WriteFile(n+".json", []byte(raw), 0o600) })
}

func (m *Manager) Delete(name string) error {
	n, err := safeName(name)
	if err != nil {
		return err
	}
	return os.Remove(filepath.Join(paths.Themes(), n+".json"))
}

// Import copies a theme file from anywhere on disk after validating it.
func (m *Manager) Import(src string) (string, error) {
	st, err := os.Lstat(src)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", errors.New("not a regular file")
	}
	b, err := paths.ReadSmall(src, maxThemeBytes)
	if err != nil {
		return "", err
	}
	name := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	return name, m.Save(name, string(b))
}

// ---- fonts ----

var styleWords = map[string]struct {
	w int
	s string
}{
	"thin": {100, ""}, "extralight": {200, ""}, "light": {300, ""}, "regular": {400, ""}, "normal": {400, ""},
	"medium": {500, ""}, "semibold": {600, ""}, "bold": {700, ""}, "extrabold": {800, ""}, "black": {900, ""},
	"italic": {0, "italic"}, "oblique": {0, "italic"},
}

func (m *Manager) Fonts() []FontFile {
	entries, _ := os.ReadDir(paths.Fonts())
	out := []FontFile{}
	for _, e := range entries {
		if len(out) >= maxFontFiles {
			break
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 || (ext != ".ttf" && ext != ".otf" && ext != ".woff" && ext != ".woff2") {
			continue
		}
		if info, err := e.Info(); err != nil || info.Size() > maxFontBytes {
			continue
		}
		base := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		family, weight, style := base, 400, "normal"
		if i := strings.LastIndex(base, "-"); i > 0 {
			rest := strings.ToLower(strings.ReplaceAll(base[i+1:], " ", ""))
			// Allow combos like BoldItalic by peeling known words off the end.
			matched := false
			for rest != "" {
				found := false
				for w, v := range styleWords {
					if strings.HasSuffix(rest, w) {
						if v.w != 0 {
							weight = v.w
						}
						if v.s != "" {
							style = v.s
						}
						rest = strings.TrimSuffix(rest, w)
						found, matched = true, true
						break
					}
				}
				if !found {
					break
				}
			}
			if matched && rest == "" {
				family = base[:i]
			}
		}
		out = append(out, FontFile{File: e.Name(), Family: family, Weight: weight, Style: style})
	}
	return out
}

// OpenFont opens a font from the fonts folder by file name. The caller closes it.
func OpenFont(name string) (f *os.File, ok bool) {
	if name != filepath.Base(name) || strings.HasPrefix(name, ".") {
		return nil, false
	}
	err := inFolder(paths.Fonts(), func(r *os.Root) error {
		st, err := r.Lstat(name)
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() {
			return errors.New("not a regular file")
		}
		f, err = r.Open(name)
		return err
	})
	return f, err == nil
}

// ---- watching ----

// Watch calls fn (debounced) whenever the themes or fonts folders change.
func (m *Manager) Watch(fn func()) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return
	}
	_ = w.Add(paths.Themes())
	_ = w.Add(paths.Fonts())
	go func() {
		var t *time.Timer
		for {
			select {
			case _, ok := <-w.Events:
				if !ok {
					return
				}
				if t != nil {
					t.Stop()
				}
				t = time.AfterFunc(250*time.Millisecond, fn)
			case <-w.Errors: //nolint:errcheck // keep watching
			}
		}
	}()
}
