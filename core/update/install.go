// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package update

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/alptekinsunnetci/Portolan/core/i18n"
)

// The macOS tools used; tests may point them elsewhere.
var (
	hdiutil   = "/usr/bin/hdiutil"
	ditto     = "/usr/bin/ditto"
	codesign  = "/usr/bin/codesign"
	plutil    = "/usr/bin/plutil"
	osascript = "/usr/bin/osascript"
)

// stagePrefix names the folder, next to the app, that holds the new app
// until it replaces the old one, and the old one until the app has quit.
const stagePrefix = ".Portolan-update-"

// workPrefix names a download's private folder in the temporary folder.
const workPrefix = "Portolan-update-"

// Prepared is a new app copied out of its disk image and checked, ready
// to replace the running one.
type Prepared struct {
	Target  string // the app it replaces
	App     string // the new app
	Version string
	// Admin is true when the app's folder is not writable: replacing the
	// app then asks for an administrator's password.
	Admin bool
	// Cleanup is the folder to delete once the old app has quit; after
	// Install it holds the old app.
	Cleanup string
}

// CheckTarget checks that appPath is an app bundle that can be replaced.
func CheckTarget(appPath string) error {
	if strings.Contains(appPath, "/AppTranslocation/") {
		return ErrTranslocate
	}
	if !filepath.IsAbs(appPath) || !strings.HasSuffix(appPath, ".app") {
		return fmt.Errorf("not an app: %q", appPath)
	}
	st, err := os.Stat(appPath)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("not an app: %q", appPath)
	}
	return nil
}

// Prepare mounts the disk image, copies the app in it next to target (or,
// when that folder is not writable, into work) and checks the copy: its
// bundle identifier, its version, its code signature and, when target is
// signed by an Apple developer team, that the same team signed it. work
// is a private folder for the mount point.
func Prepare(ctx context.Context, image, target, version, work string) (*Prepared, error) {
	if err := CheckTarget(target); err != nil {
		return nil, err
	}
	parent := filepath.Dir(target)
	removeStale(parent)
	p := &Prepared{Target: target, Version: version}
	dir, err := os.MkdirTemp(parent, stagePrefix)
	if err != nil {
		switch {
		case errors.Is(err, syscall.EROFS):
			return nil, ErrReadOnly
		case errors.Is(err, fs.ErrPermission):
			p.Admin = true
			dir, err = os.MkdirTemp(work, "stage-")
		}
		if err != nil {
			return nil, step(i18n.N("Yeni sürüm hazırlanamadı: %v"), err)
		}
	}
	p.Cleanup = dir
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(dir)
		}
	}()

	mnt, err := os.MkdirTemp(work, "mnt-")
	if err != nil {
		return nil, step(i18n.N("Yeni sürüm hazırlanamadı: %v"), err)
	}
	if err := attach(ctx, image, mnt); err != nil {
		os.Remove(mnt)
		return nil, step(i18n.N("Disk görüntüsü açılamadı: %v"), err)
	}
	defer func() {
		// Not ctx: the image must be ejected even after a cancel.
		if _, err := run(context.Background(), hdiutil, "detach", mnt); err != nil {
			run(context.Background(), hdiutil, "detach", mnt, "-force")
		}
		os.Remove(mnt)
	}()
	src := filepath.Join(mnt, AppName)
	if st, err := os.Stat(src); err != nil || !st.IsDir() {
		return nil, ErrNoApp
	}
	p.App = filepath.Join(dir, filepath.Base(target))
	if _, err := run(ctx, ditto, src, p.App); err != nil {
		return nil, step(i18n.N("Yeni sürüm hazırlanamadı: %v"), err)
	}
	if err := verifyApp(ctx, p.App, target, version); err != nil {
		return nil, step(i18n.N("İndirilen uygulama doğrulanamadı: %v"), err)
	}
	ok = true
	return p, nil
}

// verifyApp checks the new app against the release and the running app.
func verifyApp(ctx context.Context, app, running, version string) error {
	plist := filepath.Join(app, "Contents", "Info.plist")
	id, err := run(ctx, plutil, "-extract", "CFBundleIdentifier", "raw", "-o", "-", plist)
	if err != nil {
		return err
	}
	if id = strings.TrimSpace(id); id != BundleID {
		return fmt.Errorf("bundle identifier %q, want %q", id, BundleID)
	}
	v, err := run(ctx, plutil, "-extract", "CFBundleShortVersionString", "raw", "-o", "-", plist)
	if err != nil {
		return err
	}
	if c, ok := Compare(strings.TrimSpace(v), version); !ok || c != 0 {
		return fmt.Errorf("version %q, want %q", strings.TrimSpace(v), version)
	}
	if _, err := run(ctx, codesign, "--verify", "--deep", "--strict", app); err != nil {
		return err
	}
	if team := teamID(ctx, running); team != "" {
		if got := teamID(ctx, app); got != team {
			return fmt.Errorf("signed by team %q, want %q", got, team)
		}
	}
	return nil
}

