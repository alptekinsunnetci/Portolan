// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func keysOf(r scanResult) []string {
	var out []string
	for _, k := range r.Keys {
		out = append(out, k.Text)
	}
	return out
}

func TestScanSwiftKeys(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []string
	}{
		{"simple", `Text(L("Bağlantılar"))`, []string{"Bağlantılar"}},
		{"format with args", `let s = L("%ld dosya seçili", count)`, []string{"%ld dosya seçili"}},
		{"escapes", `L("a \"b\" c\\d\n\te\r\0\'\u{1F600}\u{e9}")`, []string{"a \"b\" c\\d\n\te\r\x00'😀é"}},
		{"several per line", `HStack { Text(L("bir")); Text(L("iki")) }; x = L("üç")`, []string{"bir", "iki", "üç"}},
		{"multi-line call", "button(\n  L(\n    \"Yeni bağlantı\"\n  ),\n  action: add)", []string{"Yeni bağlantı"}},
		{"comment between ( and key", "L( /* başlık */ \"Başlık\") + L( // not\n \"Alt\")", []string{"Başlık", "Alt"}},
		{"line comment", "// L(\"yorum\")\nlet a = L(\"gerçek\") // L(\"yorum 2\")", []string{"gerçek"}},
		{"nested block comment", "/* L(\"a\") /* L(\"b\") */ L(\"c\") */ L(\"d\")", []string{"d"}},
		{"identifier before L", `URL(string: "x"); myL("x"); _L("x"); L2("x"); $L("x"); çL("x")`, nil},
		{"member call", `Strings.L("üye")`, []string{"üye"}},
		{"definition", "func L(_ key: String, _ args: CVarArg...) -> String {\n return key\n}", nil},
		{"inside plain string", `print("L(\"değil\") \\")`, nil},
		{"inside multi-line string", "let s = \"\"\"\n  L(\"değil\")\n  \\\"\"\"\n  \"\"\"\nL(\"sonra\")", []string{"sonra"}},
		{"inside raw string", `let r = #"L("değil") \"#; let r2 = ##"L("x")"#"##; L("sonra")`, []string{"sonra"}},
		{"interpolation", `Text("\(L("Boyut")): \(size)")`, []string{"Boyut"}},
		{"nested interpolation", `"\(f(g(L("derin"), "\(L("iç"))")))" + L("dış")`, []string{"derin", "iç", "dış"}},
		{"raw string interpolation", `#"a \#(L("ham")) \(L("değil"))"#`, []string{"ham"}},
		{"comment marker in string", `let u = "http://x"; L("sonra")`, []string{"sonra"}},
		{"hash directives", "#if DEBUG\nL(\"hata ayıklama\")\n#endif\n#selector(foo)", []string{"hata ayıklama"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := scanSwift(tt.src)
			if got := keysOf(r); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("keys = %q, want %q", got, tt.want)
			}
			if len(r.Errors) > 0 || len(r.Warnings) > 0 {
				t.Errorf("unexpected problems: %+v %+v", r.Errors, r.Warnings)
			}
		})
	}
}

func TestScanSwiftLines(t *testing.T) {
	src := "import SwiftUI\n\nlet a = L(\"bir\")\n/*\n*/\nlet b = L(\n  \"iki\")\n"
	r := scanSwift(src)
	want := []found{{3, "bir"}, {6, "iki"}}
	if !reflect.DeepEqual(r.Keys, want) {
		t.Errorf("keys = %+v, want %+v", r.Keys, want)
	}
}

