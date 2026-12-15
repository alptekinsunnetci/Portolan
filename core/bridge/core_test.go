// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alptekinsunnetci/macSFTPClient/core/appinfo"
	"github.com/alptekinsunnetci/macSFTPClient/core/config"
)

// TestGlobalEntryPoints drives the functions behind MSC_Init, MSC_Call and
// MSC_NextEvents. It is the only test that uses the global core.
func TestGlobalEntryPoints(t *testing.T) {
	var resp struct {
		Result *InitResult `json:"result"`
		Error  *Error      `json:"error"`
	}
	if err := json.Unmarshal(Call([]byte(`{"method":"profiles.list"}`)), &resp); err != nil || resp.Error == nil || resp.Error.Code != ErrCodeInvalid {
		t.Fatalf("call before init: %+v, %v", resp.Error, err)
	}
	if got := string(NextEvents(10 * time.Millisecond)); got != "[]" {
		t.Fatalf("events before init: %s", got)
	}

	resp.Error = nil
	dir := filepath.Join(t.TempDir(), "data")
	params := `{"dataDir":` + string(mustJSON(t, dir)) + `,"language":"en"}`
	if err := json.Unmarshal(Init([]byte(params)), &resp); err != nil || resp.Error != nil || resp.Result == nil {
		t.Fatalf("init: %+v %v", resp.Error, err)
	}
	t.Cleanup(func() {
		global.mu.Lock()
		c := global.core
		global.core = nil
		global.mu.Unlock()
		c.Shutdown()
	})
	if r := resp.Result; r.Name != "macSFTPClient" || r.Version != appinfo.Version || r.Store.Locked || r.Store.HasMasterPassword {
		t.Fatalf("init result %+v", r)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Fatalf("data folder not created: %v", err)
	}
	// A second Init keeps the first core (and its language and folder).
	other := `{"dataDir":` + string(mustJSON(t, filepath.Join(t.TempDir(), "other"))) + `}`
	resp.Result = nil
	if err := json.Unmarshal(Init([]byte(other)), &resp); err != nil || resp.Result == nil || resp.Result.Name != "macSFTPClient" {
		t.Fatalf("second init: %v", err)
	}
	if got, _ := appinfo.DataDir(); got != dir {
		t.Fatalf("second init changed the data folder to %s", got)
	}

	if got := string(Call([]byte(`{"method":"profiles.list"}`))); got != `{"result":[]}` {
		t.Fatalf("profiles.list = %s", got)
	}
	if got := string(Call([]byte(`{"method":"store.status"}`))); got != `{"result":{"locked":false,"hasMasterPassword":false}}` {
		t.Fatalf("store.status = %s", got)
	}
	if got := string(Call([]byte(`{"method":"profiles.delete","params":{"id":"x"}}`))); !strings.Contains(got, `"code":"notFound"`) || !strings.Contains(got, "Saved connection not found.") {
		t.Fatalf("translated error: %s", got)
	}
	start := time.Now()
	if got := string(NextEvents(100 * time.Millisecond)); got != "[]" {
		t.Fatalf("idle events: %s", got)
	}
	if time.Since(start) < 80*time.Millisecond {
		t.Fatal("NextEvents returned before its timeout")
	}
}

func TestCallErrors(t *testing.T) {
	tc := newTestCore(t, "tr")
	for _, req := range []string{`{`, `[]`, `{"method":1}`} {
		var resp Response
		if err := json.Unmarshal(tc.c.Call([]byte(req)), &resp); err != nil || resp.Error == nil || resp.Error.Code != ErrCodeInvalid {
			t.Errorf("%s: %+v %v", req, resp.Error, err)
		}
	}
	e := tc.fails("no.such.method", nil, ErrCodeInvalid)
	if !strings.Contains(e.Message, "no.such.method") {
		t.Errorf("unknown method message: %q", e.Message)
	}
	tc.fails(MethodProfilesSave, map[string]any{"profile": "not an object"}, ErrCodeInvalid)

	// A panic in a method becomes an error response.
	handlers["test.panic"] = func(*Core, json.RawMessage) (any, error) { panic("bozuk") }
	defer delete(handlers, "test.panic")
	e = tc.fails("test.panic", nil, ErrCodeGeneric)
	if !strings.Contains(e.Message, "bozuk") {
		t.Errorf("panic message: %q", e.Message)
	}

	// Methods without a result return an empty object.
	res, err := tc.call(MethodSetLanguage, SetLanguageParams{Language: "de"})
	if err != nil || string(res) != "{}" {
		t.Fatalf("app.setLanguage: %s %v", res, err)
	}
	e = tc.fails(MethodSessionClose, SessionParams{SessionID: "x"}, ErrCodeNotFound)
	if e.Message != "Sitzung nicht gefunden." {
		t.Errorf("German error: %q", e.Message)
	}
}