// teamID is the Apple developer team that signed app; "" for ad-hoc
// signatures and unsigned apps.
func teamID(ctx context.Context, app string) string {
	out, err := run(ctx, codesign, "-dv", "--verbose=2", app)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "TeamIdentifier="); ok {
			if v == "not set" {
				return ""
			}
			return v
		}
	}
	return ""
}

// Install replaces p.Target with the new app. The old app is moved into
// p.Cleanup, which the caller deletes once the running app has quit. When
// the app's folder is not writable, macOS asks for an administrator's
// password; canceling that dialog returns context.Canceled.
func Install(ctx context.Context, p *Prepared) error {
	old := filepath.Join(p.Cleanup, "old-"+filepath.Base(p.Target))
	if !p.Admin {
		err := os.Rename(p.Target, old)
		if err == nil {
			if err = os.Rename(p.App, p.Target); err == nil {
				return nil
			}
			if rerr := os.Rename(old, p.Target); rerr != nil {
				return step(i18n.N("Yeni sürüm kurulamadı: %v"), fmt.Errorf("%v; the old app is now at %s", err, old))
			}
			return step(i18n.N("Yeni sürüm kurulamadı: %v"), err)
		}
		if !errors.Is(err, fs.ErrPermission) {
			return step(i18n.N("Yeni sürüm kurulamadı: %v"), err)
		}
		// The app itself is not writable (installed by another user):
		// moving it needs an administrator, like a non-writable folder.
	}
	_, err := run(ctx, osascript, "-e", adminScript(p.Target, p.App, old, i18n.T("Portolan güncellemesini kurmak için bir yöneticinin parolası gerekiyor.")))
	if err != nil {
		if strings.Contains(err.Error(), "-128") { // "User canceled."
			return context.Canceled
		}
		return step(i18n.N("Yeni sürüm kurulamadı: %v"), err)
	}
	return nil
}

// adminScript is the AppleScript that moves target to old and app to
// target as root, putting the old app back if the second move fails.
func adminScript(target, app, old, prompt string) string {
	sh := "/bin/mv -f " + shellQuote(target) + " " + shellQuote(old) +
		" && { /bin/mv -f " + shellQuote(app) + " " + shellQuote(target) +
		" || { /bin/mv -f " + shellQuote(old) + " " + shellQuote(target) + "; exit 1; }; }"
	return "do shell script " + appleScriptString(sh) +
		" with prompt " + appleScriptString(prompt) + " with administrator privileges"
}

// shellQuote quotes s for /bin/sh.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// appleScriptString is s as an AppleScript string literal.
func appleScriptString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

// RemoveLeftovers deletes what earlier updates of the app at target left
// behind: a downloaded update that was never installed, or an old app
// that could not be deleted. Call it only while no update is prepared.
func RemoveLeftovers(target string) {
	if CheckTarget(target) == nil {
		removeStale(filepath.Dir(target))
	}
	if entries, err := os.ReadDir(os.TempDir()); err == nil {
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), workPrefix) {
				os.RemoveAll(filepath.Join(os.TempDir(), e.Name()))
			}
		}
	}
}

// WorkFolder creates the private folder of a download in the temporary
// folder.
func WorkFolder() (string, error) {
	return os.MkdirTemp("", workPrefix)
}

// removeStale deletes staging folders an earlier update left behind (the
// app quit before it could delete them).
func removeStale(parent string) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), stagePrefix) {
			os.RemoveAll(filepath.Join(parent, e.Name()))
		}
	}
}

// attachTries is how often attach asks hdiutil, and attachPause the wait
// between two tries.
var (
	attachTries = 4
	attachPause = 2 * time.Second
)

// attach mounts a disk image read-only at mnt. hdiutil sometimes answers
// "Resource temporarily unavailable" while the disk image service is busy
// (with another image, say); it is asked again a few times then.
func attach(ctx context.Context, image, mnt string) error {
	var err error
	for try := 1; ; try++ {
		_, err = run(ctx, hdiutil, "attach", image, "-nobrowse", "-readonly", "-noautoopen", "-mountpoint", mnt)
		if err == nil || try >= attachTries || !transient(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(attachPause * time.Duration(try)):
		}
	}
}

// transient reports whether a tool failed for a reason that may go away
// by itself.
func transient(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "Resource temporarily unavailable") || strings.Contains(msg, "Resource busy")
}

// run runs a tool and returns its output (stdout and stderr together).
func run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		msg := strings.TrimSpace(out.String())
		if len(msg) > 400 {
			msg = msg[:400] + "…"
		}
		if msg == "" {
			return "", fmt.Errorf("%s: %v", filepath.Base(name), err)
		}
		return "", fmt.Errorf("%s: %v: %s", filepath.Base(name), err, msg)
	}
	return out.String(), nil
}
