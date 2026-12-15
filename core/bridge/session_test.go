// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alptekinsunnetci/macSFTPClient/core/testutil"
)

func TestSessionOpenAsksForHostKey(t *testing.T) {
	tc := newTestCore(t, "tr")
	root := t.TempDir()
	ts := testutil.StartSFTPServer(t, root, nil, "")
	host, port := ts.HostPort()
	p := tc.saveProfile("Deneme", ProtoSFTP, host, port)

	from := tc.mark()
	info := tc.open("s1", p.ID)
	if info.SessionID != "s1" || info.ProfileID != p.ID || info.Title != "Deneme" || info.Protocol != ProtoSFTP ||
		!info.Caps.Chmod || !info.Caps.Perms || info.Home == "" || info.RemoteDir != info.Home || info.LocalDir == "" ||
		!strings.Contains(info.ServerInfo, "SSH") {
		t.Fatalf("session info: %+v", info)
	}
	ev := tc.waitEvent(from, "host key prompt", func(ev Event) bool { return ev.Type == EventPrompt })
	pr := ev.Prompt
	if pr.Kind != PromptHostKey || pr.Dangerous || pr.SessionID != "s1" || pr.Title != "Bilinmeyen sunucu" ||
		!strings.Contains(pr.Message, "SHA256:") || !strings.Contains(pr.Message, "ilk kez bağlanıyorsunuz") {
		t.Fatalf("prompt: %+v", pr)
	}
	tc.waitEvent(from, "connected state", func(ev Event) bool {
		return ev.Type == EventSession && ev.SessionID == "s1" && ev.Session.State == StateConnected && ev.Session.StateText == "Bağlı"
	})

	// The key is known now: a second session connects without asking.
	tc.setPromptHandler(func(p Prompt) { t.Errorf("unexpected prompt %+v", p) })
	from = tc.mark()
	tc.must(MethodSessionOpen, OpenParams{SessionID: "s2", ProfileID: p.ID, Password: testutil.Password}, nil)
	for _, ev := range tc.eventsSince(from) {
		if ev.Type == EventPrompt {
			t.Fatal("asked again for a known host key")
		}
	}

	// The language switch re-sends the states in the new language.
	from = tc.mark()
	tc.must(MethodSetLanguage, SetLanguageParams{Language: "en"}, nil)
	tc.waitEvent(from, "English state", func(ev Event) bool {
		return ev.Type == EventSession && ev.SessionID == "s2" && ev.Session.StateText == "Connected"
	})

	// disconnect keeps the session; reconnect brings it back.
	tc.must(MethodSessionDisconnect, SessionParams{SessionID: "s2"}, nil)
	tc.fails(MethodRemoteList, PathParams{SessionID: "s2"}, ErrCodeNotConnected)
	tc.must(MethodSessionReconnect, SessionParams{SessionID: "s2"}, &info)
	tc.must(MethodRemoteList, PathParams{SessionID: "s2"}, nil)
	tc.must(MethodSessionClose, SessionParams{SessionID: "s2"}, nil)
	tc.fails(MethodRemoteList, PathParams{SessionID: "s2"}, ErrCodeNotFound)
	tc.fails(MethodSessionClose, SessionParams{SessionID: "s2"}, ErrCodeNotFound)
}

func TestSessionHostKeyRejected(t *testing.T) {
	tc := newTestCore(t, "tr")
	ts := testutil.StartSFTPServer(t, t.TempDir(), nil, "")
	host, port := ts.HostPort()
	p := tc.saveProfile("Deneme", ProtoSFTP, host, port)
	tc.answerPrompts(false)
	tc.fails(MethodSessionOpen, OpenParams{SessionID: "s", ProfileID: p.ID, Password: testutil.Password}, ErrCodeHostKeyRejected)
	// A session that never connected is not kept.
	tc.fails(MethodSessionClose, SessionParams{SessionID: "s"}, ErrCodeNotFound)

	// Not trusted: the next attempt asks again.
	from := tc.mark()
	tc.open("s", p.ID)
	tc.waitEvent(from, "second host key prompt", func(ev Event) bool { return ev.Type == EventPrompt })
}

