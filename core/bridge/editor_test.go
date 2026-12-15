// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/charmap"
)

func TestEditorUTF8KeepsCRLF(t *testing.T) {
	tc := newTestCore(t, "tr")
	root := t.TempDir()
	name := filepath.Join(root, "hakkımızda.php")
	content := "<?php\r\n// Hakkımızda sayfası\r\necho 'Çalışıyor';\r\n"
	writeFile(t, name, []byte(content))
	tc.sftpSession(root, "s")

	var doc EditorDoc
	tc.must(MethodEditorOpen, EditorOpenParams{SessionID: "s", Path: "hakkımızda.php"}, &doc)
	if doc.Text != "<?php\n// Hakkımızda sayfası\necho 'Çalışıyor';\n" || doc.Encoding != "utf-8" || doc.EOL != EOLCRLF ||
		doc.MixedEOL || !doc.Lossless || doc.Name != "hakkımızda.php" || doc.EncodingLabel != "UTF-8" || doc.Size != int64(len(content)) || doc.ModTime == 0 {
		t.Fatalf("opened %+v", doc)
	}

	from := tc.mark()
	var saved EditorSaved
	tc.must(MethodEditorSave, EditorSaveParams{DocID: doc.DocID, Text: doc.Text + "echo 'Güncellendi';\n", Encoding: doc.Encoding, EOL: doc.EOL}, &saved)
	want := "<?php\r\n// Hakkımızda sayfası\r\necho 'Çalışıyor';\r\necho 'Güncellendi';\r\n"
	if b, _ := os.ReadFile(name); string(b) != want {
		t.Fatalf("saved bytes %q", b)
	}
	if saved.Size != int64(len(want)) || saved.EncodingLabel != "UTF-8" {
		t.Fatalf("saved %+v", saved)
	}
	tc.waitEvent(from, "remoteChanged", func(ev Event) bool { return ev.Type == EventRemoteChanged && ev.SessionID == "s" })

	// Saving again right away is no conflict (the new size and time are known).
	tc.must(MethodEditorSave, EditorSaveParams{DocID: doc.DocID, Text: "tek satır", Encoding: encUTF8BOM, EOL: EOLLF}, &saved)
	if b, _ := os.ReadFile(name); string(b) != "\xef\xbb\xbftek satır" {
		t.Fatalf("BOM save %q", b)
	}
	if saved.EncodingLabel != "UTF-8 (BOM)" {
		t.Fatalf("label %q", saved.EncodingLabel)
	}

	// Someone else changes the file: conflict, unless forced.
	time.Sleep(10 * time.Millisecond)
	writeFile(t, name, []byte("başkası değiştirdi"))
	e := tc.fails(MethodEditorSave, EditorSaveParams{DocID: doc.DocID, Text: "benim sürümüm", Encoding: "utf-8", EOL: EOLLF}, ErrCodeConflict)
	if !strings.Contains(e.Message, "siz açtıktan sonra sunucuda değiştirilmiş") {
		t.Errorf("conflict message %q", e.Message)
	}
	if b, _ := os.ReadFile(name); string(b) != "başkası değiştirdi" {
		t.Fatal("conflicting save wrote the file")
	}
	tc.must(MethodEditorSave, EditorSaveParams{DocID: doc.DocID, Text: "benim sürümüm", Encoding: "utf-8", EOL: EOLLF, Force: true}, nil)
	if b, _ := os.ReadFile(name); string(b) != "benim sürümüm" {
		t.Fatalf("forced save %q", b)
	}

	// Reload reads the file again under the same document ID.
	writeFile(t, name, []byte("yeniden\nyüklendi\n"))
	tc.must(MethodEditorReload, EditorReloadParams{DocID: doc.DocID}, &doc)
	if doc.Text != "yeniden\nyüklendi\n" || doc.EOL != EOLLF {
		t.Fatalf("reloaded %+v", doc)
	}
	// ... and the reloaded state is the base for the next conflict check.
	tc.must(MethodEditorSave, EditorSaveParams{DocID: doc.DocID, Text: doc.Text, Encoding: doc.Encoding, EOL: EOLCRLF}, nil)

	// A deleted file is a conflict too; Force creates it again.
	os.Remove(name)
	tc.fails(MethodEditorSave, EditorSaveParams{DocID: doc.DocID, Text: "x", Encoding: "utf-8", EOL: EOLLF}, ErrCodeConflict)
	tc.must(MethodEditorSave, EditorSaveParams{DocID: doc.DocID, Text: "x", Encoding: "utf-8", EOL: EOLLF, Force: true}, nil)

	tc.must(MethodEditorClose, DocParams{DocID: doc.DocID}, nil)
	tc.fails(MethodEditorClose, DocParams{DocID: doc.DocID}, ErrCodeNotFound)
	tc.fails(MethodEditorSave, EditorSaveParams{DocID: doc.DocID, Text: "x"}, ErrCodeNotFound)
}

