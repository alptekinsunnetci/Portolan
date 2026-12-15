// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

// genstrings turns the translations in resources/i18n into the .lproj
// folders of the app bundle and checks them against the L("…") calls of the
// Swift sources.
//
//	go run ./tools/genstrings [build] [-out build/lproj] [-allow-missing]
//	go run ./tools/genstrings check [-allow-missing]
//	go run ./tools/genstrings keys
//	go run ./tools/genstrings missing -lang en
//	go run ./tools/genstrings stale [-lang en]
//
// The Swift code writes every user-visible text as L("Turkish text") or
// L("%ld dosya seçili", count); the Turkish text is the key. Translations
// are flat JSON objects resources/i18n/<lang>.json ({"Turkish text":
// "translation"}) for en, de, ru and az; resources/i18n/infoplist.json
// holds the translated Info.plist texts for all five languages. Paths are
// relative to the repository root, which is found by walking up from the
// working directory to the go.mod of this module.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const modulePath = "github.com/alptekinsunnetci/macSFTPClient"

const usage = `usage: go run ./tools/genstrings [command] [flags]

commands:
  build    (default) check the translations and write
           <out>/<lang>.lproj/Localizable.strings and InfoPlist.strings
           for tr, en, de, ru and az
  check    check the translations, write nothing
  keys     print every L("…") key of app/Sources, sorted, one per line
  missing  print the keys a language has no translation for, as JSON
           {"key": ""} ready to fill in (-lang is required)
  stale    print translation keys that app/Sources no longer uses

flags:
  -out dir         build: output folder (default build/lproj; a relative
                   path is relative to the repository root)
  -allow-missing   build, check: report missing, empty and unused
                   translations as warnings and fall back to the Turkish
                   key, for development builds
  -lang code       missing, stale: en, de, ru or az
  -root dir        repository root (default: found from the working folder)

Errors (exit status 1): a key without translation in some language, a
translation whose key is no longer used, an empty translation, format
specifiers (%@, %ld, %%, %1$@, …) that differ between key and translation,
and L( calls whose key is not a plain string literal.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one command and returns the exit status: 0 success,
// 1 failed checks, 2 bad usage or unreadable files.
func run(args []string, stdout, stderr io.Writer) int {
	cmd := "build"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	if cmd == "help" {
		fmt.Fprint(stdout, usage)
		return 0
	}

	fl := flag.NewFlagSet("genstrings "+cmd, flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.Usage = func() { fmt.Fprint(stderr, usage) }
	root := fl.String("root", "", "repository root")
	var out, lang *string
	var allowMissing *bool
	switch cmd {
	case "build":
		out = fl.String("out", "build/lproj", "output folder")
		allowMissing = fl.Bool("allow-missing", false, "missing translations are warnings")
	case "check":
		allowMissing = fl.Bool("allow-missing", false, "missing translations are warnings")
	case "keys":
	case "missing", "stale":
		lang = fl.String("lang", "", "language")
	default:
		fmt.Fprintf(stderr, "genstrings: unknown command %q\n\n%s", cmd, usage)
		return 2
	}
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fl.NArg() > 0 {
		fmt.Fprintf(stderr, "genstrings: unexpected argument %q\n\n%s", fl.Arg(0), usage)
		return 2
	}
	if lang != nil && *lang != "" && !isTransLang(*lang) {
		fmt.Fprintf(stderr, "genstrings: -lang must be one of %s (Turkish is the source language)\n", strings.Join(transLangs, ", "))
		return 2
	}
	if cmd == "missing" && *lang == "" {
		fmt.Fprintf(stderr, "genstrings: missing needs -lang (%s)\n", strings.Join(transLangs, ", "))
		return 2
	}

	if *root == "" {
		wd, err := os.Getwd()
		if err == nil {
			*root, err = findRoot(wd)
		}
		if err != nil {
			fmt.Fprintf(stderr, "genstrings: %v\n", err)
			return 2
		}
	}

	var d diags
	p, err := loadProject(*root, &d)
	if err != nil {
		fmt.Fprintf(stderr, "genstrings: %v\n", err)
		return 2
	}

	summary := ""
	switch cmd {
	case "build", "check":
		loc, info := p.validate(*allowMissing, &d)
		if len(d.Errors) == 0 && cmd == "build" {
			dir := *out
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(*root, filepath.FromSlash(dir))
			}
			if err := writeLproj(dir, loc, info); err != nil {
				d.errorf("%v", err)
			} else {
				summary = fmt.Sprintf("genstrings: %d keys, %d languages -> %s\n", len(p.Keys), len(allLangs), dir)
			}
		}
	case "keys":
		for _, k := range p.sortedKeys() {
			fmt.Fprintln(stdout, displayKey(k))
		}
	case "missing":
		m := map[string]string{}
		for _, k := range p.missing(*lang) {
			m[k] = ""
		}
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(m); err != nil {
			d.errorf("%v", err)
		}
	case "stale":
		for _, l := range transLangs {
			if *lang != "" && l != *lang {
				continue
			}
			for _, k := range p.stale(l) {
				if *lang != "" {
					fmt.Fprintln(stdout, displayKey(k))
				} else {
					fmt.Fprintf(stdout, "%s: %s\n", l, displayKey(k))
				}
			}
		}
	}

	for _, w := range d.Warnings {
		fmt.Fprintf(stderr, "genstrings: warning: %s\n", w)
	}
	for _, e := range d.Errors {
		fmt.Fprintf(stderr, "genstrings: error: %s\n", e)
	}
	if len(d.Errors) > 0 {
		if cmd == "build" || cmd == "check" {
			fmt.Fprintf(stderr, "genstrings: %d errors\n", len(d.Errors))
		}
		return 1
	}
	fmt.Fprint(stdout, summary)
	return 0
}

func isTransLang(l string) bool {
	for _, t := range transLangs {
		if t == l {
			return true
		}
	}
	return false
}

// findRoot walks up from dir to the folder whose go.mod declares this
// module.
func findRoot(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for d := dir; ; {
		if data, err := os.ReadFile(filepath.Join(d, "go.mod")); err == nil && moduleOf(string(data)) == modulePath {
			return d, nil
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", fmt.Errorf("repository root not found: no go.mod of module %s in %s or above (use -root)", modulePath, dir)
		}
		d = parent
	}
}

// moduleOf returns the module path declared in a go.mod file.
func moduleOf(gomod string) string {
	for _, line := range strings.Split(gomod, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && f[0] == "module" {
			return strings.Trim(f[1], `"`)
		}
	}
	return ""
}
