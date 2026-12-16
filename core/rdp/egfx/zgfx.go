// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

// Package egfx implements the client side of the RDP 8 Graphics Pipeline
// (MS-RDPEGFX), so the gateway can receive a Windows target's screen as whole
// frames instead of the legacy bitmap stream.
//
// WHY THIS EXISTS. Against a modern Windows server, the legacy bitmap path
// arrives as tiles trickled out over hundreds of milliseconds, and the
// operator's client paints each one as it lands — measured as the target going
// silent for 0.3-3s and then bursting, and described by the operator as "like a
// 90s BMP loading". A real mstsc never sees that, because it negotiates this
// pipeline: the server encodes a whole frame, sends it between StartFrame and
// EndFrame, and waits for the client to acknowledge it before sending more.
//
// WHY THE GATEWAY DECODES rather than passing the stream through to the
// operator's client: passing it through would mean the gateway never holds the
// pixels — and session recording, shadowing and the in-session tab bar all
// depend on holding them. For a bastion those are not optional. So the gateway
// is a graphics-pipeline client to the target, composites each frame, and sends
// the operator a finished frame at once.
package egfx

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// ZGFX — RDP 8.0 BULK COMPRESSION (MS-RDPEGFX 2.2.5, 3.1.9.1)
//
// Everything the target sends on the graphics channel is wrapped in
// RDP_SEGMENTED_DATA, and each segment is either raw or compressed with this
// LZ77 variant: a fixed prefix code that is either a literal byte or a
// (distance, length) back-reference into a 2.5MB history of everything already
// decompressed on the channel.
//
// The history spans the whole channel lifetime, and RAW segments are appended
// to it too. A decoder that skipped uncompressed segments, or reset between
// PDUs, would read the wrong bytes for every later back-reference — so one
// Decompressor lives as long as its channel.

const (
	segmentedSingle    = 0xE0
	segmentedMultipart = 0xE1

	// RDP8_BULK_ENCODED_DATA header bits.
	packetCompressed = 0x20
	comprTypeMask    = 0x0F
	comprTypeRDP8    = 0x04

	// historySize is the history the server may reference, from the spec.
	historySize = 2500000

	// maxSegmentOutput bounds what one segment may decompress to. The spec
	// limits a segment to 65535 uncompressed bytes; anything claiming more is
	// a stream that has lost its place, not a frame.
	maxSegmentOutput = 65535
)

// ErrZGFX is wrapped by every decompression failure, so a caller can tell a
// corrupt graphics stream from a transport error.
var ErrZGFX = errors.New("egfx: zgfx")

// token is one entry of the prefix code. A literal token with valueBits 8 reads
// its byte from the stream; one with valueBits 0 IS the byte (valueBase).
type token struct {
	prefixLen  uint
	prefixCode uint32
	valueBits  uint
	match      bool // false: literal
	valueBase  uint32
}

// tokenTable is the fixed code from MS-RDPEGFX 3.1.9.1.2, in the order the
// decoder must try it. The match rows are self-checking: each distance base is
// the previous base plus 2^(previous value bits), which the tests assert — a
// transcription error in any match row breaks that chain.
var tokenTable = []token{
	{1, 0b0, 8, false, 0},
	{5, 0b10001, 5, true, 0},
	{5, 0b10010, 7, true, 32},
	{5, 0b10011, 9, true, 160},
	{5, 0b10100, 10, true, 672},
	{5, 0b10101, 12, true, 1696},
	{5, 0b11000, 0, false, 0x00},
	{5, 0b11001, 0, false, 0x01},
	{6, 0b101100, 14, true, 5792},
	{6, 0b101101, 15, true, 22176},
	{6, 0b110100, 0, false, 0x02},
	{6, 0b110101, 0, false, 0x03},
	{6, 0b110110, 0, false, 0xFF},
	{7, 0b1011100, 18, true, 54944},
	{7, 0b1011101, 20, true, 317088},
	{7, 0b1101110, 0, false, 0x04},
	{7, 0b1101111, 0, false, 0x05},
	{7, 0b1110000, 0, false, 0x06},
	{7, 0b1110001, 0, false, 0x07},
	{7, 0b1110010, 0, false, 0x08},
	{7, 0b1110011, 0, false, 0x09},
	{7, 0b1110100, 0, false, 0x0A},
	{7, 0b1110101, 0, false, 0x0B},
	{7, 0b1110110, 0, false, 0x3A},
	{7, 0b1110111, 0, false, 0x3B},
	{7, 0b1111000, 0, false, 0x3C},
	{7, 0b1111001, 0, false, 0x3D},
	{7, 0b1111010, 0, false, 0x3E},
	{7, 0b1111011, 0, false, 0x3F},
	{7, 0b1111100, 0, false, 0x40},
	{7, 0b1111101, 0, false, 0x80},
	{8, 0b10111100, 20, true, 1365664},
	{8, 0b10111101, 21, true, 2414240},
	{8, 0b11111100, 0, false, 0x0C},
	{8, 0b11111101, 0, false, 0x38},
	{8, 0b11111110, 0, false, 0x39},
	{8, 0b11111111, 0, false, 0x66},
	{9, 0b101111100, 22, true, 4511392},
	{9, 0b101111101, 23, true, 8705696},
	{9, 0b101111110, 24, true, 17094304},
}

