package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"

	"sshivo/internal/paths"
	"sshivo/internal/themes"
)

func contextWithMinute(a *App) (context.Context, context.CancelFunc) {
	return context.WithTimeout(a.ctx, time.Minute)
}

func (a *App) ListThemes() []themes.Info                  { return a.themes.List() }
func (a *App) GetTheme(name string) (themes.Theme, error) { return a.themes.Get(name) }
func (a *App) ThemeRaw(name string) (string, error)       { return a.themes.Raw(name) }
func (a *App) SaveTheme(name, raw string) error           { return a.themes.Save(name, raw) }
func (a *App) DeleteTheme(name string) error              { return a.themes.Delete(name) }
func (a *App) ListFonts() []themes.FontFile               { return a.themes.Fonts() }

// ThemeTemplate is the starting text for "New theme".
func (a *App) ThemeTemplate() string {
	return `{
  "base": "dark",
  "colors": {
    "window": "#1b1a1f",
    "panel": "#141317",
    "surface": "#26242b",
    "text": "#ece7e1",
    "accent": "#ff9e64"
  },
  "terminal": {
    "background": "#141317",
    "foreground": "#ece7e1"
  },
  "fonts": {
    "ui": "",
    "terminal": ""
  }
}
`
}

// ImportTheme copies a .json theme chosen in a file dialog into the themes folder.
func (a *App) ImportTheme() (string, error) {
	p, err := wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{
		Title:   "Import a theme",
		Filters: []wr.FileFilter{{DisplayName: "Theme (*.json)", Pattern: "*.json"}},
	})
	if err != nil || p == "" {
		return "", err
	}
	return a.themes.Import(p)
}

// ImportFont copies a font file into the fonts folder.
func (a *App) ImportFont() (string, error) {
	p, err := wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{
		Title:   "Add a font",
		Filters: []wr.FileFilter{{DisplayName: "Fonts (*.ttf, *.otf, *.woff, *.woff2)", Pattern: "*.ttf;*.otf;*.woff;*.woff2"}},
	})
	if err != nil || p == "" {
		return "", err
	}
	st, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if st.Size() > 32<<20 {
		return "", errors.New("that font file is larger than 32 MB")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	name := filepath.Base(p)
	if err := os.WriteFile(filepath.Join(paths.Fonts(), name), b, 0o644); err != nil {
		return "", err
	}
	return name, nil
}

func openFolder(dir string) error {
	_ = os.MkdirAll(dir, 0o755)
	return openPath(dir)
}

func (a *App) OpenThemesFolder() error { return openFolder(paths.Themes()) }
func (a *App) OpenFontsFolder() error  { return openFolder(paths.Fonts()) }
func (a *App) OpenLogsFolder() error   { return openFolder(a.logDir()) }
func (a *App) OpenDataFolder() error   { return openFolder(paths.Root()) }

func openPath(p string) error {
	switch goos() {
	case "windows":
		return exec.Command("explorer", p).Start()
	case "darwin":
		return exec.Command("open", p).Start()
	}
	return exec.Command("xdg-open", p).Start()
}
