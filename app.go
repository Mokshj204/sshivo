package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"sshivo/internal/fido"
	"sshivo/internal/model"
	"sshivo/internal/paths"
	"sshivo/internal/secmem"
	"sshivo/internal/sshx"
	"sshivo/internal/store"
	"sshivo/internal/termx"
	"sshivo/internal/themes"
	"sshivo/internal/vault"
)

// appVersion must match info.productVersion in wails.json and the release tag. It is a variable only so
// that the update test can build an old version.
var appVersion = "0.1.0"

// term is one open terminal pane (ssh, local shell or serial port).
type term struct {
	id     string
	kind   string // ssh | local | serial
	hostID string
	host   model.Host // ssh only: what to connect to for drop uploads
	t      termx.Terminal
	sink   *termx.Sink // nil for ssh (the session batches itself)
	log    *os.File
	state  atomic.Value // string
}

// App is bound to the frontend; every exported method is callable from JS.
type App struct {
	ctx    context.Context
	store  *store.Store
	vault  *vault.Vault
	themes *themes.Manager
	env    *sshx.Env
	sftp   *sshx.SFTPService
	fwd    *sshx.ForwardService
	upd    *updater

	mu      sync.Mutex
	terms   map[string]*term
	prompts map[string]chan sshx.Answer

	lastActive atomic.Int64

	notice string // shown by the UI at the next refresh; guarded by mu
}

func NewApp() *App {
	a := &App{
		vault:   vault.New(),
		themes:  themes.New(),
		terms:   map[string]*term{},
		prompts: map[string]chan sshx.Answer{},
	}
	a.store = store.Open(a.vault.Exists())
	a.env = &sshx.Env{Store: a.store, Vault: a.vault, Prompt: a.ask, Emit: a.emit}
	a.sftp = sshx.NewSFTPService(a.env)
	a.fwd = sshx.NewForwardService(a.env)
	a.upd = newUpdater()
	a.touch()
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	fido.SetDir(filepath.Join(paths.Root(), "native"))
	if os.Getenv("SSHIVO_NO_HARDEN") == "" {
		secmem.Harden()
	}
	a.themes.InstallSamples()
	a.themes.Watch(func() { a.emit("themes:changed", nil) })
	if a.store.Settings().RememberVault {
		if a.vault.AutoUnlock() {
			if err := a.openLibrary(); err != nil {
				a.notify(err.Error())
			}
		}
	} else {
		_ = a.vault.Remember(false) // older versions could leave the key behind
	}
	a.startUpdates()
	go a.autoLockLoop()
}

// beforeClose asks for confirmation when the window is closed while SSH
// sessions or SFTP connections are open. Returning true keeps the app open.
func (a *App) beforeClose(ctx context.Context) bool {
	n := a.env.OpenConnections()
	if n == 0 {
		return false
	}
	what := "1 SSH connection is"
	if n > 1 {
		what = fmt.Sprintf("%d SSH connections are", n)
	}
	message := what + " still open. Quit and close all connections?"
	if a.sftp.Active() > 0 {
		message = "Files are still being transferred. Quit and stop the transfers?\n\nUploading a large file again later continues where it stopped."
	}
	// Windows shows its own Yes/No buttons for a question and returns "Yes"/"No",
	// ignoring custom labels, so answer in those terms.
	res, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
		Type:          runtime.QuestionDialog,
		Title:         "Quit SSHivo?",
		Message:       message,
		DefaultButton: "No",
		CancelButton:  "No",
	})
	if err != nil {
		return false
	}
	switch res {
	case "Yes", "Quit", "Ok", "OK":
		return false
	}
	a.keepRunning()
	return true
}

func (a *App) shutdown(ctx context.Context) {
	a.mu.Lock()
	ts := make([]*term, 0, len(a.terms))
	for _, t := range a.terms {
		ts = append(ts, t)
	}
	a.terms = map[string]*term{}
	a.mu.Unlock()
	for _, t := range ts {
		t.close()
	}
	a.fwd.StopAll()
	a.sftp.CloseAll()
	a.installWaitingUpdate()
}

func (a *App) emit(event string, data any) {
	if a.ctx == nil {
		return
	}
	runtime.EventsEmit(a.ctx, event, data)
}

// notify leaves a message for the user, which also works before the window is up.
func (a *App) notify(msg string) {
	a.mu.Lock()
	a.notice = msg
	a.mu.Unlock()
}

func (a *App) touch() { a.lastActive.Store(time.Now().Unix()) }

func (a *App) autoLockLoop() {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
			m := a.store.Settings().AutoLockMinutes
			if m > 0 && a.vault.Unlocked() && time.Now().Unix()-a.lastActive.Load() > int64(m)*60 {
				a.LockVault()
			}
		}
	}
}

// ---- prompts (host keys, passwords, passphrases) ----

func (a *App) ask(ctx context.Context, p sshx.Prompt) (sshx.Answer, error) {
	p.ID = store.NewID()
	ch := make(chan sshx.Answer, 1)
	a.mu.Lock()
	a.prompts[p.ID] = ch
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.prompts, p.ID)
		a.mu.Unlock()
	}()
	a.emit("prompt", p)
	select {
	case ans := <-ch:
		return ans, nil
	case <-ctx.Done():
		a.emit("prompt:cancel", p.ID)
		return sshx.Answer{}, ctx.Err()
	}
}

// AnswerPrompt is called by the UI when the user responds to a prompt.
func (a *App) AnswerPrompt(id string, ans sshx.Answer) {
	a.mu.Lock()
	ch := a.prompts[id]
	a.mu.Unlock()
	if ch != nil {
		select {
		case ch <- ans:
		default:
		}
	}
}

// ---- terminal bookkeeping ----

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func (a *App) openLog(label string) *os.File {
	if !a.store.Settings().LogSessions {
		return nil
	}
	name := unsafeName.ReplaceAllString(label, "_")
	if name == "" {
		name = "session"
	}
	dir, err := os.OpenRoot(a.logDir())
	if err != nil {
		return nil
	}
	defer dir.Close()
	f, err := dir.OpenFile(name+"-"+time.Now().Format("20060102-150405")+".log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil
	}
	return f
}

func (t *term) close() {
	_ = t.t.Close()
	if t.sink != nil {
		t.sink.Flush()
	}
	if t.log != nil {
		_ = t.log.Close()
	}
}

func (a *App) register(t *term) {
	a.mu.Lock()
	a.terms[t.id] = t
	a.mu.Unlock()
}

func (a *App) getTerm(id string) (*term, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t := a.terms[id]
	if t == nil {
		return nil, errors.New("that terminal is closed")
	}
	return t, nil
}

func (a *App) emitData(id string) func([]byte) {
	return func(b []byte) { a.emit("term:data:"+id, base64.StdEncoding.EncodeToString(b)) }
}

func (a *App) emitState(id string) func(state, msg string) {
	return func(state, msg string) {
		a.mu.Lock()
		t := a.terms[id]
		a.mu.Unlock()
		if t != nil {
			t.state.Store(state)
		}
		a.emit("term:state:"+id, map[string]string{"state": state, "message": msg})
	}
}

func teeFor(f *os.File) func([]byte) {
	if f == nil {
		return nil
	}
	return func(b []byte) { _, _ = f.Write(b) }
}
