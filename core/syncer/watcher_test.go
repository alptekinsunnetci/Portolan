// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package syncer

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	// Quick polling and batching keep the tests short.
	pollInterval = 50 * time.Millisecond
	syncDebounce = 300 * time.Millisecond
	syncMaxDebounce = 3 * time.Second
	os.Exit(m.Run())
}

// takeUntil collects watcher events until want returns true or time runs out.
func takeUntil(t *testing.T, w *dirWatcher, want func([]fsEvent) bool) []fsEvent {
	t.Helper()
	var all []fsEvent
	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-w.C:
			evs, _, err := w.Take()
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, evs...)
			if want(all) {
				return all
			}
		case <-deadline:
			t.Fatalf("events so far: %+v", all)
		}
	}
}

func hasEvent(evs []fsEvent, rel string, action uint32) bool {
	return slices.Contains(evs, fsEvent{Rel: rel, Action: action})
}

func TestWatcherReportsChanges(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "eski", "alt"), 0o755)
	os.WriteFile(filepath.Join(root, "eski", "alt", "a.txt"), []byte("a"), 0o644)
	os.WriteFile(filepath.Join(root, "değişecek.txt"), []byte("1"), 0o644)
	os.WriteFile(filepath.Join(root, "silinecek.txt"), []byte("x"), 0o644)
	w, err := watchDir(root)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	os.WriteFile(filepath.Join(root, "yeni.txt"), []byte("yeni"), 0o644)
	os.Remove(filepath.Join(root, "silinecek.txt"))
	os.WriteFile(filepath.Join(root, "değişecek.txt"), []byte("12"), 0o644)
	os.Rename(filepath.Join(root, "eski"), filepath.Join(root, "yeni-ad"))
	os.MkdirAll(filepath.Join(root, "klasör", "iç"), 0o755)
	os.WriteFile(filepath.Join(root, "klasör", "iç", "b.txt"), []byte("b"), 0o644)

	evs := takeUntil(t, w, func(evs []fsEvent) bool {
		return hasEvent(evs, "yeni.txt", actionAdded) && hasEvent(evs, "silinecek.txt", actionRemoved) &&
			hasEvent(evs, "değişecek.txt", actionModified) && hasEvent(evs, "klasör", actionAdded) &&
			hasEvent(evs, "eski", actionRenamedOld)
	})
	i := slices.Index(evs, fsEvent{Rel: "eski", Action: actionRenamedOld})
	if i+1 >= len(evs) || evs[i+1] != (fsEvent{Rel: "yeni-ad", Action: actionRenamedNew}) {
		t.Fatalf("rename not reported as a pair: %+v", evs)
	}
	for _, e := range evs {
		if e.Rel == "eski/alt/a.txt" || e.Rel == "yeni-ad/alt" || e.Rel == "klasör/iç/b.txt" {
			t.Errorf("contents of a moved or new folder reported separately: %+v", e)
		}
	}
}

func TestWatcherRootGone(t *testing.T) {
	root := filepath.Join(t.TempDir(), "kök")
	os.MkdirAll(root, 0o755)
	w, err := watchDir(root)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	select {
	case <-w.C:
	case <-time.After(5 * time.Second):
		t.Fatal("no signal after the root was removed")
	}
	if _, _, err := w.Take(); err == nil {
		t.Fatal("no error after the root was removed")
	}
	if _, err := watchDir(root); err == nil {
		t.Fatal("watching a missing folder worked")
	}
}

func TestWatcherUnreadableFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permissions")
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	root := t.TempDir()
	secret := filepath.Join(root, "gizli")
	os.MkdirAll(secret, 0o755)
	os.WriteFile(filepath.Join(secret, "a.txt"), []byte("a"), 0o644)
	w, err := watchDir(root)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if err := os.Chmod(secret, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(secret, 0o755) })
	os.WriteFile(filepath.Join(root, "b.txt"), []byte("b"), 0o644)
	evs := takeUntil(t, w, func(evs []fsEvent) bool { return hasEvent(evs, "b.txt", actionAdded) })
	time.Sleep(4 * pollInterval)
	more, _, err := w.Take()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range append(evs, more...) {
		if e.Rel == "gizli/a.txt" || e.Rel == "gizli" {
			t.Fatalf("unreadable folder reported as changed: %+v", e)
		}
	}
}

func TestDiffAmbiguousRename(t *testing.T) {
	sig := entrySig{size: 3, mtime: 42}
	prev := map[string]entrySig{"a.txt": sig, "b.txt": sig}
	cur := map[string]entrySig{"c.txt": sig, "d.txt": sig}
	for _, e := range diffScans(prev, cur) {
		if e.Action == actionRenamedOld || e.Action == actionRenamedNew {
			t.Fatalf("ambiguous rename reported: %+v", e)
		}
	}
	cur = map[string]entrySig{"a.txt": sig, "c.txt": sig}
	evs := diffScans(prev, cur)
	if !slices.Equal(evs, []fsEvent{{"b.txt", actionRenamedOld}, {"c.txt", actionRenamedNew}}) {
		t.Fatalf("rename: %+v", evs)
	}
}
