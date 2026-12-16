// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"math/rand"
	"testing"
)

// bgrOf returns the decoded pixel i of a decodePlanar32 result.
func bgrOf(out []byte, i int) [3]byte { return [3]byte{out[i*3], out[i*3+1], out[i*3+2]} }

// Raw planes, no alpha: R, G and B each w*h bytes, out as B, G, R.
func TestPlanarRawPlanes(t *testing.T) {
	src := []byte{planarNoAlpha,
		1, 2, 3, 4, // R
		5, 6, 7, 8, // G
		9, 10, 11, 12, // B
	}
	out, err := decodePlanar32(src, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][3]byte{{9, 5, 1}, {10, 6, 2}, {11, 7, 3}, {12, 8, 4}} {
		if got := bgrOf(out, i); got != want {
			t.Errorf("pixel %d = %v, want %v", i, got, want)
		}
	}
	// With alpha, the first plane is alpha and is not shown.
	out, err = decodePlanar32(append([]byte{0, 0xAA, 0xAA, 0xAA, 0xAA}, src[1:]...), 2, 2)
	if err != nil || bgrOf(out, 0) != [3]byte{9, 5, 1} {
		t.Errorf("with alpha: %v, %v", bgrOf(out, 0), err)
	}
}

// rlePlane builds a plane whose every row is coded as one raw run: the first
// row absolute, every later row as sign-magnitude deltas from the row above.
func rlePlane(rows [][]byte) []byte {
	var b bytes.Buffer
	for y, row := range rows {
		b.WriteByte(byte(len(row) << 4)) // raw=len, run=0
		for x, v := range row {
			if y == 0 {
				b.WriteByte(v)
				continue
			}
			// The difference is taken in byte arithmetic (MS-RDPEGDI
			// 3.1.9.2.1): 19 -> 255 is -20, not +236.
			d := int(int8(v - rows[y-1][x]))
			if d < 0 {
				b.WriteByte(byte((-d-1)<<1 | 1))
			} else {
				b.WriteByte(byte(d << 1))
			}
		}
	}
	return b.Bytes()
}

// The first row is absolute and later rows are DELTAS — decoding a delta row
// as absolute is the bug that paints stripes.
func TestPlanarRLEDeltaRows(t *testing.T) {
	r := [][]byte{{10, 20, 30, 40}, {11, 19, 30, 42}, {0, 255, 30, 41}}
	g := [][]byte{{1, 1, 1, 1}, {2, 2, 2, 2}, {3, 3, 3, 3}}
	b := [][]byte{{200, 100, 50, 25}, {200, 100, 50, 25}, {199, 101, 49, 26}}
	src := append([]byte{planarRLE | planarNoAlpha}, rlePlane(r)...)
	src = append(src, rlePlane(g)...)
	src = append(src, rlePlane(b)...)
	out, err := decodePlanar32(src, 4, 3)
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 3; y++ {
		for x := 0; x < 4; x++ {
			want := [3]byte{b[y][x], g[y][x], r[y][x]}
			if got := bgrOf(out, y*4+x); got != want {
				t.Errorf("(%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

// Run lengths 1 and 2 are escapes for 16+raw and 32+raw repeats of the last
// value, with no raw bytes following.
func TestPlanarRunEscapes(t *testing.T) {
	for _, tc := range []struct {
		w    int
		ctl  []byte
		want byte
	}{
		{18, []byte{0x10, 9, 0x11}, 9}, // one raw 9, then 1+16 = 17 repeats
		{33, []byte{0x10, 4, 0x02}, 4}, // one raw 4, then 0+32 = 32 repeats
		{4, []byte{0x13, 7}, 7},        // raw 7, then a plain run of 3
		{16, []byte{0x01}, 0},          // 0+16 repeats of the implicit 0
	} {
		src := []byte{planarRLE | planarNoAlpha}
		for i := 0; i < 3; i++ {
			src = append(src, tc.ctl...)
		}
		out, err := decodePlanar32(src, tc.w, 1)
		if err != nil {
			t.Errorf("w=%d ctl=%x: %v", tc.w, tc.ctl, err)
			continue
		}
		for x := 0; x < tc.w; x++ {
			if got := bgrOf(out, x); got != [3]byte{tc.want, tc.want, tc.want} {
				t.Errorf("w=%d ctl=%x: pixel %d = %v, want %d", tc.w, tc.ctl, x, got, tc.want)
				break
			}
		}
	}
}

func TestPlanarRefusesWhatItCannotDecode(t *testing.T) {
	for name, tc := range map[string]struct {
		src  []byte
		w, h int
	}{
		"colour loss (YCoCg)": {[]byte{planarNoAlpha | 0x03, 0, 0, 0}, 1, 1},
		"run past the row":    {[]byte{planarRLE | planarNoAlpha, 0x05}, 4, 1},
		"raw past the row":    {[]byte{planarRLE | planarNoAlpha, 0x50, 1, 2, 3, 4, 5}, 4, 1},
		"plane ran out":       {[]byte{planarRLE | planarNoAlpha, 0x20, 1, 2}, 4, 1},
		"raw plane short":     {[]byte{planarNoAlpha, 1, 2}, 2, 2},
		"empty":               {nil, 1, 1},
		"zero size":           {[]byte{planarNoAlpha}, 0, 4},
		"oversized":           {[]byte{planarNoAlpha}, maxBitmapDimension + 1, 1},
	} {
		if _, err := decodePlanar32(tc.src, tc.w, tc.h); err == nil {
			t.Errorf("%s: decoded without error", name)
		}
	}
}

func TestPlanarGarbageDoesNotPanic(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	for i := 0; i < 5000; i++ {
		src := make([]byte, rng.Intn(200))
		rng.Read(src)
		_, _ = decodePlanar32(src, 1+rng.Intn(20), 1+rng.Intn(20))
	}
}
