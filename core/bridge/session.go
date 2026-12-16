// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alptekinsunnetci/Portolan/core/config"
	"github.com/alptekinsunnetci/Portolan/core/humanize"
	"github.com/alptekinsunnetci/Portolan/core/remote"
	"github.com/alptekinsunnetci/Portolan/core/syncer"
	"github.com/alptekinsunnetci/Portolan/core/transfer"
)

// workersPerSession is how many top-level transfers one session runs at once.
const workersPerSession = 2

// Reconnect delays: reconnectBase after the first drop, doubling up to
// reconnectMax. Variables so that tests can shorten them.
var (
	reconnectBase = 2 * time.Second
	reconnectMax  = time.Minute
)

// session is one open connection with its transfer queue, sync rules and
// editor documents.
type session struct {
	c  *Core
	id string

	ctx    context.Context // canceled by close: stops workers, jobs and syncers
	cancel context.CancelFunc
	queue  *transfer.Queue

	mu          sync.Mutex
	profile     config.Profile // a copy; its SyncRules follow the store
	password    string         // kept in memory for reconnects
	passphrase  string
	rfs         remote.FS
	home        string
	state       string
	lastErr     string
	wantConn    bool // reconnect automatically when the connection drops
	closed      bool
	attempt     *connAttempt
	reconnectN  int
	reconnectAt time.Time
	waitGen     int // bumped to cancel a pending reconnect
	autoStarted bool
	rdpOpen     rdpOpenOptions // Remote Desktop: what the app said at session.open

	jobsMu sync.Mutex
	jobs   []*jobEntry

	syncMu  sync.Mutex
	syncers map[string]*syncer.Syncer // by rule ID

	promptMu sync.Mutex // prompts of a session come one at a time

	xferWake chan struct{}
	syncWake chan struct{}
}

// connAttempt is one connection attempt in progress.
type connAttempt struct {
	done   chan struct{}
	cancel context.CancelFunc
	err    *Error // set before done is closed

	// What the user answered to prompts during this attempt.
	hostKeyRejected atomic.Bool
	certRejected    atomic.Bool
	declined        atomic.Bool
}

func newSession(c *Core, id string, p config.Profile, password, passphrase string) *session {
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{
		c:          c,
		id:         id,
		ctx:        ctx,
		cancel:     cancel,
		queue:      transfer.NewQueue(),
		profile:    p,
		password:   password,
		passphrase: passphrase,
		state:      StateDisconnected,
		syncers:    map[string]*syncer.Syncer{},
		xferWake:   make(chan struct{}, 1),
		syncWake:   make(chan struct{}, 1),
	}
	s.queue.RunWorkers(ctx, workersPerSession, s.remote,
		func() transfer.Options { return transfer.Options{Log: s.logf} },
		s.jobFinished)
	go s.transferLoop()
	go s.syncLoop()
	s.wakeSync() // the rules, all stopped
	return s
}

// remote returns the live connection or nil.
func (s *session) remote() remote.FS {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rfs == nil {
		return nil
	}
	return s.rfs
}

// requireFS returns the live connection or ErrCodeNotConnected.
func (s *session) requireFS() (remote.FS, error) {
	if rfs := s.remote(); rfs != nil && !remote.IsClosed(rfs) {
		return rfs, nil
	}
	return nil, newError(ErrCodeNotConnected, T("Bu işlem için önce sunucuya bağlanın."))
}

func (s *session) profileID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.profile.ID
}

func (s *session) title() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.profile.DisplayName()
}

func (s *session) connected() bool { return s.remote() != nil }

// logf sends a line to the session's log. Safe from any goroutine.
func (s *session) logf(format string, args ...any) {
	if s.ctx.Err() != nil {
		return // closed: nobody shows it any more
	}
	s.c.emit(Event{Type: EventLog, SessionID: s.id,
		Log: &LogLine{Time: time.Now().Unix(), Text: fmt.Sprintf(format, args...)}})
}

// ---------------------------------------------------------------- state

