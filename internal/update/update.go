// Package update finds new releases on GitHub, downloads and verifies them, and installs them.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	releasesURL  = "https://api.github.com/repos/Mokshj204/sshivo/releases?per_page=20"
	sumsName     = "SHA256SUMS.txt"
	maxListBytes = 8 << 20
	maxSumsBytes = 64 << 10
	maxFileBytes = 300 << 20
)

// Release is a published version.
type Release struct {
	Version string // without the v
	Notes   string
	URL     string // its page on GitHub

	file asset
	sums asset
}

type asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"` // "sha256:..." as GitHub computed it
}

// Client talks to GitHub.
type Client struct {
	http *http.Client
	list string
	goos string
	// allowed reports whether a download may come from this address.
	allowed func(*url.URL) bool
}

// New returns a client for the real releases.
func New() *Client {
	c := &Client{list: releasesURL, goos: runtime.GOOS, allowed: fromGitHub}
	c.http = &http.Client{
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > 5 || !c.allowed(r.URL) {
				return fmt.Errorf("the update server redirected to %s", r.URL.Host)
			}
			return nil
		},
	}
	return c
}

func fromGitHub(u *url.URL) bool {
	h := strings.ToLower(u.Hostname())
	return u.Scheme == "https" && (h == "github.com" || h == "api.github.com" || strings.HasSuffix(h, ".githubusercontent.com"))
}

func (c *Client) get(ctx context.Context, address string) (*http.Response, error) {
	u, err := url.Parse(address)
	if err != nil || !c.allowed(u) {
		return nil, errors.New("the update address is not on GitHub")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Sshivo")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach GitHub: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
			return nil, errors.New("GitHub allows only a limited number of checks per hour. Try again later")
		}
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	return resp, nil
}

func (c *Client) read(ctx context.Context, address string, limit int64) ([]byte, error) {
	resp, err := c.get(ctx, address)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = errors.New("the answer from GitHub is too large")
	}
	return b, err
}

var versionRe = regexp.MustCompile(`^v?(\d{1,6})\.(\d{1,6})\.(\d{1,6})$`)

func parse(v string) (n [3]int, ok bool) {
	m := versionRe.FindStringSubmatch(v)
	if m == nil {
		return n, false
	}
	for i := range n {
		n[i], _ = strconv.Atoi(m[i+1])
	}
	return n, true
}

// Newer reports whether version a comes after b. Anything that is not x.y.z is never newer.
func Newer(a, b string) bool {
	x, ok1 := parse(a)
	y, ok2 := parse(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func assetName(version, goos string) string {
	switch goos {
	case "windows":
		return "sshivo-v" + version + "-windows-amd64-setup.exe"
	case "darwin":
		return "sshivo-v" + version + "-macos-universal.zip"
	}
	return "sshivo-v" + version + "-linux-amd64.tar.gz"
}

// Latest returns the newest release that is newer than current and complete for this system, or nil.
// Pre-releases count: so far Sshivo publishes nothing else.
func (c *Client) Latest(ctx context.Context, current string) (*Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	b, err := c.read(ctx, c.list, maxListBytes)
	if err != nil {
		return nil, err
	}
	var list []struct {
		Tag    string  `json:"tag_name"`
		Draft  bool    `json:"draft"`
		Body   string  `json:"body"`
		Page   string  `json:"html_url"`
		Assets []asset `json:"assets"`
	}
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, errors.New("GitHub sent an answer that could not be read")
	}
	var best *Release
	for _, r := range list {
		if r.Draft || !Newer(r.Tag, current) || (best != nil && !Newer(r.Tag, best.Version)) {
			continue
		}
		rel := &Release{Version: strings.TrimPrefix(r.Tag, "v"), Notes: r.Body, URL: r.Page}
		want := assetName(rel.Version, c.goos)
		for _, a := range r.Assets {
			switch a.Name {
			case want:
				rel.file = a
			case sumsName:
				rel.sums = a
			}
		}
		if rel.file.URL != "" && rel.sums.URL != "" { // otherwise it is still being published
			best = rel
		}
	}
	return best, nil
}

// Download fetches the release into dir and returns the verified file and its SHA-256.
func (c *Client) Download(ctx context.Context, r *Release, dir string, progress func(done, total int64)) (path, sum string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	sums, err := c.read(ctx, r.sums.URL, maxSumsBytes)
	if err != nil {
		return "", "", err
	}
	want := sumFor(string(sums), r.file.Name)
	if want == "" {
		return "", "", errors.New("the release has no checksum for this file")
	}
	if d, ok := strings.CutPrefix(r.file.Digest, "sha256:"); ok && !strings.EqualFold(d, want) {
		return "", "", errors.New("the release's checksums contradict each other, so it was not installed")
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", err
	}
	path = filepath.Join(dir, assetName(r.Version, c.goos)) // never a name from the network
	if Verify(path, want) == nil {
		return path, want, nil
	}
	resp, err := c.get(ctx, r.file.URL)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	tmp := path + ".part"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) //nolint:gosec // our own folder
	if err != nil {
		return "", "", err
	}
	defer func() { _ = os.Remove(tmp) }()
	n, err := io.Copy(f, &counter{r: io.LimitReader(resp.Body, maxFileBytes+1), total: r.file.Size, report: progress})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", "", fmt.Errorf("the download was interrupted: %w", err)
	}
	if n > maxFileBytes {
		return "", "", errors.New("the update is suspiciously large")
	}
	if err := Verify(tmp, want); err != nil {
		return "", "", err
	}
	return path, want, os.Rename(tmp, path)
}

type counter struct {
	r           io.Reader
	done, total int64
	last        time.Time
	report      func(done, total int64)
}

func (c *counter) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.done += int64(n)
	if c.report != nil && time.Since(c.last) > 200*time.Millisecond {
		c.last = time.Now()
		c.report(c.done, c.total)
	}
	return n, err
}

// sumFor finds a file in the output of sha256sum.
func sumFor(text, name string) string {
	for line := range strings.SplitSeq(text, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			if b, err := hex.DecodeString(f[0]); err == nil && len(b) == sha256.Size {
				return strings.ToLower(f[0])
			}
		}
	}
	return ""
}

// Verify checks a file against its SHA-256.
func Verify(path, want string) error {
	f, err := os.Open(path) //nolint:gosec // our own folder
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if want == "" || hex.EncodeToString(h.Sum(nil)) != want {
		return errors.New("the update does not match its checksum, so it was not installed")
	}
	return nil
}
