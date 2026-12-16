// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

type clipPDU struct {
	typ, flags uint16
	data       []byte
}

func parseClipPDU(t *testing.T, b []byte) clipPDU {
	t.Helper()
	if len(b) < 8 {
		t.Fatalf("short pdu % x", b)
	}
	n := binary.LittleEndian.Uint32(b[4:8])
	if int(n) != len(b)-8 {
		t.Fatalf("pdu length %d, body %d", n, len(b)-8)
	}
	return clipPDU{binary.LittleEndian.Uint16(b[0:2]), binary.LittleEndian.Uint16(b[2:4]), b[8:]}
}

// fromServer frames a PDU as one channel chunk.
func fromServer(typ, flags uint16, data []byte) []byte {
	var b bytes.Buffer
	writeU16(&b, typ)
	writeU16(&b, flags)
	writeU32(&b, uint32(len(data)))
	b.Write(data)
	return channelChunks(b.Bytes(), channelChunkLen)[0]
}

func TestClipboardBothWays(t *testing.T) {
	var sent []clipPDU
	var got []string
	c := &clipClient{
		write: func(p []byte) error { sent = append(sent, parseClipPDU(t, p)); return nil },
		got:   func(s string) { got = append(got, s) },
	}
	// Text set before the channel is ready waits for Monitor Ready.
	if err := c.setText("önce"); err != nil || len(sent) != 0 {
		t.Fatalf("before ready: %v, %d sent", err, len(sent))
	}
	c.handle(fromServer(cbMonitorReady, 0, nil))
	if len(sent) != 2 || sent[0].typ != cbClipCaps || sent[1].typ != cbFormatList || len(sent[1].data) != 36 {
		t.Fatalf("monitor ready answer: %+v", sent)
	}

	// The server pastes: it asks for the data.
	sent = nil
	c.handle(fromServer(cbFormatDataRequest, 0, u32le(cfUnicodeText)))
	if len(sent) != 1 || sent[0].typ != cbFormatDataResponse || sent[0].flags != cbResponseOK ||
		decodeClipText(sent[0].data, cfUnicodeText) != "önce" {
		t.Fatalf("data response: %+v", sent)
	}
	// The same text is not announced twice; new text is.
	sent = nil
	_ = c.setText("önce")
	_ = c.setText("satır 1\nsatır 2")
	if len(sent) != 1 || sent[0].typ != cbFormatList {
		t.Fatalf("set text: %+v", sent)
	}
	sent = nil
	c.handle(fromServer(cbFormatDataRequest, 0, u32le(cfUnicodeText)))
	if !bytes.Contains(sent[0].data, encodeClipUnicode("1\r\nsat")[:10]) {
		t.Fatalf("line breaks not CRLF: % x", sent[0].data)
	}

	// The server copies: a format list with text makes the client ask for it
	// at once, and the answer reaches the app with "\n" line breaks.
	sent = nil
	list := make([]byte, 72)
	binary.LittleEndian.PutUint32(list[0:], 0xC0FF) // a registered format
	binary.LittleEndian.PutUint32(list[36:], cfUnicodeText)
	c.handle(fromServer(cbFormatList, 0, list))
	if len(sent) != 2 || sent[0].typ != cbFormatListResponse || sent[1].typ != cbFormatDataRequest ||
		binary.LittleEndian.Uint32(sent[1].data) != cfUnicodeText {
		t.Fatalf("format list answer: %+v", sent)
	}
	c.handle(fromServer(cbFormatDataResponse, cbResponseOK, encodeClipUnicode("uzak\r\nmetin\x01")))
	if len(got) != 1 || got[0] != "uzak\nmetin" {
		t.Fatalf("remote text: %q", got)
	}
	// A failed response hands nothing over.
	c.handle(fromServer(cbFormatDataResponse, cbResponseFail, nil))
	if len(got) != 1 {
		t.Fatalf("failed response delivered: %q", got)
	}
}

func TestClipboardLongFormatList(t *testing.T) {
	var b bytes.Buffer
	writeU32(&b, cfText)
	b.Write([]byte{0, 0})
	writeU32(&b, 0xC001)
	for _, r := range "HTML Format" {
		writeU16(&b, uint16(r))
	}
	b.Write([]byte{0, 0})
	if ok, f := detectTextFormat(b.Bytes()); !ok || f != cfText {
		t.Fatalf("long list: %v %d", ok, f)
	}
	if ok, _ := detectTextFormat(nil); ok {
		t.Fatal("empty list has text")
	}
	if s := decodeClipText([]byte("ansi\r\ntext\x00junk"), cfText); s != "ansi\ntext" {
		t.Fatalf("CF_TEXT: %q", s)
	}
}

func TestChannelChunks(t *testing.T) {
	pdu := bytes.Repeat([]byte{7}, 3500)
	chunks := channelChunks(pdu, 1600)
	if len(chunks) != 3 {
		t.Fatalf("%d chunks", len(chunks))
	}
	var r chanReasm
	for i, ch := range chunks {
		if total := binary.LittleEndian.Uint32(ch[0:4]); total != 3500 {
			t.Fatalf("chunk %d total %d", i, total)
		}
		out, ok := r.feed(ch)
		if ok != (i == 2) {
			t.Fatalf("chunk %d complete=%v", i, ok)
		}
		if ok && !bytes.Equal(out, pdu) {
			t.Fatal("reassembled pdu differs")
		}
	}
	if s := clipLimit(strings.Repeat("ş", maxClipboardText+5)); len([]rune(s)) != maxClipboardText {
		t.Fatalf("clipLimit kept %d characters", len([]rune(s)))
	}
}