func TestEditorWindows1254(t *testing.T) {
	tc := newTestCore(t, "tr")
	root := t.TempDir()
	name := filepath.Join(root, "eski.asp")
	text := "<% ' Şirket bilgileri: ğüşıöç İĞÜŞÖÇ %>\r\nMerhaba\r\n"
	raw, err := charmap.Windows1254.NewEncoder().Bytes([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, name, raw)
	tc.sftpSession(root, "s")

	var doc EditorDoc
	tc.must(MethodEditorOpen, EditorOpenParams{SessionID: "s", Path: "eski.asp"}, &doc)
	if doc.Encoding != "windows-1254" || doc.EncodingLabel != "Windows-1254 (Türkçe)" || doc.EOL != EOLCRLF ||
		doc.Text != strings.ReplaceAll(text, "\r\n", "\n") || !doc.Lossless {
		t.Fatalf("opened %+v", doc)
	}

	// A character the code page lacks is reported with its position.
	e := tc.fails(MethodEditorSave, EditorSaveParams{DocID: doc.DocID, Text: "Merhaba\nFiyat: 10 € — 日本\n", Encoding: doc.Encoding, EOL: doc.EOL}, ErrCodeUnencodable)
	if e.Line != 2 || e.Column != 15 || e.Char != "日" {
		t.Fatalf("unencodable: %+v", e)
	}
	if b, _ := os.ReadFile(name); !bytes.Equal(b, raw) {
		t.Fatal("failed save changed the file")
	}

	// The same text saves in the same code page and line endings.
	newText := "Merhaba\nFiyat: 10 € ve ŞĞİ\n"
	tc.must(MethodEditorSave, EditorSaveParams{DocID: doc.DocID, Text: newText, Encoding: doc.Encoding, EOL: doc.EOL}, nil)
	wantRaw, _ := charmap.Windows1254.NewEncoder().Bytes([]byte(strings.ReplaceAll(newText, "\n", "\r\n")))
	if b, _ := os.ReadFile(name); !bytes.Equal(b, wantRaw) {
		t.Fatalf("saved %q, want %q", b, wantRaw)
	}

	// Converting to UTF-8 is a matter of choosing it.
	tc.must(MethodEditorSave, EditorSaveParams{DocID: doc.DocID, Text: "日本 Şirket", Encoding: "utf-8", EOL: EOLLF}, nil)
	if b, _ := os.ReadFile(name); string(b) != "日本 Şirket" {
		t.Fatalf("utf-8 save %q", b)
	}

	// Opening with a forced encoding.
	writeFile(t, filepath.Join(root, "rus.txt"), []byte{0xcf, 0xf0, 0xe8, 0xe2, 0xe5, 0xf2}) // "Привет" in windows-1251
	tc.must(MethodEditorOpen, EditorOpenParams{SessionID: "s", Path: "rus.txt", Encoding: "windows-1251"}, &doc)
	if doc.Text != "Привет" || doc.Encoding != "windows-1251" {
		t.Fatalf("forced encoding %+v", doc)
	}
	tc.fails(MethodEditorOpen, EditorOpenParams{SessionID: "s", Path: "rus.txt", Encoding: "ebcdic"}, ErrCodeInvalid)

	var encs []EncodingInfo
	tc.must(MethodEditorEncodings, nil, &encs)
	ids := map[string]bool{}
	for _, e := range encs {
		ids[e.ID] = true
	}
	for _, id := range []string{"utf-8", encUTF8BOM, "windows-1254", "windows-1251", "macintosh"} {
		if !ids[id] {
			t.Errorf("encoding %s missing", id)
		}
	}
}

func TestEditorRefusesBinaryAndLargeFiles(t *testing.T) {
	tc := newTestCore(t, "tr")
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "logo.png"), []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00"))
	writeFile(t, filepath.Join(root, "büyük.log"), bytes.Repeat([]byte("a"), maxEditSize+1))
	os.Mkdir(filepath.Join(root, "klasör"), 0o755)
	tc.sftpSession(root, "s")

	tc.fails(MethodEditorOpen, EditorOpenParams{SessionID: "s", Path: "logo.png"}, ErrCodeBinary)
	e := tc.fails(MethodEditorOpen, EditorOpenParams{SessionID: "s", Path: "büyük.log"}, ErrCodeTooLarge)
	if !strings.Contains(e.Message, "büyük.log düzenlemek için çok büyük") {
		t.Errorf("too large message %q", e.Message)
	}
	tc.fails(MethodEditorOpen, EditorOpenParams{SessionID: "s", Path: "yok.txt"}, ErrCodeNotFound)
	tc.fails(MethodEditorOpen, EditorOpenParams{SessionID: "s", Path: "klasör"}, ErrCodeInvalid)

	// Documents go away with their session.
	writeFile(t, filepath.Join(root, "a.txt"), []byte("a"))
	var doc EditorDoc
	tc.must(MethodEditorOpen, EditorOpenParams{SessionID: "s", Path: "a.txt"}, &doc)
	tc.must(MethodSessionDisconnect, SessionParams{SessionID: "s"}, nil)
	tc.fails(MethodEditorSave, EditorSaveParams{DocID: doc.DocID, Text: "b", Encoding: "utf-8", EOL: EOLLF}, ErrCodeNotConnected)
	tc.must(MethodSessionClose, SessionParams{SessionID: "s"}, nil)
	tc.fails(MethodEditorSave, EditorSaveParams{DocID: doc.DocID, Text: "b", Encoding: "utf-8", EOL: EOLLF}, ErrCodeNotFound)
}