// Decompressor holds the history of one graphics channel. Not safe for
// concurrent use; a channel is read by one goroutine.
type Decompressor struct {
	history []byte // ring buffer
	pos     int    // next write index into history
	filled  bool   // the ring has wrapped at least once
}

// NewDecompressor returns a decompressor with an empty history.
func NewDecompressor() *Decompressor {
	return &Decompressor{history: make([]byte, historySize)}
}

// Decompress unwraps one RDP_SEGMENTED_DATA unit and returns its payload.
func (d *Decompressor) Decompress(in []byte) ([]byte, error) {
	if len(in) < 1 {
		return nil, fmt.Errorf("%w: empty segmented data", ErrZGFX)
	}
	switch in[0] {
	case segmentedSingle:
		return d.segment(in[1:], nil)
	case segmentedMultipart:
		if len(in) < 7 {
			return nil, fmt.Errorf("%w: truncated multipart header", ErrZGFX)
		}
		count := int(binary.LittleEndian.Uint16(in[1:3]))
		total := binary.LittleEndian.Uint32(in[3:7])
		// The declared total bounds the allocation, and is itself bounded: a
		// multipart unit is at most count segments of maxSegmentOutput.
		if int64(total) > int64(count)*maxSegmentOutput {
			return nil, fmt.Errorf("%w: multipart claims %d bytes in %d segments", ErrZGFX, total, count)
		}
		out := make([]byte, 0, total)
		p := in[7:]
		for i := 0; i < count; i++ {
			if len(p) < 4 {
				return nil, fmt.Errorf("%w: truncated segment %d header", ErrZGFX, i)
			}
			n := int(binary.LittleEndian.Uint32(p[0:4]))
			if n < 0 || n > len(p)-4 {
				return nil, fmt.Errorf("%w: segment %d claims %d bytes, %d present", ErrZGFX, i, n, len(p)-4)
			}
			var err error
			if out, err = d.segment(p[4:4+n], out); err != nil {
				return nil, err
			}
			p = p[4+n:]
		}
		if uint32(len(out)) != total {
			return nil, fmt.Errorf("%w: multipart produced %d bytes, header said %d", ErrZGFX, len(out), total)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%w: unknown segmented descriptor %#x", ErrZGFX, in[0])
	}
}

// segment decompresses one RDP8_BULK_ENCODED_DATA and appends it to out.
func (d *Decompressor) segment(in, out []byte) ([]byte, error) {
	if len(in) < 1 {
		return nil, fmt.Errorf("%w: empty segment", ErrZGFX)
	}
	header, data := in[0], in[1:]
	if header&comprTypeMask != comprTypeRDP8 {
		return nil, fmt.Errorf("%w: compression type %#x is not RDP 8.0", ErrZGFX, header&comprTypeMask)
	}
	if header&packetCompressed == 0 {
		// Raw — but it still enters the history, or every later reference
		// into it would read the wrong bytes.
		if len(data) > maxSegmentOutput {
			return nil, fmt.Errorf("%w: raw segment of %d bytes", ErrZGFX, len(data))
		}
		d.remember(data)
		return append(out, data...), nil
	}
	if len(data) < 1 {
		return nil, fmt.Errorf("%w: compressed segment with no padding byte", ErrZGFX)
	}
	return d.inflate(data, out)
}

// inflate decodes one compressed segment. The final byte is not data: it says
// how many bits of the byte before it are padding.
func (d *Decompressor) inflate(data, out []byte) ([]byte, error) {
	pad := int(data[len(data)-1])
	if pad > 7 {
		return nil, fmt.Errorf("%w: %d padding bits", ErrZGFX, pad)
	}
	r := bitReader{data: data[:len(data)-1]}
	r.limit = len(r.data)*8 - pad
	if r.limit < 0 {
		return nil, fmt.Errorf("%w: padding exceeds the segment", ErrZGFX)
	}
	start := len(out)
	for r.pos < r.limit {
		t, ok := r.token()
		if !ok {
			return nil, fmt.Errorf("%w: no token matches at bit %d", ErrZGFX, r.pos)
		}
		if !t.match {
			b := byte(t.valueBase)
			if t.valueBits > 0 {
				v, ok := r.bits(t.valueBits)
				if !ok {
					return nil, fmt.Errorf("%w: literal truncated", ErrZGFX)
				}
				b = byte(v)
			}
			out = append(out, b)
			d.remember([]byte{b})
		} else {
			v, ok := r.bits(t.valueBits)
			if !ok {
				return nil, fmt.Errorf("%w: distance truncated", ErrZGFX)
			}
			distance := int(t.valueBase + v)
			if distance == 0 {
				// Unencoded run: a 15-bit count, then that many raw bytes
				// starting at the next byte boundary.
				n, ok := r.bits(15)
				if !ok {
					return nil, fmt.Errorf("%w: unencoded count truncated", ErrZGFX)
				}
				raw, ok := r.alignedBytes(int(n))
				if !ok {
					return nil, fmt.Errorf("%w: unencoded run of %d bytes runs past the segment", ErrZGFX, n)
				}
				out = append(out, raw...)
				d.remember(raw)
			} else {
				count, ok := r.matchLength()
				if !ok {
					return nil, fmt.Errorf("%w: match length truncated", ErrZGFX)
				}
				var err error
				if out, err = d.copyMatch(out, distance, count); err != nil {
					return nil, err
				}
			}
		}
		if len(out)-start > maxSegmentOutput {
			return nil, fmt.Errorf("%w: segment decompressed past %d bytes", ErrZGFX, maxSegmentOutput)
		}
	}
	return out, nil
}

// copyMatch appends count bytes copied from distance back in the history.
// Byte by byte, because a match may overlap the bytes it is producing.
func (d *Decompressor) copyMatch(out []byte, distance, count int) ([]byte, error) {
	avail := d.pos
	if d.filled {
		avail = len(d.history)
	}
	if distance > avail || distance > len(d.history) {
		return nil, fmt.Errorf("%w: distance %d reaches before the history (%d bytes)", ErrZGFX, distance, avail)
	}
	if count > maxSegmentOutput {
		return nil, fmt.Errorf("%w: match of %d bytes", ErrZGFX, count)
	}
	src := d.pos - distance
	if src < 0 {
		src += len(d.history)
	}
	for i := 0; i < count; i++ {
		b := d.history[src]
		out = append(out, b)
		d.history[d.pos] = b
		d.pos++
		if d.pos == len(d.history) {
			d.pos, d.filled = 0, true
		}
		src++
		if src == len(d.history) {
			src = 0
		}
	}
	return out, nil
}

// remember appends bytes to the history ring.
func (d *Decompressor) remember(b []byte) {
	for len(b) > 0 {
		n := copy(d.history[d.pos:], b)
		d.pos += n
		b = b[n:]
		if d.pos == len(d.history) {
			d.pos, d.filled = 0, true
		}
	}
}

// bitReader reads MSB-first from data, up to limit bits.
type bitReader struct {
	data  []byte
	pos   int // bit position
	limit int
}

func (r *bitReader) bits(n uint) (uint32, bool) {
	if n == 0 {
		return 0, true
	}
	if r.pos+int(n) > r.limit {
		return 0, false
	}
	var v uint32
	for i := uint(0); i < n; i++ {
		byteIdx, bit := r.pos>>3, 7-uint(r.pos&7)
		v = v<<1 | uint32(r.data[byteIdx]>>bit&1)
		r.pos++
	}
	return v, true
}

// token finds the table entry whose prefix the next bits spell. Codes are
// tried shortest first, which is safe because the code is prefix-free (a test
// asserts it).
func (r *bitReader) token() (token, bool) {
	for _, t := range tokenTable {
		if r.pos+int(t.prefixLen) > r.limit {
			continue
		}
		save := r.pos
		v, _ := r.bits(t.prefixLen)
		if v == t.prefixCode {
			return t, true
		}
		r.pos = save
	}
	return token{}, false
}

// matchLength reads a match length: "0" is 3; otherwise a run of 1s doubles a
// base of 4 and lengthens the trailing value, so "10"+2 bits is 4..7, "110"+3
// bits is 8..15, and so on.
func (r *bitReader) matchLength() (int, bool) {
	b, ok := r.bits(1)
	if !ok {
		return 0, false
	}
	if b == 0 {
		return 3, true
	}
	count, extra := 4, uint(2)
	for {
		b, ok := r.bits(1)
		if !ok {
			return 0, false
		}
		if b == 0 {
			break
		}
		count <<= 1
		extra++
		if extra > 24 { // no legal length needs more; the stream is lost
			return 0, false
		}
	}
	v, ok := r.bits(extra)
	if !ok {
		return 0, false
	}
	return count + int(v), true
}

// alignedBytes skips to the next byte boundary and returns n raw bytes.
func (r *bitReader) alignedBytes(n int) ([]byte, bool) {
	if r.pos&7 != 0 {
		r.pos += 8 - r.pos&7
	}
	start := r.pos >> 3
	if r.pos+n*8 > r.limit || start+n > len(r.data) {
		return nil, false
	}
	r.pos += n * 8
	return r.data[start : start+n], true
}
