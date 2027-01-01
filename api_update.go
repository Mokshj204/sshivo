package main

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"sshivo/internal/paths"
	"sshivo/internal/update"
)

// UpdateStatus is what the UI shows about updates.
type UpdateStatus struct {
	Phase      string `json:"phase"`   // idle | checking | current | available | downloading | ready | error
	Version    string `json:"version"` // the new version, if there is one
	Notes      string `json:"notes"`
	URL        string `json:"url"`
	Message    string `json:"message"`
	Progress   int    `json:"progress"`  // percent, while downloading
	LastCheck  int64  `json:"lastCheck"` // unix seconds, 0 = never
	CanInstall bool   `json:"canInstall"`
}

type updater struct {
	client *update.Client
	dir    string // downloads
	path   string // update.json

	busy sync.Mutex // one check or download at a time

	mu       sync.Mutex // guards the fields below
	state    update.State
	status   UpdateStatus
	relaunch bool // the user pressed "Restart to update"
}

func newUpdater() *updater {
	u := &updater{client: update.New(), dir: paths.File("updates"), path: paths.File("update.json")}
	u.state = update.LoadState(u.path)
	u.status = UpdateStatus{Phase: "idle"}
	return u
}

// canUpdate reports whether this copy can replace itself.
func canUpdate() (bool, string) {
	if paths.Dev() {
		return false, "This is a development build, so it does not update itself."
	}
	return update.CanInstall()
}

// startUpdates cleans up after an update, and then checks for new ones now and then.
func (a *App) startUpdates() {
	u := a.upd
	u.mu.Lock()
	if v := u.state.Version; v != "" && !u.state.Ready(appVersion) {
		if v == appVersion {
			a.notify("SSHivo was updated to version " + v + ".")
		}
		u.state.ClearDownload(u.dir)
		_ = u.state.Save(u.path)
	}
	u.mu.Unlock()
	a.showReady()
	if paths.Dev() {
		return
	}
	go func() {
		wait := time.Minute // let the app start in peace
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = 15 * time.Minute
			u.mu.Lock()
			due := u.state.AutoDue(time.Now())
			u.mu.Unlock()
			if due && a.store.Settings().AutoUpdate {
				a.checkUpdates(true)
			}
		}
	}()
}

// setUpdate changes the status and tells the UI.
func (a *App) setUpdate(change func(*UpdateStatus)) UpdateStatus {
	u := a.upd
	u.mu.Lock()
	change(&u.status)
	if !u.state.LastCheck.IsZero() {
		u.status.LastCheck = u.state.LastCheck.Unix()
	}
	st := u.status
	u.mu.Unlock()
	a.emit("update:state", st)
	return st
}

// showReady switches to "ready" when a verified download is waiting. It reports whether there is one.
func (a *App) showReady() bool {
	u := a.upd
	u.mu.Lock()
	s := u.state
	u.mu.Unlock()
	if !s.Ready(appVersion) {
		return false
	}
	a.setUpdate(func(st *UpdateStatus) {
		*st = UpdateStatus{Phase: "ready", Version: s.Version, Notes: s.Notes, URL: s.URL, CanInstall: true}
		if s.GaveUp() {
			st.Message = "Installing it did not work before. Try again, or download it from the release page."
		}
	})
	return true
}

// UpdateStatus returns what is known without asking GitHub.
func (a *App) UpdateStatus() UpdateStatus { return a.setUpdate(func(*UpdateStatus) {}) }

// CheckForUpdates asks GitHub now, as often as the user likes.
func (a *App) CheckForUpdates() UpdateStatus {
	a.touch()
	a.checkUpdates(false)
	return a.UpdateStatus()
}

