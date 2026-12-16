// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

// Package update keeps Portolan up to date: it asks GitHub for the newest
// release, downloads its disk image, checks the image's SHA-256 against
// the release, and (on macOS, install.go) replaces the app with the one in
// the image.
//
// Trust: the release metadata and the image come from GitHub over HTTPS,
// and the image must match the SHA-256 listed in the release's
// SHA256SUMS.txt and the digest GitHub computed when it was uploaded: the
// same trust as the Homebrew cask, whose checksum also lives on GitHub. The
// app copied out of the image must have Portolan's bundle identifier, the
// release's version and a valid code signature (with the same Apple team as
// the running app, should it ever be signed with a Developer ID).
package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/alptekinsunnetci/Portolan/core/i18n"
)

const (
	// Repo is the GitHub repository the releases come from.
	Repo = "alptekinsunnetci/Portolan"

	// BundleID is the bundle identifier the downloaded app must have.
	BundleID = "net.sunnetci.Portolan"

	// AppName is the app's name inside the disk image.
	AppName = "Portolan.app"

	maxImageSize = 512 << 20 // the 1.2 image is 11 MB
	maxAPIBody   = 4 << 20
	maxSumsBody  = 64 << 10
	maxNotes     = 64 << 10

	// stallTimeout ends a download that receives nothing for this long.
	stallTimeout = 60 * time.Second
)

// Errors with a translated text. Errors of the steps wrap the cause
// (errors.Is works on it, e.g. for context.Canceled).
var (
	ErrNoRelease   = i18n.E("GitHub'da yayımlanmış bir sürüm bulunamadı.")
	ErrRateLimit   = i18n.E("GitHub'ın istek sınırı doldu; bir saat kadar sonra yeniden deneyin.")
	ErrNoImage     = i18n.E("Son sürümde Portolan'ın disk görüntüsü (.dmg) yok.")
	ErrNoChecksum  = i18n.E("Son sürümde disk görüntüsünün SHA-256 özeti yok; güncelleme doğrulanamaz.")
	ErrChecksum    = i18n.E("İndirilen disk görüntüsü bozuk: SHA-256 özeti tutmuyor.")
	ErrStalled     = i18n.E("İndirme durdu: bir dakikadır veri gelmiyor.")
	ErrNotNewer    = i18n.E("Bu sürüm, kullandığınız sürümden yeni değil.")
	ErrTranslocate = i18n.E("Portolan geçici bir konumdan çalışıyor (macOS bunu indirilen uygulamalar için yapar). Portolan'ı Uygulamalar klasörüne taşıyıp oradan açın, sonra yeniden deneyin.")
	ErrReadOnly    = i18n.E("Portolan salt okunur bir diskten çalışıyor. Portolan'ı Uygulamalar klasörüne kopyalayıp oradan açın, sonra yeniden deneyin.")
	ErrNoApp       = i18n.E("Disk görüntüsünde Portolan.app bulunamadı.")
)

// stepError is a failed step: a translated format with one %v for the cause.
type stepError struct {
	format string // marked with i18n.N
	err    error
}

func (e *stepError) Error() string { return fmt.Sprintf(i18n.T(e.format), e.err) }
func (e *stepError) Unwrap() error { return e.err }

func step(format string, err error) error {
	if err == nil {
		return nil
	}
	return &stepError{format, err}
}

// Release is the newest published release.
type Release struct {
	Version   string // "1.3.0": the tag without its "v"
	Tag       string // "v1.3.0"
	Notes     string // release notes, Markdown
	PageURL   string // the release's page on GitHub
	Published time.Time
	Image     Asset  // the disk image
	SumsURL   string // SHA256SUMS.txt; "" when the release has none
}

// Asset is a file attached to a release.
type Asset struct {
	Name   string
	URL    string
	Size   int64
	SHA256 string // lowercase hex from GitHub's digest; "" when not given
}

// Client talks to GitHub.
type Client struct {
	HTTP *http.Client
	// LatestURL is the API endpoint of the newest release.
	LatestURL string
	// DownloadPrefix starts every URL the client downloads from (before
	// redirects): the repository's release downloads.
	DownloadPrefix string
	UserAgent      string
}

