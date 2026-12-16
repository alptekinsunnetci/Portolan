// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"encoding/binary"
)

// THE CLIENT HALF OF DYNAMIC VIRTUAL CHANNELS, AND WHY IT HAS TO EXIST.
//
// When a target is allowed drive redirection, this client joins "drdynvc"
// because a modern Windows server only brings up device redirection when the
// client presents the dynamic-channel transport the way mstsc does. It joined
// it — and then never said another word on it. The server's Capabilities
// Request went unanswered, so every dynamic channel it wanted was left pending.
//
// That is a protocol violation (MS-RDPEDYC 3.2.5.1: the client MUST respond),
// and it is not a harmless one. Windows decides between the RDP 8 graphics
// pipeline and the legacy bitmap path by trying to open
// "Microsoft::Windows::RDS::Graphics" over this transport. A client that
// advertises the transport and then goes silent leaves that decision hanging,
// and the observed symptom on exactly that configuration was a target that
// stopped sending anything for seconds at a time — 4.4s and 32s right after
// connecting, and repeated sub-second silences during use, while the gateway
// itself sat idle.
//
// This answers the way a client with the transport but no dynamic channels
// should: confirm the capabilities, and DECLINE every channel the server tries
// to open. The server then knows immediately that there is no graphics
// pipeline and commits to the bitmap path, instead of waiting to find out.

// dvcCreateDeclined is the CreationStatus sent for every channel this client
// refuses. Any negative HRESULT is a failure; this is E_FAIL.
const dvcCreateDeclined = 0x80004005

// gfxChannelName is the dynamic channel the RDP 8 graphics pipeline runs on.
const gfxChannelName = "Microsoft::Windows::RDS::Graphics"

// dvcClient answers the target's drdynvc traffic. It declines every channel —
// except the graphics pipeline, when this connection asked for it.
type dvcClient struct {
	reasm chanReasm
	// declined counts refused channels, for the one-time log line.
	declined []string
	answered bool

	// acceptGfx opens the graphics channel instead of declining it.
	acceptGfx bool
	gfxOpen   bool
	gfxID     uint32
	gfxCbID   byte
	// gfxBuf reassembles a graphics message the server split with
	// DATA_FIRST + DATA; gfxWant is its declared total.
	gfxBuf  []byte
	gfxWant int
}

// maxGfxMessage bounds one reassembled graphics message. A server declares the
// total up front in DATA_FIRST; anything past this is not a frame.
const maxGfxMessage = 64 << 20

