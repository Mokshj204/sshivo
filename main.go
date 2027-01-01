package main

import (
	"embed"
	"net/http"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"sshivo/internal/paths"
	"sshivo/internal/store"
	"sshivo/internal/themes"
)

//go:embed all:frontend/dist
var assets embed.FS

func (a *App) newID() string { return store.NewID() }

// fontServer hands out the user's own font files from the fonts folder, so a
// theme can name any font the user dropped in there.
type fontServer struct{}

func (fontServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, ok := strings.CutPrefix(r.URL.Path, "/_fonts/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	f, ok := themes.OpenFont(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, name, time.Time{}, f)
}

func main() {
	app := NewApp()

	title, webviewData := "SSHivo", ""
	if paths.Dev() {
		// WebView2 otherwise names its folder after the exe, which is the same
		// for the installed app.
		title, webviewData = "SSHivo (dev)", paths.File("webview")
	}

	err := wails.Run(&options.App{
		Title:            title,
		Width:            1280,
		Height:           800,
		MinWidth:         720,
		MinHeight:        480,
		WindowStartState: options.Maximised,
		AssetServer: &assetserver.Options{
			Assets:  assets,
			Handler: fontServer{},
		},
		BackgroundColour: &options.RGBA{R: 27, G: 26, B: 31, A: 255},
		OnStartup:        app.startup,
		OnBeforeClose:    app.beforeClose,
		DragAndDrop:      &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: true},
		OnShutdown:       app.shutdown,
		Bind:             []any{app},
		Windows: &windows.Options{
			WebviewUserDataPath:  webviewData,
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Theme:                windows.SystemDefault,
		},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