func TestScanSwiftProblems(t *testing.T) {
	tests := []struct {
		name   string
		src    string
		errs   int
		warns  int
		reason string
	}{
		{"interpolation in key", `L("Merhaba \(name)")`, 1, 0, "interpolation"},
		{"concatenation", `L("a" + "b")`, 1, 0, "single string literal"},
		{"method on literal", `L("a".uppercased())`, 1, 0, "single string literal"},
		{"multi-line literal", "L(\"\"\"\n a\n \"\"\")", 1, 0, "plain one-line"},
		{"raw literal", `L(#"a"#)`, 1, 0, "plain one-line"},
		{"unterminated", "L(\"abc\nfoo()", 1, 0, "unterminated"},
		{"bad escape", `L("a\qb")`, 1, 0, "invalid escape"},
		{"bad unicode escape", `L("a\u{110000}")`, 1, 0, "invalid"},
		{"variable", `L(title)`, 0, 1, "without a string literal"},
		{"selector is not a raw string", `L(#selector(foo))`, 0, 1, "without a string literal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := scanSwift(tt.src)
			if len(r.Errors) != tt.errs || len(r.Warnings) != tt.warns {
				t.Fatalf("errors %+v, warnings %+v; want %d errors, %d warnings", r.Errors, r.Warnings, tt.errs, tt.warns)
			}
			all := append(r.Errors, r.Warnings...)
			if !strings.Contains(all[0].Text, tt.reason) {
				t.Errorf("message %q does not mention %q", all[0].Text, tt.reason)
			}
			if len(r.Keys) != 0 {
				t.Errorf("keys = %+v, want none", r.Keys)
			}
		})
	}
}

