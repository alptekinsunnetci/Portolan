// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"errors"
)

// Slow-path input event message types (MS-RDPBCGR 2.2.8.1.1.3.1.1).
const (
	inputEventSync     = 0x0000
	inputEventScancode = 0x0004
	inputEventUnicode  = 0x0005
	inputEventMouse    = 0x8001
	inputEventMouseX   = 0x8002
)

// Keyboard device flags.
const (
	kbdFlagsRelease  = 0x8000
	kbdFlagsExtended = 0x0100
)

// ErrClientGone signals that the client closed the connection.
var ErrClientGone = errors.New("rdp: client disconnected")

// ErrResized signals that the client changed the desktop size (Display Control /
// rotation) and the session was reactivated at the new size. Callers should
// rebuild their framebuffer from Width()/Height() and re-render.
var ErrResized = errors.New("rdp: desktop resized")

// KeyEvent is a decoded keyboard event. Exactly one of ScanCode/Unicode is
// meaningful depending on Unicode.
type KeyEvent struct {
	Down      bool
	Extended  bool
	ScanCode  uint16 // PC/XT set 1 scancode (Unicode == false)
	Unicode   rune   // UTF-16 code unit (Unicode == true)
	IsUnicode bool
}

// MouseEvent is a decoded pointer event (forwarded to the relay target).
type MouseEvent struct {
	Flags    uint16 // pointerFlags / pointerXFlags
	X, Y     uint16
	Extended bool // INPUT_EVENT_MOUSEX (extended buttons)
}
