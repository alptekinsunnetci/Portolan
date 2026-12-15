// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Languages of the app. Turkish is the source language: its texts are the
// keys themselves.
var (
	sourceLang = "tr"
	transLangs = []string{"en", "de", "ru", "az"}
	allLangs   = append([]string{sourceLang}, transLangs...)
)

// Repository-relative paths.
const (
	swiftDir      = "app/Sources"
	i18nDir       = "resources/i18n"
	infoPlistJSON = "resources/i18n/infoplist.json"
	infoPlistPath = "resources/Info.plist"
)

// location is where a key is used, e.g. "app/Sources/macSFTPClient/X.swift:12".
type location string

// diags collects errors and warnings.
type diags struct {
	Errors   []string
	Warnings []string
}

func (d *diags) errorf(format string, a ...any) {
	d.Errors = append(d.Errors, fmt.Sprintf(format, a...))
}
func (d *diags) warnf(format string, a ...any) {
	d.Warnings = append(d.Warnings, fmt.Sprintf(format, a...))
}

// problem is an error, or a warning when allowed is true.
func (d *diags) problem(allowed bool, format string, a ...any) {
	if allowed {
		d.warnf(format, a...)
	} else {
		d.errorf(format, a...)
	}
}

// scanSources collects the L("…") keys of every .swift file under
// <root>/app/Sources, each with the places it is used.
func scanSources(root string, d *diags) (map[string][]location, error) {
	dir := filepath.Join(root, filepath.FromSlash(swiftDir))
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("%s not found under %s", swiftDir, root)
	}
	var files []string
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() && path != dir && strings.HasPrefix(e.Name(), ".") {
			return filepath.SkipDir
		}
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".swift") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	keys := map[string][]location{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		rel, _ := filepath.Rel(root, f)
		rel = filepath.ToSlash(rel)
		if !utf8.Valid(data) {
			d.errorf("%s: not valid UTF-8", rel)
			continue
		}
		res := scanSwift(string(data))
		for _, k := range res.Keys {
			keys[k.Text] = append(keys[k.Text], location(fmt.Sprintf("%s:%d", rel, k.Line)))
		}
		for _, e := range res.Errors {
			d.errorf("%s:%d: %s", rel, e.Line, e.Text)
		}
		for _, w := range res.Warnings {
			d.warnf("%s:%d: %s", rel, w.Line, w.Text)
		}
	}
	return keys, nil
}

// readJSONObject reads a file holding one JSON object; see parseJSONObject.
func readJSONObject(path string, value func(key string, raw json.RawMessage) error) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return parseJSONObject(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), value)
}

// parseJSONObject parses a JSON object and hands each member to value.
// Duplicate keys and invalid UTF-8 are reported instead of being silently
// accepted, because translators edit these files by hand.
func parseJSONObject(data []byte, value func(key string, raw json.RawMessage) error) error {
	if !utf8.Valid(data) {
		return errors.New("not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return errors.New("not a JSON object")
	}
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		key := tok.(string)
		if seen[key] {
			return fmt.Errorf("duplicate key %q", key)
		}
		seen[key] = true
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return err
		}
		if err := value(key, raw); err != nil {
			return err
		}
	}
	if _, err := dec.Token(); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("extra data after the JSON object")
	}
	return nil
}

// readCatalog reads a flat {"Turkish key": "translation"} file.
func readCatalog(path string) (map[string]string, error) {
	m := map[string]string{}
	err := readJSONObject(path, func(key string, raw json.RawMessage) error {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return fmt.Errorf("value of %q is not a string", key)
		}
		m[key] = s
		return nil
	})
	return m, err
}

// readInfoPlistCatalog reads {"<lang>": {"<Info.plist key>": "text"}}.
func readInfoPlistCatalog(path string) (map[string]map[string]string, error) {
	m := map[string]map[string]string{}
	err := readJSONObject(path, func(lang string, raw json.RawMessage) error {
		inner := map[string]string{}
		err := parseJSONObject(raw, func(key string, raw json.RawMessage) error {
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return fmt.Errorf("value of %q is not a string", key)
			}
			inner[key] = s
			return nil
		})
		if err != nil {
			return fmt.Errorf("%s: %w", lang, err)
		}
		m[lang] = inner
		return nil
	})
	return m, err
}

