// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

// Command notices writes the license notices of the third-party code that
// the app contains: Go, the Go modules linked into the core and the Swift
// packages linked into the app. scripts/build.sh puts the result into the
// app bundle as Contents/Resources/Acknowledgements.txt, because the MIT,
// BSD and ISC licenses ask for their notice in every copy. With -json it
// also writes them as JSON, which the Licenses window of the About box
// reads: [{"name", "version", "kind", "text"}], kind being an SPDX
// identifier such as "BSD-3-Clause" or "" if the text is not recognized.
//
//	go run ./tools/notices -swift app/.build/checkouts -out Acknowledgements.txt -json Acknowledgements.json
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// swiftPackages are the Swift packages linked into the app, by their
// checkout folder name. Packages that only build tools of a dependency are
// not linked and not listed.
var swiftPackages = []string{"SwiftTerm"}

func main() {
	out := flag.String("out", "", "output file (default: standard output)")
	jsonOut := flag.String("json", "", "also write the notices as JSON to this file")
	swiftDir := flag.String("swift", "app/.build/checkouts", "SwiftPM checkouts folder")
	pkg := flag.String("pkg", "./core/cbridge", "Go package linked into the app")
	flag.Parse()

	fail := func(err error) {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
	all, err := collect(*pkg, *swiftDir)
	if err != nil {
		fail(err)
	}
	text := render(all)
	if *out == "" {
		os.Stdout.WriteString(text)
	} else if err := os.WriteFile(*out, []byte(text), 0o644); err != nil {
		fail(err)
	}
	if *jsonOut != "" {
		b, err := renderJSON(all)
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(*jsonOut, b, 0o644); err != nil {
			fail(err)
		}
	}
}

type notice struct {
	name    string // module path or package name
	version string
	license string // text
}

// build returns the notices as text.
func build(pkg, swiftDir string) (string, error) {
	all, err := collect(pkg, swiftDir)
	if err != nil {
		return "", err
	}
	return render(all), nil
}

// collect gathers the notices: Go first, then the Go modules by path, then
// the Swift packages.
func collect(pkg, swiftDir string) ([]notice, error) {
	var all []notice
	goNotice, err := goLicense()
	if err != nil {
		return nil, err
	}
	all = append(all, goNotice)
	mods, err := goModules(pkg)
	if err != nil {
		return nil, err
	}
	all = append(all, mods...)
	for _, name := range swiftPackages {
		n, err := swiftPackage(swiftDir, name)
		if err != nil {
			return nil, err
		}
		all = append(all, n)
	}
	return all, nil
}

// jsonNotice is one entry of the JSON output.
type jsonNotice struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Kind    string `json:"kind"`
	Text    string `json:"text"`
}

