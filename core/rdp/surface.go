// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// SURFACE BITS
//
// RemoteFX tiles travel inside SURFCMD_SET_SURFACE_BITS. What follows reads the
// HEADER of such a command — where the pixels go, which codec encoded them, how
// many bytes they are — and hands the encoded payload on untouched.
//
// Not decoding it is the point. The gateway is a client to the target and a
// server to the operator; when both have negotiated the same codec, the tiles
// can be forwarded exactly as they arrived, and the wavelet transform and the
// entropy coder never have to exist here. The header is the only part that has
// to be understood, and it is twenty bytes of integers.

// ErrNotSurfaceBits is returned for a surface command this code does not carry.
var ErrNotSurfaceBits = errors.New("rdp: not a set-surface-bits command")

// maxSurfaceBitmapBytes caps a single command's payload. Every length on the
// wire is attacker-influenced, and a bitmapDataLength of 4 GB must fail rather
// than allocate — recover() cannot catch an out-of-memory.
const maxSurfaceBitmapBytes = 16 << 20

// SurfaceBits is one SET_SURFACE_BITS command: a destination rectangle and an
// opaque, codec-encoded payload.
type SurfaceBits struct {
	DestLeft, DestTop     int
	DestRight, DestBottom int
	BitsPerPixel          int
	CodecID               byte
	Width, Height         int
	// Data is the encoded bitmap exactly as it arrived. Nothing in this package
	// interprets it.
	Data []byte
}

// Rect is the destination of the command.
func (s SurfaceBits) Rect() (x, y, w, h int) {
	return s.DestLeft, s.DestTop, s.DestRight - s.DestLeft, s.DestBottom - s.DestTop
}

// parseSurfaceBits reads one surface command from b and returns it with the
// number of bytes consumed. Commands other than SET_SURFACE_BITS are skipped by
// the caller using the returned size.
//
// Layout (MS-RDPBCGR 2.2.9.2.1): cmdType u16, destLeft u16, destTop u16,
// destRight u16, destBottom u16, then TS_BITMAP_DATA_EX: bpp u8, flags u8,
// reserved u8, codecID u8, width u16, height u16, bitmapDataLength u32, data.
func parseSurfaceBits(b []byte) (SurfaceBits, int, error) {
	if len(b) < 2 {
		return SurfaceBits{}, 0, fmt.Errorf("rdp: surface command truncated (%d bytes)", len(b))
	}
	cmd := binary.LittleEndian.Uint16(b)
	switch cmd {
	case surfaceCmdFrameMarker:
		// TS_FRAME_MARKER: cmdType u16, frameAction u16, frameId u32.
		if len(b) < 8 {
			return SurfaceBits{}, 0, fmt.Errorf("rdp: frame marker truncated (%d bytes)", len(b))
		}
		return SurfaceBits{}, 8, ErrNotSurfaceBits
	case surfaceCmdSetBits, surfaceCmdSetBitsNS:
	default:
		// An unknown command cannot be skipped safely: its length is not known,
		// so the rest of the buffer is no longer parseable.
		return SurfaceBits{}, 0, fmt.Errorf("rdp: unknown surface command %#04x", cmd)
	}

	const headerLen = 2 + 8 + 4 + 4 + 4 // cmd + dest rect + bpp/flags/res/codec + w/h + length
	if len(b) < headerLen {
		return SurfaceBits{}, 0, fmt.Errorf("rdp: set-surface-bits header truncated (%d bytes)", len(b))
	}
	s := SurfaceBits{
		DestLeft:     int(binary.LittleEndian.Uint16(b[2:])),
		DestTop:      int(binary.LittleEndian.Uint16(b[4:])),
		DestRight:    int(binary.LittleEndian.Uint16(b[6:])),
		DestBottom:   int(binary.LittleEndian.Uint16(b[8:])),
		BitsPerPixel: int(b[10]),
		CodecID:      b[13],
		Width:        int(binary.LittleEndian.Uint16(b[14:])),
		Height:       int(binary.LittleEndian.Uint16(b[16:])),
	}
	n := binary.LittleEndian.Uint32(b[18:])
	if n > maxSurfaceBitmapBytes {
		return SurfaceBits{}, 0, fmt.Errorf("rdp: surface bitmap claims %d bytes (cap %d)", n, maxSurfaceBitmapBytes)
	}
	end := headerLen + int(n)
	if end > len(b) {
		return SurfaceBits{}, 0, fmt.Errorf("rdp: surface bitmap claims %d bytes, %d present", n, len(b)-headerLen)
	}
	s.Data = b[headerLen:end]
	return s, end, nil
}

// parseSurfaceCommandStream reads every SET_SURFACE_BITS command in one
// fast-path update. Frame markers are skipped; anything unrecognised stops the
// walk, because without a length the rest of the buffer cannot be trusted.
func parseSurfaceCommandStream(b []byte) (surfaceStream, error) {
	var out surfaceStream
	for len(b) > 0 {
		// The frame markers are counted before the command is parsed, because
		// parseSurfaceBits reports them only as "not surface bits". They are
		// what the target uses to say where one picture ends — information the
		// gateway used to discard, and the reason a frame reached the operator
		// as a stream of fragments instead of a frame.
		if len(b) >= 4 && binary.LittleEndian.Uint16(b) == surfaceCmdFrameMarker {
			switch binary.LittleEndian.Uint16(b[2:]) {
			case frameActionBegin:
				out.FrameBegins++
			case frameActionEnd:
				out.FrameEnds++
			}
		}
		s, n, err := parseSurfaceBits(b)
		if errors.Is(err, ErrNotSurfaceBits) {
			b = b[n:]
			continue
		}
		if err != nil {
			return out, err
		}
		out.Bits = append(out.Bits, s)
		b = b[n:]
	}
	return out, nil
}

// surfaceStream is what one Surface Commands update carried: the tiles, and how
// many frame boundaries went past with them.
type surfaceStream struct {
	Bits        []SurfaceBits
	FrameBegins int
	FrameEnds   int
}