func TestParseSpecs(t *testing.T) {
	got := parseSpecs("%1$@ ve %ld, %% %5.2f %lld %-3d %i %y %")
	want := []spec{
		{Text: "%1$@", Pos: 1, Conv: "@"},
		{Text: "%ld", Conv: "ld"},
		{Text: "%%", Conv: "%"},
		{Text: "%5.2f", Conv: "f"},
		{Text: "%lld", Conv: "lld"},
		{Text: "%-3d", Conv: "d"},
		{Text: "%i", Conv: "d"},
		{Text: "%y"},
		{Text: "%"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseSpecs =\n%+v\nwant\n%+v", got, want)
	}
}

func TestFormatSignature(t *testing.T) {
	tests := []struct {
		key, trans string
		same       bool
	}{
		{"Bağlantılar", "Connections", true},
		{"%ld dosya seçili", "%ld files selected", true},
		{"%@ ve %ld", "%@ and %ld", true},
		{"%@ ve %ld", "%ld and %@", false},
		{"%1$@ → %2$ld", "%2$ld ← %1$@", true},
		{"%@ → %ld", "%2$ld ← %1$@", true},
		{"%%%ld", "%ld%%", true},
		{"%%%ld", "%ld", false},
		{"%ld", "%d", false},
		{"%d", "%i", true},
		{"%.1f MB", "%f MB", true},
		{"%@", "%@ %@", false},
		{"%@ %@", "%1$@ %@", false},
		{"%@ %@", "%2$@", false},
		{"%@", "%1$@ (%1$@)", true},
		{"%1$@ %1$ld", "%1$@ %1$ld", true},
		{"%@", "", false},
		{"Yüzde 50", "50 per cent", true},
		{"50%", "50 %", true},             // a stray % in a text without arguments
		{"%50 indirim", "50% off", false}, // "% o" is a conversion
		{"%@", "%s", false},
	}
	for _, tt := range tests {
		ks, ts := formatSignature(tt.key), formatSignature(tt.trans)
		if (ks == ts) != tt.same {
			t.Errorf("%q vs %q: signatures %q and %q, want same=%v", tt.key, tt.trans, ks, ts, tt.same)
		}
	}
	if sig := formatSignature("%1$@ %1$ld"); !strings.Contains(sig, "argument 1 used as") {
		t.Errorf("conflicting reuse not reported: %q", sig)
	}
	if sig := formatSignature("%@ %1$@"); !strings.Contains(sig, "mixed") {
		t.Errorf("mixed specifiers not reported: %q", sig)
	}
}

// parseStrings reads the subset of the .strings grammar that encodeStrings
// writes, the way Foundation does, to check that escaping round-trips.
func parseStrings(t *testing.T, data string) map[string]string {
	t.Helper()
	out := map[string]string{}
	i := 0
	skip := func() {
		for i < len(data) {
			switch {
			case strings.HasPrefix(data[i:], "/*"):
				end := strings.Index(data[i:], "*/")
				if end < 0 {
					t.Fatalf("unterminated comment")
				}
				i += end + 2
			case data[i] == ' ' || data[i] == '\n' || data[i] == '\t':
				i++
			default:
				return
			}
		}
	}
	quoted := func() string {
		if data[i] != '"' {
			t.Fatalf("expected '\"' at %d: %q", i, data[i:])
		}
		i++
		var b strings.Builder
		for data[i] != '"' {
			if data[i] == '\n' {
				t.Fatalf("raw newline inside a quoted string")
			}
			if data[i] != '\\' {
				b.WriteByte(data[i])
				i++
				continue
			}
			i++
			switch c := data[i]; c {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case '"', '\\':
				b.WriteByte(c)
			case 'U':
				n, err := strconv.ParseUint(data[i+1:i+5], 16, 16)
				if err != nil {
					t.Fatal(err)
				}
				b.WriteRune(rune(n))
				i += 4
			default:
				t.Fatalf("unknown escape \\%c", c)
			}
			i++
		}
		i++
		return b.String()
	}
	for skip(); i < len(data); skip() {
		k := quoted()
		skip()
		if data[i] != '=' {
			t.Fatalf("expected '=' at %d", i)
		}
		i++
		skip()
		v := quoted()
		skip()
		if data[i] != ';' {
			t.Fatalf("expected ';' at %d", i)
		}
		i++
		out[k] = v
	}
	return out
}

func TestEncodeStrings(t *testing.T) {
	table := map[string]string{
		"b \"tırnak\" ve \\ ters": "b \"quote\" and \\ backslash",
		"a satır\nsonu\tsekme\r":  "a line\nend\ttab\r",
		"kontrol \x01 \x7f":       "control \x1f",
		"Ünicode ğüşıöç 😀 Привет": "Azərbaycanca Deutsch ß",
	}
	got := string(encodeStrings(table))
	// Keys sort by bytes, so "Ü" (0xC3 …) comes after the ASCII letters.
	want := stringsHeader + "\n" +
		`"a satır\nsonu\tsekme\r" = "a line\nend\ttab\r";` + "\n" +
		`"b \"tırnak\" ve \\ ters" = "b \"quote\" and \\ backslash";` + "\n" +
		`"kontrol \U0001 \U007F" = "control \U001F";` + "\n" +
		`"Ünicode ğüşıöç 😀 Привет" = "Azərbaycanca Deutsch ß";` + "\n"
	if got != want {
		t.Errorf("encodeStrings =\n%s\nwant\n%s", got, want)
	}
	if back := parseStrings(t, got); !reflect.DeepEqual(back, table) {
		t.Errorf("round trip = %q, want %q", back, table)
	}
}

func TestFindRoot(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "// comment\nmodule "+modulePath+"\n\ngo 1.26\n")
	sub := filepath.Join(root, "app", "Sources", "x")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	// A nested module with another path must be skipped.
	write(t, root, "app/go.mod", "module example.com/other\n")
	got, err := findRoot(sub)
	if err != nil {
		t.Fatal(err)
	}
	if got != root {
		t.Errorf("findRoot = %q, want %q", got, root)
	}
}

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeJSON(t *testing.T, root, rel string, v any) {
	t.Helper()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	write(t, root, rel, b.String())
}

