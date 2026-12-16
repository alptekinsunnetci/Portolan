// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"bytes"
	"sync"
	"time"

	"github.com/alptekinsunnetci/macSFTPClient/core/remote"
)

// terminal is an interactive shell on the SSH connection of a session.
type terminal struct {
	id        string
	sessionID string
	shell     *remote.Shell
	connDone  <-chan struct{} // the session's connection is gone

	done      chan struct{} // closed by close: nobody wants the output any more
	closeOnce sync.Once
}

// close ends the shell without an event (Swift closed the terminal, or the
// session went away).
func (t *terminal) close() {
	t.closeOnce.Do(func() {
		close(t.done)
		t.shell.Close()
	})
}

func (t *terminal) closed() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

func (c *Core) terminal(id string) (*terminal, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t := c.terms[id]; t != nil {
		return t, nil
	}
	return nil, newError(ErrCodeNotFound, T("Terminal bulunamadı."))
}

func (c *Core) terminalOpen(p TerminalOpenParams) (any, error) {
	if p.TerminalID == "" {
		return nil, newError(ErrCodeInvalid, Tf("Geçersiz parametreler: %v", "terminalId"))
	}
	s, err := c.session(p.SessionID)
	if err != nil {
		return nil, err
	}
	rfs, err := s.requireFS()
	if err != nil {
		return nil, err
	}
	host, ok := rfs.(remote.ShellHost)
	if !ok {
		return nil, newError(ErrCodeInvalid, T("Terminal yalnızca SFTP ve SSH bağlantılarında açılabilir."))
	}
	c.mu.Lock()
	_, exists := c.terms[p.TerminalID]
	c.mu.Unlock()
	if exists {
		return nil, newError(ErrCodeExists, T("Bu terminal zaten açık."))
	}

	shell, err := host.OpenShell(p.Cols, p.Rows)
	if err != nil {
		s.logf(T("Terminal açılamadı: %v"), err)
		return nil, newError(ErrCodeGeneric, Tf("Terminal açılamadı: %v", err))
	}
	t := &terminal{id: p.TerminalID, sessionID: s.id, shell: shell, connDone: rfs.Done(), done: make(chan struct{})}

	c.mu.Lock()
	_, stillOpen := c.sessions[s.id]
	if c.down || !stillOpen || c.terms[t.id] != nil {
		c.mu.Unlock()
		shell.Close()
		return nil, errCanceled()
	}
	c.terms[t.id] = t
	c.mu.Unlock()

	s.logf("%s", T("Terminal açıldı."))
	go c.pumpTerminal(s, t)

	s.mu.Lock()
	cfg := s.profile.Config("", "")
	s.mu.Unlock()
	return TerminalInfo{TerminalID: t.id, Title: cfg.User + "@" + cfg.Host}, nil
}

// pumpTerminal sends the shell's output as events until it ends.
func (c *Core) pumpTerminal(s *session, t *terminal) {
	buf := make([]byte, 32<<10)
	for {
		n, err := t.shell.Read(buf)
		if n > 0 {
			if !c.events.waitTerminalRoom(t.id, t.done) {
				break
			}
			c.emit(Event{Type: EventTerminalOutput, SessionID: t.sessionID,
				Terminal: &TerminalEvent{TerminalID: t.id, Data: bytes.Clone(buf[:n])}})
		}
		if err != nil {
			break
		}
	}

	c.mu.Lock()
	if c.terms[t.id] == t {
		delete(c.terms, t.id)
	}
	c.mu.Unlock()
	if t.closed() {
		return // closed by Swift: it no longer shows the terminal
	}
	t.close()

	var text string
	if code, ok := t.shell.ExitStatus(); ok {
		if code == 0 {
			text = T("Oturum sona erdi.")
		} else {
			text = Tf("Oturum sona erdi (çıkış kodu %d).", code)
		}
	} else {
		// No exit status: the shell was killed, or the connection is gone
		// (its end may be noticed a moment after the channel's).
		select {
		case <-t.connDone:
			text = T("Bağlantı kesildi.")
		case <-time.After(500 * time.Millisecond):
			text = T("Oturum sona erdi.")
		}
	}
	s.logf(T("Terminal kapandı: %s"), text)
	c.emit(Event{Type: EventTerminalClosed, SessionID: t.sessionID,
		Terminal: &TerminalEvent{TerminalID: t.id, Text: text}})
}

func (c *Core) terminalWrite(p TerminalWriteParams) (any, error) {
	t, err := c.terminal(p.TerminalID)
	if err != nil {
		return nil, err
	}
	if len(p.Data) == 0 {
		return nil, nil
	}
	if _, err := t.shell.Write(p.Data); err != nil {
		if t.closed() {
			return nil, newError(ErrCodeNotFound, T("Terminal bulunamadı."))
		}
		return nil, newError(ErrCodeNotConnected, Tf("Terminale yazılamadı: %v", err))
	}
	return nil, nil
}

func (c *Core) terminalResize(p TerminalResizeParams) (any, error) {
	t, err := c.terminal(p.TerminalID)
	if err != nil {
		return nil, err
	}
	// A shell that is ending cannot be resized; that is not worth an error.
	t.shell.Resize(p.Cols, p.Rows)
	return nil, nil
}

func (c *Core) terminalClose(p TerminalParams) (any, error) {
	c.mu.Lock()
	t := c.terms[p.TerminalID]
	delete(c.terms, p.TerminalID)
	c.mu.Unlock()
	if t != nil {
		t.close()
	}
	return nil, nil
}
