// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	ftpserver "github.com/fclairamb/ftpserverlib"

	"github.com/alptekinsunnetci/macSFTPClient/core/testutil"
)

// termOutput returns the output of terminal id in the events after mark.
func (tc *tcore) termOutput(from int, id string) string {
	var b bytes.Buffer
	for _, ev := range tc.eventsSince(from) {
		if ev.Type == EventTerminalOutput && ev.Terminal.TerminalID == id {
			b.Write(ev.Terminal.Data)
		}
	}
	return b.String()
}

// waitOutput waits until the output of terminal id after mark contains want.
func (tc *tcore) waitOutput(from int, id, want string) string {
	tc.t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		if out := tc.termOutput(from, id); strings.Contains(out, want) {
			return out
		}
		time.Sleep(20 * time.Millisecond)
	}
	tc.t.Fatalf("timed out waiting for %q in terminal %s; output %q", want, id, tc.termOutput(from, id))
	return ""
}

// typeLine sends a command line to a terminal.
func (tc *tcore) typeLine(id, line string) {
	tc.t.Helper()
	tc.must(MethodTerminalWrite, TerminalWriteParams{TerminalID: id, Data: []byte(line + "\r")}, nil)
}

func (tc *tcore) waitTermClosed(from int, id string) TerminalEvent {
	tc.t.Helper()
	ev := tc.waitEvent(from, "terminalClosed "+id, func(ev Event) bool {
		return ev.Type == EventTerminalClosed && ev.Terminal.TerminalID == id
	})
	return *ev.Terminal
}

func TestTerminalOnSFTPSession(t *testing.T) {
	tc := newTestCore(t, "en")
	root := t.TempDir()
	writeFile(t, root+"/hakkımızda.txt", []byte("Türkçe içerik\n"))
	tc.sftpSession(root, "s1")

	m := tc.mark()
	var info TerminalInfo
	tc.must(MethodTerminalOpen, TerminalOpenParams{SessionID: "s1", TerminalID: "t1", Cols: 100, Rows: 30}, &info)
	if info.TerminalID != "t1" || info.Title != testutil.User+"@127.0.0.1" {
		t.Fatalf("terminal info %+v", info)
	}
	tc.waitOutput(m, "t1", "$ ")
	tc.fails(MethodTerminalOpen, TerminalOpenParams{SessionID: "s1", TerminalID: "t1", Cols: 80, Rows: 24}, ErrCodeExists)

	// UTF-8 in both directions.
	m = tc.mark()
	tc.typeLine("t1", "cat hakkımızda.txt")
	tc.waitOutput(m, "t1", "Türkçe içerik\r\n")

	// The file panes keep working next to the terminal.
	var l Listing
	tc.must(MethodRemoteList, PathParams{SessionID: "s1"}, &l)
	if len(l.Entries) != 1 {
		t.Fatalf("listing next to a terminal: %+v", l)
	}

	m = tc.mark()
	tc.must(MethodTerminalResize, TerminalResizeParams{TerminalID: "t1", Cols: 132, Rows: 43}, nil)
	time.Sleep(100 * time.Millisecond)
	tc.typeLine("t1", "stty size")
	tc.waitOutput(m, "t1", "43 132\r\n")

	// A second terminal on the same connection.
	m2 := tc.mark()
	tc.must(MethodTerminalOpen, TerminalOpenParams{SessionID: "s1", TerminalID: "t2", Cols: 80, Rows: 24}, nil)
	tc.waitOutput(m2, "t2", "$ ")

	m = tc.mark()
	tc.typeLine("t1", "exit 3")
	if ev := tc.waitTermClosed(m, "t1"); ev.Text != "Session ended (exit code 3)." {
		t.Fatalf("closed text %q", ev.Text)
	}
	tc.fails(MethodTerminalWrite, TerminalWriteParams{TerminalID: "t1", Data: []byte("x")}, ErrCodeNotFound)

	// Closed by the app: no event.
	m = tc.mark()
	tc.must(MethodTerminalClose, TerminalParams{TerminalID: "t2"}, nil)
	tc.must(MethodTerminalClose, TerminalParams{TerminalID: "t2"}, nil) // twice is fine
	time.Sleep(700 * time.Millisecond)
	for _, ev := range tc.eventsSince(m) {
		if ev.Type == EventTerminalClosed {
			t.Fatalf("event after terminal.close: %+v", ev.Terminal)
		}
	}
	tc.c.mu.Lock()
	n := len(tc.c.terms)
	tc.c.mu.Unlock()
	if n != 0 {
		t.Fatalf("%d terminals left", n)
	}
}