func read(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// fixture builds a small repository: two Swift files and complete,
// consistent translations.
func fixture(t *testing.T) string {
	root := t.TempDir()
	write(t, root, "go.mod", "module "+modulePath+"\n\ngo 1.26\n")
	write(t, root, "app/Sources/macSFTPClient/App.swift", `import SwiftUI

// L("Yorumdaki anahtar") is not a key.
func L(_ key: String, _ args: CVarArg...) -> String { key }

struct ContentView: View {
    var body: some View {
        Text(L("Bağlantılar"))
        Text(L(
            "%ld dosya seçili",
            3))
    }
}
`)
	write(t, root, "app/Sources/macSFTPClient/Views/Transfer.swift", `let a = "\(L("Boyut")): \(URL(string: "x")!)"
let b = L("\"%@\" silinsin mi?\nGeri alınamaz.", name)
`)
	write(t, root, "resources/Info.plist", `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleDisplayName</key><string>macSFTPClient</string>
<key>NSDesktopFolderUsageDescription</key><string>x</string>
</dict></plist>
`)
	tr := map[string]map[string]string{
		"en": {"Bağlantılar": "Connections", "%ld dosya seçili": "%ld files selected", "Boyut": "Size", "\"%@\" silinsin mi?\nGeri alınamaz.": "Delete \"%@\"?\nThis cannot be undone."},
		"de": {"Bağlantılar": "Verbindungen", "%ld dosya seçili": "%ld Dateien ausgewählt", "Boyut": "Größe", "\"%@\" silinsin mi?\nGeri alınamaz.": "„%@“ löschen?\nDies kann nicht rückgängig gemacht werden."},
		"ru": {"Bağlantılar": "Подключения", "%ld dosya seçili": "Выбрано файлов: %ld", "Boyut": "Размер", "\"%@\" silinsin mi?\nGeri alınamaz.": "Удалить «%@»?\nЭто действие нельзя отменить."},
		"az": {"Bağlantılar": "Bağlantılar", "%ld dosya seçili": "%ld fayl seçilib", "Boyut": "Ölçü", "\"%@\" silinsin mi?\nGeri alınamaz.": "\"%@\" silinsin?\nBunu geri qaytarmaq olmaz."},
	}
	for lang, m := range tr {
		writeJSON(t, root, "resources/i18n/"+lang+".json", m)
	}
	info := map[string]map[string]string{}
	for _, lang := range allLangs {
		info[lang] = map[string]string{
			"CFBundleDisplayName":             "macSFTPClient",
			"NSDesktopFolderUsageDescription": "Desktop " + lang,
		}
	}
	writeJSON(t, root, "resources/i18n/infoplist.json", info)
	return root
}

func runCmd(args ...string) (status int, stdout, stderr string) {
	var o, e bytes.Buffer
	status = run(args, &o, &e)
	return status, o.String(), e.String()
}

func TestBuildEndToEnd(t *testing.T) {
	root := fixture(t)
	status, stdout, stderr := runCmd("-root", root, "-out", "out")
	if status != 0 {
		t.Fatalf("status %d\n%s", status, stderr)
	}
	if stderr != "" {
		t.Errorf("unexpected output on stderr:\n%s", stderr)
	}
	if !strings.Contains(stdout, "4 keys, 5 languages") {
		t.Errorf("stdout = %q", stdout)
	}

	wantTR := stringsHeader + "\n" +
		`"\"%@\" silinsin mi?\nGeri alınamaz." = "\"%@\" silinsin mi?\nGeri alınamaz.";` + "\n" +
		`"%ld dosya seçili" = "%ld dosya seçili";` + "\n" +
		`"Bağlantılar" = "Bağlantılar";` + "\n" +
		`"Boyut" = "Boyut";` + "\n"
	if got := read(t, root, "out/tr.lproj/Localizable.strings"); got != wantTR {
		t.Errorf("tr Localizable.strings =\n%s\nwant\n%s", got, wantTR)
	}
	wantEN := stringsHeader + "\n" +
		`"\"%@\" silinsin mi?\nGeri alınamaz." = "Delete \"%@\"?\nThis cannot be undone.";` + "\n" +
		`"%ld dosya seçili" = "%ld files selected";` + "\n" +
		`"Bağlantılar" = "Connections";` + "\n" +
		`"Boyut" = "Size";` + "\n"
	if got := read(t, root, "out/en.lproj/Localizable.strings"); got != wantEN {
		t.Errorf("en Localizable.strings =\n%s\nwant\n%s", got, wantEN)
	}
	for _, lang := range allLangs {
		loc := parseStrings(t, read(t, root, "out/"+lang+".lproj/Localizable.strings"))
		if len(loc) != 4 {
			t.Errorf("%s: %d entries, want 4", lang, len(loc))
		}
		info := parseStrings(t, read(t, root, "out/"+lang+".lproj/InfoPlist.strings"))
		want := map[string]string{"CFBundleDisplayName": "macSFTPClient", "NSDesktopFolderUsageDescription": "Desktop " + lang}
		if !reflect.DeepEqual(info, want) {
			t.Errorf("%s InfoPlist.strings = %v, want %v", lang, info, want)
		}
	}
	if got := parseStrings(t, read(t, root, "out/ru.lproj/Localizable.strings"))["Boyut"]; got != "Размер" {
		t.Errorf("ru Boyut = %q", got)
	}

	// The other commands.
	status, stdout, _ = runCmd("keys", "-root", root)
	wantKeys := "\"%@\" silinsin mi?\\nGeri alınamaz.\n%ld dosya seçili\nBağlantılar\nBoyut\n"
	if status != 0 || stdout != wantKeys {
		t.Errorf("keys: status %d, output\n%s\nwant\n%s", status, stdout, wantKeys)
	}
	status, stdout, _ = runCmd("missing", "-lang", "de", "-root", root)
	if status != 0 || stdout != "{}\n" {
		t.Errorf("missing: status %d, output %q", status, stdout)
	}
	if status, _, _ = runCmd("check", "-root", root); status != 0 {
		t.Errorf("check: status %d", status)
	}
}

func TestBuildProblems(t *testing.T) {
	tests := []struct {
		name         string
		change       func(t *testing.T, root string)
		strict       string // expected error without -allow-missing
		allowed      string // expected warning with -allow-missing; "" if still an error
		fallbackLang string // language whose Boyut falls back to Turkish with -allow-missing
	}{
		{
			name: "missing translation",
			change: func(t *testing.T, root string) {
				writeJSON(t, root, "resources/i18n/de.json", map[string]string{"Bağlantılar": "Verbindungen", "%ld dosya seçili": "%ld Dateien", "\"%@\" silinsin mi?\nGeri alınamaz.": "„%@“ löschen?"})
			},
			strict:       `de.json: 1 of 4 keys have no translation`,
			allowed:      `de.json: 1 of 4 keys have no translation`,
			fallbackLang: "de",
		},
		{
			name: "empty translation",
			change: func(t *testing.T, root string) {
				writeJSON(t, root, "resources/i18n/az.json", map[string]string{"Bağlantılar": "Bağlantılar", "%ld dosya seçili": "%ld fayl", "Boyut": " ", "\"%@\" silinsin mi?\nGeri alınamaz.": "\"%@\" silinsin?"})
			},
			strict:       `az.json: 1 of 4 keys have no translation`,
			allowed:      `"Boyut"`,
			fallbackLang: "az",
		},
		{
			name: "stale translation",
			change: func(t *testing.T, root string) {
				m, _ := readCatalog(filepath.Join(root, "resources/i18n/en.json"))
				m["Eski metin"] = "Old text"
				writeJSON(t, root, "resources/i18n/en.json", m)
			},
			strict:  `en.json: 1 keys are not used in app/Sources any more`,
			allowed: `"Eski metin"`,
		},
		{
			name: "format mismatch",
			change: func(t *testing.T, root string) {
				m, _ := readCatalog(filepath.Join(root, "resources/i18n/ru.json"))
				m["%ld dosya seçili"] = "Выбрано файлов: %@"
				writeJSON(t, root, "resources/i18n/ru.json", m)
			},
			strict: `format specifiers differ for "%ld dosya seçili" (used at app/Sources/macSFTPClient/App.swift:9): key has %ld, translation has %@`,
		},
		{
			name: "duplicate key",
			change: func(t *testing.T, root string) {
				write(t, root, "resources/i18n/en.json", `{"Boyut": "Size", "Boyut": "Size 2"}`)
			},
			strict: `en.json: duplicate key "Boyut"`,
		},
		{
			name: "not a string",
			change: func(t *testing.T, root string) {
				write(t, root, "resources/i18n/en.json", `{"Boyut": 3}`)
			},
			strict: `value of "Boyut" is not a string`,
		},
		{
			name: "missing language file",
			change: func(t *testing.T, root string) {
				os.Remove(filepath.Join(root, "resources/i18n/ru.json"))
			},
			strict:       `resources/i18n/ru.json does not exist`,
			allowed:      `resources/i18n/ru.json does not exist`,
			fallbackLang: "ru",
		},
		{
			name: "infoplist language missing a key",
			change: func(t *testing.T, root string) {
				info, _ := readInfoPlistCatalog(filepath.Join(root, "resources/i18n/infoplist.json"))
				delete(info["ru"], "NSDesktopFolderUsageDescription")
				writeJSON(t, root, "resources/i18n/infoplist.json", info)
			},
			strict:  `infoplist.json: ru has no NSDesktopFolderUsageDescription`,
			allowed: `infoplist.json: ru has no NSDesktopFolderUsageDescription`,
		},
		{
			name: "bad key literal in Swift",
			change: func(t *testing.T, root string) {
				write(t, root, "app/Sources/macSFTPClient/Bad.swift", "\n\nlet x = L(\"Merhaba \\(name)\")\n")
			},
			strict: `app/Sources/macSFTPClient/Bad.swift:3: L( key: string interpolation is not allowed`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := fixture(t)
			tt.change(t, root)

			status, _, stderr := runCmd("build", "-root", root, "-out", "out")
			if status != 1 || !strings.Contains(stderr, "error: ") || !strings.Contains(stderr, tt.strict) {
				t.Fatalf("strict: status %d, stderr\n%s\nwant an error containing %q", status, stderr, tt.strict)
			}
			if _, err := os.Stat(filepath.Join(root, "out")); err == nil {
				t.Errorf("strict: output written despite errors")
			}

			status, _, stderr = runCmd("build", "-allow-missing", "-root", root, "-out", "out")
			if tt.allowed == "" {
				if status != 1 {
					t.Errorf("-allow-missing: status %d, want 1 (still an error)\n%s", status, stderr)
				}
				return
			}
			if status != 0 || strings.Contains(stderr, "error: ") || !strings.Contains(stderr, "warning: ") || !strings.Contains(stderr, tt.allowed) {
				t.Fatalf("-allow-missing: status %d, stderr\n%s\nwant a warning containing %q", status, stderr, tt.allowed)
			}
			loc := parseStrings(t, read(t, root, "out/en.lproj/Localizable.strings"))
			if _, ok := loc["Eski metin"]; ok {
				t.Errorf("stale key written")
			}
			if tt.fallbackLang != "" {
				loc := parseStrings(t, read(t, root, "out/"+tt.fallbackLang+".lproj/Localizable.strings"))
				if loc["Boyut"] != "Boyut" {
					t.Errorf("%s Boyut = %q, want the Turkish fallback", tt.fallbackLang, loc["Boyut"])
				}
			}
		})
	}
}