func TestStoreMasterPassword(t *testing.T) {
	tc := newTestCore(t, "tr")
	var st StoreStatus
	tc.must(MethodStoreStatus, nil, &st)
	if st.Locked || st.HasMasterPassword {
		t.Fatalf("new store: %+v", st)
	}
	tc.fails(MethodStoreSetMaster, MasterPasswordParams{New: "kısa"}, ErrCodeInvalid)
	tc.saveProfile("Gizli sunucu", ProtoSFTP, "example.com", 0)
	tc.must(MethodStoreSetMaster, MasterPasswordParams{New: "çok gizli parola"}, &st)
	if !st.HasMasterPassword || st.Locked {
		t.Fatalf("after set: %+v", st)
	}
	tc.fails(MethodStoreSetMaster, MasterPasswordParams{New: "başka bir parola"}, ErrCodeInvalid)

	raw, err := os.ReadFile(filepath.Join(tc.dir, config.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "example.com") || strings.Contains(string(raw), "Gizli sunucu") {
		t.Fatal("sessions.json is not encrypted")
	}

	// The next start is locked until the master password is given.
	tc2 := openTestCore(t, tc.dir, "tr")
	tc2.must(MethodStoreStatus, nil, &st)
	if !st.Locked || !st.HasMasterPassword {
		t.Fatalf("restart: %+v", st)
	}
	tc2.fails(MethodProfilesList, nil, ErrCodeLocked)
	tc2.fails(MethodProfilesSave, ProfileParams{Profile: Profile{Host: "h", User: "u"}}, ErrCodeLocked)
	tc2.fails(MethodSessionOpen, OpenParams{SessionID: "s", ProfileID: "p"}, ErrCodeLocked)
	tc2.fails(MethodStoreUnlock, UnlockParams{Password: "yanlış parola"}, ErrCodeWrongPassword)
	tc2.must(MethodStoreUnlock, UnlockParams{Password: "çok gizli parola"}, &st)
	if st.Locked {
		t.Fatal("still locked after unlock")
	}
	var list []Profile
	tc2.must(MethodProfilesList, nil, &list)
	if len(list) != 1 || list[0].Name != "Gizli sunucu" {
		t.Fatalf("profiles after unlock: %+v", list)
	}

	tc2.fails(MethodStoreChangeMaster, MasterPasswordParams{Current: "yanlış parola", New: "yeni parola 123"}, ErrCodeWrongPassword)
	tc2.must(MethodStoreChangeMaster, MasterPasswordParams{Current: "çok gizli parola", New: "yeni parola 123"}, &st)
	tc2.fails(MethodStoreRemoveMaster, MasterPasswordParams{Current: "çok gizli parola"}, ErrCodeWrongPassword)
	tc2.must(MethodStoreRemoveMaster, MasterPasswordParams{Current: "yeni parola 123"}, &st)
	if st.HasMasterPassword || st.Locked {
		t.Fatalf("after remove: %+v", st)
	}
	raw, _ = os.ReadFile(filepath.Join(tc.dir, config.FileName))
	if !strings.Contains(string(raw), "example.com") {
		t.Fatal("sessions.json should be plain again")
	}

	// Forgotten master password: start over with an empty list.
	tc2.must(MethodStoreSetMaster, MasterPasswordParams{New: "unutulacak parola"}, nil)
	tc3 := openTestCore(t, tc.dir, "tr")
	var reset ResetResult
	tc3.must(MethodStoreResetLocked, nil, &reset)
	if _, err := os.Stat(reset.BackupPath); err != nil {
		t.Fatalf("backup %q: %v", reset.BackupPath, err)
	}
	tc3.must(MethodStoreStatus, nil, &st)
	if st.Locked || st.HasMasterPassword {
		t.Fatalf("after reset: %+v", st)
	}
	tc3.must(MethodProfilesList, nil, &list)
	if len(list) != 0 {
		t.Fatalf("profiles after reset: %+v", list)
	}
}

func TestDamagedStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	writeFile(t, filepath.Join(dir, config.FileName), []byte("{bozuk"))
	tc := openTestCore(t, dir, "tr")
	var list []Profile
	tc.must(MethodProfilesList, nil, &list)
	if len(list) != 0 {
		t.Fatalf("profiles: %+v", list)
	}
	tc.waitEvent(0, "log about the damaged file", func(ev Event) bool {
		return ev.Type == EventLog && strings.Contains(ev.Log.Text, "Kayıtlı bağlantılar okunamadı")
	})
	matches, _ := filepath.Glob(filepath.Join(dir, config.FileName+".damaged-*"))
	if len(matches) != 1 {
		t.Fatalf("damaged file not kept: %v", matches)
	}
}

