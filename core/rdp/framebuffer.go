// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

// Framebuffer is the remote desktop as the app shows it: W×H pixels of four
// bytes each (B, G, R, A — little-endian 32-bit BGRA with A = 255), rows
// top-down. It is not safe for concurrent use; the owner locks it.
type Framebuffer struct {
	W, H int
	Pix  []byte
}

// NewFramebuffer returns a black (opaque) framebuffer.
func NewFramebuffer(w, h int) *Framebuffer {
	f := &Framebuffer{W: w, H: h, Pix: make([]byte, w*h*4)}
	for i := 3; i < len(f.Pix); i += 4 {
		f.Pix[i] = 0xFF
	}
	return f
}

// Rect is a rectangle in desktop pixels.
type Rect struct {
	X, Y, W, H int
}

// Empty reports whether r covers no pixels.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

// Union returns the smallest rectangle covering r and o.
func (r Rect) Union(o Rect) Rect {
	if r.Empty() {
		return o
	}
	if o.Empty() {
		return r
	}
	x0, y0 := min(r.X, o.X), min(r.Y, o.Y)
	x1, y1 := max(r.X+r.W, o.X+o.W), max(r.Y+r.H, o.Y+o.H)
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// Apply paints the rectangles ReadUpdate returned and reports the area that
// changed. Tiles it cannot decode are skipped (and counted in skipped), so a
// single bad tile costs a patch of the picture, never the session.
func (f *Framebuffer) Apply(rects []BitmapRect) (changed Rect, skipped int) {
	for _, r := range rects {
		if r.CodecID != 0 {
			// A codec tile carries its plain picture alongside.
			c, s := f.Apply(r.Pixels)
			changed, skipped = changed.Union(c), skipped+s
			continue
		}
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		bpp := r.BPP
		if bpp == 0 {
			bpp = 16
		}
		px := r.Data
		if r.Compressed {
			var err error
			if px, err = rleDecompressDepth(r.Data, r.W, r.H, bpp); err != nil {
				skipped++
				continue
			}
		}
		var ok bool
		switch bpp {
		case 24:
			ok = f.blit(r, px, 3, func(p []byte) (byte, byte, byte) { return p[0], p[1], p[2] })
		case 16:
			ok = f.blit(r, px, 2, rgb565)
		case 15:
			ok = f.blit(r, px, 2, rgb555)
		}
		if !ok {
			skipped++
			continue
		}
		changed = changed.Union(f.clip(Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}))
	}
	return changed, skipped
}

// blit copies a tile of ps-byte pixels, stored bottom-up as RDP bitmaps are,
// converting each pixel to B, G, R with conv.
func (f *Framebuffer) blit(r BitmapRect, px []byte, ps int, conv func([]byte) (b, g, r byte)) bool {
	if len(px) < r.W*r.H*ps {
		return false
	}
	for row := 0; row < r.H; row++ {
		y := r.Y + row
		if y < 0 || y >= f.H {
			continue
		}
		src := (r.H - 1 - row) * r.W * ps // bottom-up source → top-down destination
		for col := 0; col < r.W; col++ {
			x := r.X + col
			if x < 0 || x >= f.W {
				continue
			}
			b, g, rr := conv(px[src+col*ps:])
			d := (y*f.W + x) * 4
			f.Pix[d], f.Pix[d+1], f.Pix[d+2], f.Pix[d+3] = b, g, rr, 0xFF
		}
	}
	return true
}

func (f *Framebuffer) clip(r Rect) Rect {
	x0, y0 := max(r.X, 0), max(r.Y, 0)
	x1, y1 := min(r.X+r.W, f.W), min(r.Y+r.H, f.H)
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// rgb565 expands a little-endian RGB565 pixel to 8 bits per channel.
func rgb565(p []byte) (b, g, r byte) {
	v := uint16(p[0]) | uint16(p[1])<<8
	r5, g6, b5 := byte(v>>11&0x1F), byte(v>>5&0x3F), byte(v&0x1F)
	return b5<<3 | b5>>2, g6<<2 | g6>>4, r5<<3 | r5>>2
}

// rgb555 expands a little-endian RGB555 pixel to 8 bits per channel.
func rgb555(p []byte) (b, g, r byte) {
	v := uint16(p[0]) | uint16(p[1])<<8
	r5, g5, b5 := byte(v>>10&0x1F), byte(v>>5&0x1F), byte(v&0x1F)
	return b5<<3 | b5>>2, g5<<3 | g5>>2, r5<<3 | r5>>2
}