// project is everything genstrings knows about the repository.
type project struct {
	Root     string
	Keys     map[string][]location        // keys used in Swift
	Catalogs map[string]map[string]string // lang -> key -> translation (translated languages only; nil if the file is missing)
	InfoJSON map[string]map[string]string // lang -> Info.plist key -> text
}

// loadProject scans the Swift sources and reads the translation files.
// Unreadable files are errors in d; a missing translation file is noted as
// a nil catalog and judged by validate.
func loadProject(root string, d *diags) (*project, error) {
	keys, err := scanSources(root, d)
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		d.warnf("no L(\"…\") calls found under %s", swiftDir)
	}
	p := &project{Root: root, Keys: keys, Catalogs: map[string]map[string]string{}}
	for _, lang := range transLangs {
		path := filepath.Join(root, filepath.FromSlash(i18nDir), lang+".json")
		cat, err := readCatalog(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			p.Catalogs[lang] = nil
		case err != nil:
			d.errorf("%s/%s.json: %v", i18nDir, lang, err)
			p.Catalogs[lang] = map[string]string{}
		default:
			p.Catalogs[lang] = cat
		}
	}
	info, err := readInfoPlistCatalog(filepath.Join(root, filepath.FromSlash(infoPlistJSON)))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		d.errorf("%s: %v", infoPlistJSON, err)
	default:
		p.InfoJSON = info
	}
	return p, nil
}