func (s *session) stateLocked() SessionState {
	st := SessionState{State: s.state, Message: s.lastErr}
	switch s.state {
	case StateConnected:
		st.StateText = T("Bağlı")
	case StateConnecting:
		st.StateText = T("Bağlanıyor…")
	case StateReconnecting:
		if s.attempt != nil || s.reconnectAt.IsZero() {
			st.StateText = Tf("Yeniden bağlanıyor (%d. deneme)…", s.reconnectN)
		} else {
			left := max(int(time.Until(s.reconnectAt).Seconds()+0.5), 0)
			st.StateText = Tf("Bağlantı koptu — %d sn sonra yeniden denenecek", left)
		}
	default:
		st.State = StateDisconnected
		st.StateText = T("Bağlı değil")
		if s.lastErr != "" {
			st.StateText = Tf("Bağlı değil: %s", s.lastErr)
		}
	}
	return st
}

func (s *session) emitStateLocked() {
	st := s.stateLocked()
	s.c.emit(Event{Type: EventSession, SessionID: s.id, Session: &st})
	select {
	case s.xferWake <- struct{}{}: // queued jobs show whether they wait for the connection
	default:
	}
}

func (s *session) emitState() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.emitStateLocked()
	}
}

// info describes the session for Swift.
func (s *session) info() SessionInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.profile
	cfg := p.Config("", "")
	sub := cfg.User + "@" + cfg.Addr() + " · " + remote.ProtocolLabel(cfg.Protocol)
	switch cfg.Protocol {
	case remote.ProtoFTP:
		sub += " " + T("(şifresiz)")
	case remote.ProtoSFTP, remote.ProtoSSH:
		if cfg.AuthType == remote.AuthKey {
			sub += " · " + T("anahtar ile")
		}
	}
	info := SessionInfo{
		SessionID:     s.id,
		ProfileID:     p.ID,
		Title:         p.DisplayName(),
		Subtitle:      sub,
		Protocol:      cfg.Protocol,
		ProtocolLabel: remote.ProtocolLabel(cfg.Protocol),
		Home:          s.home,
		LocalDir:      p.LocalDir,
		RemoteDir:     p.RemoteDir,
	}
	if s.rfs != nil {
		caps := s.rfs.Caps()
		info.Caps = Caps{Chmod: caps.Chmod, Perms: caps.Perms, PreciseTimes: caps.PreciseTimes}
		info.ServerInfo = s.rfs.ServerInfo()
		if conn, ok := s.rfs.(*remote.RDPConn); ok {
			info.DesktopWidth, info.DesktopHeight = conn.DesktopSize()
		}
	}
	if info.LocalDir == "" {
		info.LocalDir, _ = os.UserHomeDir()
	}
	if info.RemoteDir == "" {
		info.RemoteDir = s.home
	}
	return info
}

// ---------------------------------------------------------------- connecting

func errCanceled() *Error { return newError(ErrCodeCanceled, T("iptal edildi")) }

