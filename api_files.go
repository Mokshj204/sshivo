package main

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"

	"sshivo/internal/sshx"
)

// ---- remote (SFTP) ----

// SftpOpen connects and returns the session id plus the remote home folder.
func (a *App) SftpOpen(hostID string) (map[string]string, error) {
	a.touch()
	h, ok := a.store.Host(hostID)
	if !ok {
		return nil, errors.New("host not found")
	}
	ctx, cancel := contextWithMinute(a)
	defer cancel()
	id := "sftp-" + hostID + "-" + strings.ReplaceAll(a.newID(), "-", "")
	home, err := a.sftp.Open(ctx, id, h)
	if err != nil {
		return nil, err
	}
	return map[string]string{"id": id, "home": home}, nil
}

func (a *App) SftpClose(id string) { a.sftp.Close(id) }
func (a *App) SftpList(id, dir string) ([]sshx.FileEntry, error) {
	a.touch()
	return a.sftp.List(id, dir)
}
func (a *App) SftpRealPath(id, p string) (string, error) { return a.sftp.RealPath(id, p) }
func (a *App) SftpMkdir(id, p string) error              { return a.sftp.Mkdir(id, p) }
func (a *App) SftpRename(id, from, to string) error      { return a.sftp.Rename(id, from, to) }
func (a *App) SftpChmod(id, p string, mode uint32) error { return a.sftp.Chmod(id, p, mode) }
func (a *App) SftpDelete(id string, ps []string) error   { return a.sftp.Delete(id, ps) }
func (a *App) SftpReadText(id, p string) (string, error) { return a.sftp.ReadText(id, p) }
func (a *App) SftpWriteText(id, p, c string) error       { return a.sftp.WriteText(id, p, c) }
func (a *App) SftpUpload(id string, locals []string, dir string) ([]string, error) {
	a.touch()
	return a.sftp.Upload(id, locals, dir)
}
func (a *App) SftpDownload(id string, remotes []string, dir string) ([]string, error) {
	a.touch()
	return a.sftp.Download(id, remotes, dir)
}

// UploadConflicts returns the names that already exist in the remote folder.
func (a *App) UploadConflicts(id string, locals []string, dir string) ([]string, error) {
	return a.sftp.Existing(id, locals, dir)
}

// CancelTransfer stops a transfer and removes an unfinished upload from the server.
func (a *App) CancelTransfer(id string) { a.sftp.CancelTransfer(id) }

// StopTransfer stops an upload but keeps the unfinished file, so that it can be resumed.
func (a *App) StopTransfer(id string) { a.sftp.StopTransfer(id) }

// RetryTransfer resumes a failed or stopped upload on the given SFTP connection, connecting again if needed.
func (a *App) RetryTransfer(id, sftpID string) error {
	a.touch()
	ctx, cancel := contextWithMinute(a)
	defer cancel()
	if err := a.sftp.Retry(ctx, id, sftpID); err != nil {
		return err
	}
	// The pane this upload was dropped on may be closed by now, so nothing else would disconnect it.
	if termID, ok := strings.CutPrefix(sftpID, dropPrefix); ok {
		if _, err := a.getTerm(termID); err != nil {
			a.sftp.CloseWhenIdle(sftpID)
		}
	}
	return nil
}
func (a *App) ClearFinishedTransfers()    { a.sftp.ClearFinished() }
func (a *App) Transfers() []sshx.Transfer { return a.sftp.Transfers() }

// ---- local files (the left pane of the file manager) ----

func (a *App) LocalHome() string {
	h, _ := os.UserHomeDir()
	return h
}

// LocalDrives lists drive letters on Windows and "/" elsewhere.
func (a *App) LocalDrives() []string {
	if goos() != "windows" {
		return []string{"/"}
	}
	var out []string
	for c := 'A'; c <= 'Z'; c++ {
		d := string(c) + `:\`
		if _, err := os.Stat(d); err == nil {
			out = append(out, d)
		}
	}
	return out
}

func (a *App) LocalList(dir string) ([]sshx.FileEntry, error) {
	if dir == "" {
		dir = a.LocalHome()
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]sshx.FileEntry, 0, len(ents))
	for _, e := range ents {
		fi, err := e.Info()
		if err != nil {
			continue
		}
		fe := sshx.FileEntry{
			Name: e.Name(), Path: filepath.Join(dir, e.Name()), Size: fi.Size(),
			Mode: fi.Mode().String(), Perm: uint32(fi.Mode().Perm()), IsDir: fi.IsDir(),
			IsLink: fi.Mode()&os.ModeSymlink != 0, ModTime: fi.ModTime().Unix(),
		}
		if fe.IsLink {
			if st, err := os.Stat(fe.Path); err == nil {
				fe.IsDir = st.IsDir()
			}
		}
		out = append(out, fe)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (a *App) LocalParent(dir string) string     { return filepath.Dir(dir) }
func (a *App) LocalMkdir(p string) error         { return os.Mkdir(p, 0o755) } //nolint:gosec // a normal folder in the user's own files
func (a *App) LocalRename(from, to string) error { return os.Rename(from, to) }
func (a *App) LocalDelete(ps []string) error {
	for _, p := range ps {
		if filepath.Dir(p) == p {
			return errors.New("refusing to delete a drive root")
		}
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	return nil
}

// ---- dialogs ----

func (a *App) PickFiles() ([]string, error) {
	return wr.OpenMultipleFilesDialog(a.ctx, wr.OpenDialogOptions{Title: "Choose files to upload"})
}

func (a *App) PickFolder() (string, error) {
	return wr.OpenDirectoryDialog(a.ctx, wr.OpenDialogOptions{Title: "Choose a folder"})
}
