// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

// Interleaved RLE bitmap compression (MS-RDPBCGR 2.2.9.1.1.3.1.2.4).
//
// The orders are the same whatever the colour depth; only the width of a pixel
// changes. So the encoder takes that width as a parameter rather than existing
// twice: 2 bytes for RGB565, 3 for RGB24. Everything else — the control codes,
// the length forms, the choice between a run and literals — is identical, which
// is why there is one implementation and the round-trip test runs it at both
// widths.
//
// We emit only two order types — Color Run (a run of identical pixels) and
// Color Image (literal pixels) — which are absolute orders (no inter-scanline
// delta), so correctness does not depend on the row stride. This compresses
// solid regions (the TUI background) to a handful of bytes while remaining a
// valid stream that mstsc decodes with the standard algorithm. The encoder is
// validated end-to-end by a round-trip test against a spec decoder.

const (
	// Regular-form order: code in the top 3 bits, run length in the low 5.
	rleColorRunRegular   = 0x60 // 011x xxxx
	rleColorImageRegular = 0x80 // 100x xxxx
	// MEGA_MEGA-form order: full-byte code + 16-bit length.
	rleColorRunMega   = 0xF3
	rleColorImageMega = 0xF4

	// Run of >= this many identical pixels is worth a Color Run.
	rleMinRun = 4
)

// compressRLE16 compresses a little-endian 16bpp pixel stream. It returns the
// compressed bytes; callers fall back to the raw data if compression does not
// help.
func compressRLE16(data []byte) []byte { return compressRLE(data, 2) }

// compressRLE compresses a pixel stream whose pixels are bpp bytes wide.
// An unsupported width returns nil, which a caller reads as "did not help" and
// sends raw — the one safe answer, since a stream encoded at the wrong width
// would decode to garbage on the operator's screen.
func compressRLE(data []byte, bpp int) []byte {
	if bpp != 2 && bpp != 3 || len(data) < bpp {
		return nil
	}
	n := len(data) / bpp
	out := make([]byte, 0, len(data)/2+16)
	i := 0
	for i < n {
		runLen := runLengthAt(data, bpp, n, i)
		if runLen >= rleMinRun {
			out = emitColorRun(out, data[i*bpp:(i+1)*bpp], runLen)
			i += runLen
			continue
		}
		// Collect literals until a worthwhile run begins.
		start := i
		for i < n {
			if runLengthAt(data, bpp, n, i) >= rleMinRun {
				break
			}
			i += runLengthAt(data, bpp, n, i)
		}
		out = emitColorImage(out, data, bpp, start, i)
	}
	return out
}

func runLengthAt(data []byte, bpp, n, i int) int {
	c := data[i*bpp : (i+1)*bpp]
	j := i + 1
	for j < n && samePixel(data[j*bpp:(j+1)*bpp], c) {
		j++
	}
	return j - i
}

func samePixel(a, b []byte) bool {
	for k := range a {
		if a[k] != b[k] {
			return false
		}
	}
	return true
}

// emitColorRun appends a Color Run order for n pixels of color, splitting into
// MEGA orders above 65535 and choosing the shortest length encoding.
func emitColorRun(out, color []byte, n int) []byte {
	for n > 0 {
		chunk := n
		if chunk > 0xFFFF {
			chunk = 0xFFFF
		}
		out = appendRunHeader(out, rleColorRunRegular, rleColorRunMega, chunk)
		out = append(out, color...)
		n -= chunk
	}
	return out
}

// emitColorImage appends Color Image (literal) orders for the pixels
// data[start:end].
func emitColorImage(out, data []byte, bpp, start, end int) []byte {
	for start < end {
		chunk := end - start
		if chunk > 0xFFFF {
			chunk = 0xFFFF
		}
		out = appendRunHeader(out, rleColorImageRegular, rleColorImageMega, chunk)
		out = append(out, data[bpp*start:bpp*(start+chunk)]...)
		start += chunk
	}
	return out
}

// appendRunHeader writes the order header for a run of length n (1..65535)
// using the regular (1..31), regular-extended (32..287) or MEGA_MEGA form.
func appendRunHeader(out []byte, regularCode, megaCode byte, n int) []byte {
	switch {
	case n <= 31:
		return append(out, regularCode|byte(n))
	case n <= 287:
		return append(out, regularCode, byte(n-32))
	default:
		return append(out, megaCode, byte(n), byte(n>>8))
	}
}
