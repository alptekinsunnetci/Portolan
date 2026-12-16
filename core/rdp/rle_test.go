// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"testing"
)

// rlePictures are pixel streams that exercise runs, literals and both mixed.
func rlePictures(ps int) map[string][]byte {
	pix := func(n int, f func(i int) uint32) []byte {
		b := make([]byte, n*ps)
		for i := 0; i < n; i++ {
			v := f(i)
			for k := 0; k < ps; k++ {
				b[i*ps+k] = byte(v >> (8 * k))
			}
		}
		return b
	}
	return map[string][]byte{
		"solid":  pix(5000, func(int) uint32 { return 0x00101F }),
		"varied": pix(1000, func(i int) uint32 { return uint32(i*7 + 1) }),
		"mixed": pix(2250, func(i int) uint32 {
			if i%45 < 40 {
				return 0x2B00 // background
			}
			return uint32(i*30+1) | 0xFF00
		}),
	}
}

func TestRLERoundTrip(t *testing.T) {
	for _, tc := range []struct {
		ps, bpp int
		mask    uint32
	}{{2, 16, 0xFFFF}, {2, 15, 0x7FFF}, {3, 24, 0xFFFFFF}} {
		for name, data := range rlePictures(tc.ps) {
			if tc.bpp == 15 {
				// RGB555 has no top bit.
				for i := 1; i < len(data); i += 2 {
					data[i] &= 0x7F
				}
			}
			n := len(data) / tc.ps
			w, h := 50, n/50
			comp := compressRLE(data, tc.ps)
			got, err := rleDecompressDepth(comp, w, h, tc.bpp)
			if err != nil {
				t.Fatalf("%d bpp %s: %v", tc.bpp, name, err)
			}
			if !bytes.Equal(got, data[:w*h*tc.ps]) {
				t.Fatalf("%d bpp %s: round trip differs", tc.bpp, name)
			}
		}
	}
	solid := rlePictures(2)["solid"]
	if c := compressRLE16(solid); len(c) > 32 {
		t.Fatalf("solid compression poor: %d bytes for %d", len(c), len(solid))
	}
}

// TestRLEForegroundBackground decodes the inter-scanline orders the encoder
// never writes but Windows does: a background run copies the row above (or
// black on the first row), and a fg/bg image XORs the foreground colour into
// it.
func TestRLEForegroundBackground(t *testing.T) {
	const w = 4
	// Row 0 (first line): a colour image of 4 pixels.
	// Row 1: a background run of 4 copies row 0.
	// Row 2: fg/bg image of 4 with bitmask 0b0101 and the default
	// foreground (white): pixels 0 and 2 are row 1 XOR white.
	src := []byte{
		0x84, 0x01, 0x00, 0x02, 0x00, 0x03, 0x00, 0x04, 0x00, // colour image, 4 px
		0x04,             // background run, 4 px
		0x40, 0x03, 0x05, // fg/bg image, length byte 3 (+1) = 4 px, bitmask 0101
	}
	got, err := rleDecompressDepth(src, w, 3, 16)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{
		1, 0, 2, 0, 3, 0, 4, 0,
		1, 0, 2, 0, 3, 0, 4, 0,
		0xFE, 0xFF, 2, 0, 0xFC, 0xFF, 4, 0,
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("got  % x\nwant % x", got, want)
	}
}

// A truncated or malformed stream must not panic.
func TestRLEMalformedNoPanic(t *testing.T) {
	streams := [][]byte{
		compressRLE16(rlePictures(2)["solid"][:600]),
		compressRLE16(rlePictures(2)["varied"][:600]),
		compressRLE(rlePictures(3)["mixed"][:900], 3),
	}
	noPanic := func(name string, src []byte, w, h, bpp int) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("%s panicked (len=%d): %v", name, len(src), r)
			}
		}()
		_, _ = rleDecompressDepth(src, w, h, bpp)
	}
	for _, s := range streams {
		for n := 0; n <= len(s); n++ {
			noPanic("truncation", s[:n], 300, 1, 16)
			noPanic("truncation24", s[:n], 100, 3, 24)
		}
	}
	for _, g := range [][]byte{{0x00}, {0xf3}, {0x0c}, {0xf6, 0x01, 0x00}, {0xff, 0xff, 0xff, 0xff}} {
		noPanic("garbage", g, 64, 64, 16)
		noPanic("garbage24", g, 64, 64, 24)
	}
}