func renderJSON(all []notice) ([]byte, error) {
	list := make([]jsonNotice, 0, len(all))
	for _, n := range all {
		text := strings.TrimSpace(strings.ReplaceAll(n.license, "\r\n", "\n"))
		list = append(list, jsonNotice{Name: n.name, Version: n.version, Kind: licenseKind(text), Text: text})
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// licenseKind recognizes the common permissive licenses by their wording
// and returns their SPDX identifier, or "".
func licenseKind(text string) string {
	t := strings.Join(strings.Fields(text), " ")
	switch {
	case strings.Contains(t, "Apache License") && strings.Contains(t, "Version 2.0"):
		return "Apache-2.0"
	case strings.Contains(t, "Permission is hereby granted, free of charge"):
		return "MIT"
	case strings.Contains(t, "Permission to use, copy, modify, and/or distribute this software for any purpose"),
		strings.Contains(t, "Permission to use, copy, modify, and distribute this software for any purpose"):
		return "ISC"
	case strings.Contains(t, "Redistribution and use in source and binary forms"):
		if strings.Contains(t, "endorse or promote products") {
			return "BSD-3-Clause"
		}
		return "BSD-2-Clause"
	}
	return ""
}

// render writes the notices as plain text.
func render(all []notice) string {
	var b strings.Builder
	b.WriteString("Portolan contains the following third-party software. Their\n" +
		"licenses ask for these notices to be included with every copy.\n")
	for _, n := range all {
		title := n.name
		if n.version != "" {
			title += " " + n.version
		}
		fmt.Fprintf(&b, "\n%s\n%s\n\n%s\n", title, strings.Repeat("=", len([]rune(title))), strings.TrimSpace(n.license))
	}
	return b.String()
}

// goLicense is the license of the Go runtime and standard library.
func goLicense() (notice, error) {
	root := runtime.GOROOT()
	if out, err := exec.Command("go", "env", "GOROOT").Output(); err == nil {
		root = strings.TrimSpace(string(out))
	}
	text, err := os.ReadFile(filepath.Join(root, "LICENSE"))
	if err != nil {
		return notice{}, fmt.Errorf("the Go license: %w", err)
	}
	version := runtime.Version()
	if out, err := exec.Command("go", "env", "GOVERSION").Output(); err == nil {
		version = strings.TrimSpace(string(out))
	}
	return notice{name: "The Go programming language", version: version, license: string(text)}, nil
}

// goModules lists the modules whose packages pkg links, for macOS.
func goModules(pkg string) ([]notice, error) {
	cmd := exec.Command("go", "list", "-deps", "-json", pkg)
	cmd.Env = append(os.Environ(), "GOOS=darwin", "CGO_ENABLED=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %v: %s", err, stderr.String())
	}
	type module struct {
		Path, Version, Dir string
		Main               bool
		Replace            *module
	}
	seen := map[string]bool{}
	var list []notice
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p struct{ Module *module }
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		m := p.Module
		if m == nil || m.Main || seen[m.Path] {
			continue
		}
		seen[m.Path] = true
		dir, version := m.Dir, m.Version
		if m.Replace != nil {
			dir, version = m.Replace.Dir, m.Replace.Version
		}
		text, err := licenseIn(dir)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.Path, err)
		}
		list = append(list, notice{name: m.Path, version: version, license: text})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].name < list[j].name })
	return list, nil
}

func swiftPackage(dir, name string) (notice, error) {
	pkgDir := filepath.Join(dir, name)
	text, err := licenseIn(pkgDir)
	if err != nil {
		return notice{}, fmt.Errorf("Swift package %s (run swift build first): %w", name, err)
	}
	return notice{name: name, version: swiftVersion(dir, name), license: text}, nil
}

// swiftVersion reads the resolved version of a package from
// Package.resolved next to the checkouts folder's .build parent.
func swiftVersion(checkouts, name string) string {
	resolved := filepath.Join(filepath.Dir(filepath.Dir(checkouts)), "Package.resolved")
	b, err := os.ReadFile(resolved)
	if err != nil {
		return ""
	}
	var r struct {
		Pins []struct {
			Identity string
			State    struct{ Version string }
		}
	}
	if json.Unmarshal(b, &r) != nil {
		return ""
	}
	for _, p := range r.Pins {
		if strings.EqualFold(p.Identity, name) {
			return p.State.Version
		}
	}
	return ""
}

// licenseIn returns the text of the license file of a module or package
// folder (LICENSE, LICENSE.md, COPYING, ...).
func licenseIn(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var names []string
	for _, e := range entries {
		n := strings.ToUpper(e.Name())
		if !e.IsDir() && (strings.HasPrefix(n, "LICENSE") || strings.HasPrefix(n, "LICENCE") || strings.HasPrefix(n, "COPYING")) {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return "", errors.New("no license file in " + dir)
	}
	sort.Strings(names) // LICENSE before LICENSE.md etc.
	b, err := os.ReadFile(filepath.Join(dir, names[0]))
	if err != nil {
		return "", err
	}
	return string(b), nil
}