// connect makes a connection attempt and waits for it. byUser is true for
// session.open and session.reconnect: a failure is returned to the caller
// and not retried automatically, as in netio.winSftpClient.
func (s *session) connect(byUser bool) *Error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errCanceled()
	}
	if byUser {
		s.wantConn = true
	}
	if s.rfs != nil && !remote.IsClosed(s.rfs) {
		s.mu.Unlock()
		return nil
	}
	if a := s.attempt; a != nil {
		// An automatic attempt is under way: its outcome is ours.
		s.mu.Unlock()
		<-a.done
		return a.err
	}
	s.stopReconnectLocked()
	if byUser {
		s.reconnectN = 0
	}
	ctx, cancel := context.WithCancel(s.ctx)
	a := &connAttempt{done: make(chan struct{}), cancel: cancel}
	s.attempt = a
	n := s.reconnectN
	if n > 0 {
		s.state = StateReconnecting
	} else {
		s.state = StateConnecting
	}
	s.lastErr = ""
	cfg := s.profile.Config(s.password, s.passphrase)
	if cfg.Protocol == remote.ProtoRDP {
		s.rdpOpen.apply(&cfg.RDP)
	}
	s.emitStateLocked()
	s.mu.Unlock()

	if n > 0 {
		s.logf(T("Yeniden bağlanılıyor (%d. deneme): %s@%s (%s)"), n, cfg.User, cfg.Addr(), remote.ProtocolLabel(cfg.Protocol))
	} else {
		s.logf(T("Bağlanılıyor: %s@%s (%s)"), cfg.User, cfg.Addr(), remote.ProtocolLabel(cfg.Protocol))
	}
	rfs, err := remote.Open(ctx, cfg, remote.DialOptions{
		HostKeyCallback:   remote.NewHostKeyCallback(func(info remote.HostKeyInfo) bool { return s.askHostKey(ctx, a, info) }),
		HostKeyAlgorithms: remote.KnownHostKeyAlgorithms(cfg.Addr()),
		KeyboardInteractive: func(name, instruction string, questions []string, echos []bool) ([]string, error) {
			return s.askChallenge(ctx, a, name, instruction, questions, echos)
		},
		CertDecider:  func(info remote.CertInfo) bool { return s.askCert(ctx, a, info) },
		RDPFrame:     s.rdpFrame,
		RDPClipboard: s.rdpClipboard,
	})
	var home string
	if err == nil && cfg.Protocol != remote.ProtoRDP {
		if home, _ = rfs.Getwd(); home == "" {
			home = "/"
		}
	}
	cancel()

	s.mu.Lock()
	s.attempt = nil
	if s.closed {
		s.mu.Unlock()
		if rfs != nil {
			go rfs.Close()
		}
		a.err = errCanceled()
		close(a.done)
		return a.err
	}
	if err != nil {
		a.err = s.connError(err, a)
		s.connectFailedLocked(a.err, byUser)
		s.mu.Unlock()
		close(a.done)
		return a.err
	}
	s.rfs = rfs
	s.home = home
	s.reconnectN = 0
	s.state = StateConnected
	s.lastErr = ""
	startAuto := !s.autoStarted
	s.autoStarted = true
	s.emitStateLocked()
	s.mu.Unlock()
	close(a.done)

	s.logf(T("Bağlandı. Sunucu: %s"), rfs.ServerInfo())
	if cfg.Protocol == remote.ProtoRDP {
		s.rdpFrame() // the desktop size is known now
	}
	go s.watch(rfs)
	s.queue.Notify()
	s.kickSyncers()
	if startAuto {
		s.startAutoSyncs()
	}
	return nil
}

// connError classifies a failed attempt.
func (s *session) connError(err error, a *connAttempt) *Error {
	switch {
	case a.declined.Load(), errors.Is(err, context.Canceled):
		return errCanceled()
	case a.hostKeyRejected.Load(), errors.Is(err, remote.ErrHostKeyRejected):
		return newError(ErrCodeHostKeyRejected, T("sunucu anahtarı reddedildi"))
	case a.certRejected.Load(), errors.Is(err, remote.ErrCertRejected):
		return newError(ErrCodeCertRejected, T("sunucu sertifikası reddedildi"))
	case errors.Is(err, remote.ErrPassphraseRequired), errors.Is(err, remote.ErrPassphraseWrong):
		return newError(ErrCodePassphraseRequired, err.Error())
	case remote.IsAuthError(err):
		return newError(ErrCodeAuth, friendlyConnError(err))
	}
	return newError(ErrCodeGeneric, friendlyConnError(err))
}

// connectFailedLocked records a failed attempt and decides about retrying.
func (s *session) connectFailedLocked(e *Error, byUser bool) {
	msg := e.Message
	s.logf(T("Bağlantı kurulamadı: %s"), msg)
	switch e.Code {
	case ErrCodeCanceled, ErrCodeHostKeyRejected, ErrCodeCertRejected, ErrCodeAuth, ErrCodePassphraseRequired:
		// Retrying cannot help.
		byUser = true
	}
	if e.Code == ErrCodeCanceled {
		msg = ""
	}
	s.lastErr = msg
	if byUser || !s.wantConn {
		s.wantConn = false
		s.state = StateDisconnected
		s.emitStateLocked()
		return
	}
	s.scheduleReconnectLocked()
}

