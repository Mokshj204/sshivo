package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeGitHub serves one release. Change the fields before asking.
type fakeGitHub struct {
	*httptest.Server
	tag, digest  string
	draft        bool
	file, sums   string
	status, hits int
	redirect     string
}

func startGitHub(t *testing.T) (*fakeGitHub, *Client) {
	t.Helper()
	g := &fakeGitHub{tag: "v0.2.0", file: "the new program", status: 200}
	name := func() string { return assetName(strings.TrimPrefix(g.tag, "v"), "windows") }
	sum := sha256.Sum256([]byte(g.file))
	g.sums = hex.EncodeToString(sum[:]) + "  " + name() + "\n"
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/list":
			g.hits++
			w.WriteHeader(g.status)
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"tag_name": "v0.0.9", "assets": []any{}},
				{"tag_name": g.tag, "draft": g.draft, "prerelease": true, "body": "notes", "html_url": "page", "assets": []map[string]any{
					{"name": name(), "browser_download_url": g.URL + "/file", "size": len(g.file), "digest": g.digest},
					{"name": sumsName, "browser_download_url": g.URL + "/sums"},
				}},
				{"tag_name": "nightly", "assets": []any{}},
			})
		case "/file":
			if g.redirect != "" {
				http.Redirect(w, r, g.redirect, http.StatusFound)
				return
			}
			fmt.Fprint(w, g.file)
		case "/sums":
			fmt.Fprint(w, g.sums)
		}
	}))
	t.Cleanup(g.Close)
	c := New()
	c.list, c.goos = g.URL+"/list", "windows"
	own, _ := url.Parse(g.URL)
	c.allowed = func(u *url.URL) bool { return u.Host == own.Host }
	return g, c
}

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"v0.2.0", "0.1.0", true}, {"0.1.10", "0.1.9", true}, {"1.0.0", "0.99.99", true},
		{"0.1.0", "0.1.0", false}, {"0.1.0", "0.2.0", false},
		{"nightly", "0.1.0", false}, {"0.2", "0.1.0", false}, {"0.2.0-beta", "0.1.0", false}, {"0.2.0", "", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestFindAndDownload(t *testing.T) {
	g, c := startGitHub(t)
	ctx := context.Background()
	r, err := c.Latest(ctx, "0.1.0")
	if err != nil || r == nil || r.Version != "0.2.0" || r.Notes != "notes" {
		t.Fatalf("%+v, %v", r, err)
	}
	dir := t.TempDir()
	p, sum, err := c.Download(ctx, r, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != g.file || filepath.Dir(p) != dir || Verify(p, sum) != nil {
		t.Errorf("downloaded %q to %s", b, p)
	}
	if r, err := c.Latest(ctx, "0.2.0"); r != nil || err != nil {
		t.Errorf("offered the version that is running: %+v, %v", r, err)
	}
	if r, err := c.Latest(ctx, "0.3.0"); r != nil || err != nil {
		t.Errorf("offered a downgrade: %+v, %v", r, err)
	}
	g.draft = true
	if r, _ := c.Latest(ctx, "0.1.0"); r != nil {
		t.Error("offered a draft")
	}
	g.status = 403
	if _, err := c.Latest(ctx, "0.1.0"); err == nil || !strings.Contains(err.Error(), "limited number") {
		t.Errorf("rate limit: %v", err)
	}
}

func TestBadDownloadsAreRefused(t *testing.T) {
	for name, spoil := range map[string]func(*fakeGitHub){
		"changed file":        func(g *fakeGitHub) { g.file = "malware" },
		"no checksum":         func(g *fakeGitHub) { g.sums = "abc  other.exe\n" },
		"digest disagrees":    func(g *fakeGitHub) { g.digest = "sha256:" + strings.Repeat("0", 64) },
		"redirect elsewhere":  func(g *fakeGitHub) { g.redirect = "http://evil.example/x" },
		"empty checksum file": func(g *fakeGitHub) { g.sums = "" },
	} {
		t.Run(name, func(t *testing.T) {
			g, c := startGitHub(t)
			spoil(g)
			r, err := c.Latest(context.Background(), "0.1.0")
			if err != nil || r == nil {
				t.Fatal(r, err)
			}
			dir := t.TempDir()
			if p, _, err := c.Download(context.Background(), r, dir, nil); err == nil {
				t.Errorf("accepted %s", p)
			}
			if left, _ := os.ReadDir(dir); len(left) != 0 {
				t.Errorf("left %v behind", left)
			}
		})
	}
}

func TestOnlyGitHubIsAllowed(t *testing.T) {
	for address, want := range map[string]bool{
		"https://api.github.com/x": true, "https://github.com/x": true,
		"https://release-assets.githubusercontent.com/x": true,
		"http://github.com/x":                            false, "https://github.com.evil.example/x": false,
		"https://evilgithubusercontent.com/x": false, "https://example.com/github.com": false,
	} {
		u, err := url.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		if fromGitHub(u) != want {
			t.Errorf("%s: %v", address, !want)
		}
	}
}

func TestAtMostTwoAutomaticChecksADay(t *testing.T) {
	var s State
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	perDay := map[int]int{}
	for m := 0; m < 10*24*60; m += 7 { // as if the app were started every few minutes
		now := start.Add(time.Duration(m) * time.Minute)
		if s.AutoDue(now) {
			s.LastAuto = now
			perDay[now.YearDay()]++
		}
	}
	for day, n := range perDay {
		if n > 2 {
			t.Errorf("day %d: %d checks", day, n)
		}
	}
	if len(perDay) != 10 {
		t.Errorf("checked on %d of 10 days", len(perDay))
	}
	s.LastAuto = start.AddDate(5, 0, 0)
	if !s.AutoDue(start) {
		t.Error("a wrong clock in the past stops checks for years")
	}
}

func TestStateSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "update.json")
	if s := LoadState(p); s.Ready("0.1.0") {
		t.Error("something is ready without a file")
	}
	s := State{Version: "0.2.0", File: filepath.Join(dir, "sshivo-v0.2.0-x"), Tries: 1}
	if err := os.WriteFile(s.File, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	s = LoadState(p)
	if !s.Ready("0.1.0") || s.Ready("0.2.0") || s.GaveUp() {
		t.Errorf("%+v", s)
	}
	s.Tries++
	if !s.GaveUp() {
		t.Error("tries forever")
	}
	s.ClearDownload(dir)
	if left, _ := filepath.Glob(filepath.Join(dir, "sshivo-v*")); len(left) != 0 || s.Ready("0.1.0") {
		t.Errorf("left %v, %+v", left, s)
	}
}
