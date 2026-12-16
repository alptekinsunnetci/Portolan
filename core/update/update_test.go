// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompare(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
		ok   bool
	}{
		{"1.2.0", "1.2.0", 0, true},
		{"1.2", "1.2.0", 0, true},
		{"v1.3.0", "1.2.9", 1, true},
		{"1.10.0", "1.9.0", 1, true},
		{"1.2.0", "1.2.1", -1, true},
		{"2", "1.99.99", 1, true},
		{"1.3.0-beta1", "1.3.0", 0, true},
		{"1.2.x", "1.2.0", 0, false},
		{"", "1.0", 0, false},
		{"1.02", "1.2", 0, false},
	} {
		got, ok := Compare(tc.a, tc.b)
		if got != tc.want || ok != tc.ok {
			t.Errorf("Compare(%q, %q) = %d, %v; want %d, %v", tc.a, tc.b, got, ok, tc.want, tc.ok)
		}
	}
	if !Newer("1.3.0", "1.2.0") || Newer("1.2.0", "1.2.0") || Newer("x", "1.0") {
		t.Error("Newer")
	}
}

func TestPlainNotes(t *testing.T) {
	md := "First release under the new name **Portolan**.\r\n\r\n\r\n" +
		"### New name\r\n- macSFTPClient is now **Portolan**.\r\n  - nested `item`\r\n" +
		"<!-- hidden -->\r\n---\r\n## Türkçe özet\r\n* Uzak Masaüstü [RDP](https://example.com)\r\n\r\n"
	want := "First release under the new name **Portolan**.\n\n" +
		"**New name**\n• macSFTPClient is now **Portolan**.\n  • nested `item`\n\n" +
		"**Türkçe özet**\n• Uzak Masaüstü [RDP](https://example.com)"
	if got := PlainNotes(md); got != want {
		t.Errorf("PlainNotes =\n%q\nwant\n%q", got, want)
	}
}

func TestFindSum(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	sums := "deadbeef  other.dmg\n" + strings.ToUpper(sum) + " *Portolan-1.3.0.dmg\n"
	if got := findSum(sums, "Portolan-1.3.0.dmg"); got != sum {
		t.Errorf("findSum = %q", got)
	}
	if got := findSum(sums, "other.dmg"); got != "" {
		t.Errorf("short hash accepted: %q", got)
	}
}

// fakeGitHub serves a release like GitHub does: the API's latest release
// and the release's files.
type fakeGitHub struct {
	srv    *httptest.Server
	image  []byte
	sums   string // SHA256SUMS.txt; "" for none
	digest string // the image's digest; "" for none
	status int    // of the API; 0 = 200
	extra  []byte // appended to the image when served
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	g := &fakeGitHub{image: []byte(strings.Repeat("Portolan disk image\n", 5000))}
	sum := sha256.Sum256(g.image)
	g.sums = hex.EncodeToString(sum[:]) + "  Portolan-1.3.0.dmg\n"
	g.digest = "sha256:" + hex.EncodeToString(sum[:])
	mux := http.NewServeMux()
	mux.HandleFunc("/api/latest", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			http.Error(w, "no user agent", http.StatusForbidden)
			return
		}
		if g.status != 0 {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(g.status)
			return
		}
		dl := g.srv.URL + "/dl/v1.3.0/"
		assets := []map[string]any{
			{"name": "Portolan-1.3.0.dmg", "browser_download_url": dl + "Portolan-1.3.0.dmg", "size": len(g.image), "digest": g.digest},
			{"name": "Evil.dmg", "browser_download_url": "https://evil.example/Evil.dmg", "size": 1},
		}
		if g.sums != "" {
			assets = append(assets, map[string]any{"name": "SHA256SUMS.txt", "browser_download_url": dl + "SHA256SUMS.txt", "size": len(g.sums)})
		}
		json.NewEncoder(w).Encode(map[string]any{
			"tag_name":     "v1.3.0",
			"body":         "## Notes\n- one",
			"html_url":     g.srv.URL + "/releases/tag/v1.3.0",
			"published_at": "2026-12-20T10:00:00Z",
			"assets":       assets,
		})
	})
	mux.HandleFunc("/dl/v1.3.0/Portolan-1.3.0.dmg", func(w http.ResponseWriter, r *http.Request) {
		w.Write(g.image)
		w.Write(g.extra)
	})
	mux.HandleFunc("/dl/v1.3.0/SHA256SUMS.txt", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, g.sums)
	})
	g.srv = httptest.NewTLSServer(mux)
	t.Cleanup(g.srv.Close)
	return g
}

func (g *fakeGitHub) client() *Client {
	c := NewClient("1.2.0")
	c.HTTP = g.srv.Client()
	c.LatestURL = g.srv.URL + "/api/latest"
	c.DownloadPrefix = g.srv.URL + "/dl/"
	return c
}