// handle consumes one drdynvc SVC data unit from the target. It returns the
// replies to send back on drdynvc (each already wrapped in its
// CHANNEL_PDU_HEADER) and any complete graphics-channel messages.
func (d *dvcClient) handle(raw []byte) (replies [][]byte, gfx [][]byte) {
	pdu, ok := d.reasm.feed(raw)
	if !ok || len(pdu) < 1 {
		return nil, nil
	}
	cmd := pdu[0] >> 4
	cbID := pdu[0] & 0x03
	switch cmd {
	case dvcCmdCapabilities:
		// DYNVC_CAPS_RSP: header, pad, version. Version 1 is the floor every
		// server accepts.
		d.answered = true
		return [][]byte{wrapChannelPDU([]byte{dvcCmdCapabilities << 4, 0x00, 0x01, 0x00})}, nil
	case dvcCmdCreate:
		id, rest, ok := readDVCChannelID(pdu[1:], cbID)
		if !ok {
			return nil, nil
		}
		name := rest
		if i := bytes.IndexByte(name, 0); i >= 0 {
			name = name[:i]
		}
		status := uint32(dvcCreateDeclined)
		if d.acceptGfx && string(name) == gfxChannelName && !d.gfxOpen {
			status = 0
			d.gfxOpen, d.gfxID, d.gfxCbID = true, id, cbID
		} else {
			d.declined = append(d.declined, string(name))
		}
		// DYNVC_CREATE_RSP: the same id width the server used (Pri is zero in
		// a response), then the id, then the status.
		var out bytes.Buffer
		out.WriteByte(dvcCmdCreate<<4 | cbID)
		writeDVCChannelID(&out, id, cbID)
		var st [4]byte
		binary.LittleEndian.PutUint32(st[:], status)
		out.Write(st[:])
		return [][]byte{wrapChannelPDU(out.Bytes())}, nil
	case dvcCmdDataFirst, dvcCmdData:
		id, rest, ok := readDVCChannelID(pdu[1:], cbID)
		if !ok || !d.gfxOpen || id != d.gfxID {
			return nil, nil // data for a channel that was never opened
		}
		if cmd == dvcCmdDataFirst {
			lenBytes := pdu[0] >> 2 & 0x03
			total, data, ok := readDVCLength(rest, lenBytes)
			if !ok || total > maxGfxMessage {
				d.gfxBuf, d.gfxWant = nil, 0
				return nil, nil
			}
			d.gfxBuf, d.gfxWant = append(d.gfxBuf[:0], data...), total
		} else if d.gfxWant > 0 {
			d.gfxBuf = append(d.gfxBuf, rest...)
		} else {
			// A message that fit in one DATA PDU.
			return nil, [][]byte{append([]byte(nil), rest...)}
		}
		if len(d.gfxBuf) > d.gfxWant {
			d.gfxBuf, d.gfxWant = nil, 0 // overran its declared length: lost
			return nil, nil
		}
		if len(d.gfxBuf) == d.gfxWant {
			msg := d.gfxBuf
			d.gfxBuf, d.gfxWant = nil, 0
			return nil, [][]byte{msg}
		}
		return nil, nil
	default:
		return nil, nil
	}
}

// gfxJustOpened reports whether a create reply is the one that accepted the
// graphics channel, so it is not logged as a decline.
func (d *dvcClient) gfxJustOpened(reply []byte) bool {
	if !d.gfxOpen || len(reply) < 13 {
		return false
	}
	return binary.LittleEndian.Uint32(reply[len(reply)-4:]) == 0
}

// gfxData wraps a client-to-server graphics message as a DYNVC_DATA on the
// open graphics channel, ready for drdynvc.
func (d *dvcClient) gfxData(msg []byte) []byte {
	var out bytes.Buffer
	out.WriteByte(dvcCmdData<<4 | d.gfxCbID)
	writeDVCChannelID(&out, d.gfxID, d.gfxCbID)
	out.Write(msg)
	return wrapChannelPDU(out.Bytes())
}

// readDVCLength reads DATA_FIRST's total length in the width lenBytes names
// (0→1, 1→2, 2→4 bytes).
func readDVCLength(b []byte, lenBytes byte) (int, []byte, bool) {
	switch lenBytes {
	case 0:
		if len(b) < 1 {
			return 0, nil, false
		}
		return int(b[0]), b[1:], true
	case 1:
		if len(b) < 2 {
			return 0, nil, false
		}
		return int(binary.LittleEndian.Uint16(b[:2])), b[2:], true
	default:
		if len(b) < 4 {
			return 0, nil, false
		}
		return int(binary.LittleEndian.Uint32(b[:4])), b[4:], true
	}
}

// writeDVCChannelID writes id in the width cbID names (0→1, 1→2, 2→4 bytes).
func writeDVCChannelID(out *bytes.Buffer, id uint32, cbID byte) {
	switch cbID {
	case 0:
		out.WriteByte(byte(id))
	case 1:
		var b [2]byte
		binary.LittleEndian.PutUint16(b[:], uint16(id))
		out.Write(b[:])
	default:
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], id)
		out.Write(b[:])
	}
}

// wrapChannelPDU prepends the CHANNEL_PDU_HEADER for an unfragmented payload.
func wrapChannelPDU(payload []byte) []byte {
	var out bytes.Buffer
	writeU32(&out, uint32(len(payload)))
	writeU32(&out, chanFlagFirst|chanFlagLast)
	out.Write(payload)
	return out.Bytes()
}
