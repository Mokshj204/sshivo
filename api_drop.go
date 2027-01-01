package main

import (
	"context"
	"errors"
	"os"
	"time"

	"sshivo/internal/sshx"
)

// DropPlan describes what a file drop onto a terminal would do.
type DropPlan struct {
	TermID  string   `json:"termId"`
	Host    string   `json:"host"`    // label shown to the user
	Dest    string   `json:"dest"`    // remote directory
	Source  string   `json:"source"`  // session | connection | home
	Names   []string `json:"names"`   // base names of what was dropped
	Command string   `json:"command"` // the equivalent scp command
}

// dropPrefix plus a terminal id names the SFTP connection for files dropped on that terminal.
const dropPrefix = "drop-"

func (a *App) sshTerm(termID string) (*term, *sshx.Session, error) {
	t, err := a.getTerm(termID)
	if err != nil {
		return nil, nil, err
	}
	sess, ok := t.t.(*sshx.Session)
	if t.kind != "ssh" || !ok {
		return nil, nil, errors.New("files can only be dropped onto an SSH terminal")
	}
	return t, sess, nil
}

// ensureDropSftp opens (or reuses) the SFTP connection used for drops on this
// terminal. It rides the terminal's existing SSH connection, so there is no
// new login. It returns the remote home directory.
func (a *App) ensureDropSftp(ctx context.Context, t *term) (home string, id string, err error) {
	id = dropPrefix + t.id
	if a.sftp.Has(id) {
		if h, err := a.sftp.RealPath(id, "."); err == nil {
			return h, id, nil
		}
	}
	home, err = a.sftp.Open(ctx, id, t.host)
	return home, id, err
}

// PrepareDrop works out where dropped files should go: the directory the shell
// in that pane is in right now when the server lets us see it, else the home folder.
func (a *App) PrepareDrop(termID string, paths []string) (DropPlan, error) {
	a.touch()
	t, sess, err := a.sshTerm(termID)
	if err != nil {
		return DropPlan{}, err
	}
	if len(paths) == 0 {
		return DropPlan{}, errors.New("nothing was dropped")
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			return DropPlan{}, err
		}
	}
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	plan := DropPlan{TermID: termID, Host: t.host.Label}
	for _, p := range paths {
		plan.Names = append(plan.Names, baseName(p))
	}
	if dir, src, ok := sess.Cwd(ctx); ok {
		plan.Dest, plan.Source = dir, src
	} else {
		home, _, err := a.ensureDropSftp(ctx, t)
		if err != nil {
			return DropPlan{}, err
		}
		plan.Dest, plan.Source = home, "home"
	}
	plan.Command = a.env.ScpCommand(t.host, paths, plan.Dest)
	return plan, nil
}

// ScpCommand rebuilds the equivalent scp command (used while the destination is edited).
func (a *App) ScpCommand(termID string, paths []string, dest string) string {
	t, err := a.getTerm(termID)
	if err != nil {
		return ""
	}
	return a.env.ScpCommand(t.host, paths, dest)
}

// DropConflicts returns the names that already exist in the destination folder.
func (a *App) DropConflicts(termID string, paths []string, dest string) ([]string, error) {
	t, _, err := a.sshTerm(termID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
	defer cancel()
	_, id, err := a.ensureDropSftp(ctx, t)
	if err != nil {
		return nil, err
	}
	return a.sftp.Existing(id, paths, dest)
}

// StartDrop uploads the dropped items into dest over the terminal's SSH
// connection. Progress arrives as the usual transfer:update events.
func (a *App) StartDrop(termID string, paths []string, dest string) ([]string, error) {
	a.touch()
	t, _, err := a.sshTerm(termID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
	defer cancel()
	_, id, err := a.ensureDropSftp(ctx, t)
	if err != nil {
		return nil, err
	}
	if dest == "" {
		return nil, errors.New("choose a destination folder")
	}
	return a.sftp.Upload(id, paths, dest)
}

func baseName(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '\\' || p[i] == '/' {
			if i == len(p)-1 {
				return baseName(p[:i])
			}
			return p[i+1:]
		}
	}
	return p
}
