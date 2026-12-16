// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"encoding/binary"
	"strings"
	"sync"
	"unicode/utf16"
)

// CLIENT-SIDE CLIPBOARD REDIRECTION (MS-RDPECLIP) over the static "cliprdr"
// virtual channel, text only.
//
// Remote → local: when the server announces a Format List with text, the
// client answers it and asks for the text straight away (Format Data
// Request); the answer is handed to ClientConfig.OnClipboard, which puts it
// on the Mac's pasteboard. Asking eagerly keeps the app's side simple: the
// pasteboard always holds plain text, never a promise that needs the session
// to stay up.
//
// Local → remote: SetClipboardText offers text with a Format List; the server
// asks for it (Format Data Request) when something on the remote side pastes.

// CLIPRDR PDU message types (CLIPRDR_HEADER.msgType).
const (
	cbMonitorReady       = 0x0001
	cbFormatList         = 0x0002
	cbFormatListResponse = 0x0003
	cbFormatDataRequest  = 0x0004
	cbFormatDataResponse = 0x0005
	cbClipCaps           = 0x0007
)

// CLIPRDR message flags (CLIPRDR_HEADER.msgFlags).
const (
	cbResponseOK   = 0x0001
	cbResponseFail = 0x0002
)

// Standard clipboard format ids this client understands.
const (
	cfText        = 1  // CF_TEXT (ANSI)
	cfUnicodeText = 13 // CF_UNICODETEXT (UTF-16LE)
)

// CHANNEL_PDU_HEADER flags: a single-chunk PDU is FIRST|LAST.
const (
	chanFlagFirst = 0x00000001
	chanFlagLast  = 0x00000002
)

// maxClipboardText bounds the text offered to or taken from the server
// (characters). Larger copies are cut rather than refused.
const maxClipboardText = 1 << 20

// clipClient is the clipboard state of one connection. handle runs on the
// connection's reader goroutine; setText on the caller's.
type clipClient struct {
	write func(pdu []byte) error // frames one CLIPRDR PDU on the channel
	got   func(text string)      // remote text arrived (may be nil)
	reasm chanReasm

	mu      sync.Mutex
	ready   bool   // the server sent Monitor Ready
	outText string // what this client offers the server
	offered bool   // outText was announced since the last Monitor Ready
	textFmt uint32 // the text format the server announced last
}

// handle consumes one CHANNEL_PDU_HEADER-framed chunk of cliprdr data.
func (c *clipClient) handle(raw []byte) {
	pdu, ok := c.reasm.feed(raw)
	if !ok {
		return
	}
	c.process(pdu)
}

func (c *clipClient) process(pdu []byte) {
	if len(pdu) < 8 {
		return
	}
	msgType := binary.LittleEndian.Uint16(pdu[0:2])
	msgFlags := binary.LittleEndian.Uint16(pdu[2:4])
	dataLen := binary.LittleEndian.Uint32(pdu[4:8])
	data := pdu[8:]
	if int(dataLen) <= len(data) {
		data = data[:dataLen]
	}
	switch msgType {
	case cbMonitorReady:
		// The client speaks next: its capabilities, then the formats it
		// has (MS-RDPECLIP 1.3.2.1). An empty list is a valid answer.
		_ = c.send(cbClipCaps, 0, clipCaps())
		c.mu.Lock()
		c.ready = true
		text := c.outText
		c.offered = text != ""
		c.mu.Unlock()
		if text != "" {
			_ = c.send(cbFormatList, 0, textFormatList())
		} else {
			_ = c.send(cbFormatList, 0, nil)
		}
	case cbFormatList:
		has, format := detectTextFormat(data)
		_ = c.send(cbFormatListResponse, cbResponseOK, nil)
		// The remote side owns the clipboard now: what this client offered
		// before is no longer current.
		c.mu.Lock()
		c.offered = false
		c.textFmt = format
		c.mu.Unlock()
		if has {
			_ = c.send(cbFormatDataRequest, 0, u32le(format))
		}
	case cbFormatDataResponse:
		if msgFlags&cbResponseOK == 0 || c.got == nil {
			return
		}
		c.mu.Lock()
		format := c.textFmt
		c.mu.Unlock()
		if text := decodeClipText(data, format); text != "" {
			c.got(text)
		}
	case cbFormatDataRequest:
		c.mu.Lock()
		text := c.outText
		c.mu.Unlock()
		format := uint32(cfUnicodeText)
		if len(data) >= 4 {
			format = binary.LittleEndian.Uint32(data[0:4])
		}
		switch {
		case text == "":
			_ = c.send(cbFormatDataResponse, cbResponseFail, nil)
		case format == cfText:
			_ = c.send(cbFormatDataResponse, cbResponseOK, append([]byte(text), 0))
		default:
			_ = c.send(cbFormatDataResponse, cbResponseOK, encodeClipUnicode(text))
		}
	}
}

