// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuild(t *testing.T) {
	app := t.TempDir()
	checkouts := filepath.Join(app, ".build", "checkouts")
	if err := os.MkdirAll(filepath.Join(checkouts, "SwiftTerm"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkouts, "SwiftTerm", "LICENSE"), []byte("Copyright (c) SwiftTerm authors\nMIT\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resolved := `{"pins":[{"identity":"swiftterm","state":{"version":"1.21.0"}}],"version":2}`
	if err := os.WriteFile(filepath.Join(app, "Package.resolved"), []byte(resolved), 0o644); err != nil {
		t.Fatal(err)
	}

	text, err := build("github.com/alptekinsunnetci/macSFTPClient/core/cbridge", checkouts)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"The Go programming language go1.",
		"github.com/pkg/sftp v",
		"golang.org/x/crypto v",
		"github.com/jlaffaye/ftp v",
		"SwiftTerm 1.21.0\n================",
		"Copyright (c) SwiftTerm authors",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("notices lack %q", want)
		}
	}
	if strings.Contains(text, "macSFTPClient v") || strings.Contains(text, "Commons Clause") {
		t.Error("the app's own module must not be listed")
	}

	if _, err := build("github.com/alptekinsunnetci/macSFTPClient/core/cbridge", filepath.Join(app, "missing")); err == nil {
		t.Error("a missing Swift package must fail")
	}
}