// NewClient returns a client for Repo; version is the running app's, sent
// in the User-Agent header that the GitHub API requires.
func NewClient(version string) *Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = 30 * time.Second
	tr.TLSHandshakeTimeout = 15 * time.Second
	return &Client{
		HTTP: &http.Client{
			Transport: tr,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return errors.New("too many redirects")
				}
				if req.URL.Scheme != "https" {
					return fmt.Errorf("redirect to %s refused (not HTTPS)", req.URL.Redacted())
				}
				return nil
			},
		},
		LatestURL:      "https://api.github.com/repos/" + Repo + "/releases/latest",
		DownloadPrefix: "https://github.com/" + Repo + "/releases/download/",
		UserAgent:      "Portolan/" + version + " (+https://github.com/" + Repo + ")",
	}
}

// githubRelease is the part of GitHub's release JSON that is used.
type githubRelease struct {
	TagName     string    `json:"tag_name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Size   int64  `json:"size"`
		Digest string `json:"digest"` // "sha256:<hex>"
	} `json:"assets"`
}

// Latest asks GitHub for the newest release.
func (c *Client) Latest(ctx context.Context) (*Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.LatestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIBody))
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrNoRelease
	case (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests) &&
		resp.Header.Get("X-RateLimit-Remaining") == "0":
		return nil, ErrRateLimit
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("GitHub: HTTP %d", resp.StatusCode)
	}
	var gr githubRelease
	if err := json.Unmarshal(body, &gr); err != nil {
		return nil, fmt.Errorf("GitHub: %v", err)
	}
	return c.parseRelease(gr)
}

func (c *Client) parseRelease(gr githubRelease) (*Release, error) {
	if gr.Draft || gr.Prerelease {
		return nil, ErrNoRelease
	}
	tag := strings.TrimSpace(gr.TagName)
	version := strings.TrimPrefix(tag, "v")
	if _, ok := parseVersion(version); !ok {
		return nil, fmt.Errorf("GitHub: unreadable version %q", tag)
	}
	r := &Release{
		Version:   version,
		Tag:       tag,
		Notes:     gr.Body,
		PageURL:   gr.HTMLURL,
		Published: gr.PublishedAt,
	}
	if len(r.Notes) > maxNotes {
		r.Notes = r.Notes[:maxNotes]
	}
	ours := func(url string) bool { return strings.HasPrefix(url, c.DownloadPrefix) }
	imageName := "Portolan-" + version + ".dmg"
	found := false
	for _, a := range gr.Assets {
		switch {
		case a.Name == "SHA256SUMS.txt" && ours(a.URL):
			r.SumsURL = a.URL
		case strings.HasSuffix(a.Name, ".dmg") && ours(a.URL) && validFileName(a.Name):
			// The image named after the version wins over any other .dmg.
			if found && a.Name != imageName {
				continue
			}
			sum, _ := strings.CutPrefix(strings.ToLower(a.Digest), "sha256:")
			if !isHexSHA256(sum) {
				sum = ""
			}
			r.Image = Asset{Name: a.Name, URL: a.URL, Size: a.Size, SHA256: sum}
			found = true
		}
	}
	if !found {
		return nil, ErrNoImage
	}
	return r, nil
}

func validFileName(name string) bool {
	return name != "" && name == filepath.Base(name) && !strings.ContainsAny(name, `/\`) &&
		name != "." && name != ".." && !strings.HasPrefix(name, ".")
}

func isHexSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// expectedSum is the image's SHA-256: the one SHA256SUMS.txt lists for it,
// checked against GitHub's digest when both are there.
func (c *Client) expectedSum(ctx context.Context, r *Release) (string, error) {
	var listed string
	if r.SumsURL != "" {
		data, err := c.get(ctx, r.SumsURL, maxSumsBody)
		if err != nil {
			return "", err
		}
		listed = findSum(string(data), r.Image.Name)
	}
	digest := r.Image.SHA256
	switch {
	case listed != "" && digest != "" && listed != digest:
		return "", ErrChecksum
	case listed != "":
		return listed, nil
	case digest != "":
		return digest, nil
	}
	return "", ErrNoChecksum
}

// findSum reads a shasum file ("<hex>  <name>" or "<hex> *<name>" per
// line) and returns the lowercase hex for name.
func findSum(sums, name string) string {
	sc := bufio.NewScanner(strings.NewReader(sums))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 {
			continue
		}
		sum, file := strings.ToLower(f[0]), strings.TrimPrefix(f[1], "*")
		if file == name && isHexSHA256(sum) {
			return sum
		}
	}
	return ""
}

// get downloads a small file of the release.
func (c *Client) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	if !strings.HasPrefix(url, c.DownloadPrefix) {
		return nil, fmt.Errorf("refusing to download %s", url)
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", filepath.Base(url), resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// Download saves the release's disk image into dir and checks its size
// and SHA-256. progress, if not nil, is called as data comes in with the
// bytes received so far and the image's size.
func (c *Client) Download(ctx context.Context, r *Release, dir string, progress func(done, total int64)) (string, error) {
	if !strings.HasPrefix(r.Image.URL, c.DownloadPrefix) || !validFileName(r.Image.Name) {
		return "", fmt.Errorf("refusing to download %s", r.Image.URL)
	}
	if r.Image.Size <= 0 || r.Image.Size > maxImageSize {
		return "", fmt.Errorf("%s: unexpected size %d", r.Image.Name, r.Image.Size)
	}
	want, err := c.expectedSum(ctx, r)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, r.Image.Name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(path)
		}
	}()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var stalled atomic.Bool
	watchdog := time.AfterFunc(stallTimeout, func() {
		stalled.Store(true)
		cancel()
	})
	defer watchdog.Stop()
	fail := func(err error) error {
		if stalled.Load() {
			return ErrStalled
		}
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.Image.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fail(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: HTTP %d", r.Image.Name, resp.StatusCode)
	}
	total := r.Image.Size
	h := sha256.New()
	buf := make([]byte, 256<<10)
	var done int64
	if progress != nil {
		progress(0, total)
	}
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			watchdog.Reset(stallTimeout)
			if done+int64(n) > total {
				return "", ErrChecksum // more data than the release says
			}
			h.Write(buf[:n])
			if _, err := f.Write(buf[:n]); err != nil {
				return "", err
			}
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", fail(rerr)
		}
	}
	if done != total || hex.EncodeToString(h.Sum(nil)) != want {
		return "", ErrChecksum
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	ok = true
	return path, nil
}

// ---------------------------------------------------------------- versions

// parseVersion reads "1.2.3" (a leading "v" and a "-beta"/"+build" suffix
// are ignored) into its numbers.
func parseVersion(s string) ([]int, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	if s == "" {
		return nil, false
	}
	parts := strings.Split(s, ".")
	if len(parts) > 4 {
		return nil, false
	}
	out := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || p != strconv.Itoa(n) {
			return nil, false
		}
		out[i] = n
	}
	return out, true
}

// Compare returns -1, 0 or +1 as version a is older than, the same as or
// newer than b; missing parts count as 0 ("1.2" = "1.2.0"). ok is false
// when either cannot be read.
func Compare(a, b string) (cmp int, ok bool) {
	va, okA := parseVersion(a)
	vb, okB := parseVersion(b)
	if !okA || !okB {
		return 0, false
	}
	for i := 0; i < max(len(va), len(vb)); i++ {
		var x, y int
		if i < len(va) {
			x = va[i]
		}
		if i < len(vb) {
			y = vb[i]
		}
		if x != y {
			if x < y {
				return -1, true
			}
			return 1, true
		}
	}
	return 0, true
}

// Newer reports whether version a is newer than b; unreadable versions are
// never newer.
func Newer(a, b string) bool {
	c, ok := Compare(a, b)
	return ok && c > 0
}

// ---------------------------------------------------------------- notes

// PlainNotes turns release notes written in Markdown into text for a plain
// text view that understands only inline Markdown (bold, code, links):
// headings become bold lines, list markers become bullets, HTML comments
// and runs of blank lines go.
func PlainNotes(md string) string {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	for {
		i := strings.Index(md, "<!--")
		if i < 0 {
			break
		}
		j := strings.Index(md[i:], "-->")
		if j < 0 {
			md = md[:i]
			break
		}
		md = md[:i] + md[i+j+3:]
	}
	var out []string
	blank := 0
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed == "---" || trimmed == "***" || trimmed == "___" {
			// A rule counts as a blank line.
			blank++
			if blank == 1 && len(out) > 0 {
				out = append(out, "")
			}
			continue
		}
		blank = 0
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		pad := strings.Repeat("  ", min(indent/2, 4))
		switch {
		case strings.HasPrefix(trimmed, "#"):
			text := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			text = strings.Trim(text, "*")
			if text != "" {
				out = append(out, "**"+text+"**")
			}
		case strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ "):
			out = append(out, pad+"• "+strings.TrimSpace(trimmed[2:]))
		default:
			out = append(out, pad+trimmed)
		}
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}