func TestListCommands(t *testing.T) {
	root := fixture(t)
	writeJSON(t, root, "resources/i18n/de.json", map[string]string{"Boyut": "Größe", "Alt <ve> üst": "Oben & unten", "Bağlantılar": ""})
	status, stdout, _ := runCmd("missing", "-lang", "de", "-root", root)
	want := "{\n  \"\\\"%@\\\" silinsin mi?\\nGeri alınamaz.\": \"\",\n  \"%ld dosya seçili\": \"\",\n  \"Bağlantılar\": \"\"\n}\n"
	if status != 0 || stdout != want {
		t.Errorf("missing: status %d, output\n%s\nwant\n%s", status, stdout, want)
	}
	status, stdout, _ = runCmd("stale", "-lang", "de", "-root", root)
	if status != 0 || stdout != "Alt <ve> üst\n" {
		t.Errorf("stale -lang de: status %d, output %q", status, stdout)
	}
	status, stdout, _ = runCmd("stale", "-root", root)
	if status != 0 || stdout != "de: Alt <ve> üst\n" {
		t.Errorf("stale: status %d, output %q", status, stdout)
	}
	if status, _, _ = runCmd("missing", "-root", root); status != 2 {
		t.Errorf("missing without -lang: status %d, want 2", status)
	}
	if status, _, _ = runCmd("missing", "-lang", "tr", "-root", root); status != 2 {
		t.Errorf("missing -lang tr: status %d, want 2", status)
	}
	if status, _, _ = runCmd("sync", "-root", root); status != 2 {
		t.Errorf("unknown command: status %d, want 2", status)
	}
}
