// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package main

import (
	"encoding/json"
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

	text, err := build("github.com/alptekinsunnetci/Portolan/core/cbridge", checkouts)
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
	if strings.Contains(text, "Portolan v") || strings.Contains(text, "Commons Clause") {
		t.Error("the app's own module must not be listed")
	}

	if _, err := build("github.com/alptekinsunnetci/Portolan/core/cbridge", filepath.Join(app, "missing")); err == nil {
		t.Error("a missing Swift package must fail")
	}

	// The JSON for the Licenses window: the same entries, with the kind
	// of each license recognized.
	all, err := collect("github.com/alptekinsunnetci/Portolan/core/cbridge", checkouts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := renderJSON(all)
	if err != nil {
		t.Fatal(err)
	}
	var list []jsonNotice
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != len(all) {
		t.Fatalf("JSON has %d entries, want %d", len(list), len(all))
	}
	kinds := map[string]string{}
	for _, n := range list {
		if n.Name == "" || n.Text == "" {
			t.Errorf("entry without name or text: %+v", n)
		}
		if strings.Contains(n.Text, "\r") {
			t.Errorf("%s: text keeps carriage returns", n.Name)
		}
		kinds[n.Name] = n.Kind
	}
	for name, want := range map[string]string{
		"The Go programming language": "BSD-3-Clause",
		"golang.org/x/crypto":         "BSD-3-Clause",
		"github.com/pkg/sftp":         "BSD-2-Clause",
		"github.com/jlaffaye/ftp":     "ISC",
		"SwiftTerm":                   "", // the fake license above is not recognized
	} {
		got, ok := kinds[name]
		if !ok {
			t.Errorf("JSON lacks %s", name)
		} else if got != want {
			t.Errorf("%s: kind %q, want %q", name, got, want)
		}
	}
	if list[len(list)-1].Version != "1.21.0" {
		t.Errorf("SwiftTerm version %q", list[len(list)-1].Version)
	}
}

func TestLicenseKind(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"MIT License\n\nCopyright (c) 2019 Miguel de Icaza\n\nPermission is hereby granted, free of charge, to any person obtaining a copy", "MIT"},
		{"ISC License\n\nPermission to use, copy, modify, and/or distribute this software for any\npurpose with or without fee is hereby granted", "ISC"},
		{"Redistribution and use in source and binary forms, with or without\nmodification, are permitted provided that ...\n * Neither the name of Google Inc. nor the names of its\ncontributors may be used to endorse or promote products derived", "BSD-3-Clause"},
		{"Redistribution and use in source and binary forms, with or without modification,\nare permitted provided that the following conditions are met:", "BSD-2-Clause"},
		{"                                 Apache License\n                           Version 2.0, January 2004", "Apache-2.0"},
		{"All rights reserved.", ""},
	} {
		if got := licenseKind(c.text); got != c.want {
			t.Errorf("licenseKind(%.40q) = %q, want %q", c.text, got, c.want)
		}
	}
}
