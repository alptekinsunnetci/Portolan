// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestFoldersAPI(t *testing.T) {
	tc := newTestCore(t, "tr")
	var a, b Profile
	tc.must(MethodProfilesSave, ProfileParams{Profile: Profile{
		Name: "a", Protocol: ProtoSFTP, Host: "a.example", User: "u", Folder: " Müşteriler / ACME ",
	}}, &a)
	tc.must(MethodProfilesSave, ProfileParams{Profile: Profile{Name: "b", Protocol: ProtoSFTP, Host: "b.example", User: "u"}}, &b)
	if a.Folder != "Müşteriler/ACME" || b.Folder != "" {
		t.Fatalf("folders of saved profiles: %q %q", a.Folder, b.Folder)
	}
	folders := func(want ...string) {
		t.Helper()
		var got []string
		tc.must(MethodFoldersList, nil, &got)
		if !slices.Equal(got, want) {
			t.Fatalf("folders %q, want %q", got, want)
		}
	}
	folders("Müşteriler", "Müşteriler/ACME")

	tc.must(MethodFolderCreate, FolderParams{Path: "Ev"}, nil)
	folders("Ev", "Müşteriler", "Müşteriler/ACME")
	tc.fails(MethodFolderCreate, FolderParams{Path: " / "}, ErrCodeInvalid)

	tc.must(MethodProfilesMove, MoveProfilesParams{IDs: []string{b.ID}, Folder: "Ev/Lab"}, nil)
	tc.fails(MethodProfilesMove, MoveProfilesParams{IDs: []string{"yok"}, Folder: "Ev"}, ErrCodeNotFound)

	tc.must(MethodFolderRename, FolderRenameParams{From: "Müşteriler", To: "Ev/Müşteriler"}, nil)
	folders("Ev", "Ev/Lab", "Ev/Müşteriler", "Ev/Müşteriler/ACME")
	tc.fails(MethodFolderRename, FolderRenameParams{From: "Ev", To: "Ev/Lab/Ev"}, ErrCodeInvalid)
	tc.fails(MethodFolderRename, FolderRenameParams{From: "Yok", To: "Var"}, ErrCodeNotFound)

	// Deleting a folder keeps what it held, one level up.
	tc.must(MethodFolderDelete, FolderParams{Path: "Ev"}, nil)
	folders("Lab", "Müşteriler", "Müşteriler/ACME")
	tc.fails(MethodFolderDelete, FolderParams{Path: "Ev"}, ErrCodeNotFound)
	var list []Profile
	tc.must(MethodProfilesList, nil, &list)
	if len(list) != 2 || list[0].Folder != "Müşteriler/ACME" || list[1].Folder != "Lab" {
		t.Fatalf("profiles after the folder changes: %+v", list)
	}

	// A profile saved without its folder goes to the top level; an invalid
	// one is refused.
	tc.fails(MethodProfilesSave, ProfileParams{Profile: Profile{Name: "c", Protocol: ProtoSFTP, Host: "c", User: "u",
		Folder: string(make([]byte, 200))}}, ErrCodeInvalid)
}

func TestRDPProfile(t *testing.T) {
	tc := newTestCore(t, "tr")
	var p Profile
	tc.must(MethodProfilesSave, ProfileParams{Profile: Profile{
		Name: "Windows", Protocol: ProtoRDP, Host: "win.example:3390", User: `CORP\ayse`,
		AuthType: AuthKey, KeyPath: "/k", LocalDir: "/l", RemoteDir: "/r",
		SyncRules:     []SyncRule{{LocalDir: "/l", RemoteDir: "/r"}},
		RDPResolution: " 1920 × 1080 ", RDPFastGraphics: true, RDPKeyboard: "41f",
	}}, &p)
	if p.Port != 3390 || p.AuthType != AuthPassword || p.KeyPath != "" || p.LocalDir != "" || p.RemoteDir != "" ||
		len(p.SyncRules) != 0 || p.ProtocolLabel != "RDP" || p.Subtitle != `CORP\ayse@win.example:3390` {
		t.Fatalf("rdp profile: %+v", p)
	}
	if p.RDPResolution != "1920x1080" || !p.RDPFastGraphics || p.RDPKeyboard != "0000041F" {
		t.Fatalf("rdp options: %+v", p)
	}
	// The default port is not stored.
	p.Host, p.Port = "win.example", 3389
	tc.must(MethodProfilesSave, ProfileParams{Profile: p}, &p)
	if p.Port != 0 || p.Subtitle != `CORP\ayse@win.example` {
		t.Fatalf("default port: %+v", p)
	}
	for _, bad := range []Profile{
		{Protocol: ProtoRDP, Host: "h"}, // no user
		{Protocol: ProtoRDP, Host: "h", User: "u", RDPResolution: "big"},
		{Protocol: ProtoRDP, Host: "h", User: "u", RDPResolution: "100x100"},
		{Protocol: ProtoRDP, Host: "h", User: "u", RDPKeyboard: "tr"},
	} {
		tc.fails(MethodProfilesSave, ProfileParams{Profile: bad}, ErrCodeInvalid)
	}
	// Other protocols do not keep Remote Desktop options.
	var s Profile
	tc.must(MethodProfilesSave, ProfileParams{Profile: Profile{Protocol: ProtoSFTP, Host: "h", User: "u",
		RDPResolution: "1920x1080", RDPKeyboard: "0000041F", RDPFastGraphics: true}}, &s)
	if s.RDPResolution != "" || s.RDPKeyboard != "" || s.RDPFastGraphics {
		t.Fatalf("sftp profile kept rdp options: %+v", s)
	}
}