func TestTerminalOutputInOrderUnderLoad(t *testing.T) {
	tc := newTestCore(t, "en")
	tc.sftpSession(t.TempDir(), "s")
	m := tc.mark()
	tc.must(MethodTerminalOpen, TerminalOpenParams{SessionID: "s", TerminalID: "t", Cols: 80, Rows: 24}, nil)
	tc.waitOutput(m, "t", "$ ")

	// About 590 KB: more than the backlog one terminal may have queued.
	const n = 100000
	m = tc.mark()
	tc.typeLine("t", fmt.Sprintf("seq %d", n))
	out := tc.waitOutput(m, "t", fmt.Sprintf("\r\n%d\r\n", n))
	i := strings.Index(out, "\r\n1\r\n")
	if i < 0 {
		t.Fatalf("no start in %q", out[:min(len(out), 200)])
	}
	lines := strings.Split(out[i+2:], "\r\n")
	for k := 1; k <= n; k++ {
		if lines[k-1] != fmt.Sprint(k) {
			t.Fatalf("line %d is %q", k, lines[k-1])
		}
	}
	for _, ev := range tc.eventsSince(m) {
		if ev.Type == EventTerminalOutput && len(ev.Terminal.Data) > maxTerminalBacklog+64<<10 {
			t.Fatalf("one output event holds %d bytes", len(ev.Terminal.Data))
		}
	}
}

func TestSSHSession(t *testing.T) {
	tc := newTestCore(t, "en")
	root := t.TempDir()
	ts := testutil.StartSFTPServer(t, root, nil, "")
	host, port := ts.HostPort()

	// Sync rules and folders make no sense without file panes.
	var p Profile
	tc.must(MethodProfilesSave, ProfileParams{Profile: Profile{
		Name: "Shell", Protocol: ProtoSSH, Host: host, Port: port, User: testutil.User, AuthType: AuthPassword,
		LocalDir: "/tmp", RemoteDir: "/var", SyncRules: []SyncRule{{LocalDir: "/tmp", RemoteDir: "/var"}},
	}}, &p)
	if p.Protocol != ProtoSSH || p.ProtocolLabel != "SSH" || len(p.SyncRules) != 0 || p.LocalDir != "" || p.RemoteDir != "" {
		t.Fatalf("saved ssh profile %+v", p)
	}

	info := tc.open("s", p.ID)
	if info.Protocol != ProtoSSH || info.ProtocolLabel != "SSH" || info.Caps != (Caps{}) ||
		!strings.HasSuffix(info.Subtitle, "· SSH") || !strings.HasPrefix(info.ServerInfo, "SSH-2.0-") {
		t.Fatalf("ssh session %+v", info)
	}
	tc.fails(MethodRemoteList, PathParams{SessionID: "s"}, ErrCodeGeneric)

	m := tc.mark()
	tc.must(MethodTerminalOpen, TerminalOpenParams{SessionID: "s", TerminalID: "t", Cols: 80, Rows: 24}, nil)
	tc.waitOutput(m, "t", testutil.User+"@"+testutil.ShellHost)
	tc.typeLine("t", "whoami")
	tc.waitOutput(m, "t", "\r\n"+testutil.User+"\r\n")

	// Disconnecting ends the shell with a reason.
	m = tc.mark()
	tc.must(MethodSessionDisconnect, SessionParams{SessionID: "s"}, nil)
	if ev := tc.waitTermClosed(m, "t"); ev.Text != "The connection was closed." {
		t.Fatalf("closed text %q", ev.Text)
	}
	tc.fails(MethodTerminalOpen, TerminalOpenParams{SessionID: "s", TerminalID: "t3", Cols: 80, Rows: 24}, ErrCodeNotConnected)

	// Reconnected: a new shell works; closing the session ends it silently.
	tc.must(MethodSessionReconnect, SessionParams{SessionID: "s"}, nil)
	m = tc.mark()
	tc.must(MethodTerminalOpen, TerminalOpenParams{SessionID: "s", TerminalID: "t4", Cols: 80, Rows: 24}, nil)
	tc.waitOutput(m, "t4", "$ ")
	m = tc.mark()
	tc.must(MethodSessionClose, SessionParams{SessionID: "s"}, nil)
	time.Sleep(700 * time.Millisecond)
	for _, ev := range tc.eventsSince(m) {
		if ev.Type == EventTerminalClosed {
			t.Fatalf("event after session.close: %+v", ev.Terminal)
		}
	}
	tc.fails(MethodTerminalWrite, TerminalWriteParams{TerminalID: "t4", Data: []byte("x")}, ErrCodeNotFound)
}

