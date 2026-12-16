// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import "testing"

func TestFramebufferApply(t *testing.T) {
	f := NewFramebuffer(4, 3)
	if f.Pix[3] != 0xFF || len(f.Pix) != 4*3*4 {
		t.Fatalf("new framebuffer: %d bytes, alpha %#x", len(f.Pix), f.Pix[3])
	}
	px := func(x, y int) [4]byte {
		i := (y*f.W + x) * 4
		return [4]byte(f.Pix[i : i+4])
	}

	// 24 bpp, stored bottom-up as B G R: the first row of data is the
	// bottom row of the rectangle.
	changed, skipped := f.Apply([]BitmapRect{{X: 1, Y: 1, W: 2, H: 2, BPP: 24, Data: []byte{
		1, 2, 3, 4, 5, 6, // bottom row (y=2)
		7, 8, 9, 10, 11, 12, // top row (y=1)
	}}})
	if skipped != 0 || changed != (Rect{X: 1, Y: 1, W: 2, H: 2}) {
		t.Fatalf("24 bpp: changed %+v, skipped %d", changed, skipped)
	}
	if px(1, 1) != [4]byte{7, 8, 9, 0xFF} || px(2, 2) != [4]byte{4, 5, 6, 0xFF} || px(0, 0) != [4]byte{0, 0, 0, 0xFF} {
		t.Fatalf("24 bpp pixels: %v %v %v", px(1, 1), px(2, 2), px(0, 0))
	}

	// 16 bpp, compressed, partly outside: only the inside is painted.
	red := []byte{0x00, 0xF8} // RGB565 red
	data := make([]byte, 0, 2*2*2)
	for range 4 {
		data = append(data, red...)
	}
	changed, skipped = f.Apply([]BitmapRect{{X: 3, Y: 2, W: 2, H: 2, BPP: 16, Compressed: true, Data: compressRLE16(data)}})
	if skipped != 0 || changed != (Rect{X: 3, Y: 2, W: 1, H: 1}) {
		t.Fatalf("clipped: changed %+v, skipped %d", changed, skipped)
	}
	if px(3, 2) != [4]byte{0, 0, 0xFF, 0xFF} {
		t.Fatalf("rgb565 red: %v", px(3, 2))
	}

	// 15 bpp green; BPP 0 means 16.
	changed, _ = f.Apply([]BitmapRect{
		{X: 0, Y: 0, W: 1, H: 1, BPP: 15, Data: []byte{0xE0, 0x03}},
		{X: 1, Y: 0, W: 1, H: 1, Data: []byte{0x1F, 0x00}},
	})
	if px(0, 0) != [4]byte{0, 0xFF, 0, 0xFF} || px(1, 0) != [4]byte{0xFF, 0, 0, 0xFF} || changed != (Rect{X: 0, Y: 0, W: 2, H: 1}) {
		t.Fatalf("15/16 bpp: %v %v, changed %+v", px(0, 0), px(1, 0), changed)
	}

	// Bad tiles are skipped, not fatal; a codec tile paints its plain pixels.
	changed, skipped = f.Apply([]BitmapRect{
		{X: 0, Y: 0, W: 2, H: 2, BPP: 24, Data: []byte{1, 2}},                   // too short
		{X: 0, Y: 0, W: 2, H: 2, BPP: 16, Compressed: true, Data: []byte{0xF3}}, // bad RLE
		{X: 0, Y: 0, W: 2, H: 2, BPP: 8, Data: make([]byte, 4)},                 // depth not supported
		{CodecID: 3, Pixels: []BitmapRect{{X: 0, Y: 2, W: 1, H: 1, BPP: 24, Data: []byte{9, 9, 9}}}},
	})
	if skipped != 3 || changed != (Rect{X: 0, Y: 2, W: 1, H: 1}) || px(0, 2) != [4]byte{9, 9, 9, 0xFF} {
		t.Fatalf("bad tiles: changed %+v, skipped %d, pixel %v", changed, skipped, px(0, 2))
	}
}

func TestRectUnion(t *testing.T) {
	a := Rect{X: 1, Y: 1, W: 2, H: 2}
	if got := (Rect{}).Union(a); got != a {
		t.Fatalf("empty ∪ a = %+v", got)
	}
	if got := a.Union(Rect{X: 5, Y: 0, W: 1, H: 1}); got != (Rect{X: 1, Y: 0, W: 5, H: 3}) {
		t.Fatalf("union %+v", got)
	}
}