func TestSessionWrongPassword(t *testing.T) {
	tc := newTestCore(t, "tr")
	ts := testutil.StartSFTPServer(t, t.TempDir(), nil, "")
	host, port := ts.HostPort()
	p := tc.saveProfile("Deneme", ProtoSFTP, host, port)
	tc.answerPrompts(true)
	tc.fails(MethodSessionOpen, OpenParams{SessionID: "s", ProfileID: p.ID, Password: "yanlış"}, ErrCodeAuth)
	// The session is gone; Swift asks for the password and opens it again.
	tc.fails(MethodSessionClose, SessionParams{SessionID: "s"}, ErrCodeNotFound)
	tc.open("s", p.ID)

	tc.fails(MethodSessionOpen, OpenParams{SessionID: "x", ProfileID: "yok"}, ErrCodeNotFound)
}

func TestSessionCloseWhileConnecting(t *testing.T) {
	tc := newTestCore(t, "tr")
	ts := testutil.StartSFTPServer(t, t.TempDir(), nil, "")
	host, port := ts.HostPort()
	p := tc.saveProfile("Deneme", ProtoSFTP, host, port)
	tc.setPromptHandler(func(Prompt) {}) // nobody answers

	from := tc.mark()
	result := make(chan *Error, 1)
	go func() {
		_, e := tc.call(MethodSessionOpen, OpenParams{SessionID: "s", ProfileID: p.ID, Password: testutil.Password})
		result <- e
	}()
	ev := tc.waitEvent(from, "prompt", func(ev Event) bool { return ev.Type == EventPrompt })
	tc.waitEvent(from, "connecting state", func(ev Event) bool {
		return ev.Type == EventSession && ev.Session.State == StateConnecting
	})
	tc.must(MethodSessionClose, SessionParams{SessionID: "s"}, nil)
	select {
	case e := <-result:
		if e == nil || e.Code != ErrCodeCanceled {
			t.Fatalf("open after close: %+v", e)
		}
	case <-time.After(waitTimeout):
		t.Fatal("session.open did not return after session.close")
	}
	tc.waitEvent(from, "promptClosed", func(e Event) bool { return e.Type == EventPromptClosed && e.PromptID == ev.Prompt.ID })
	tc.fails(MethodPromptAnswer, AnswerParams{PromptID: ev.Prompt.ID, Accept: true}, ErrCodeNotFound)
}

func TestReconnectAfterDrop(t *testing.T) {
	tc := newTestCore(t, "tr")
	ts := testutil.StartSFTPServer(t, t.TempDir(), nil, "")
	proxy := testutil.StartProxy(t, ts.Addr)
	host, port := splitHostPort(t, proxy.Addr())
	p := tc.saveProfile("Deneme", ProtoSFTP, host, port)
	tc.open("s", p.ID)

	from := tc.mark()
	proxy.Kill()
	tc.waitEvent(from, "reconnecting state", func(ev Event) bool {
		return ev.Type == EventSession && ev.Session.State == StateReconnecting
	})
	tc.waitEvent(from, "a retry", func(ev Event) bool {
		return ev.Type == EventLog && strings.Contains(ev.Log.Text, "Yeniden bağlanılıyor (1. deneme)")
	})
	// The user gives up: no more retries.
	tc.must(MethodSessionDisconnect, SessionParams{SessionID: "s"}, nil)
	from = tc.mark()
	time.Sleep(1500 * time.Millisecond)
	for _, ev := range tc.eventsSince(from) {
		if ev.Type == EventLog && strings.Contains(ev.Log.Text, "Yeniden bağlanılıyor") {
			t.Fatalf("retried after disconnect: %s", ev.Log.Text)
		}
	}
	var st SessionState
	for _, ev := range tc.eventsSince(0) {
		if ev.Type == EventSession {
			st = *ev.Session
		}
	}
	if st.State != StateDisconnected {
		t.Fatalf("last state %+v", st)
	}
}

func splitHostPort(t *testing.T, addr string) (string, int) {
	t.Helper()
	i := strings.LastIndex(addr, ":")
	var port int
	for _, c := range addr[i+1:] {
		port = port*10 + int(c-'0')
	}
	return addr[:i], port
}

