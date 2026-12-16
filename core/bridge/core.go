// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alptekinsunnetci/Portolan/core/appinfo"
	"github.com/alptekinsunnetci/Portolan/core/config"
	"github.com/alptekinsunnetci/Portolan/core/i18n"
)

// Core is one instance of the Go core: the saved connections, the open
// sessions, the editor documents and the event queue. The C functions use
// a single global Core (see Init); tests create their own.
type Core struct {
	events *eventQueue

	// storeMu guards store. Unlocking it derives a key with Argon2id, so
	// it is kept apart from mu.
	storeMu sync.Mutex
	store   *config.Store

	mu       sync.Mutex // guards the maps below
	sessions map[string]*session
	docs     map[string]*editorDoc
	prompts  map[string]*pendingPrompt
	terms    map[string]*terminal
	down     bool

	nextJobID atomic.Int64

	upd updater // the app's own update
}

// NewCore sets the data folder and language and loads the saved
// connections. A damaged sessions.json is moved aside (a log event says
// where) and the core starts with an empty list.
func NewCore(p InitParams) (*Core, error) {
	i18n.Set(p.Language)
	dir := p.DataDir
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(base, appinfo.Name)
	}
	if err := appinfo.SetDataDir(dir); err != nil {
		return nil, err
	}
	c := &Core{
		events:   newEventQueue(),
		sessions: map[string]*session{},
		docs:     map[string]*editorDoc{},
		prompts:  map[string]*pendingPrompt{},
		terms:    map[string]*terminal{},
	}
	store, err := config.Load()
	if store == nil {
		return nil, err
	}
	if err != nil {
		// Keep the damaged file for a closer look instead of overwriting it
		// with the next save.
		backup := store.Path() + ".damaged-" + time.Now().Format("20060102-150405")
		if os.Rename(store.Path(), backup) == nil {
			err = fmt.Errorf("%w\n%s", err, backup)
		}
		c.events.push(Event{Type: EventLog, Log: &LogLine{Time: time.Now().Unix(),
			Text: Tf("Kayıtlı bağlantılar okunamadı:\n%v", err)}})
	}
	c.store = store
	return c, nil
}

// InitResult describes the core and the state of its store.
func (c *Core) InitResult() InitResult {
	return InitResult{Name: appinfo.Name, Version: appinfo.Version, Store: c.storeStatus()}
}

// Call handles one JSON request and returns the JSON response. It never
// panics: a panic inside a method becomes an error response.
func (c *Core) Call(request []byte) (out []byte) {
	defer func() {
		if r := recover(); r != nil {
			out = marshalResponse(nil, &Error{Code: ErrCodeGeneric, Message: Tf("Beklenmeyen hata: %v", r)})
			fmt.Fprintf(os.Stderr, "Portolan core: panic: %v\n%s", r, debug.Stack())
		}
	}()
	var req Request
	if err := json.Unmarshal(request, &req); err != nil {
		return marshalResponse(nil, &Error{Code: ErrCodeInvalid, Message: Tf("Geçersiz istek: %v", err)})
	}
	result, err := c.Handle(req.Method, req.Params)
	return marshalResponse(result, err)
}

// Handle runs one method with its JSON parameters.
func (c *Core) Handle(method string, params json.RawMessage) (any, error) {
	h, ok := handlers[method]
	if !ok {
		return nil, &Error{Code: ErrCodeInvalid, Message: Tf("Bilinmeyen işlem: %s", method)}
	}
	return h(c, params)
}

// NextEvents waits up to timeout for events and returns them as a JSON
// array ("[]" when none came).
func (c *Core) NextEvents(timeout time.Duration) []byte {
	evs := c.events.next(timeout)
	if len(evs) == 0 {
		return []byte("[]")
	}
	b, err := json.Marshal(evs)
	if err != nil {
		return []byte("[]")
	}
	return b
}

// Shutdown closes every session (tests use it; the app simply exits).
func (c *Core) Shutdown() {
	c.mu.Lock()
	c.down = true
	var all []*session
	for _, s := range c.sessions {
		all = append(all, s)
	}
	c.sessions = map[string]*session{}
	c.docs = map[string]*editorDoc{}
	terms := c.terms
	c.terms = map[string]*terminal{}
	c.mu.Unlock()
	for _, t := range terms {
		t.close()
	}
	for _, s := range all {
		s.close()
	}
}

func (c *Core) emit(ev Event) { c.events.push(ev) }

// ---------------------------------------------------------------- responses

func marshalResponse(result any, err error) []byte {
	var resp Response
	if err != nil {
		resp.Error = toError(err)
	} else {
		if result == nil {
			result = Empty{}
		}
		resp.Result = result
	}
	b, merr := json.Marshal(resp)
	if merr != nil {
		b, _ = json.Marshal(Response{Error: &Error{Code: ErrCodeGeneric, Message: merr.Error()}})
	}
	return b
}

// toError turns any error into an API error; plain errors become
// ErrCodeGeneric with their (already translated) text.
func toError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Code: ErrCodeGeneric, Message: err.Error()}
}

func newError(code, msg string) *Error { return &Error{Code: code, Message: msg} }

// decode reads method parameters; missing parameters give the zero value.
func decode[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 || string(raw) == "null" {
		return v, nil
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, &Error{Code: ErrCodeInvalid, Message: Tf("Geçersiz parametreler: %v", err)}
	}
	return v, nil
}

// handler adapts a typed method to the dispatch table.
func handler[P any](fn func(c *Core, p P) (any, error)) func(*Core, json.RawMessage) (any, error) {
	return func(c *Core, raw json.RawMessage) (any, error) {
		p, err := decode[P](raw)
		if err != nil {
			return nil, err
		}
		return fn(c, p)
	}
}

type noParams struct{}