// checkUpdates looks for a new version and starts downloading it. Automatic checks are quiet about
// problems: there will be another one.
func (a *App) checkUpdates(auto bool) {
	u := a.upd
	if !u.busy.TryLock() {
		return // already at it
	}
	a.setUpdate(func(s *UpdateStatus) { *s = UpdateStatus{Phase: "checking"} })

	// Counted before asking, so that failures and crashes cannot lead to more than two a day.
	now := time.Now()
	u.mu.Lock()
	u.state.LastCheck = now
	if auto {
		u.state.LastAuto = now
	}
	err := u.state.Save(u.path)
	u.mu.Unlock()

	var rel *update.Release
	if err == nil {
		rel, err = u.client.Latest(a.ctx, appVersion)
	}
	if err != nil {
		u.busy.Unlock()
		if !a.showReady() {
			a.setUpdate(func(s *UpdateStatus) {
				if *s = (UpdateStatus{Phase: "idle"}); !auto {
					s.Phase, s.Message = "error", err.Error()
				}
			})
		}
		return
	}
	if rel == nil {
		u.busy.Unlock()
		if !a.showReady() {
			a.setUpdate(func(s *UpdateStatus) { *s = UpdateStatus{Phase: "current"} })
		}
		return
	}
	found := UpdateStatus{Phase: "available", Version: rel.Version, Notes: rel.Notes, URL: rel.URL}
	if ok, why := canUpdate(); !ok {
		found.Message = why
		u.busy.Unlock()
		a.setUpdate(func(s *UpdateStatus) { *s = found })
		return
	}
	u.mu.Lock()
	waiting := u.state.Ready(appVersion) && u.state.Version == rel.Version
	u.mu.Unlock()
	if waiting {
		u.busy.Unlock()
		a.showReady()
		return
	}
	found.Phase, found.CanInstall = "downloading", true
	a.setUpdate(func(s *UpdateStatus) { *s = found })
	go func() {
		defer u.busy.Unlock()
		a.downloadUpdate(rel)
	}()
}

func (a *App) downloadUpdate(rel *update.Release) {
	u := a.upd
	file, sum, err := u.client.Download(a.ctx, rel, u.dir, func(done, total int64) {
		a.setUpdate(func(s *UpdateStatus) {
			if total > 0 {
				s.Progress = int(min(99, done*100/total))
			}
		})
	})
	if err == nil {
		u.mu.Lock()
		s := &u.state
		if s.File != file && filepath.Dir(s.File) == filepath.Clean(u.dir) {
			_ = os.Remove(s.File) // an older one that was never installed
		}
		s.Version, s.File, s.SHA256, s.Notes, s.URL, s.Tries = rel.Version, file, sum, rel.Notes, rel.URL, 0
		err = s.Save(u.path)
		u.mu.Unlock()
	}
	if err != nil {
		a.setUpdate(func(s *UpdateStatus) { s.Phase, s.Message, s.Progress = "error", err.Error(), 0 })
		return
	}
	a.showReady()
}

// RestartToUpdate closes the app, installs the waiting update and starts again. The usual question
// about open connections comes first.
func (a *App) RestartToUpdate() {
	a.upd.mu.Lock()
	a.upd.relaunch = true
	a.upd.mu.Unlock()
	runtime.Quit(a.ctx)
}

// installWaitingUpdate runs while the app is quitting, when nothing can be interrupted any more.
func (a *App) installWaitingUpdate() {
	u := a.upd
	u.mu.Lock()
	defer u.mu.Unlock()
	s := &u.state
	wanted := u.relaunch || (a.store.Settings().AutoUpdate && !s.GaveUp())
	if ok, _ := canUpdate(); !ok || !wanted || !s.Ready(appVersion) || filepath.Dir(s.File) != filepath.Clean(u.dir) {
		return
	}
	if update.Verify(s.File, s.SHA256) != nil { // it may have been changed since the download
		s.ClearDownload(u.dir)
		_ = s.Save(u.path)
		return
	}
	s.Tries++
	if s.Save(u.path) != nil {
		return // without the count it could try forever
	}
	_ = update.Install(s.File, u.relaunch)
}

// keepRunning is called when the user decided not to quit after all.
func (a *App) keepRunning() {
	a.upd.mu.Lock()
	a.upd.relaunch = false
	a.upd.mu.Unlock()
}