// sortedKeys returns the keys used in Swift, sorted.
func (p *project) sortedKeys() []string {
	keys := make([]string, 0, len(p.Keys))
	for k := range p.Keys {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// missing returns the keys used in Swift that lang has no (or an empty)
// translation for.
func (p *project) missing(lang string) []string {
	var out []string
	for _, k := range p.sortedKeys() {
		if strings.TrimSpace(p.Catalogs[lang][k]) == "" {
			out = append(out, k)
		}
	}
	return out
}

// stale returns the keys of lang's file that Swift no longer uses.
func (p *project) stale(lang string) []string {
	var out []string
	for k := range p.Catalogs[lang] {
		if _, ok := p.Keys[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// maxListed is how many missing or stale keys a message lists by name.
const maxListed = 10

// validate checks the translations and returns the tables to write:
// Localizable.strings and InfoPlist.strings per language. With
// allowMissing, missing, empty and stale entries are warnings and a missing
// text falls back to the Turkish key.
func (p *project) validate(allowMissing bool, d *diags) (loc, info map[string]map[string]string) {
	keys := p.sortedKeys()
	loc = map[string]map[string]string{}
	info = map[string]map[string]string{}

	src := map[string]string{}
	for _, k := range keys {
		src[k] = k
	}
	loc[sourceLang] = src

	for _, lang := range transLangs {
		file := fmt.Sprintf("%s/%s.json", i18nDir, lang)
		cat := p.Catalogs[lang]
		if cat == nil {
			d.problem(allowMissing, "%s does not exist", file)
		}
		out := map[string]string{}
		for _, k := range keys {
			v := cat[k]
			if strings.TrimSpace(v) == "" {
				out[k] = k // fallback; reported below
				continue
			}
			if ks, vs := formatSignature(k), formatSignature(v); ks != vs {
				d.errorf("%s: format specifiers differ for %s (used at %s): key has %s, translation has %s",
					file, quoteKey(k), p.Keys[k][0], specList(k), specList(v))
			}
			out[k] = v
		}
		loc[lang] = out

		if cat == nil {
			continue
		}
		if m := p.missing(lang); len(m) > 0 {
			d.problem(allowMissing, "%s: %d of %d keys have no translation (list them with: go run ./tools/genstrings missing -lang %s): %s",
				file, len(m), len(keys), lang, listKeys(m))
		}
		if s := p.stale(lang); len(s) > 0 {
			d.problem(allowMissing, "%s: %d keys are not used in %s any more (list them with: go run ./tools/genstrings stale -lang %s): %s",
				file, len(s), swiftDir, lang, listKeys(s))
		}
	}

	p.validateInfoPlist(allowMissing, d, info)
	return loc, info
}

// validateInfoPlist checks resources/i18n/infoplist.json: every language,
// the same keys in each, no empty text, and only keys of Info.plist.
func (p *project) validateInfoPlist(allowMissing bool, d *diags, info map[string]map[string]string) {
	if p.InfoJSON == nil {
		d.problem(allowMissing, "%s does not exist", infoPlistJSON)
		return
	}
	known := map[string]bool{}
	for _, l := range allLangs {
		known[l] = true
	}
	union := map[string]bool{}
	for lang, m := range p.InfoJSON {
		if !known[lang] {
			d.errorf("%s: unknown language %q (expected one of %s)", infoPlistJSON, lang, strings.Join(allLangs, ", "))
			continue
		}
		for k := range m {
			union[k] = true
		}
	}
	plistKeys := readPlistKeys(filepath.Join(p.Root, filepath.FromSlash(infoPlistPath)))
	for _, k := range sortedSet(union) {
		if plistKeys != nil && !plistKeys[k] {
			d.warnf("%s: %s is not a key of %s, so its translation has no effect", infoPlistJSON, k, infoPlistPath)
		}
	}
	for _, lang := range allLangs {
		m, ok := p.InfoJSON[lang]
		if !ok {
			d.problem(allowMissing, "%s: language %q is missing", infoPlistJSON, lang)
			continue
		}
		out := map[string]string{}
		for _, k := range sortedSet(union) {
			v, ok := m[k]
			switch {
			case !ok:
				d.problem(allowMissing, "%s: %s has no %s", infoPlistJSON, lang, k)
			case strings.TrimSpace(v) == "":
				d.problem(allowMissing, "%s: %s has an empty %s", infoPlistJSON, lang, k)
			default:
				out[k] = v
			}
		}
		info[lang] = out
	}
}

var plistKeyRE = regexp.MustCompile(`<key>([^<]+)</key>`)

// readPlistKeys returns the keys named in an XML plist, or nil if it cannot
// be read (the check is then skipped).
func readPlistKeys(path string) map[string]bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	keys := map[string]bool{}
	for _, m := range plistKeyRE.FindAllSubmatch(data, -1) {
		keys[string(m[1])] = true
	}
	return keys
}

func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// listKeys quotes up to maxListed keys for a message.
func listKeys(keys []string) string {
	var q []string
	for i, k := range keys {
		if i == maxListed {
			q = append(q, fmt.Sprintf("… and %d more", len(keys)-maxListed))
			break
		}
		q = append(q, quoteKey(k))
	}
	return strings.Join(q, ", ")
}

// quoteKey quotes a key for messages, showing control characters as
// escapes but keeping non-ASCII letters readable.
func quoteKey(k string) string {
	return `"` + strings.ReplaceAll(displayKey(k), `"`, `\"`) + `"`
}

// displayKey shows a key on one line: \n, \r, \t and other control
// characters become escapes, everything else stays as it is.
func displayKey(k string) string {
	var b strings.Builder
	for _, r := range k {
		switch {
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u{%x}`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// stringsHeader starts every generated .strings file.
const stringsHeader = "/* Generated by tools/genstrings. Do not edit. */\n"

// encodeStrings writes a table as an Apple .strings file in UTF-8, sorted
// by key.
func encodeStrings(table map[string]string) []byte {
	keys := make([]string, 0, len(table))
	for k := range table {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b bytes.Buffer
	b.WriteString(stringsHeader)
	b.WriteString("\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "\"%s\" = \"%s\";\n", escapeStrings(k), escapeStrings(table[k]))
	}
	return b.Bytes()
}

// escapeStrings escapes a text for a quoted .strings value.
func escapeStrings(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\r':
			b.WriteString(`\r`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\U%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// writeLproj writes <out>/<lang>.lproj/Localizable.strings and
// InfoPlist.strings. A table without entries is not written (and an old
// file of that name is removed), so every written file holds at least one
// entry.
func writeLproj(out string, loc, info map[string]map[string]string) error {
	for _, lang := range allLangs {
		dir := filepath.Join(out, lang+".lproj")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		for name, table := range map[string]map[string]string{
			"Localizable.strings": loc[lang],
			"InfoPlist.strings":   info[lang],
		} {
			path := filepath.Join(dir, name)
			if len(table) == 0 {
				if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return err
				}
				continue
			}
			if err := os.WriteFile(path, encodeStrings(table), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}
