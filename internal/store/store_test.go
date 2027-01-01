package store

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"sshivo/internal/model"
	"sshivo/internal/paths"
)

// paths caches its root on first use, so one data directory serves all tests.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "sshivo-store-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("SSHIVO_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func fresh(t *testing.T) *Store {
	t.Helper()
	for _, f := range []string{"data.json", "settings.json", "known_hosts", "library.enc"} {
		_ = os.Remove(paths.File(f))
	}
	return Open(false)
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestHostsSurviveARestart(t *testing.T) {
	s := fresh(t)
	h := must[model.Host](t)(s.SaveHost(model.Host{Address: "srv", Forwards: []model.Forward{{Type: "local"}}}))
	if h.ID == "" || h.Created == 0 || h.Kind != "ssh" || h.Port != 22 || h.Auth != "auto" || h.Label != "srv" || h.Forwards[0].ID == "" {
		t.Fatalf("defaults were not filled in: %+v", h)
	}
	edited := h
	edited.Label, edited.Created = "web", 0
	must[model.Host](t)(s.SaveHost(edited))
	s.Touch(h.ID)

	got, ok := Open(false).Host(h.ID)
	if !ok || got.Label != "web" || got.Created != h.Created || got.LastUsed == 0 {
		t.Fatalf("after a restart: %+v", got)
	}
	if n := len(Open(false).Data().Hosts); n != 1 {
		t.Fatalf("editing made %d hosts", n)
	}
	if left, _ := filepath.Glob(filepath.Join(paths.Root(), "*.tmp")); len(left) != 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
	if st, err := os.Stat(paths.File("data.json")); err != nil || (runtime.GOOS != "windows" && st.Mode().Perm() != 0o600) {
		t.Errorf("data.json should be readable by the user only: %v %v", st.Mode(), err)
	}
}

func TestDeletingAHostUnlinksIt(t *testing.T) {
	s := fresh(t)
	hs := must[[]model.Host](t)(s.SaveHosts([]model.Host{{Address: "gate"}, {Address: "inner"}}))
	hs[1].JumpHostID = hs[0].ID
	must[model.Host](t)(s.SaveHost(hs[1]))
	if err := s.DeleteHost(hs[0].ID); err != nil {
		t.Fatal(err)
	}
	d := Open(false).Data()
	if len(d.Hosts) != 1 || d.Hosts[0].ID != hs[1].ID || d.Hosts[0].JumpHostID != "" {
		t.Fatalf("left: %+v", d.Hosts)
	}
}

func TestDeletingAGroupMovesItsContentsUp(t *testing.T) {
	s := fresh(t)
	save := must[model.Group](t)
	top := save(s.SaveGroup(model.Group{Name: "top"}))
	mid := save(s.SaveGroup(model.Group{Name: "mid", ParentID: top.ID}))
	low := save(s.SaveGroup(model.Group{Name: "low", ParentID: mid.ID}))
	h := must[model.Host](t)(s.SaveHost(model.Host{Address: "x", GroupID: mid.ID}))
	if err := s.DeleteGroup(mid.ID); err != nil {
		t.Fatal(err)
	}
	d := Open(false).Data()
	if len(d.Groups) != 2 || d.Groups[1].ID != low.ID || d.Groups[1].ParentID != top.ID {
		t.Errorf("groups: %+v", d.Groups)
	}
	if got, _ := s.Host(h.ID); got.GroupID != top.ID {
		t.Errorf("the host is in group %q, want the parent", got.GroupID)
	}
}

func TestSnippets(t *testing.T) {
	s := fresh(t)
	save := must[model.Snippet](t)
	a := save(s.SaveSnippet(model.Snippet{Name: "a"}))
	b := save(s.SaveSnippet(model.Snippet{Name: "b"}))
	a.Command = "uptime"
	save(s.SaveSnippet(a))
	if err := s.DeleteSnippet(b.ID); err != nil {
		t.Fatal(err)
	}
	if d := Open(false).Data(); len(d.Snippets) != 1 || d.Snippets[0].Command != "uptime" {
		t.Fatalf("snippets: %+v", d.Snippets)
	}
}

func TestSettingsMissingFromTheFileKeepDefaults(t *testing.T) {
	fresh(t)
	if err := os.WriteFile(paths.File("settings.json"), []byte(`{"tabLayout":"vertical","autoReconnect":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, want := Open(false).Settings(), model.DefaultSettings()
	want.TabLayout, want.AutoReconnect = "vertical", false
	if got != want {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestDataIsACopy(t *testing.T) {
	s := fresh(t)
	h := must[model.Host](t)(s.SaveHost(model.Host{Address: "x"}))
	s.Data().Hosts[0].Address = "changed"
	if got, _ := s.Host(h.ID); got.Address != "x" {
		t.Fatal("changing the result of Data changed the store")
	}
}