// scheduleReconnectLocked retries with a growing delay (2 s ... 1 min) and
// sends the countdown every second meanwhile.
func (s *session) scheduleReconnectLocked() {
	s.stopReconnectLocked()
	s.reconnectN++
	delay := reconnectBase << min(s.reconnectN-1, 5)
	if delay > reconnectMax {
		delay = reconnectMax
	}
	s.reconnectAt = time.Now().Add(delay)
	s.state = StateReconnecting
	gen := s.waitGen
	s.logf(T("%s sonra yeniden bağlanılacak."), humanize.Duration(delay))
	s.emitStateLocked()
	go s.reconnectWait(gen, s.reconnectAt)
}

func (s *session) reconnectWait(gen int, at time.Time) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	due := time.NewTimer(time.Until(at))
	defer due.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-tick.C:
			s.mu.Lock()
			if s.waitGen != gen {
				s.mu.Unlock()
				return
			}
			s.emitStateLocked()
			s.mu.Unlock()
		case <-due.C:
			s.mu.Lock()
			ok := s.waitGen == gen && s.wantConn && !s.closed && s.rfs == nil && s.attempt == nil
			s.mu.Unlock()
			if ok {
				s.connect(false)
			}
			return
		}
	}
}

func (s *session) stopReconnectLocked() {
	s.waitGen++
	s.reconnectAt = time.Time{}
}

// watch notices a dropped connection.
func (s *session) watch(rfs remote.FS) {
	<-rfs.Done()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rfs != rfs || s.closed {
		return
	}
	s.rfs = nil
	if conn, ok := rfs.(*remote.RDPConn); ok && s.wantConn {
		// The server may have said why it ended the session. After a logoff
		// or another login taking it over, connecting again would be wrong.
		if text, final := conn.EndReason(); text != "" {
			s.logf("%s", text)
			s.lastErr = text
			if final {
				s.wantConn = false
				s.state = StateDisconnected
				s.emitStateLocked()
			} else {
				s.scheduleReconnectLocked()
			}
			return
		}
	}
	if s.wantConn {
		s.logf("%s", T("Bağlantı beklenmedik biçimde koptu."))
		s.lastErr = T("bağlantı koptu")
		s.scheduleReconnectLocked()
		return
	}
	s.logf("%s", T("Bağlantı kapatıldı."))
	s.state = StateDisconnected
	s.lastErr = ""
	s.emitStateLocked()
}

// disconnect drops the connection (or the attempt) and stops reconnecting.
func (s *session) disconnect() {
	s.mu.Lock()
	s.wantConn = false
	waiting := s.state == StateReconnecting && s.attempt == nil && !s.reconnectAt.IsZero()
	s.stopReconnectLocked()
	a := s.attempt
	rfs := s.rfs
	s.rfs = nil
	if a == nil {
		s.state = StateDisconnected
		s.lastErr = ""
		s.emitStateLocked()
	}
	s.mu.Unlock()
	if a != nil {
		a.cancel()
		<-a.done
	}
	if rfs != nil {
		go rfs.Close() // never wait for the network
		s.logf("%s", T("Bağlantı kapatıldı."))
	}
	if waiting {
		s.logf("%s", T("Yeniden bağlanma durduruldu."))
	}
	s.wakeTransfers()
}

// close tears the session down: connection, attempt, prompts, jobs and syncers.
func (s *session) close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.wantConn = false
	s.stopReconnectLocked()
	a := s.attempt
	rfs := s.rfs
	s.rfs = nil
	s.mu.Unlock()
	if a != nil {
		a.cancel()
	}
	s.stopAllSyncers()
	s.cancel() // stops the workers and cancels every job and open prompt
	if rfs != nil {
		go rfs.Close()
	}
}

