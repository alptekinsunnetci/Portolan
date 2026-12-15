// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncRuleUploadsNewFiles(t *testing.T) {
	tc := newTestCore(t, "tr")
	root := t.TempDir()
	local := t.TempDir()
	writeFile(t, filepath.Join(local, "index.html"), []byte("<h1>Hoş geldiniz</h1>"))
	p, _ := tc.sftpSession(root, "s")

	tc.fails(MethodSyncSave, SyncSaveParams{ProfileID: p.ID, Rule: SyncRule{LocalDir: filepath.Join(local, "yok"), RemoteDir: "site"}}, ErrCodeInvalid)
	tc.fails(MethodSyncSave, SyncSaveParams{ProfileID: p.ID, Rule: SyncRule{LocalDir: local, RemoteDir: "/", DeleteRemote: true}}, ErrCodeInvalid)

	from := tc.mark()
	var rs RuleStatus
	tc.must(MethodSyncSave, SyncSaveParams{ProfileID: p.ID, SessionID: "s", Start: true,
		Rule: SyncRule{LocalDir: local, RemoteDir: "site", AutoStart: true, Excludes: "*.tmp"}}, &rs)
	rule := rs.Rule
	if rule.ID == "" || !rs.Running || rs.DeletionsText != "Sunucuda kalır" {
		t.Fatalf("saved rule %+v", rs)
	}
	tc.waitEvent(from, "rule idle", func(ev Event) bool {
		return ev.Type == EventSync && len(ev.Rules) == 1 && ev.Rules[0].State == SyncIdle && ev.Rules[0].StateText == "Güncel · izleniyor"
	})
	waitFile(t, filepath.Join(root, "site", "index.html"), []byte("<h1>Hoş geldiniz</h1>"))
	tc.waitEvent(from, "start log", func(ev Event) bool {
		return ev.Type == EventLog && ev.SessionID == "s" && strings.Contains(ev.Log.Text, "Başlatıldı")
	})

	// A new local file goes up by itself (the folder is watched).
	writeFile(t, filepath.Join(local, "yeni sayfa.html"), []byte("yeni"))
	writeFile(t, filepath.Join(local, "geçici.tmp"), []byte("x"))
	waitFile(t, filepath.Join(root, "site", "yeni sayfa.html"), []byte("yeni"))
	ev := tc.waitEvent(from, "sent counter", func(ev Event) bool {
		return ev.Type == EventSync && len(ev.Rules) == 1 && strings.HasPrefix(ev.Rules[0].SentText, "2 dosya")
	})
	if ev.Rules[0].LastSyncText == "—" {
		t.Errorf("no last sync time: %+v", ev.Rules[0])
	}
	tc.waitEvent(from, "remoteChanged for the rule's folder", func(ev Event) bool {
		return ev.Type == EventRemoteChanged && ev.SessionID == "s" && strings.HasSuffix(ev.Path, "/site")
	})

	// The rule is part of the saved profile.
	var list []Profile
	tc.must(MethodProfilesList, nil, &list)
	if len(list) != 1 || len(list[0].SyncRules) != 1 || list[0].SyncRules[0].ID != rule.ID || list[0].SyncRules[0].Excludes != "*.tmp" {
		t.Fatalf("profile rules %+v", list)
	}

	from = tc.mark()
	tc.must(MethodSyncStop, SyncRuleParams{SessionID: "s", RuleID: rule.ID}, nil)
	tc.waitEvent(from, "rule stopped", func(ev Event) bool {
		return ev.Type == EventSync && len(ev.Rules) == 1 && ev.Rules[0].State == SyncStopped && !ev.Rules[0].Running
	})

	// Auto start: a new session of the profile starts the rule once connected.
	tc.must(MethodSessionClose, SessionParams{SessionID: "s"}, nil)
	from = tc.mark()
	tc.open("s2", p.ID)
	tc.waitEvent(from, "rule started by itself", func(ev Event) bool {
		return ev.Type == EventSync && ev.SessionID == "s2" && len(ev.Rules) == 1 && ev.Rules[0].Running
	})
	writeFile(t, filepath.Join(local, "ikinci.html"), []byte("2"))
	waitFile(t, filepath.Join(root, "site", "ikinci.html"), []byte("2"))
	tc.must(MethodSyncNow, SyncRuleParams{SessionID: "s2", RuleID: rule.ID}, nil)

	// Removing it stops it and takes it out of the profile.
	tc.must(MethodSyncRemove, SyncRuleParams{SessionID: "s2", RuleID: rule.ID}, nil)
	var statuses []RuleStatus
	tc.must(MethodSyncList, SessionParams{SessionID: "s2"}, &statuses)
	if statuses == nil || len(statuses) != 0 {
		t.Fatalf("rules after remove: %+v", statuses)
	}
	tc.must(MethodProfilesList, nil, &list)
	if len(list[0].SyncRules) != 0 {
		t.Fatalf("profile rules after remove: %+v", list[0].SyncRules)
	}
	tc.fails(MethodSyncStart, SyncRuleParams{SessionID: "s2", RuleID: rule.ID}, ErrCodeNotFound)
}
