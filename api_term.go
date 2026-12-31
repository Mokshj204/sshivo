package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"sshivo/internal/model"
	"sshivo/internal/paths"
	"sshivo/internal/store"
	"sshivo/internal/termx"
)

func (a *App) logDir() string { return paths.Logs() }

// OpenSSH starts an SSH shell for a saved host and returns the terminal id.
// Output arrives as base64 on "term:data:<id>", status on "term:state:<id>".
func (a *App) OpenSSH(hostID string, cols, rows int) (string, error) {
	a.touch()
	h, ok := a.store.Host(hostID)
	if !ok {
		return "", errors.New("that host no longer exists")
	}
	return a.startSSH(h, cols, rows)
}

// OpenQuick connects to "user@host:port" without saving it.
func (a *App) OpenQuick(target string, cols, rows int) (string, error) {
	a.touch()
	target = strings.TrimSpace(target)
	if target == "" {
		return "", errors.New("type something like user@server or server:2222")
	}
	h := model.Host{ID: store.NewID(), Label: target, Kind: "ssh", Auth: "auto", Port: 22}
	if i := strings.LastIndex(target, "@"); i >= 0 {
		h.Username, target = target[:i], target[i+1:]
	}
	if i := strings.LastIndex(target, ":"); i > 0 && !strings.Contains(target[i:], "]") {
		p := 0
		for _, c := range target[i+1:] {
			if c < '0' || c > '9' {
				return "", errors.New("invalid port")
			}
			p = p*10 + int(c-'0')
		}
		h.Port, target = p, target[:i]
	}
	h.Address = strings.Trim(target, "[]")
	if h.Address == "" {
		return "", errors.New("missing server address")
	}
	return a.startSSH(h, cols, rows)
}

func (a *App) startSSH(h model.Host, cols, rows int) (string, error) {
	if h.Kind == "local" {
		return a.openLocalShell(h.LocalShell, cols, rows, h.Label)
	}
	if h.Kind == "serial" {
		return a.openSerialPort(h, cols, rows)
	}
	id := store.NewID()
	t := &term{id: id, kind: "ssh", hostID: h.ID, host: h, log: a.openLog(h.Label)}
	t.state.Store("connecting")
	sess := a.env.NewSession(id, h, cols, rows, a.emitData(id), a.emitState(id), teeFor(t.log))
	t.t = sess
	a.register(t)
	a.store.Touch(h.ID)
	sess.Start()
	for _, f := range h.Forwards {
		if f.AutoStart {
			_ = a.fwd.Start(h, f)
		}
	}
	return id, nil
}

func (a *App) openLocalShell(shellID string, cols, rows int, label string) (string, error) {
	shells := termx.ListShells()
	if len(shells) == 0 {
		return "", errors.New("no shell found on this computer")
	}
	if shellID == "" {
		shellID = a.store.Settings().DefaultShell
	}
	sh := shells[0]
	for _, s := range shells {
		if s.ID == shellID {
			sh = s
		}
	}
	home, _ := os.UserHomeDir()
	id := store.NewID()
	t := &term{id: id, kind: "local", log: a.openLog("local-" + sh.Name)}
	t.sink = termx.NewSink(a.emitData(id), teeFor(t.log))
	l, err := termx.StartLocal(sh, home, nil, cols, rows, t.sink, func(error) {
		a.emitState(id)("closed", "Process exited")
	})
	if err != nil {
		if t.log != nil {
			_ = t.log.Close()
		}
		return "", err
	}
	t.t = l
	t.state.Store("connected")
	a.register(t)
	go a.emitState(id)("connected", "")
	return id, nil
}

// OpenLocal opens a local shell tab.
func (a *App) OpenLocal(shellID string, cols, rows int) (string, error) {
	a.touch()
	return a.openLocalShell(shellID, cols, rows, "")
}

func (a *App) openSerialPort(h model.Host, cols, rows int) (string, error) {
	if h.Serial == nil {
		return "", errors.New("this serial host has no port configured")
	}
	id := store.NewID()
	t := &term{id: id, kind: "serial", hostID: h.ID, log: a.openLog(h.Label)}
	t.sink = termx.NewSink(a.emitData(id), teeFor(t.log))
	s, err := termx.OpenSerial(*h.Serial, t.sink, func(err error) {
		msg := "Port closed"
		if err != nil {
			msg = err.Error()
		}
		a.emitState(id)("closed", msg)
	})
	if err != nil {
		if t.log != nil {
			_ = t.log.Close()
		}
		return "", err
	}
	t.t = s
	t.state.Store("connected")
	a.register(t)
	a.store.Touch(h.ID)
	go a.emitState(id)("connected", "")
	return id, nil
}

// OpenSerialPort opens an unsaved serial connection.
func (a *App) OpenSerialPort(cfg model.SerialConfig, cols, rows int) (string, error) {
	a.touch()
	return a.openSerialPort(model.Host{ID: store.NewID(), Label: cfg.Port, Kind: "serial", Serial: &cfg}, cols, rows)
}

// WriteTerm sends keystrokes (or pasted text) to a terminal.
func (a *App) WriteTerm(id, data string) error {
	a.touch()
	t, err := a.getTerm(id)
	if err != nil {
		return err
	}
	_, err = t.t.Write([]byte(data))
	return err
}

func (a *App) ResizeTerm(id string, cols, rows int) {
	if t, err := a.getTerm(id); err == nil && cols > 0 && rows > 0 {
		_ = t.t.Resize(cols, rows)
	}
}

func (a *App) CloseTerm(id string) {
	a.mu.Lock()
	t := a.terms[id]
	delete(a.terms, id)
	a.mu.Unlock()
	if t != nil {
		t.close()
		a.sftp.Close("drop-" + id)
	}
}

func (a *App) TermState(id string) string {
	if t, err := a.getTerm(id); err == nil {
		if s, ok := t.state.Load().(string); ok {
			return s
		}
	}
	return "closed"
}

func (a *App) ListShells() []termx.Shell { return termx.ListShells() }

func (a *App) ListSerialPorts() ([]string, error) { return termx.ListSerialPorts() }

// OpenLogsFolder reveals the session logs.
func (a *App) LogsFolder() string {
	d := a.logDir()
	_ = os.MkdirAll(d, 0o700)
	return filepath.Clean(d)
}
