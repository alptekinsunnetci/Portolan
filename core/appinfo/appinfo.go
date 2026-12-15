// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

// Package appinfo holds the application's name, version and data folder.
package appinfo

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
)

const (
	// Name is shown in titles and names the default data folder.
	Name = "macSFTPClient"

	// Version is the release version (scripts/build.sh reads this line).
	Version = "1.0.1"

	// Copyright is shown in the about box.
	Copyright = "© 2026 Alptekin Sünnetci"

	// Website is the project page.
	Website = "https://alptekin.sunnetci.net"
)

// ShortVersion is Version without a trailing ".0", e.g. "1.0" for "1.0.0".
func ShortVersion() string {
	return shortVersion(Version)
}

func shortVersion(v string) string {
	if len(v) > 2 && v[len(v)-2:] == ".0" {
		return v[:len(v)-2]
	}
	return v
}

var (
	mu      sync.Mutex
	dataDir string
)

// SetDataDir selects the folder for sessions.json, known_hosts and
// known_certs and creates it, readable only by the current user (0700).
func SetDataDir(dir string) error {
	if dir == "" {
		return errors.New("appinfo: empty data folder")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err := makePrivateDir(abs); err != nil {
		return err
	}
	mu.Lock()
	dataDir = abs
	mu.Unlock()
	return nil
}

// DataDir returns (and creates) the data folder: the one given to
// SetDataDir, otherwise <user config folder>/macSFTPClient, which on macOS
// is ~/Library/Application Support/macSFTPClient.
func DataDir() (string, error) {
	mu.Lock()
	dir := dataDir
	mu.Unlock()
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(base, Name)
	}
	if err := makePrivateDir(dir); err != nil {
		return "", err
	}
	return dir, nil
}

// makePrivateDir creates dir with mode 0700. A folder that already exists
// with looser permissions is tightened (best effort: a shared volume may
// not allow it).
func makePrivateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if st, err := os.Stat(dir); err == nil && st.Mode().Perm()&0o077 != 0 {
		_ = os.Chmod(dir, 0o700)
	}
	return nil
}