func TestRemoteAndLocalFiles(t *testing.T) {
	tc := newTestCore(t, "tr")
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "hakkımızda.php"), []byte("<?php echo 'merhaba'; ?>"))
	writeFile(t, filepath.Join(root, "Zeytin.txt"), []byte("z"))
	writeFile(t, filepath.Join(root, "ana sayfa.html"), []byte("<html></html>"))
	writeFile(t, filepath.Join(root, ".gizli"), []byte("x"))
	writeFile(t, filepath.Join(root, "Görseller", "logo.png"), []byte("png"))
	writeFile(t, filepath.Join(root, "belgeler", "alt", "not.txt"), []byte("not"))
	_, info := tc.sftpSession(root, "s")

	var l Listing
	tc.must(MethodRemoteList, PathParams{SessionID: "s"}, &l)
	var names []string
	for _, e := range l.Entries {
		names = append(names, e.Name)
	}
	want := []string{"belgeler", "Görseller", ".gizli", "ana sayfa.html", "hakkımızda.php", "Zeytin.txt"}
	if strings.Join(names, "|") != strings.Join(want, "|") {
		t.Fatalf("remote order %q, want %q", names, want)
	}
	if l.Path != info.Home || l.Parent != path.Dir(info.Home) || l.Summary != "2 klasör, 4 dosya (39 B)" {
		t.Fatalf("listing: path %q parent %q summary %q", l.Path, l.Parent, l.Summary)
	}
	for _, e := range l.Entries {
		switch e.Name {
		case ".gizli":
			if !e.Hidden {
				t.Error(".gizli not hidden")
			}
		case "hakkımızda.php":
			if e.Path != path.Join(info.Home, "hakkımızda.php") || e.Size != 24 || e.SizeText != "24 B" || e.TimeText == "" || e.ModTime == 0 || e.Perms == "" {
				t.Errorf("file entry %+v", e)
			}
		case "belgeler":
			if !e.IsDir || e.SizeText != "" || e.Hidden {
				t.Errorf("folder entry %+v", e)
			}
		}
	}

	tc.must(MethodRemoteMkdir, PathParams{SessionID: "s", Path: "yeni klasör"}, nil)
	if st, err := os.Stat(filepath.Join(root, "yeni klasör")); err != nil || !st.IsDir() {
		t.Fatal("remote mkdir did not create the folder")
	}
	tc.fails(MethodRemoteMkdir, PathParams{SessionID: "s", Path: "yeni klasör"}, ErrCodeExists)
	e := tc.fails(MethodRemoteRename, RenameParams{SessionID: "s", From: "yeni klasör", To: "Görseller"}, ErrCodeExists)
	if e.Message != "\"Görseller\" adında bir öğe zaten var." {
		t.Errorf("exists message %q", e.Message)
	}
	tc.must(MethodRemoteRename, RenameParams{SessionID: "s", From: path.Join(info.Home, "yeni klasör"), To: "boş"}, nil)
	tc.must(MethodRemoteList, PathParams{SessionID: "s", Path: "belgeler/alt"}, &l)
	if len(l.Entries) != 1 || l.Parent != path.Join(info.Home, "belgeler") {
		t.Fatalf("sub listing %+v", l)
	}
	tc.must(MethodRemoteChmod, ChmodParams{SessionID: "s", Path: "Zeytin.txt", Mode: 0o600}, nil)
	tc.fails(MethodRemoteChmod, ChmodParams{SessionID: "s", Path: "Zeytin.txt", Mode: 0o17777}, ErrCodeInvalid)
	tc.must(MethodRemoteDelete, PathsParams{SessionID: "s", Paths: []string{"belgeler", "boş", "Zeytin.txt"}}, nil)
	for _, n := range []string{"belgeler", "boş", "Zeytin.txt"} {
		if _, err := os.Stat(filepath.Join(root, n)); !os.IsNotExist(err) {
			t.Errorf("%s not deleted", n)
		}
	}
	tc.fails(MethodRemoteDelete, PathsParams{SessionID: "s", Paths: []string{"yok.txt"}}, ErrCodeNotFound)
	tc.fails(MethodRemoteList, PathParams{SessionID: "s", Path: "yok"}, ErrCodeNotFound)

	// Local files.
	local := t.TempDir()
	writeFile(t, filepath.Join(local, "Müşteriler.xlsx"), []byte("1234"))
	writeFile(t, filepath.Join(local, "çizimler", "a.svg"), []byte("<svg/>"))
	writeFile(t, filepath.Join(local, ".DS_Store"), []byte("x"))
	tc.must(MethodLocalList, PathParams{Path: local}, &l)
	names = names[:0]
	for _, e := range l.Entries {
		names = append(names, e.Name)
	}
	if strings.Join(names, "|") != "çizimler|.DS_Store|Müşteriler.xlsx" || l.Parent != filepath.Dir(local) || !l.Entries[1].Hidden {
		t.Fatalf("local listing %q parent %q", names, l.Parent)
	}
	tc.must(MethodLocalMkdir, PathParams{Path: filepath.Join(local, "yeni")}, nil)
	tc.fails(MethodLocalMkdir, PathParams{Path: filepath.Join(local, "yeni")}, ErrCodeExists)
	tc.fails(MethodLocalRename, RenameParams{From: filepath.Join(local, "yeni"), To: filepath.Join(local, "çizimler")}, ErrCodeExists)
	tc.must(MethodLocalRename, RenameParams{From: filepath.Join(local, "yeni"), To: filepath.Join(local, "eski")}, nil)
	tc.fails(MethodLocalList, PathParams{Path: filepath.Join(local, "yok")}, ErrCodeNotFound)
	var home PathResult
	tc.must(MethodLocalHome, nil, &home)
	if home.Path == "" {
		t.Fatal("empty home")
	}

	// An empty folder lists as [], never null (checked by call).
	tc.must(MethodLocalList, PathParams{Path: filepath.Join(local, "eski")}, &l)
	if l.Entries == nil || len(l.Entries) != 0 || l.Summary != "0 klasör, 0 dosya (0 B)" {
		t.Fatalf("empty listing %+v", l)
	}
}