// setText offers text to the server. Before the channel is ready it is kept
// and offered at Monitor Ready. The same text is not announced twice.
func (c *clipClient) setText(text string) error {
	text = clipLimit(text)
	c.mu.Lock()
	if text == c.outText && c.offered {
		c.mu.Unlock()
		return nil
	}
	c.outText = text
	ready := c.ready
	c.offered = ready && text != ""
	c.mu.Unlock()
	if !ready || text == "" {
		return nil
	}
	return c.send(cbFormatList, 0, textFormatList())
}

// send frames one CLIPRDR PDU.
func (c *clipClient) send(msgType, msgFlags uint16, data []byte) error {
	var pdu bytes.Buffer
	writeU16(&pdu, msgType)
	writeU16(&pdu, msgFlags)
	writeU32(&pdu, uint32(len(data)))
	pdu.Write(data)
	return c.write(pdu.Bytes())
}

// clipLimit cuts text to maxClipboardText characters.
func clipLimit(s string) string {
	n := 0
	for i := range s {
		if n == maxClipboardText {
			return s[:i]
		}
		n++
	}
	return s
}

// textFormatList is a short-format Format List with CF_UNICODETEXT only.
func textFormatList() []byte {
	rec := make([]byte, 36)
	binary.LittleEndian.PutUint32(rec[0:4], cfUnicodeText)
	return rec
}

// channelChunkLen is the data carried per outbound static-channel chunk: the
// protocol's CHANNEL_CHUNK_LENGTH, which every server accepts.
const channelChunkLen = 1600

// channelChunks splits one virtual channel PDU into CHANNEL_PDU_HEADER-framed
// chunks of at most size data bytes: each header carries the PDU's TOTAL
// length, the first is flagged FIRST and the last LAST (one chunk is both).
func channelChunks(pdu []byte, size int) [][]byte {
	total := len(pdu)
	var out [][]byte
	for off := 0; ; {
		end := min(off+size, total)
		flags := uint32(0)
		if off == 0 {
			flags |= chanFlagFirst
		}
		if end == total {
			flags |= chanFlagLast
		}
		var b bytes.Buffer
		writeU32(&b, uint32(total))
		writeU32(&b, flags)
		b.Write(pdu[off:end])
		out = append(out, b.Bytes())
		if off = end; off >= total {
			return out
		}
	}
}

// clipCaps is the Clipboard Capabilities PDU body: one General capability
// set, version 2, no special flags (short format names, no files).
func clipCaps() []byte {
	var b bytes.Buffer
	writeU16(&b, 1)  // cCapabilitiesSets
	writeU16(&b, 0)  // pad2octets
	writeU16(&b, 1)  // capabilitySetType = CB_CAPSTYPE_GENERAL
	writeU16(&b, 12) // lengthCapability
	writeU32(&b, 2)  // version = CB_CAPS_VERSION_2
	writeU32(&b, 0)  // generalFlags
	return b.Bytes()
}

// detectTextFormat scans a Format List for a text format, preferring
// CF_UNICODETEXT. It handles both short-format (fixed 36-byte records) and
// long-format (id + null-terminated UTF-16 name) lists.
func detectTextFormat(data []byte) (bool, uint32) {
	best := uint32(0)
	consider := func(id uint32) {
		if id == cfUnicodeText {
			best = cfUnicodeText
		} else if id == cfText && best == 0 {
			best = cfText
		}
	}
	if len(data) >= 36 && len(data)%36 == 0 {
		for i := 0; i+4 <= len(data); i += 36 {
			consider(binary.LittleEndian.Uint32(data[i:]))
			if best == cfUnicodeText {
				break
			}
		}
	} else {
		for i := 0; i+4 <= len(data); {
			id := binary.LittleEndian.Uint32(data[i:])
			i += 4
			for i+1 < len(data) { // skip the UTF-16 null-terminated name
				u := binary.LittleEndian.Uint16(data[i:])
				i += 2
				if u == 0 {
					break
				}
			}
			consider(id)
			if best == cfUnicodeText {
				break
			}
		}
	}
	return best != 0, best
}

// decodeClipText turns Format Data Response bytes into a plain string with
// "\n" line breaks. Trailing NULs and stray control characters are dropped.
func decodeClipText(data []byte, format uint32) string {
	var s string
	if format == cfUnicodeText {
		u16 := make([]uint16, 0, len(data)/2)
		for i := 0; i+1 < len(data); i += 2 {
			u16 = append(u16, binary.LittleEndian.Uint16(data[i:]))
		}
		s = string(utf16.Decode(u16))
	} else {
		s = string(data)
	}
	if i := strings.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var b strings.Builder
	for _, r := range s {
		if r == '\t' || r == '\n' || r >= 0x20 {
			b.WriteRune(r)
		}
	}
	return clipLimit(b.String())
}

// encodeClipUnicode encodes s as CF_UNICODETEXT (UTF-16LE, CRLF line breaks,
// NUL terminated), the way Windows programs expect clipboard text.
func encodeClipUnicode(s string) []byte {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
	u16 := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(u16)*2+2)
	for _, u := range u16 {
		b = append(b, byte(u), byte(u>>8))
	}
	return append(b, 0, 0)
}

// u32le encodes a uint32 little-endian (Format Data Request body).
func u32le(v uint32) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, v)
	return b
}
