// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

//go:build darwin

package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// makeApp writes a minimal app bundle and signs it ad hoc, like
// scripts/build.sh does.
func makeApp(t *testing.T, path, bundleID, version string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(path, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleExecutable</key>
	<string>Portolan</string>
	<key>CFBundleIdentifier</key>
	<string>%s</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>%s</string>
</dict>
</plist>
`, bundleID, version)
	if err := os.WriteFile(filepath.Join(path, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	// A real Mach-O executable, so the signature is checked as in the app.
	if out, err := exec.Command("/bin/cp", "/usr/bin/true", filepath.Join(path, "Contents", "MacOS", "Portolan")).CombinedOutput(); err != nil {
		t.Fatalf("cp: %v\n%s", err, out)
	}
	if out, err := exec.Command(codesign, "--force", "--deep", "--sign", "-", "--timestamp=none", path).CombinedOutput(); err != nil {
		t.Fatalf("codesign: %v\n%s", err, out)
	}
}

// makeImage puts app (when not "") into a disk image as Portolan.app.
func makeImage(t *testing.T, app string) string {
	t.Helper()
	dir := t.TempDir()
	stage := filepath.Join(dir, "stage")
	if err := os.Mkdir(stage, 0o755); err != nil {
		t.Fatal(err)
	}
	if app != "" {
		if out, err := exec.Command(ditto, app, filepath.Join(stage, AppName)).CombinedOutput(); err != nil {
			t.Fatalf("ditto: %v\n%s", err, out)
		}
	}
	if err := os.Symlink("/Applications", filepath.Join(stage, "Applications")); err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(dir, "Portolan-test.dmg")
	if out, err := exec.Command(hdiutil, "create", "-volname", "Portolan", "-srcfolder", stage, "-ov", "-format", "UDZO", image).CombinedOutput(); err != nil {
		t.Fatalf("hdiutil create: %v\n%s", err, out)
	}
	return image
}

func version(t *testing.T, app string) string {
	t.Helper()
	out, err := run(context.Background(), plutil, "-extract", "CFBundleShortVersionString", "raw", "-o", "-",
		filepath.Join(app, "Contents", "Info.plist"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

// apps returns a folder holding the installed old app, and the new app.
func apps(t *testing.T, newID, newVersion string) (target, newApp string) {
	t.Helper()
	root := t.TempDir()
	target = filepath.Join(root, "Applications", "Portolan.app")
	makeApp(t, target, BundleID, "1.2.0")
	newApp = filepath.Join(root, "build", "Portolan.app")
	makeApp(t, newApp, newID, newVersion)
	return target, newApp
}

func TestPrepareAndInstall(t *testing.T) {
	target, newApp := apps(t, BundleID, "1.3.0")
	image := makeImage(t, newApp)
	work := t.TempDir()

	p, err := Prepare(context.Background(), image, target, "1.3.0", work)
	if err != nil {
		t.Fatal(err)
	}
	if p.Admin || filepath.Dir(p.Cleanup) != filepath.Dir(target) || !strings.HasPrefix(filepath.Base(p.Cleanup), stagePrefix) {
		t.Errorf("prepared %+v", p)
	}
	if v := version(t, p.App); v != "1.3.0" {
		t.Errorf("staged version %q", v)
	}
	if out, _ := exec.Command(hdiutil, "info").CombinedOutput(); strings.Contains(string(out), work) {
		t.Errorf("image still mounted:\n%s", out)
	}

	if err := Install(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if v := version(t, target); v != "1.3.0" {
		t.Errorf("installed version %q", v)
	}
	if v := version(t, filepath.Join(p.Cleanup, "old-Portolan.app")); v != "1.2.0" {
		t.Errorf("old app version %q", v)
	}
	if _, err := run(context.Background(), codesign, "--verify", "--deep", "--strict", target); err != nil {
		t.Errorf("installed app: %v", err)
	}

	// A later update removes the folder this one left behind.
	image2 := makeImage(t, newApp)
	p2, err := Prepare(context.Background(), image2, target, "1.3.0", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p.Cleanup); !os.IsNotExist(err) {
		t.Errorf("stale folder %s: %v", p.Cleanup, err)
	}
	os.RemoveAll(p2.Cleanup)
}

func TestPrepareRejects(t *testing.T) {
	t.Run("wrong version", func(t *testing.T) {
		target, newApp := apps(t, BundleID, "1.3.0")
		_, err := Prepare(context.Background(), makeImage(t, newApp), target, "1.4.0", t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "version") {
			t.Fatalf("error %v", err)
		}
		assertNoStage(t, target)
	})
	t.Run("wrong bundle id", func(t *testing.T) {
		target, newApp := apps(t, "com.example.Other", "1.3.0")
		_, err := Prepare(context.Background(), makeImage(t, newApp), target, "1.3.0", t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "bundle identifier") {
			t.Fatalf("error %v", err)
		}
		assertNoStage(t, target)
	})
	t.Run("broken signature", func(t *testing.T) {
		target, newApp := apps(t, BundleID, "1.3.0")
		// A file added after signing breaks the bundle's seal.
		res := filepath.Join(newApp, "Contents", "Resources")
		os.MkdirAll(res, 0o755)
		if err := os.WriteFile(filepath.Join(res, "added.txt"), []byte("added after signing\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := Prepare(context.Background(), makeImage(t, newApp), target, "1.3.0", t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "codesign") {
			t.Fatalf("error %v", err)
		}
		assertNoStage(t, target)
	})
	t.Run("no app in image", func(t *testing.T) {
		target, _ := apps(t, BundleID, "1.3.0")
		_, err := Prepare(context.Background(), makeImage(t, ""), target, "1.3.0", t.TempDir())
		if !errors.Is(err, ErrNoApp) {
			t.Fatalf("error %v", err)
		}
		assertNoStage(t, target)
	})
	t.Run("not a disk image", func(t *testing.T) {
		target, _ := apps(t, BundleID, "1.3.0")
		bad := filepath.Join(t.TempDir(), "bad.dmg")
		os.WriteFile(bad, []byte("not a disk image"), 0o644)
		_, err := Prepare(context.Background(), bad, target, "1.3.0", t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "hdiutil") {
			t.Fatalf("error %v", err)
		}
		assertNoStage(t, target)
	})
}

// TestPrepareReadOnlyFolder: when the app's folder is not writable, the
// new app is staged in the work folder and installing needs an
// administrator.
func TestPrepareReadOnlyFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	target, newApp := apps(t, BundleID, "1.3.0")
	image := makeImage(t, newApp)
	parent := filepath.Dir(target)
	if err := os.Chmod(parent, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(parent, 0o755)
	work := t.TempDir()
	p, err := Prepare(context.Background(), image, target, "1.3.0", work)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Admin || filepath.Dir(p.Cleanup) != work {
		t.Errorf("prepared %+v, want Admin in %s", p, work)
	}
}

func assertNoStage(t *testing.T, target string) {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Dir(target))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), stagePrefix) {
			t.Errorf("staging folder left behind: %s", e.Name())
		}
	}
}

// attach asks hdiutil again when it is busy, and not when the image is bad.
func TestAttachRetries(t *testing.T) {
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	fake := filepath.Join(dir, "hdiutil")
	script := `#!/bin/sh
n=$(cat "` + count + `" 2>/dev/null || echo 0)
n=$((n + 1))
echo "$n" > "` + count + `"
case "$2" in
busy.dmg) [ "$n" -ge 3 ] && exit 0; echo "hdiutil: attach failed - Resource temporarily unavailable" >&2; exit 1 ;;
*) echo "hdiutil: attach failed - image not recognized" >&2; exit 1 ;;
esac
`
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	oldTool, oldPause := hdiutil, attachPause
	hdiutil, attachPause = fake, 10*time.Millisecond
	defer func() { hdiutil, attachPause = oldTool, oldPause }()

	tries := func() string {
		b, _ := os.ReadFile(count)
		os.Remove(count)
		return strings.TrimSpace(string(b))
	}
	if err := attach(context.Background(), "busy.dmg", dir); err != nil {
		t.Fatalf("busy image: %v", err)
	}
	if n := tries(); n != "3" {
		t.Errorf("busy image: %s tries, want 3", n)
	}
	if err := attach(context.Background(), "bad.dmg", dir); err == nil {
		t.Fatal("bad image: no error")
	}
	if n := tries(); n != "1" {
		t.Errorf("bad image: %s tries, want 1", n)
	}
}
