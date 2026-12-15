// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alptekinsunnetci/macSFTPClient/core/testutil"
)

func TestMain(m *testing.M) {
	reconnectBase = 200 * time.Millisecond
	reconnectMax = time.Second
	os.Exit(m.Run())
}

// waitTimeout bounds every wait for an event or a file.
const waitTimeout = 20 * time.Second

// tcore is a Core under test, with a goroutine that collects its events
// the way the Swift event thread does.
type tcore struct {
	t    *testing.T
	c    *Core
	dir  string
	stop chan struct{}
	done chan struct{}

	mu       sync.Mutex
	events   []Event
	onPrompt func(Prompt)
}

func newTestCore(t *testing.T, lang string) *tcore {
	t.Helper()
	return openTestCore(t, filepath.Join(t.TempDir(), "data"), lang)
}

// openTestCore starts a core on an existing data folder (as on the next
// start of the app).
func openTestCore(t *testing.T, dir, lang string) *tcore {
	t.Helper()
	c, err := NewCore(InitParams{DataDir: dir, Language: lang})
	if err != nil {
		t.Fatal(err)
	}
	tc := &tcore{t: t, c: c, dir: dir, stop: make(chan struct{}), done: make(chan struct{})}
	go tc.collect()
	t.Cleanup(func() {
		c.Shutdown()
		close(tc.stop)
		<-tc.done
	})
	return tc
}

func (tc *tcore) collect() {
	defer close(tc.done)
	for {
		select {
		case <-tc.stop:
			return
		default:
		}
		raw := tc.c.NextEvents(50 * time.Millisecond)
		if strings.Contains(string(raw), ":null") {
			tc.t.Errorf("events contain null: %s", raw)
		}
		var evs []Event
		if err := json.Unmarshal(raw, &evs); err != nil {
			tc.t.Errorf("events: %v: %s", err, raw)
			continue
		}
		tc.mu.Lock()
		tc.events = append(tc.events, evs...)
		handler := tc.onPrompt
		tc.mu.Unlock()
		for _, ev := range evs {
			if ev.Type == EventPrompt && handler != nil {
				go handler(*ev.Prompt) // Swift answers from another thread
			}
		}
	}
}

// answerPrompts makes every prompt get the given answer from a goroutine.
func (tc *tcore) answerPrompts(accept bool) {
	tc.setPromptHandler(func(p Prompt) {
		tc.c.Call(mustJSON(tc.t, Request{Method: MethodPromptAnswer,
			Params: mustJSON(tc.t, AnswerParams{PromptID: p.ID, Accept: accept})}))
	})
}

func (tc *tcore) setPromptHandler(fn func(Prompt)) {
	tc.mu.Lock()
	tc.onPrompt = fn
	tc.mu.Unlock()
}

// mark returns the number of events seen so far, for waitEvent.
func (tc *tcore) mark() int {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	return len(tc.events)
}

// waitEvent waits for an event after mark that matches ok.
func (tc *tcore) waitEvent(from int, what string, ok func(Event) bool) Event {
	tc.t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		tc.mu.Lock()
		for _, ev := range tc.events[from:] {
			if ok(ev) {
				tc.mu.Unlock()
				return ev
			}
		}
		tc.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	tc.t.Fatalf("timed out waiting for %s", what)
	return Event{}
}

