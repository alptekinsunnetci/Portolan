// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"errors"

	"github.com/alptekinsunnetci/Portolan/core/rdp"
	"github.com/alptekinsunnetci/Portolan/core/remote"
)

// REMOTE DESKTOP sessions.
//
// The desktop picture does not travel as JSON: an "rdpFrame" event says it
// changed, and Swift copies it with MSC_RDPFrame (RDPFrame) into a buffer of
// its own. Keyboard and mouse go the other way with rdp.input.

// rdpOpenOptions is what the app said about the Mac at session.open; it is
// kept for reconnecting.
type rdpOpenOptions struct {
	width, height  int    // view size in points
	keyboardSource string // macOS input source ID
	keyboardISO    bool
}

// apply fills in what the profile leaves open: the desktop size (the view's)
// and the keyboard layout (the Mac's).
func (o rdpOpenOptions) apply(set *remote.RDPSettings) {
	if set.Width == 0 || set.Height == 0 {
		set.Width, set.Height = o.width, o.height
	}
	if set.KeyboardLayout == 0 {
		set.KeyboardLayout = rdp.KeyboardLayoutForMac(o.keyboardSource)
	}
	set.KeyboardISO = o.keyboardISO
}

// rdpFrame tells Swift that the desktop picture changed. RDPConn calls it at
// most ~60 times a second; waiting events merge in the queue.
func (s *session) rdpFrame() {
	if s.ctx.Err() == nil {
		s.c.emit(Event{Type: EventRDPFrame, SessionID: s.id})
	}
}

// rdpClipboard hands text copied on the remote desktop to Swift.
func (s *session) rdpClipboard(text string) {
	if s.ctx.Err() == nil && text != "" {
		s.c.emit(Event{Type: EventRDPClipboard, SessionID: s.id, Text: text})
	}
}

// rdpConn returns the live Remote Desktop connection of a session.
func (c *Core) rdpConn(sessionID string) (*remote.RDPConn, error) {
	s, err := c.session(sessionID)
	if err != nil {
		return nil, err
	}
	rfs, err := s.requireFS()
	if err != nil {
		return nil, err
	}
	conn, ok := rfs.(*remote.RDPConn)
	if !ok {
		return nil, newError(ErrCodeInvalid, T("Bu bir Uzak Masaüstü oturumu değil."))
	}
	return conn, nil
}

// maxRDPInputBatch bounds one rdp.input call.
const maxRDPInputBatch = 1024

func rdpInputIn(in RDPInput) (remote.RDPInput, error) {
	ev := remote.RDPInput{Kind: in.Kind, KeyCode: in.KeyCode, Down: in.Down, Button: in.Button,
		X: in.X, Y: in.Y, Delta: in.Delta, Toggles: in.Toggles}
	switch in.Kind {
	case RDPKey:
		if in.KeyCode < 0 || in.KeyCode > 0xFF {
			return ev, errors.New("keyCode")
		}
	case RDPDown, RDPUp:
		switch in.Button {
		case RDPButtonLeft, RDPButtonRight, RDPButtonMiddle:
		default:
			return ev, errors.New("button")
		}
	case RDPMove, RDPWheel, RDPHWheel, RDPSync, RDPCtrlAltDel, RDPWindowsKey:
	default:
		return ev, errors.New("kind")
	}
	return ev, nil
}

func (c *Core) rdpInput(p RDPInputParams) (any, error) {
	if len(p.Events) > maxRDPInputBatch {
		return nil, newError(ErrCodeInvalid, Tf("Geçersiz parametreler: %v", "events"))
	}
	events := make([]remote.RDPInput, 0, len(p.Events))
	for _, in := range p.Events {
		ev, err := rdpInputIn(in)
		if err != nil {
			return nil, newError(ErrCodeInvalid, Tf("Geçersiz parametreler: %v", err))
		}
		events = append(events, ev)
	}
	conn, err := c.rdpConn(p.SessionID)
	if err != nil {
		return nil, err
	}
	if err := conn.Input(events); err != nil {
		// The connection broke while sending; watch reconnects.
		return nil, newError(ErrCodeNotConnected, T("Bu işlem için önce sunucuya bağlanın."))
	}
	return nil, nil
}

// maxRDPClipboard is the most text offered to the remote desktop at once.
const maxRDPClipboard = 1 << 20

func (c *Core) rdpClipboardSet(p RDPClipboardParams) (any, error) {
	if len(p.Text) > maxRDPClipboard {
		return nil, newError(ErrCodeTooLarge, T("Pano metni Uzak Masaüstü'ne göndermek için çok büyük."))
	}
	conn, err := c.rdpConn(p.SessionID)
	if err != nil {
		return nil, err
	}
	if err := conn.SetClipboard(p.Text); err != nil {
		return nil, newError(ErrCodeNotConnected, T("Bu işlem için önce sunucuya bağlanın."))
	}
	return nil, nil
}

// RDPFrame statuses.
const (
	RDPFrameNone     = 0  // no picture: unknown session, not connected, not Remote Desktop
	RDPFrameCopied   = 1  // dst holds width×height×4 bytes
	RDPFrameTooSmall = -1 // dst is smaller than width×height×4; nothing copied
)

// RDPFrame copies the desktop picture of a Remote Desktop session into dst
// (MSC_RDPFrame): width×height pixels of 4 bytes, B G R A (A is 255), rows
// top-down with no padding. The size comes back with every status but
// RDPFrameNone, so a too small buffer can be grown and the call repeated.
func RDPFrame(sessionID string, dst []byte) (width, height, status int) {
	c := current()
	if c == nil {
		return 0, 0, RDPFrameNone
	}
	return c.rdpFrameCopy(sessionID, dst)
}

func (c *Core) rdpFrameCopy(sessionID string, dst []byte) (width, height, status int) {
	conn, err := c.rdpConn(sessionID)
	if err != nil {
		return 0, 0, RDPFrameNone
	}
	w, h, ok := conn.CopyFrame(dst)
	if !ok {
		return w, h, RDPFrameTooSmall
	}
	return w, h, RDPFrameCopied
}