func TestRDPInputValidation(t *testing.T) {
	tc := newTestCore(t, "tr")
	tc.fails(MethodRDPInput, RDPInputParams{SessionID: "yok", Events: []RDPInput{{Kind: RDPMove}}}, ErrCodeNotFound)
	for _, bad := range []RDPInput{
		{Kind: "jump"},
		{Kind: RDPKey, KeyCode: 300},
		{Kind: RDPDown, Button: "fourth"},
	} {
		tc.fails(MethodRDPInput, RDPInputParams{SessionID: "yok", Events: []RDPInput{bad}}, ErrCodeInvalid)
	}
	tc.fails(MethodRDPInput, RDPInputParams{SessionID: "yok", Events: make([]RDPInput, maxRDPInputBatch+1)}, ErrCodeInvalid)
	tc.fails(MethodRDPClipboard, RDPClipboardParams{SessionID: "yok", Text: "x"}, ErrCodeNotFound)
	if w, h, st := tc.c.rdpFrameCopy("yok", make([]byte, 16)); st != RDPFrameNone || w != 0 || h != 0 {
		t.Fatalf("frame of an unknown session: %d×%d %d", w, h, st)
	}
	if _, _, st := RDPFrame("yok", nil); st != RDPFrameNone {
		t.Fatalf("frame without a global core: %d", st)
	}
}

func TestRDPFrameEventsMerge(t *testing.T) {
	q := newEventQueue()
	q.push(Event{Type: EventRDPFrame, SessionID: "a"})
	q.push(Event{Type: EventRDPClipboard, SessionID: "a", Text: "x"})
	q.push(Event{Type: EventRDPFrame, SessionID: "b"})
	q.push(Event{Type: EventRDPFrame, SessionID: "a"})
	evs := q.next(time.Second)
	if len(evs) != 3 || evs[0].Type != EventRDPClipboard || evs[1].SessionID != "b" || evs[2].SessionID != "a" {
		t.Fatalf("rdpFrame events: %+v", evs)
	}
}

// TestRDPLiveSession connects to a real Remote Desktop server when
// RDP_LIVE_ADDR is set (host:port; RDP_LIVE_USER and RDP_LIVE_PASSWORD
// optional) and checks the session, the picture and input end to end.
func TestRDPLiveSession(t *testing.T) {
	addr := os.Getenv("RDP_LIVE_ADDR")
	if addr == "" {
		t.Skip("RDP_LIVE_ADDR not set")
	}
	tc := newTestCore(t, "en")
	tc.answerPrompts(true) // the self-signed certificate
	host, portText, _ := cutPort(addr)
	port, _ := strconv.Atoi(portText)
	user := os.Getenv("RDP_LIVE_USER")
	if user == "" {
		user = "Administrator"
	}
	var p Profile
	tc.must(MethodProfilesSave, ProfileParams{Profile: Profile{Name: "live", Protocol: ProtoRDP, Host: host, Port: port,
		User: user}}, &p)
	mark := tc.mark()
	var info SessionInfo
	tc.must(MethodSessionOpen, OpenParams{SessionID: "s1", ProfileID: p.ID, Password: os.Getenv("RDP_LIVE_PASSWORD"),
		DesktopWidth: 1023, DesktopHeight: 700, KeyboardSource: "com.apple.keylayout.Turkish-QWERTY-PC"}, &info)
	if info.DesktopWidth != 1020 || info.DesktopHeight != 700 || info.Protocol != ProtoRDP {
		t.Fatalf("session info: %+v", info)
	}
	tc.waitEvent(mark, "rdpFrame", func(ev Event) bool { return ev.Type == EventRDPFrame && ev.SessionID == "s1" })

	if w, h, st := tc.c.rdpFrameCopy("s1", make([]byte, 10)); st != RDPFrameTooSmall || w != 1020 || h != 700 {
		t.Fatalf("small buffer: %d×%d %d", w, h, st)
	}
	// Wait for something other than black.
	buf := make([]byte, 1020*700*4)
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, _, st := tc.c.rdpFrameCopy("s1", buf); st != RDPFrameCopied {
			t.Fatalf("copy: %d", st)
		}
		if slices.ContainsFunc(buf, func(b byte) bool { return b != 0 && b != 0xFF }) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the desktop stayed black")
		}
		time.Sleep(100 * time.Millisecond)
	}
	tc.must(MethodRDPInput, RDPInputParams{SessionID: "s1", Events: []RDPInput{
		{Kind: RDPSync, Toggles: RDPToggleNum},
		{Kind: RDPMove, X: 500, Y: 300},
		{Kind: RDPKey, KeyCode: 0x38, Down: true}, // Shift
		{Kind: RDPKey, KeyCode: 0x38},
		{Kind: RDPWheel, Delta: -120, X: 500, Y: 300},
	}}, nil)
	tc.must(MethodRDPClipboard, RDPClipboardParams{SessionID: "s1", Text: "merhaba"}, nil)
	tc.must(MethodSessionClose, SessionParams{SessionID: "s1"}, nil)
	if _, _, st := tc.c.rdpFrameCopy("s1", buf); st != RDPFrameNone {
		t.Fatalf("frame after close: %d", st)
	}
}

func cutPort(addr string) (host, port string, ok bool) {
	for i := len(addr) - 1; i >= 0; i-- {
		if addr[i] == ':' {
			return addr[:i], addr[i+1:], true
		}
	}
	return addr, "3389", false
}
