// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	ftpserver "github.com/fclairamb/ftpserverlib"

	"github.com/alptekinsunnetci/macSFTPClient/core/testutil"
)

func TestFTPSession(t *testing.T) {
	tc := newTestCore(t, "tr")
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "hakkımızda.php"), []byte("<?php\n"))
	writeFile(t, filepath.Join(root, "resimler", "a.jpg"), []byte("jpg"))
	srv := testutil.StartFTPServer(t, root, ftpserver.ClearOrEncrypted, nil)
	host, port := srv.HostPort()
	p := tc.saveProfile("Eski FTP", ProtoFTP, host, port)
	tc.setPromptHandler(func(p Prompt) { t.Errorf("unexpected prompt %+v", p) })

	var info SessionInfo
	tc.must(MethodSessionOpen, OpenParams{SessionID: "f", ProfileID: p.ID, Password: testutil.Password}, &info)
	if info.Protocol != ProtoFTP || info.ProtocolLabel != "FTP" || !strings.Contains(info.Subtitle, "(şifresiz)") || info.Home != "/" {
		t.Fatalf("ftp session %+v", info)
	}

	var l Listing
	tc.must(MethodRemoteList, PathParams{SessionID: "f"}, &l)
	if l.Path != "/" || l.Parent != "" || len(l.Entries) != 2 || l.Entries[0].Name != "resimler" || l.Entries[1].Name != "hakkımızda.php" ||
		l.Entries[1].Path != "/hakkımızda.php" {
		t.Fatalf("ftp listing %+v", l)
	}
	tc.must(MethodRemoteList, PathParams{SessionID: "f", Path: "/resimler"}, &l)
	if l.Parent != "/" || len(l.Entries) != 1 {
		t.Fatalf("ftp sub listing %+v", l)
	}

	// Upload through the queue, then edit the file.
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "iletişim.html"), []byte("<p>İletişim</p>\r\n"))
	from := tc.mark()
	var enq EnqueueResult
	tc.must(MethodTransferEnqueue, TransferParams{SessionID: "f", Direction: DirUpload, TargetDir: "/resimler",
		Sources: []string{filepath.Join(src, "iletişim.html")}}, &enq)
	tc.waitJobs(from, "f", enq.JobIDs)
	waitFile(t, filepath.Join(root, "resimler", "iletişim.html"), []byte("<p>İletişim</p>\r\n"))

	var doc EditorDoc
	tc.must(MethodEditorOpen, EditorOpenParams{SessionID: "f", Path: "/resimler/iletişim.html"}, &doc)
	if doc.Text != "<p>İletişim</p>\n" || doc.EOL != EOLCRLF {
		t.Fatalf("ftp doc %+v", doc)
	}
	tc.must(MethodEditorSave, EditorSaveParams{DocID: doc.DocID, Text: "<p>İletişim formu</p>\n", Encoding: "utf-8", EOL: EOLCRLF}, nil)
	waitFile(t, filepath.Join(root, "resimler", "iletişim.html"), []byte("<p>İletişim formu</p>\r\n"))

	tc.must(MethodRemoteRename, RenameParams{SessionID: "f", From: "/resimler/iletişim.html", To: "/iletişim.html"}, nil)
	tc.fails(MethodRemoteRename, RenameParams{SessionID: "f", From: "/iletişim.html", To: "/hakkımızda.php"}, ErrCodeExists)
	tc.must(MethodRemoteDelete, PathsParams{SessionID: "f", Paths: []string{"/resimler"}}, nil)
	if _, err := os.Stat(filepath.Join(root, "resimler")); !os.IsNotExist(err) {
		t.Fatal("ftp folder not deleted")
	}
	tc.fails(MethodRemoteChmod, ChmodParams{SessionID: "f", Path: "/iletişim.html", Mode: 0o644}, ErrCodeInvalid)
}

func TestFTPSCertificatePrompt(t *testing.T) {
	tc := newTestCore(t, "tr")
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "gizli.txt"), []byte("şifreli kanal"))
	cert := testutil.SelfSignedCert(t)
	srv := testutil.StartFTPServer(t, root, ftpserver.MandatoryEncryption, &cert)
	host, port := srv.HostPort()
	p := tc.saveProfile("Güvenli FTP", ProtoFTPS, host, port)

	// Rejecting the certificate fails the connection.
	tc.answerPrompts(false)
	tc.fails(MethodSessionOpen, OpenParams{SessionID: "f", ProfileID: p.ID, Password: testutil.Password}, ErrCodeCertRejected)

	from := tc.mark()
	info := tc.open("f", p.ID)
	if info.ProtocolLabel != "FTPS" || strings.Contains(info.Subtitle, "şifresiz") {
		t.Fatalf("ftps session %+v", info)
	}
	ev := tc.waitEvent(from, "certificate prompt", func(ev Event) bool { return ev.Type == EventPrompt })
	if pr := ev.Prompt; pr.Kind != PromptCert || pr.Dangerous || pr.Title != "Doğrulanamayan sertifika" ||
		!strings.Contains(pr.Message, "macOS tarafından doğrulanamadı") || !strings.Contains(pr.Message, "macSFTPClient test") {
		t.Fatalf("cert prompt %+v", pr)
	}
	var doc EditorDoc
	tc.must(MethodEditorOpen, EditorOpenParams{SessionID: "f", Path: "/gizli.txt"}, &doc)
	if doc.Text != "şifreli kanal" {
		t.Fatalf("ftps doc %+v", doc)
	}

	// The certificate is trusted from now on.
	tc.setPromptHandler(func(p Prompt) { t.Errorf("unexpected prompt %+v", p) })
	tc.must(MethodSessionOpen, OpenParams{SessionID: "f2", ProfileID: p.ID, Password: testutil.Password}, nil)
}