// eventsSince returns a copy of the events after mark.
func (tc *tcore) eventsSince(from int) []Event {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	return append([]Event(nil), tc.events[from:]...)
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// call sends a request through the JSON entry point and returns the raw
// result or the error. A "null" anywhere in the response fails the test:
// Swift expects arrays, never null.
func (tc *tcore) call(method string, params any) (json.RawMessage, *Error) {
	tc.t.Helper()
	req := Request{Method: method}
	if params != nil {
		req.Params = mustJSON(tc.t, params)
	}
	raw := tc.c.Call(mustJSON(tc.t, req))
	if strings.Contains(string(raw), ":null") {
		tc.t.Errorf("%s: response contains null: %s", method, raw)
	}
	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  *Error          `json:"error"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		tc.t.Fatalf("%s: bad response %s: %v", method, raw, err)
	}
	if (resp.Error == nil) == (resp.Result == nil) {
		tc.t.Fatalf("%s: response needs exactly one of result and error: %s", method, raw)
	}
	return resp.Result, resp.Error
}

// must calls method, fails the test on an error and decodes the result
// into out (when not nil).
func (tc *tcore) must(method string, params, out any) {
	tc.t.Helper()
	res, e := tc.call(method, params)
	if e != nil {
		tc.t.Fatalf("%s: %s: %s", method, e.Code, e.Message)
	}
	if out != nil {
		if err := json.Unmarshal(res, out); err != nil {
			tc.t.Fatalf("%s: %v: %s", method, err, res)
		}
	}
}

// fails calls method and checks the error code.
func (tc *tcore) fails(method string, params any, code string) *Error {
	tc.t.Helper()
	res, e := tc.call(method, params)
	if e == nil {
		tc.t.Fatalf("%s: want error %q, got result %s", method, code, res)
	}
	if e.Code != code {
		tc.t.Fatalf("%s: want error %q, got %q: %s", method, code, e.Code, e.Message)
	}
	if e.Message == "" {
		tc.t.Errorf("%s: error without message", method)
	}
	return e
}

// saveProfile saves a profile for a test server.
func (tc *tcore) saveProfile(name, proto, host string, port int) Profile {
	tc.t.Helper()
	var p Profile
	tc.must(MethodProfilesSave, ProfileParams{Profile: Profile{
		Name: name, Protocol: proto, Host: host, Port: port, User: testutil.User, AuthType: AuthPassword,
	}}, &p)
	if p.ID == "" {
		tc.t.Fatal("saved profile without ID")
	}
	return p
}

// open opens a session with the test password, accepting every prompt.
func (tc *tcore) open(sessionID, profileID string) SessionInfo {
	tc.t.Helper()
	tc.answerPrompts(true)
	var info SessionInfo
	tc.must(MethodSessionOpen, OpenParams{SessionID: sessionID, ProfileID: profileID, Password: testutil.Password}, &info)
	return info
}

// sftpSession starts an SFTP server on root and opens a session to it.
func (tc *tcore) sftpSession(root, sessionID string) (Profile, SessionInfo) {
	tc.t.Helper()
	ts := testutil.StartSFTPServer(tc.t, root, nil, "")
	host, port := ts.HostPort()
	p := tc.saveProfile("Test SFTP", ProtoSFTP, host, port)
	return p, tc.open(sessionID, p.ID)
}

// waitJobs waits for a transfers event in which every job of ids is done.
func (tc *tcore) waitJobs(from int, sessionID string, ids []int64) []Job {
	tc.t.Helper()
	ev := tc.waitEvent(from, fmt.Sprintf("jobs %v to finish", ids), func(ev Event) bool {
		if ev.Type != EventTransfers || ev.SessionID != sessionID {
			return false
		}
		left := map[int64]bool{}
		for _, id := range ids {
			left[id] = true
		}
		for _, j := range ev.Jobs {
			if left[j.ID] && !j.Active {
				delete(left, j.ID)
			}
		}
		return len(left) == 0
	})
	for _, j := range ev.Jobs {
		for _, id := range ids {
			if j.ID == id && j.State != JobDone {
				tc.t.Fatalf("job %d: %s (%s)", j.ID, j.State, j.StateText)
			}
		}
	}
	return ev.Jobs
}

// waitFile waits until name exists with the given content.
func waitFile(t *testing.T, name string, want []byte) {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(name); err == nil && string(b) == string(want) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	b, err := os.ReadFile(name)
	t.Fatalf("%s: want %q, have %q (%v)", name, want, b, err)
}

func writeFile(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