func TestProfiles(t *testing.T) {
	tc := newTestCore(t, "tr")
	var p Profile
	tc.must(MethodProfilesSave, ProfileParams{Profile: Profile{
		Name: "Web sunucusu", Protocol: ProtoSFTP, Host: "  sftp://deploy@örnek.com.tr:2222/var/www ", User: "deploy",
		AuthType: AuthPassword, SavePassword: true, LocalDir: "/Users/ali/Siteler",
	}}, &p)
	if p.ID == "" || p.Host != "örnek.com.tr" || p.Port != 2222 || p.ProtocolLabel != "SFTP" || !p.SavePassword ||
		p.Subtitle != "deploy@örnek.com.tr:2222" || p.SyncRules == nil {
		t.Fatalf("saved profile: %+v", p)
	}

	// Default port is stored as 0; FTPS keeps its own label.
	var q Profile
	tc.must(MethodProfilesSave, ProfileParams{Profile: Profile{
		Name: "Arşiv", Protocol: ProtoFTPSImplicit, Host: "ftp.example.com", Port: 990, User: "anonymous",
	}}, &q)
	if q.Port != 0 || q.ProtocolLabel != "FTPS (örtük)" || q.Subtitle != "anonymous@ftp.example.com" || q.AuthType != AuthPassword {
		t.Fatalf("ftps profile: %+v", q)
	}

	// A rule keeps the profile's subtitle informed.
	local := t.TempDir()
	p.SyncRules = []SyncRule{{LocalDir: local, RemoteDir: "/var/www", AutoStart: true}}
	tc.must(MethodProfilesSave, ProfileParams{Profile: p}, &p)
	if len(p.SyncRules) != 1 || p.SyncRules[0].ID == "" || !strings.Contains(p.Subtitle, "1 eşitleme") {
		t.Fatalf("with rule: %+v", p)
	}
	// Saving without syncRules keeps the stored rules.
	tc.must(MethodProfilesSave, map[string]any{"profile": map[string]any{
		"id": p.ID, "name": "Web", "protocol": "sftp", "host": "örnek.com.tr", "port": 2222, "user": "deploy", "authType": "password",
	}}, &p)
	if len(p.SyncRules) != 1 || p.Name != "Web" {
		t.Fatalf("rules lost: %+v", p)
	}

	var list []Profile
	tc.must(MethodProfilesList, nil, &list)
	if len(list) != 2 || list[0].Name != "Arşiv" || list[1].Name != "Web" {
		t.Fatalf("list not sorted by name: %+v", list)
	}

	tc.fails(MethodProfilesSave, ProfileParams{Profile: Profile{User: "u"}}, ErrCodeInvalid)
	tc.fails(MethodProfilesSave, ProfileParams{Profile: Profile{Host: "h"}}, ErrCodeInvalid)
	tc.fails(MethodProfilesSave, ProfileParams{Profile: Profile{Host: "h", User: "u", AuthType: AuthKey}}, ErrCodeInvalid)
	tc.fails(MethodProfilesSave, ProfileParams{Profile: Profile{Host: "h", User: "u", Port: 70000}}, ErrCodeInvalid)

	tc.must(MethodProfilesDelete, IDParams{ID: q.ID}, nil)
	tc.fails(MethodProfilesDelete, IDParams{ID: q.ID}, ErrCodeNotFound)
	tc.must(MethodProfilesList, nil, &list)
	if len(list) != 1 || list[0].ID != p.ID {
		t.Fatalf("after delete: %+v", list)
	}

	// Nothing secret reaches the disk.
	raw, err := os.ReadFile(filepath.Join(tc.dir, config.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"password":`) || strings.Contains(string(raw), `"passphrase":`) {
		t.Fatalf("secret field in sessions.json:\n%s", raw)
	}
}

func TestEventQueue(t *testing.T) {
	q := newEventQueue()
	if evs := q.next(0); evs != nil {
		t.Fatalf("empty queue: %v", evs)
	}
	q.push(Event{Type: EventSession, SessionID: "a", Session: &SessionState{State: StateConnecting}})
	q.push(Event{Type: EventLog, SessionID: "a", Log: &LogLine{Text: "1"}})
	q.push(Event{Type: EventSession, SessionID: "b", Session: &SessionState{State: StateConnecting}})
	q.push(Event{Type: EventSession, SessionID: "a", Session: &SessionState{State: StateConnected}})
	evs := q.next(time.Second)
	if len(evs) != 3 || evs[0].Type != EventLog || evs[1].SessionID != "b" || evs[2].Session.State != StateConnected {
		t.Fatalf("coalescing: %+v", evs)
	}

	// A blocked reader wakes on the first push.
	go func() {
		time.Sleep(50 * time.Millisecond)
		q.push(Event{Type: EventRemoteChanged, Path: "/x"})
	}()
	if evs := q.next(5 * time.Second); len(evs) != 1 || evs[0].Path != "/x" {
		t.Fatalf("wake: %+v", evs)
	}

	// The queue is bounded; log lines go first, prompts stay.
	q.push(Event{Type: EventPrompt, Prompt: &Prompt{ID: "p"}})
	for i := 0; i < maxQueuedEvents+100; i++ {
		q.push(Event{Type: EventLog, Log: &LogLine{Text: "x"}})
	}
	evs = q.next(0)
	if len(evs) != maxQueuedEvents || evs[0].Type != EventPrompt {
		t.Fatalf("bounded queue: %d events, first %s", len(evs), evs[0].Type)
	}
}