func friendlyConnError(err error) string {
	msg := err.Error()
	switch {
	case remote.IsAuthError(err):
		return T("kimlik doğrulama başarısız (kullanıcı adı, parola veya anahtar hatalı)")
	case errors.Is(err, remote.ErrFTPTimeout), strings.Contains(msg, "i/o timeout"):
		return T("zaman aşımı: sunucuya ulaşılamadı")
	case strings.Contains(msg, "actively refused"), strings.Contains(msg, "connection refused"):
		return T("bağlantı reddedildi (port kapalı olabilir)")
	case strings.Contains(msg, "no such host"):
		return T("sunucu adı çözümlenemedi")
	case errors.Is(err, remote.ErrHostKeyRejected):
		return T("sunucu anahtarı reddedildi")
	case errors.Is(err, remote.ErrCertRejected):
		return T("sunucu sertifikası reddedildi")
	case strings.Contains(msg, "first record does not look like a TLS handshake"),
		strings.Contains(msg, "tls: "):
		return Tf("TLS hatası (sunucu bu FTPS türünü desteklemiyor olabilir; diğer FTPS seçeneğini deneyin): %s", msg)
	}
	return msg
}

// ---------------------------------------------------------------- methods

func (c *Core) session(id string) (*session, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.sessions[id]; s != nil {
		return s, nil
	}
	return nil, newError(ErrCodeNotFound, T("Oturum bulunamadı."))
}

func (c *Core) allSessions() []*session {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]*session, 0, len(c.sessions))
	for _, s := range c.sessions {
		out = append(out, s)
	}
	return out
}

func (c *Core) sessionOpen(p OpenParams) (any, error) {
	if p.SessionID == "" {
		return nil, newError(ErrCodeInvalid, Tf("Geçersiz parametreler: %v", "sessionId"))
	}
	prof, err := c.profile(p.ProfileID)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.down {
		c.mu.Unlock()
		return nil, errCanceled()
	}
	s := c.sessions[p.SessionID]
	isNew := s == nil
	if isNew {
		s = newSession(c, p.SessionID, prof, p.Password, p.Passphrase)
		c.sessions[p.SessionID] = s
	}
	c.mu.Unlock()
	s.mu.Lock()
	if !isNew {
		// Opened again, e.g. with a new password after ErrCodeAuth on
		// session.reconnect: use the new secrets and connect.
		s.password, s.passphrase = p.Password, p.Passphrase
	}
	s.rdpOpen = rdpOpenOptions{width: p.DesktopWidth, height: p.DesktopHeight,
		keyboardSource: p.KeyboardSource, keyboardISO: p.KeyboardISO}
	s.mu.Unlock()

	if e := s.connect(true); e != nil {
		if isNew {
			// A session that never connected is not kept: Swift asks for the
			// secret (ErrCodeAuth, ErrCodePassphraseRequired) and opens a new
			// one, or shows the error.
			c.removeSession(s.id)
		}
		return nil, e
	}
	return s.info(), nil
}

func (c *Core) removeSession(id string) {
	c.mu.Lock()
	s := c.sessions[id]
	delete(c.sessions, id)
	for docID, d := range c.docs {
		if d.sessionID == id {
			delete(c.docs, docID)
		}
	}
	var terms []*terminal
	for termID, t := range c.terms {
		if t.sessionID == id {
			delete(c.terms, termID)
			terms = append(terms, t)
		}
	}
	c.mu.Unlock()
	for _, t := range terms {
		t.close()
	}
	if s != nil {
		s.close()
	}
}

func (c *Core) sessionClose(p SessionParams) (any, error) {
	if _, err := c.session(p.SessionID); err != nil {
		return nil, err
	}
	c.removeSession(p.SessionID)
	return nil, nil
}

func (c *Core) sessionDisconnect(p SessionParams) (any, error) {
	s, err := c.session(p.SessionID)
	if err != nil {
		return nil, err
	}
	s.disconnect()
	return nil, nil
}

func (c *Core) sessionReconnect(p SessionParams) (any, error) {
	s, err := c.session(p.SessionID)
	if err != nil {
		return nil, err
	}
	if e := s.connect(true); e != nil {
		return nil, e
	}
	return s.info(), nil
}
