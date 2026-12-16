// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"fmt"
)

// UPDATETYPE_BITMAP — the slow-path update carrying bitmap rectangles.
const updateTypeBitmap = 0x0001

// BitmapRect is one rectangle of 16bpp (RGB565, little-endian, bottom-up) pixel
// data to paint on the client. When Compressed is true, Data is an interleaved
// RLE stream (headerless, NO_BITMAP_COMPRESSION_HDR) rather than raw pixels —
// the relay forwards the target's already-compressed tiles straight through to
// avoid a decompress+recompress round-trip per tile.
type BitmapRect struct {
	X, Y, W, H int
	Data       []byte
	Compressed bool
	// CodecID marks Data as a codec bitstream (RemoteFX) rather than pixels.
	// Zero is an ordinary bitmap, which is what everything that draws its own
	// content produces; non-zero means SendBitmap must emit a Surface Bits
	// command instead of a Bitmap Update, and the number is whatever the SENDER
	// called the codec — the receiving leg retags it with its own.
	//
	// Adding a field here rather than changing ReadFrames' signature is
	// deliberate: six tabs implement that method and none of them has an opinion
	// about codecs. They keep producing bitmaps; only this package changes.
	CodecID byte
	// BPP is this rectangle's colour depth in BITS; zero means 16 (RGB565),
	// which is what every producer meant before there was a choice.
	//
	// Per RECTANGLE, because TS_BITMAP_DATA carries it per rectangle and the
	// two sources differ: what the gateway DRAWS is RGB888 all the way to the
	// wire and can go out at 24, while what it FORWARDS from an RDP target is
	// that target's own 16bpp stream, passed through untouched. Making this a
	// session-wide setting would have forced the target leg to move too, and
	// with it the RLE decoder that recordings depend on.
	BPP int
	// Pixels is, for a codec rectangle, the SAME picture as plain 24bpp
	// bitmaps: what a receiver that cannot decode the codec is sent instead
	// (a shadow viewer whose client did not negotiate RemoteFX), and what the
	// recorder composes. Without it those receivers get nothing for every
	// area the target encoded — a frozen recording, a blank shadow.
	//
	// A codec rectangle's own W×H is its destination BOUND; the codec paints
	// only its region inside it. Pixels covers exactly what it paints.
	Pixels []BitmapRect
}

// OffsetRects moves rectangles by (dx, dy), codec rectangles' Pixels with them.
func OffsetRects(rects []BitmapRect, dx, dy int) {
	for i := range rects {
		rects[i].X += dx
		rects[i].Y += dy
		OffsetRects(rects[i].Pixels, dx, dy)
	}
}

// CloneRects deep-copies rectangles, Data and Pixels included, for handing to
// another goroutine while the producer reuses its buffers.
func CloneRects(rects []BitmapRect) []BitmapRect {
	if rects == nil {
		return nil
	}
	cp := make([]BitmapRect, len(rects))
	for i, r := range rects {
		cp[i] = r
		cp[i].Data = append([]byte(nil), r.Data...)
		cp[i].Pixels = CloneRects(r.Pixels)
	}
	return cp
}

// bitsPerPixel is the value that goes in the rectangle's header.
func (r BitmapRect) bitsPerPixel() int {
	switch r.BPP {
	case 24:
		return 24
	case 32:
		return 32
	}
	return 16
}

// DecodeBitmapRect returns the raw RGB565 pixels of r, decompressing if needed.
// SendBitmap does not require this (it forwards compressed data as-is); it exists
// for consumers that need pixels (tests, future screen capture).
func DecodeBitmapRect(r BitmapRect) ([]byte, error) {
	// THE DECODER IS 16BPP ONLY, and its one production consumer is session
	// recording. Returning 24bpp pixels through it would produce a recording
	// that is quietly wrong — the failure nobody sees, because nothing is wrong
	// on screen. Refusing says so instead.
	if r.bitsPerPixel() != 16 {
		return nil, fmt.Errorf("rdp: cannot decode a %d-bit rectangle; the RLE decoder is 16bpp", r.bitsPerPixel())
	}
	if r.Compressed {
		return rleDecompress(r.Data, r.W, r.H)
	}
	return r.Data, nil
}

// MaxBitmapPayload bounds the pixel data per Bitmap Update so the framed MCS
// Send Data Indication's PER length stays within the 2-byte aligned form
// (total payload < 16384 bytes). Larger PDUs would require PER length
// fragmentation, which neither side implements; keeping updates small avoids
// it. With ~32 bytes of framing overhead this leaves the total well under the
// 0x3FFF limit.
const MaxBitmapPayload = 15 * 1024