func TestTransfers(t *testing.T) {
	tc := newTestCore(t, "tr")
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "hakkımızda.php"), []byte("<?php echo 'merhaba dünya'; ?>"))
	_, info := tc.sftpSession(root, "s")

	src := t.TempDir()
	writeFile(t, filepath.Join(src, "rapor.txt"), []byte("aylık rapor"))
	files := testutil.WriteTree(t, filepath.Join(src, "site"))

	var check CheckResult
	params := TransferParams{SessionID: "s", Direction: DirUpload, TargetDir: "",
		Sources: []string{filepath.Join(src, "rapor.txt"), filepath.Join(src, "site")}}
	tc.must(MethodTransferCheck, params, &check)
	if check.Conflicts == nil || len(check.Conflicts) != 0 {
		t.Fatalf("conflicts before upload: %v", check.Conflicts)
	}
	from := tc.mark()
	var enq EnqueueResult
	tc.must(MethodTransferEnqueue, params, &enq)
	if len(enq.JobIDs) != 2 {
		t.Fatalf("job ids %v", enq.JobIDs)
	}
	jobs := tc.waitJobs(from, "s", enq.JobIDs)
	for _, j := range jobs {
		if j.Direction != DirUpload || j.Progress != 1 || !strings.HasPrefix(j.StateText, "Tamamlandı") || j.Target == "" {
			t.Errorf("finished job %+v", j)
		}
	}
	waitFile(t, filepath.Join(root, "rapor.txt"), []byte("aylık rapor"))
	testutil.CompareTree(t, filepath.Join(root, "site"), files)
	tc.waitEvent(from, "remoteChanged", func(ev Event) bool {
		return ev.Type == EventRemoteChanged && ev.SessionID == "s" && ev.Path == info.Home
	})

	// The second time the file is reported, and skipping it queues nothing.
	tc.must(MethodTransferCheck, params, &check)
	if strings.Join(check.Conflicts, "|") != "rapor.txt" {
		t.Fatalf("conflicts after upload: %v", check.Conflicts)
	}
	tc.must(MethodTransferEnqueue, TransferParams{SessionID: "s", Direction: DirUpload,
		Sources: []string{filepath.Join(src, "rapor.txt")}, Skip: []string{"rapor.txt"}}, &enq)
	if enq.JobIDs == nil || len(enq.JobIDs) != 0 {
		t.Fatalf("skipped enqueue: %v", enq.JobIDs)
	}

	// Download.
	down := t.TempDir()
	dl := TransferParams{SessionID: "s", Direction: DirDownload, TargetDir: down,
		Sources: []string{path.Join(info.Home, "hakkımızda.php"), "site"}}
	tc.must(MethodTransferCheck, dl, &check)
	if len(check.Conflicts) != 0 {
		t.Fatalf("download conflicts %v", check.Conflicts)
	}
	from = tc.mark()
	tc.must(MethodTransferEnqueue, dl, &enq)
	tc.waitJobs(from, "s", enq.JobIDs)
	waitFile(t, filepath.Join(down, "hakkımızda.php"), []byte("<?php echo 'merhaba dünya'; ?>"))
	testutil.CompareTree(t, filepath.Join(down, "site"), files)
	tc.waitEvent(from, "localChanged", func(ev Event) bool {
		return ev.Type == EventLocalChanged && ev.Path == down
	})
	tc.must(MethodTransferCheck, dl, &check)
	if strings.Join(check.Conflicts, "|") != "hakkımızda.php" {
		t.Fatalf("download conflicts after download %v", check.Conflicts)
	}

	// A failing job can be retried; clear removes finished rows.
	from = tc.mark()
	tc.must(MethodTransferEnqueue, TransferParams{SessionID: "s", Direction: DirDownload, TargetDir: down,
		Sources: []string{"yok.txt"}}, &enq)
	ev := tc.waitEvent(from, "failed job", func(ev Event) bool {
		for _, j := range ev.Jobs {
			if j.ID == enq.JobIDs[0] && j.State == JobFailed {
				return true
			}
		}
		return false
	})
	for _, j := range ev.Jobs {
		if j.ID == enq.JobIDs[0] && (j.Error == "" || !strings.HasPrefix(j.StateText, "Hata: ")) {
			t.Errorf("failed job %+v", j)
		}
	}
	writeFile(t, filepath.Join(root, "yok.txt"), []byte("artık var"))
	from = tc.mark()
	tc.must(MethodTransferRetry, JobsParams{SessionID: "s"}, nil)
	var list []Job
	tc.must(MethodTransferList, SessionParams{SessionID: "s"}, &list)
	retried := list[len(list)-1].ID
	if retried == enq.JobIDs[0] {
		t.Fatal("retried job kept its ID")
	}
	tc.waitJobs(from, "s", []int64{retried})
	waitFile(t, filepath.Join(down, "yok.txt"), []byte("artık var"))

	tc.must(MethodTransferClear, ClearParams{SessionID: "s"}, nil)
	tc.must(MethodTransferList, SessionParams{SessionID: "s"}, &list)
	if list == nil || len(list) != 0 {
		t.Fatalf("list after clear: %+v", list)
	}
	tc.fails(MethodTransferEnqueue, TransferParams{SessionID: "s", Direction: "sideways"}, ErrCodeInvalid)
}

func TestTransferCancel(t *testing.T) {
	tc := newTestCore(t, "tr")
	root := t.TempDir()
	tc.sftpSession(root, "s")
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "büyük.bin"), testutil.RandBytes(64<<20))
	from := tc.mark()
	var enq EnqueueResult
	tc.must(MethodTransferEnqueue, TransferParams{SessionID: "s", Direction: DirUpload,
		Sources: []string{filepath.Join(src, "büyük.bin")}}, &enq)
	tc.must(MethodTransferCancel, JobsParams{SessionID: "s"}, nil)
	tc.waitEvent(from, "canceled job", func(ev Event) bool {
		for _, j := range ev.Jobs {
			if j.ID == enq.JobIDs[0] && j.State == JobCanceled && !j.Active && j.StateText == "İptal edildi" {
				return true
			}
		}
		return false
	})
}
