// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"encoding/binary"
	"fmt"
)

// rleDecompress decompresses a 16bpp interleaved-RLE bitmap into
// width*height*2 little-endian RGB565 bytes (see rleDecompressDepth).
func rleDecompress(src []byte, width, height int) ([]byte, error) {
	return rleDecompressDepth(src, width, height, 16)
}

// rleDecompressDepth decompresses an interleaved-RLE bitmap (MS-RDPBCGR
// 2.2.9.1.1.3.1.2.4) of 15, 16 or 24 bits per pixel into width*height pixels
// of 2 (15/16bpp, little-endian) or 3 (24bpp, B G R) bytes, rows bottom-up as
// on the wire. It is a faithful translation of the spec decompression
// pseudo-code and handles every order (background/foreground run, FGBG
// image/FOM, color run, color image, dithered, special, white, black;
// regular/lite/MEGA length forms). The orders are the same at every depth;
// only the pixel size and the value of white change.
func rleDecompressDepth(src []byte, width, height, bpp int) (out []byte, err error) {
	// The order stream comes from the (semi-trusted) server. A truncated or
	// malformed frame can make the spec-translation code below read a length or
	// pixel byte past the end of src; convert any such out-of-range index into a
	// clean error so the caller drops the tile rather than the reader goroutine
	// panicking. (Writes into dest are already bounds-guarded by readPx/writePx.)
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("rdp: malformed RLE stream: %v", r)
		}
	}()
	var ps int // bytes per pixel
	var white uint32
	switch bpp {
	case 15:
		ps, white = 2, 0x7FFF
	case 16:
		ps, white = 2, 0xFFFF
	case 24:
		ps, white = 3, 0xFFFFFF
	default:
		return nil, fmt.Errorf("rdp: no RLE decoder for %d bits per pixel", bpp)
	}
	dest := make([]byte, width*height*ps)
	rowDelta := width * ps

	fgPel := white
	insertFgPel := false
	firstLine := true
	pos := 0 // dest write offset (bytes)

	readPx := func(off int) uint32 {
		if off < 0 || off+ps > len(dest) {
			return 0
		}
		if ps == 2 {
			return uint32(binary.LittleEndian.Uint16(dest[off:]))
		}
		return uint32(dest[off]) | uint32(dest[off+1])<<8 | uint32(dest[off+2])<<16
	}
	writePx := func(off int, px uint32) {
		if off < 0 || off+ps > len(dest) {
			return
		}
		dest[off] = byte(px)
		dest[off+1] = byte(px >> 8)
		if ps == 3 {
			dest[off+2] = byte(px >> 16)
		}
	}
	// srcPx reads one pixel value from the order stream.
	srcPx := func(i int) uint32 {
		if ps == 2 {
			return uint32(binary.LittleEndian.Uint16(src[i:]))
		}
		return uint32(src[i]) | uint32(src[i+1])<<8 | uint32(src[i+2])<<16
	}

	i := 0
	for i < len(src) {
		if firstLine && pos >= rowDelta {
			firstLine = false
			insertFgPel = false
		}

		ctrl := src[i]
		code := extractCodeID(ctrl)

		// --- Background Run ---
		if code == rcRegularBgRun || code == rcMegaMegaBgRun {
			runLen := extractRunLength(code, src, i)
			i += orderHeaderLen(code, src, i)
			if firstLine {
				if insertFgPel {
					writePx(pos, fgPel)
					pos += ps
					runLen--
				}
				for ; runLen > 0; runLen-- {
					writePx(pos, 0)
					pos += ps
				}
			} else {
				if insertFgPel {
					writePx(pos, readPx(pos-rowDelta)^fgPel)
					pos += ps
					runLen--
				}
				for ; runLen > 0; runLen-- {
					writePx(pos, readPx(pos-rowDelta))
					pos += ps
				}
			}
			insertFgPel = true
			continue
		}

		insertFgPel = false

		switch {
		// --- Foreground Run ---
		case code == rcRegularFgRun || code == rcMegaMegaFgRun ||
			code == rcLiteSetFgFgRun || code == rcMegaMegaSetFgRun:
			runLen := extractRunLength(code, src, i)
			i += orderHeaderLen(code, src, i)
			if code == rcLiteSetFgFgRun || code == rcMegaMegaSetFgRun {
				fgPel = srcPx(i)
				i += ps
			}
			for ; runLen > 0; runLen-- {
				if firstLine {
					writePx(pos, fgPel)
				} else {
					writePx(pos, readPx(pos-rowDelta)^fgPel)
				}
				pos += ps
			}

		// --- Dithered Run ---
		case code == rcLiteDitheredRun || code == rcMegaMegaDitheredRun:
			runLen := extractRunLength(code, src, i)
			i += orderHeaderLen(code, src, i)
			a := srcPx(i)
			b := srcPx(i + ps)
			i += 2 * ps
			for ; runLen > 0; runLen-- {
				writePx(pos, a)
				pos += ps
				writePx(pos, b)
				pos += ps
			}

		// --- Color Run ---
		case code == rcRegularColorRun || code == rcMegaMegaColorRun:
			runLen := extractRunLength(code, src, i)
			i += orderHeaderLen(code, src, i)
			px := srcPx(i)
			i += ps
			for ; runLen > 0; runLen-- {
				writePx(pos, px)
				pos += ps
			}

		// --- Foreground/Background Image (FOM) ---
		case code == rcRegularFgBgImage || code == rcMegaMegaFgBgImage ||
			code == rcLiteSetFgFgBgImage || code == rcMegaMegaSetFgBgImage:
			runLen := extractRunLength(code, src, i)
			i += orderHeaderLen(code, src, i)
			if code == rcLiteSetFgFgBgImage || code == rcMegaMegaSetFgBgImage {
				fgPel = srcPx(i)
				i += ps
			}
			for runLen > 8 {
				pos = writeFgBg(pos, ps, rowDelta, src[i], fgPel, 8, firstLine, readPx, writePx)
				i++
				runLen -= 8
			}
			if runLen > 0 {
				pos = writeFgBg(pos, ps, rowDelta, src[i], fgPel, runLen, firstLine, readPx, writePx)
				i++
			}

		// --- Color Image (literal) ---
		case code == rcRegularColorImage || code == rcMegaMegaColorImage:
			runLen := extractRunLength(code, src, i)
			i += orderHeaderLen(code, src, i)
			n := runLen * ps
			for k := 0; k < n && i < len(src); k++ {
				if pos < len(dest) {
					dest[pos] = src[i]
					pos++
				}
				i++
			}

		// --- Special / White / Black ---
		case code == rcSpecialFgBg1:
			pos = writeFgBg(pos, ps, rowDelta, 0x03, fgPel, 8, firstLine, readPx, writePx)
			i++
		case code == rcSpecialFgBg2:
			pos = writeFgBg(pos, ps, rowDelta, 0x05, fgPel, 8, firstLine, readPx, writePx)
			i++
		case code == rcWhite:
			writePx(pos, white)
			pos += ps
			i++
		case code == rcBlack:
			writePx(pos, 0)
			pos += ps
			i++
		default:
			return nil, fmt.Errorf("rdp: unknown RLE order %#x", ctrl)
		}
	}
	return dest, nil
}

