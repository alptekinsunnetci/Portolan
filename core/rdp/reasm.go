// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import "encoding/binary"

// STATIC VIRTUAL CHANNEL REASSEMBLY
//
// A channel PDU arrives as CHANNEL_PDU_HEADER-framed chunks that the receiver
// accumulates until the LAST flag. Three channels did this with their own copy
// of the same five lines — an unbounded `append` that ignored the header's
// declared length. A peer that sets FIRST and then never sets LAST is asking
// the gateway to buffer for as long as it keeps sending.
//
// That is reachable BEFORE authentication: EnableClipboard and
// EnableDisplayControl run before the login screen, and the console's input
// loop dispatches channel data from the first PDU on. Measured: 500 unfinished
// chunks grew each buffer to 28 MB, linearly, until the process died — taking
// every other user's session with it. recover() cannot catch that.
//
// The cap is enforced in ONE place now, so a fourth channel cannot reintroduce
// the hole by copying the pattern.

// maxChannelPDU bounds one reassembled channel PDU. The largest legitimate
// payloads on these channels are an rdpdr file chunk (32 KiB) and a clipboard
// transfer; VCChunkSize (caps.go) advertises 1600 bytes per chunk, so 4 MiB is
// ~2600 chunks — far above any real PDU and far below memory pressure.
const maxChannelPDU = 4 << 20

// chanReasm reassembles one channel's chunked PDUs. The zero value is ready to
// use. It is owned by the input goroutine, like the channels it serves.
type chanReasm struct {
	buf []byte
	// dropping discards the rest of an oversized PDU instead of buffering it.
	// Cleared by the next FIRST, so one abusive PDU does not wedge the channel.
	dropping bool
	// overflow is a one-shot flag for the caller to log; overflowed() clears it.
	overflow bool
}

// feed accumulates one CHANNEL_PDU_HEADER-framed chunk and returns the complete
// PDU once LAST arrives. ok is false while more chunks are expected, for a
// runt frame, or when the PDU was discarded for exceeding maxChannelPDU.
//
// The returned slice is the accumulator itself, handed over to the caller (the
// buffer is released here), so the caller may retain it.
func (r *chanReasm) feed(raw []byte) (pdu []byte, ok bool) {
	if len(raw) < 8 {
		return nil, false
	}
	declared := binary.LittleEndian.Uint32(raw[0:4])
	flags := binary.LittleEndian.Uint32(raw[4:8])
	chunk := raw[8:]

	if flags&chanFlagFirst != 0 {
		// A new PDU: release whatever an unfinished one left behind, and reject
		// up front when the header itself declares more than we will ever hold.
		r.buf, r.dropping = r.buf[:0], false
		if declared > maxChannelPDU {
			r.drop()
		}
	}
	if !r.dropping && len(r.buf)+len(chunk) > maxChannelPDU {
		// The declared length may be absent or a lie; this is the guard that
		// actually holds, because it counts what arrived.
		r.drop()
	}
	if r.dropping {
		if flags&chanFlagLast != 0 {
			r.dropping = false // the PDU ended; the channel is usable again
		}
		return nil, false
	}

	r.buf = append(r.buf, chunk...)
	if flags&chanFlagLast == 0 {
		return nil, false
	}
	pdu, r.buf = r.buf, nil
	return pdu, true
}

// drop enters discard mode and frees what was buffered.
func (r *chanReasm) drop() {
	r.dropping, r.overflow, r.buf = true, true, nil
}
