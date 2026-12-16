// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alptekinsunnetci/Portolan/core/appinfo"
	"github.com/alptekinsunnetci/Portolan/core/update"
)

// fakeRelease serves a release of the given version the way GitHub does;
// its disk image is not a real one, so preparing it fails.
func fakeRelease(t *testing.T, tc *tcore, version string) {
	t.Helper()
	image := []byte(strings.Repeat("not really a disk image\n", 40000))
	sum := sha256.Sum256(image)
	name := "Portolan-" + version + ".dmg"
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"tag_name":     "v" + version,
			"body":         "## What's new\n- **Updates** from the app\n",
			"html_url":     srv.URL + "/release",
			"published_at": "2026-12-20T10:00:00Z",
			"assets": []map[string]any{{
				"name": name, "browser_download_url": srv.URL + "/dl/" + name, "size": len(image),
				"digest": "sha256:" + hex.EncodeToString(sum[:]),
			}},
		})
	})
	mux.HandleFunc("/dl/"+name, func(w http.ResponseWriter, r *http.Request) { w.Write(image) })
	srv = httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	c := update.NewClient(appinfo.Version)
	c.HTTP = srv.Client()
	c.LatestURL = srv.URL + "/api"
	c.DownloadPrefix = srv.URL + "/dl/"
	tc.c.upd.client = c
}

func TestUpdateCheck(t *testing.T) {
	tc := newTestCore(t, "en")
	fakeRelease(t, tc, "99.0.0")
	var info UpdateInfo
	tc.must(MethodUpdateCheck, nil, &info)
	if !info.Available || info.LatestVersion != "99.0.0" || info.CurrentVersion != appinfo.Version ||
		info.Notes != "**What's new**\n• **Updates** from the app" || info.PublishedAt == 0 ||
		info.Size != 960000 || info.SizeText != "937.5 KB" || !strings.HasSuffix(info.PageURL, "/release") {
		t.Errorf("info %+v", info)
	}

	// The same version as the app is no update.
	fakeRelease(t, tc, appinfo.Version)
	tc.must(MethodUpdateCheck, nil, &info)
	if info.Available {
		t.Errorf("same version offered: %+v", info)
	}
	app := filepath.Join(t.TempDir(), "Portolan.app")
	os.Mkdir(app, 0o755)
	tc.fails(MethodUpdateDownload, UpdateAppParams{AppPath: app}, ErrCodeInvalid)
	tc.fails(MethodUpdateInstall, UpdateAppParams{AppPath: app}, ErrCodeInvalid)
}

func TestUpdateDownloadReportsProgress(t *testing.T) {
	tc := newTestCore(t, "en")
	fakeRelease(t, tc, "99.0.0")
	tc.must(MethodUpdateCheck, nil, nil)

	// Not an app: refused before anything is downloaded.
	e := tc.fails(MethodUpdateDownload, UpdateAppParams{AppPath: t.TempDir()}, ErrCodeGeneric)
	if !strings.HasPrefix(e.Message, "Could not download the update: ") {
		t.Errorf("message %q", e.Message)
	}

	app := filepath.Join(t.TempDir(), "Portolan.app")
	os.Mkdir(app, 0o755)
	from := tc.mark()
	// The image downloads and its checksum matches, but it is no disk
	// image (and outside macOS there is no hdiutil): preparing fails.
	e = tc.fails(MethodUpdateDownload, UpdateAppParams{AppPath: app}, ErrCodeGeneric)
	if !strings.HasPrefix(e.Message, "Could not open the disk image: ") {
		t.Errorf("message %q", e.Message)
	}
	tc.waitEvent(from, "preparing", func(ev Event) bool {
		return ev.Type == EventUpdate && ev.Update.Phase == UpdatePhasePreparing
	})
	var downloading int
	for _, ev := range tc.eventsSince(from) {
		if ev.Type == EventUpdate && ev.Update.Phase == UpdatePhaseDownloading {
			downloading++
			if ev.Update.Total != 960000 || !strings.HasPrefix(ev.Update.Text, "Downloading: ") {
				t.Errorf("progress %+v", ev.Update)
			}
		}
	}
	if downloading == 0 {
		t.Error("no download progress")
	}
	// Nothing is left: no staging folder next to the app, no download.
	entries, _ := os.ReadDir(filepath.Dir(app))
	if len(entries) != 1 {
		t.Errorf("left next to the app: %v", entries)
	}
	if tc.c.upd.work != "" || tc.c.upd.prepared != nil || tc.c.upd.cancel != nil {
		t.Errorf("state left: %+v", fmt.Sprint(tc.c.upd.work, tc.c.upd.prepared))
	}
	// Cancel without a download is harmless.
	tc.must(MethodUpdateCancel, nil, nil)

	// A staging folder an earlier update left next to the app goes at
	// start-up; other folders stay.
	stale := filepath.Join(filepath.Dir(app), ".Portolan-update-123")
	other := filepath.Join(filepath.Dir(app), "Other.app")
	os.MkdirAll(filepath.Join(stale, "old-Portolan.app"), 0o755)
	os.Mkdir(other, 0o755)
	tc.must(MethodUpdateCleanup, UpdateAppParams{AppPath: app}, nil)
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale folder: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("other app: %v", err)
	}
}