func TestLatestAndDownload(t *testing.T) {
	g := newFakeGitHub(t)
	c := g.client()
	r, err := c.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Version != "1.3.0" || r.Tag != "v1.3.0" || r.Image.Name != "Portolan-1.3.0.dmg" ||
		r.Image.Size != int64(len(g.image)) || r.SumsURL == "" || r.Notes != "## Notes\n- one" ||
		r.Published.IsZero() || len(r.Image.SHA256) != 64 {
		t.Fatalf("release %+v", r)
	}
	dir := t.TempDir()
	var calls int
	var last int64
	path, err := c.Download(context.Background(), r, dir, func(done, total int64) {
		calls++
		if done < last || total != int64(len(g.image)) {
			t.Errorf("progress %d/%d after %d", done, total, last)
		}
		last = done
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != string(g.image) {
		t.Fatalf("downloaded %d bytes, %v", len(data), err)
	}
	if calls < 2 || last != int64(len(g.image)) {
		t.Errorf("%d progress calls, last %d", calls, last)
	}
}

func TestDownloadChecks(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(g *fakeGitHub)
		want  error
	}{
		{"wrong sum listed", func(g *fakeGitHub) { g.sums = strings.Repeat("0", 64) + "  Portolan-1.3.0.dmg\n"; g.digest = "" }, ErrChecksum},
		{"sums and digest disagree", func(g *fakeGitHub) { g.digest = "sha256:" + strings.Repeat("1", 64) }, ErrChecksum},
		{"no checksum at all", func(g *fakeGitHub) { g.sums = ""; g.digest = "" }, ErrNoChecksum},
		{"image differs", func(g *fakeGitHub) { g.image = append([]byte("X"), g.image[1:]...) }, ErrChecksum},
		{"image longer", func(g *fakeGitHub) { g.extra = []byte("more") }, ErrChecksum},
		{"only the digest", func(g *fakeGitHub) { g.sums = "" }, nil},
		{"only the sums file", func(g *fakeGitHub) { g.digest = "" }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newFakeGitHub(t)
			tc.setup(g)
			c := g.client()
			r, err := c.Latest(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			_, err = c.Download(context.Background(), r, dir, nil)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error %v, want %v", err, tc.want)
			}
			if tc.want != nil {
				if left, _ := os.ReadDir(dir); len(left) != 0 {
					t.Errorf("left behind: %v", left)
				}
			}
		})
	}
}

func TestLatestErrors(t *testing.T) {
	g := newFakeGitHub(t)
	g.status = http.StatusForbidden
	if _, err := g.client().Latest(context.Background()); !errors.Is(err, ErrRateLimit) {
		t.Errorf("403: %v", err)
	}
	g.status = http.StatusNotFound
	if _, err := g.client().Latest(context.Background()); !errors.Is(err, ErrNoRelease) {
		t.Errorf("404: %v", err)
	}
	// Assets outside the repository's downloads are ignored.
	c := g.client()
	_, err := c.parseRelease(githubRelease{TagName: "v2.0.0", Assets: []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Size   int64  `json:"size"`
		Digest string `json:"digest"`
	}{{Name: "Portolan-2.0.0.dmg", URL: "https://evil.example/Portolan-2.0.0.dmg", Size: 10}}})
	if !errors.Is(err, ErrNoImage) {
		t.Errorf("foreign asset: %v", err)
	}
	if _, err := c.parseRelease(githubRelease{TagName: "latest"}); err == nil {
		t.Error("unreadable tag accepted")
	}
	if _, err := c.parseRelease(githubRelease{TagName: "v2.0.0", Prerelease: true}); !errors.Is(err, ErrNoRelease) {
		t.Errorf("prerelease: %v", err)
	}
}

func TestDownloadCanceled(t *testing.T) {
	g := newFakeGitHub(t)
	c := g.client()
	r, err := c.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Download(ctx, r, t.TempDir(), nil); !errors.Is(err, context.Canceled) {
		t.Errorf("error %v, want context.Canceled", err)
	}
}

func TestAdminScript(t *testing.T) {
	got := adminScript(`/Applications/Port "o" lan.app`, `/tmp/it's/new.app`, `/tmp/a\b/old.app`, `Need "admin"`)
	want := `do shell script "/bin/mv -f '/Applications/Port \"o\" lan.app' '/tmp/a\\b/old.app' && ` +
		`{ /bin/mv -f '/tmp/it'\\''s/new.app' '/Applications/Port \"o\" lan.app' || ` +
		`{ /bin/mv -f '/tmp/a\\b/old.app' '/Applications/Port \"o\" lan.app'; exit 1; }; }" ` +
		`with prompt "Need \"admin\"" with administrator privileges`
	if got != want {
		t.Errorf("adminScript =\n%s\nwant\n%s", got, want)
	}
}

func TestCheckTarget(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "Portolan.app")
	if err := os.Mkdir(app, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := CheckTarget(app); err != nil {
		t.Errorf("app: %v", err)
	}
	if err := CheckTarget("Portolan.app"); err == nil {
		t.Error("relative path accepted")
	}
	if err := CheckTarget(dir); err == nil {
		t.Error("folder without .app accepted")
	}
	if err := CheckTarget("/private/var/folders/x/AppTranslocation/ABC/d/Portolan.app"); !errors.Is(err, ErrTranslocate) {
		t.Errorf("translocated: %v", err)
	}
}

// TestLiveGitHub downloads the real newest release when
// PORTOLAN_LIVE_UPDATE=1 is set:
//
//	PORTOLAN_LIVE_UPDATE=1 go test -run TestLiveGitHub -v ./core/update
func TestLiveGitHub(t *testing.T) {
	if os.Getenv("PORTOLAN_LIVE_UPDATE") != "1" {
		t.Skip("set PORTOLAN_LIVE_UPDATE=1 to download the real release")
	}
	c := NewClient("0.0.1")
	r, err := c.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("latest %s (%s), %s, %d bytes, digest %q, sums %q", r.Version, r.Published, r.Image.Name, r.Image.Size, r.Image.SHA256, r.SumsURL)
	path, err := c.Download(context.Background(), r, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("downloaded and verified %s", path)
	t.Logf("notes:\n%s", PlainNotes(r.Notes))
}