func TestSSHProfileWithKey(t *testing.T) {
	tc := newTestCore(t, "en")
	var p Profile
	tc.must(MethodProfilesSave, ProfileParams{Profile: Profile{
		Name: "Key", Protocol: ProtoSSH, Host: "example.com", User: "root", AuthType: AuthKey, KeyPath: "/k/id_ed25519",
	}}, &p)
	if p.AuthType != AuthKey || p.KeyPath != "/k/id_ed25519" || p.Port != 0 {
		t.Fatalf("ssh key profile %+v", p)
	}
	tc.fails(MethodProfilesSave, ProfileParams{Profile: Profile{
		Name: "Key", Protocol: ProtoSSH, Host: "example.com", User: "root", AuthType: AuthKey,
	}}, ErrCodeInvalid)
}

func TestTerminalNotOnFTP(t *testing.T) {
	tc := newTestCore(t, "en")
	srv := testutil.StartFTPServer(t, t.TempDir(), ftpserver.ClearOrEncrypted, nil)
	host, port := srv.HostPort()
	p := tc.saveProfile("FTP", ProtoFTP, host, port)
	tc.open("f", p.ID)
	e := tc.fails(MethodTerminalOpen, TerminalOpenParams{SessionID: "f", TerminalID: "t", Cols: 80, Rows: 24}, ErrCodeInvalid)
	if !strings.Contains(e.Message, "SSH") {
		t.Fatalf("message %q", e.Message)
	}
	tc.fails(MethodTerminalOpen, TerminalOpenParams{SessionID: "nope", TerminalID: "t", Cols: 80, Rows: 24}, ErrCodeNotFound)
	tc.fails(MethodTerminalOpen, TerminalOpenParams{SessionID: "f", Cols: 80, Rows: 24}, ErrCodeInvalid)
}

func TestEventQueueTerminalBacklog(t *testing.T) {
	q := newEventQueue()
	chunk := bytes.Repeat([]byte("x"), 64<<10)
	out := func(id string) Event {
		return Event{Type: EventTerminalOutput, Terminal: &TerminalEvent{TerminalID: id, Data: bytes.Clone(chunk)}}
	}
	stop := make(chan struct{})
	for range maxTerminalBacklog / len(chunk) {
		if !q.waitTerminalRoom("a", stop) {
			t.Fatal("room expected")
		}
		q.push(out("a"))
		q.push(Event{Type: EventLog, Log: &LogLine{Text: "between"}})
	}
	q.push(out("b")) // another terminal is not held up

	full := make(chan bool)
	go func() { full <- q.waitTerminalRoom("a", stop) }()
	select {
	case <-full:
		t.Fatal("a full backlog must wait")
	case <-time.After(100 * time.Millisecond):
	}
	evs := q.next(0)
	if !<-full {
		t.Fatal("room after the queue was taken")
	}
	// The output of a is merged into its first event, in order.
	var outs []Event
	for _, ev := range evs {
		if ev.Type == EventTerminalOutput {
			outs = append(outs, ev)
		}
	}
	if len(outs) != 2 || outs[0].Terminal.TerminalID != "a" || len(outs[0].Terminal.Data) != maxTerminalBacklog ||
		outs[1].Terminal.TerminalID != "b" {
		t.Fatalf("merged events: %d", len(outs))
	}

	q.push(out("a"))
	q.push(out("a"))
	q.push(out("a"))
	q.push(out("a"))
	go func() { full <- q.waitTerminalRoom("a", stop) }()
	close(stop)
	if <-full {
		t.Fatal("stop must end the wait")
	}
}
