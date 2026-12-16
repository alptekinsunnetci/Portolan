// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"errors"
	"fmt"
)

// RDP 6.0 PLANAR BITMAP CODEC (MS-RDPEGDI 2.2.2.5.1, 3.1.9.2)
//
// WHY THE GATEWAY NEEDS IT. Asking a target for the graphics pipeline requires
// advertising 32bpp — measured: a Windows server RESETS a connection that sets
// the pipeline flag without 32bpp among the supported depths. A target that
// does not HAVE the pipeline (older Windows, xrdp, appliances) then falls back
// to legacy bitmaps at 32bpp, compressed with this codec. Without a decoder
// those tiles are dropped and the operator gets a blank screen, so turning the
// pipeline on would have broken every target that lacks it.
//
// A 32bpp tile is four byte-planes — alpha (unless the header says there is
// none), red, green, blue — each optionally run-length coded. The first
// scanline of a plane is absolute; every later one is coded as differences
// from the scanline before it. Rows are stored in the order legacy bitmaps
// always are (bottom-up), so decoding in stored order yields bottom-up rows.

var errPlanar = errors.New("rdp: planar")

const (
	planarRLE     = 0x10
	planarNoAlpha = 0x20
	planarCLLMask = 0x07
)

// decodePlanar32 decodes one planar tile into 24bpp BGR, bottom-up — the form
// the rest of the gateway forwards and records.
func decodePlanar32(src []byte, w, h int) ([]byte, error) {
	if w <= 0 || h <= 0 || w > maxBitmapDimension || h > maxBitmapDimension {
		return nil, fmt.Errorf("%w: tile %dx%d", errPlanar, w, h)
	}
	if len(src) < 1 {
		return nil, fmt.Errorf("%w: empty", errPlanar)
	}
	header := src[0]
	if header&planarCLLMask != 0 {
		// Colour loss means the planes are YCoCg, not RGB. Not produced by
		// the Windows servers measured; refused loudly rather than decoded as
		// if it were RGB, which would paint wrong colours with no error.
		return nil, fmt.Errorf("%w: colour loss level %d is not supported", errPlanar, header&planarCLLMask)
	}
	p := src[1:]
	n := w * h
	planes := 3
	if header&planarNoAlpha == 0 {
		planes = 4
	}
	buf := make([]byte, n*planes)
	for i := 0; i < planes; i++ {
		plane := buf[i*n : (i+1)*n]
		var used int
		var err error
		if header&planarRLE != 0 {
			used, err = planarPlaneRLE(p, plane, w, h)
		} else {
			if len(p) < n {
				return nil, fmt.Errorf("%w: raw plane %d needs %d bytes, %d present", errPlanar, i, n, len(p))
			}
			copy(plane, p[:n])
			used = n
		}
		if err != nil {
			return nil, err
		}
		p = p[used:]
	}
	// Alpha, if present, is plane 0 and is not shown.
	off := 0
	if planes == 4 {
		off = n
	}
	r, g, b := buf[off:off+n], buf[off+n:off+2*n], buf[off+2*n:off+3*n]
	out := make([]byte, n*3)
	for i := 0; i < n; i++ {
		out[i*3], out[i*3+1], out[i*3+2] = b[i], g[i], r[i]
	}
	return out, nil
}

// planarPlaneRLE decodes one run-length coded plane and returns the bytes it
// consumed. Each control byte carries a raw count (high nibble) and a run
// length (low nibble); run lengths 1 and 2 are escapes meaning 16+raw and
// 32+raw with no raw bytes.
func planarPlaneRLE(src, dst []byte, w, h int) (int, error) {
	pos := 0
	for y := 0; y < h; y++ {
		row := dst[y*w : (y+1)*w]
		var prev []byte
		if y > 0 {
			prev = dst[(y-1)*w : y*w]
		}
		var pixel int // the last raw value (first row) or delta (later rows)
		for x := 0; x < w; {
			if pos >= len(src) {
				return 0, fmt.Errorf("%w: plane ran out at row %d", errPlanar, y)
			}
			ctl := src[pos]
			pos++
			run, raw := int(ctl&0x0F), int(ctl>>4)
			switch run {
			case 1:
				run, raw = raw+16, 0
			case 2:
				run, raw = raw+32, 0
			}
			if x+raw+run > w {
				return 0, fmt.Errorf("%w: row %d overruns its width", errPlanar, y)
			}
			if pos+raw > len(src) {
				return 0, fmt.Errorf("%w: raw bytes run past the plane", errPlanar)
			}
			for ; raw > 0; raw-- {
				v := src[pos]
				pos++
				if prev == nil {
					pixel = int(v)
					row[x] = v
				} else {
					// Sign-magnitude delta: odd is negative.
					if v&1 == 1 {
						pixel = -(int(v>>1) + 1)
					} else {
						pixel = int(v >> 1)
					}
					row[x] = byte(int(prev[x]) + pixel)
				}
				x++
			}
			for ; run > 0; run-- {
				if prev == nil {
					row[x] = byte(pixel)
				} else {
					row[x] = byte(int(prev[x]) + pixel)
				}
				x++
			}
		}
	}
	return pos, nil
}
