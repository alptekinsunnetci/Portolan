// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import "bytes"

// SendKeys forwards keyboard events to the target as a slow-path Client Input
// Event PDU (PDUTYPE2_INPUT). Scancode and Unicode events are both supported.
func (c *Client) SendKeys(events []KeyEvent) error {
	if len(events) == 0 {
		return nil
	}
	var inner bytes.Buffer
	writeU16(&inner, uint16(len(events)))
	writeU16(&inner, 0) // pad2octets
	for _, k := range events {
		writeU32(&inner, 0) // eventTime
		flags := uint16(0)
		if !k.Down {
			flags |= kbdFlagsRelease
		}
		if k.IsUnicode {
			writeU16(&inner, inputEventUnicode)
			writeU16(&inner, flags)
			writeU16(&inner, uint16(k.Unicode))
		} else {
			if k.Extended {
				flags |= kbdFlagsExtended
			}
			writeU16(&inner, inputEventScancode)
			writeU16(&inner, flags)
			writeU16(&inner, k.ScanCode)
		}
		writeU16(&inner, 0) // pad
	}
	return c.sendShare(dataPDU(c.shareID, c.userChannelID, pduType2Input, inner.Bytes()))
}

// SendMouse forwards pointer events to the target.
func (c *Client) SendMouse(events []MouseEvent) error {
	if len(events) == 0 {
		return nil
	}
	var inner bytes.Buffer
	writeU16(&inner, uint16(len(events)))
	writeU16(&inner, 0) // pad2octets
	for _, m := range events {
		writeU32(&inner, 0) // eventTime
		if m.Extended {
			writeU16(&inner, inputEventMouseX)
		} else {
			writeU16(&inner, inputEventMouse)
		}
		writeU16(&inner, m.Flags)
		writeU16(&inner, m.X)
		writeU16(&inner, m.Y)
	}
	return c.sendShare(dataPDU(c.shareID, c.userChannelID, pduType2Input, inner.Bytes()))
}

// SendSync tells the server the state of the toggle keys (SyncCapsLock and
// friends), so its Caps Lock and Num Lock follow the local keyboard. Send it
// after connecting and whenever the desktop gets the keyboard focus.
func (c *Client) SendSync(toggles uint32) error {
	var inner bytes.Buffer
	writeU16(&inner, 1) // numEvents
	writeU16(&inner, 0) // pad2octets
	writeU32(&inner, 0) // eventTime
	writeU16(&inner, inputEventSync)
	writeU16(&inner, 0) // pad2Octets
	writeU32(&inner, toggles)
	return c.sendShare(dataPDU(c.shareID, c.userChannelID, pduType2Input, inner.Bytes()))
}