var handlers map[string]func(*Core, json.RawMessage) (any, error)

func init() {
	handlers = map[string]func(*Core, json.RawMessage) (any, error){
		MethodSetLanguage: handler((*Core).setLanguage),

		MethodStoreStatus:       handler((*Core).storeStatusMethod),
		MethodStoreUnlock:       handler((*Core).storeUnlock),
		MethodStoreResetLocked:  handler((*Core).storeResetLocked),
		MethodStoreSetMaster:    handler((*Core).storeSetMaster),
		MethodStoreChangeMaster: handler((*Core).storeChangeMaster),
		MethodStoreRemoveMaster: handler((*Core).storeRemoveMaster),

		MethodProfilesList:   handler((*Core).profilesList),
		MethodProfilesSave:   handler((*Core).profilesSave),
		MethodProfilesDelete: handler((*Core).profilesDelete),
		MethodProfilesMove:   handler((*Core).profilesMove),
		MethodFoldersList:    handler((*Core).foldersList),
		MethodFolderCreate:   handler((*Core).folderCreate),
		MethodFolderRename:   handler((*Core).folderRename),
		MethodFolderDelete:   handler((*Core).folderDelete),

		MethodSessionOpen:       handler((*Core).sessionOpen),
		MethodSessionClose:      handler((*Core).sessionClose),
		MethodSessionDisconnect: handler((*Core).sessionDisconnect),
		MethodSessionReconnect:  handler((*Core).sessionReconnect),

		MethodRemoteList:   handler((*Core).remoteList),
		MethodRemoteMkdir:  handler((*Core).remoteMkdir),
		MethodRemoteRename: handler((*Core).remoteRename),
		MethodRemoteDelete: handler((*Core).remoteDelete),
		MethodRemoteChmod:  handler((*Core).remoteChmod),

		MethodLocalList:   handler((*Core).localList),
		MethodLocalMkdir:  handler((*Core).localMkdir),
		MethodLocalRename: handler((*Core).localRename),
		MethodLocalHome:   handler((*Core).localHome),

		MethodTransferCheck:   handler((*Core).transferCheck),
		MethodTransferEnqueue: handler((*Core).transferEnqueue),
		MethodTransferCancel:  handler((*Core).transferCancel),
		MethodTransferRetry:   handler((*Core).transferRetry),
		MethodTransferClear:   handler((*Core).transferClear),
		MethodTransferList:    handler((*Core).transferList),

		MethodSyncList:   handler((*Core).syncList),
		MethodSyncSave:   handler((*Core).syncSave),
		MethodSyncRemove: handler((*Core).syncRemove),
		MethodSyncStart:  handler((*Core).syncStart),
		MethodSyncStop:   handler((*Core).syncStop),
		MethodSyncNow:    handler((*Core).syncNow),

		MethodEditorEncodings: handler((*Core).editorEncodings),
		MethodEditorOpen:      handler((*Core).editorOpen),
		MethodEditorReload:    handler((*Core).editorReload),
		MethodEditorSave:      handler((*Core).editorSave),
		MethodEditorClose:     handler((*Core).editorClose),

		MethodPromptAnswer: handler((*Core).promptAnswer),

		MethodTerminalOpen:   handler((*Core).terminalOpen),
		MethodTerminalWrite:  handler((*Core).terminalWrite),
		MethodTerminalResize: handler((*Core).terminalResize),
		MethodTerminalClose:  handler((*Core).terminalClose),

		MethodRDPInput:     handler((*Core).rdpInput),
		MethodRDPClipboard: handler((*Core).rdpClipboardSet),

		MethodUpdateCheck:    handler((*Core).updateCheck),
		MethodUpdateDownload: handler((*Core).updateDownload),
		MethodUpdateCancel:   handler((*Core).updateCancel),
		MethodUpdateInstall:  handler((*Core).updateInstall),
		MethodUpdateCleanup:  handler((*Core).updateCleanup),
	}
}

// setLanguage switches the language of Go's texts and sends the live
// texts (states, transfers, sync rules) again in the new language.
func (c *Core) setLanguage(p SetLanguageParams) (any, error) {
	i18n.Set(p.Language)
	for _, s := range c.allSessions() {
		s.emitState()
		s.wakeTransfers()
		s.wakeSync()
	}
	return nil, nil
}

// ---------------------------------------------------------------- global instance

var global struct {
	mu   sync.Mutex
	core *Core
}

func current() *Core {
	global.mu.Lock()
	defer global.mu.Unlock()
	return global.core
}

// Init creates the global core from InitParams JSON (MSC_Init) and returns
// a Response with an InitResult. Later calls return the current state of
// the core created first.
func Init(params []byte) []byte {
	global.mu.Lock()
	defer global.mu.Unlock()
	if global.core != nil {
		return marshalResponse(global.core.InitResult(), nil)
	}
	p, err := decode[InitParams](params)
	if err != nil {
		return marshalResponse(nil, err)
	}
	c, err := NewCore(p)
	if err != nil {
		return marshalResponse(nil, err)
	}
	global.core = c
	return marshalResponse(c.InitResult(), nil)
}

// Call handles a Request JSON with the global core (MSC_Call).
func Call(request []byte) []byte {
	c := current()
	if c == nil {
		return marshalResponse(nil, &Error{Code: ErrCodeInvalid, Message: T("Çekirdek başlatılmadı (önce MSC_Init çağrılmalı).")})
	}
	return c.Call(request)
}

// NextEvents waits up to timeout for events of the global core
// (MSC_NextEvents) and returns them as a JSON array, "[]" on timeout.
func NextEvents(timeout time.Duration) []byte {
	c := current()
	if c == nil {
		time.Sleep(timeout)
		return []byte("[]")
	}
	return c.NextEvents(timeout)
}
