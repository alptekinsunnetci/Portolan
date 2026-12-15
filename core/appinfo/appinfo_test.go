// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package appinfo

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSetDataDirIsPrivate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Application Support", Name)
	if err := SetDataDir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		mu.Lock()
		dataDir = ""
		mu.Unlock()
	})
	got, err := DataDir()
	if err != nil {
		t.Fatal(err)
	}
	if got != dir {
		t.Fatalf("DataDir() = %q, want %q", got, dir)
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		t.Fatalf("folder not created: %v", err)
	}
	// Windows has no Unix permission bits.
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o700 {
		t.Fatalf("mode %v, want 0700", st.Mode().Perm())
	}
	if err := SetDataDir(""); err == nil {
		t.Fatal("empty folder accepted")
	}
}

func TestShortVersion(t *testing.T) {
	for v, want := range map[string]string{"1.0.0": "1.0", "1.0.1": "1.0.1", "1.2.0": "1.2", "2.10": "2.10"} {
		if got := shortVersion(v); got != want {
			t.Errorf("shortVersion(%q) = %q, want %q", v, got, want)
		}
	}
	if got := ShortVersion(); got != shortVersion(Version) {
		t.Fatalf("ShortVersion() = %q", got)
	}
}