func writeFgBg(pos, ps, rowDelta int, bitmask byte, fgPel uint32, cBits int, firstLine bool,
	readPx func(int) uint32, writePx func(int, uint32)) int {
	for k := 0; k < cBits; k++ {
		set := bitmask&(1<<uint(k)) != 0
		if firstLine {
			if set {
				writePx(pos, fgPel)
			} else {
				writePx(pos, 0)
			}
		} else {
			xor := readPx(pos - rowDelta)
			if set {
				writePx(pos, xor^fgPel)
			} else {
				writePx(pos, xor)
			}
		}
		pos += ps
	}
	return pos
}

// RLE order code identifiers (abstract; from ExtractCodeId).
const (
	rcRegularBgRun         = 0x00
	rcRegularFgRun         = 0x01
	rcRegularFgBgImage     = 0x02
	rcRegularColorRun      = 0x03
	rcRegularColorImage    = 0x04
	rcLiteSetFgFgRun       = 0x0C
	rcLiteSetFgFgBgImage   = 0x0D
	rcLiteDitheredRun      = 0x0E
	rcMegaMegaBgRun        = 0xF0
	rcMegaMegaFgRun        = 0xF1
	rcMegaMegaFgBgImage    = 0xF2
	rcMegaMegaColorRun     = 0xF3
	rcMegaMegaColorImage   = 0xF4
	rcMegaMegaSetFgRun     = 0xF6
	rcMegaMegaSetFgBgImage = 0xF7
	rcMegaMegaDitheredRun  = 0xF8
	rcSpecialFgBg1         = 0xF9
	rcSpecialFgBg2         = 0xFA
	rcWhite                = 0xFD
	rcBlack                = 0xFE
)

func extractCodeID(b byte) int {
	switch {
	case b < 0xC0:
		return int(b >> 5) // regular (top 3 bits)
	case b < 0xF0:
		return int(b >> 4) // lite (top 4 bits)
	default:
		return int(b) // MEGA_MEGA (full byte)
	}
}

func isRegular(code int) bool { return code >= 0x00 && code <= 0x04 }
func isLite(code int) bool    { return code >= 0x0C && code <= 0x0E }
func isMega(code int) bool    { return code >= 0xF0 }

// extractRunLength returns the run length encoded at src[i] for the order code.
func extractRunLength(code int, src []byte, i int) int {
	switch {
	case code == rcRegularFgBgImage:
		l := int(src[i] & 0x1F)
		if l == 0 {
			return int(src[i+1]) + 1
		}
		return l * 8
	case code == rcLiteSetFgFgBgImage:
		l := int(src[i] & 0x0F)
		if l == 0 {
			return int(src[i+1]) + 1
		}
		return l * 8
	case isRegular(code):
		l := int(src[i] & 0x1F)
		if l == 0 {
			return int(src[i+1]) + 32
		}
		return l
	case isLite(code):
		l := int(src[i] & 0x0F)
		if l == 0 {
			return int(src[i+1]) + 16
		}
		return l
	case isMega(code):
		return int(binary.LittleEndian.Uint16(src[i+1:]))
	default:
		return 0
	}
}

// orderHeaderLen returns the number of bytes the order header occupies
// (control byte + optional extended length byte(s)).
func orderHeaderLen(code int, src []byte, i int) int {
	switch {
	case isMega(code):
		return 3 // control + 2 length bytes
	case code == rcRegularFgBgImage, isRegular(code):
		if src[i]&0x1F == 0 {
			return 2
		}
		return 1
	case code == rcLiteSetFgFgBgImage, isLite(code):
		if src[i]&0x0F == 0 {
			return 2
		}
		return 1
	default:
		return 1 // special / white / black
	}
}
