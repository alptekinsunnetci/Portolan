// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"testing"

	"github.com/alptekinsunnetci/Portolan/core/rdp/egfx"
)

// gfxPDU builds one RDPGFX message: header, then body.
func gfxPDU(cmd uint16, body ...[]byte) []byte {
	var b bytes.Buffer
	for _, p := range body {
		b.Write(p)
	}
	out := make([]byte, 8, 8+b.Len())
	binary.LittleEndian.PutUint16(out[0:], cmd)
	binary.LittleEndian.PutUint32(out[4:], uint32(8+b.Len()))
	return append(out, b.Bytes()...)
}

func le16(v ...int) []byte {
	out := make([]byte, 0, 2*len(v))
	for _, x := range v {
		out = binary.LittleEndian.AppendUint16(out, uint16(x))
	}
	return out
}

func le32(v ...int) []byte {
	out := make([]byte, 0, 4*len(v))
	for _, x := range v {
		out = binary.LittleEndian.AppendUint32(out, uint32(x))
	}
	return out
}

// zgfxRaw wraps messages the way a server sends an uncompressed segment.
func zgfxRaw(msgs ...[]byte) []byte {
	out := []byte{0xE0, 0x04}
	for _, m := range msgs {
		out = append(out, m...)
	}
	return out
}

func createSurface(id, w, h int) []byte {
	return gfxPDU(egfx.CmdCreateSurface, le16(id, w, h), []byte{0x20})
}
func mapSurface(id, x, y int) []byte {
	return gfxPDU(egfx.CmdMapSurfaceToOutput, le16(id, 0), le32(x, y))
}
func startFrame(id int) []byte { return gfxPDU(egfx.CmdStartFrame, le32(0, id)) }
func endFrame(id int) []byte   { return gfxPDU(egfx.CmdEndFrame, le32(id)) }

// uncompressed paints a w×h block whose pixel (x, y) is pix(x, y) as BGRX.
func uncompressed(id, left, top, w, h int, pix func(x, y int) [3]byte) []byte {
	data := make([]byte, 0, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := pix(x, y)
			data = append(data, p[0], p[1], p[2], 0) // alpha 0, as XRGB sends it
		}
	}
	return gfxPDU(egfx.CmdWireToSurface1, le16(id, egfx.CodecUncompressed), []byte{0x20},
		le16(left, top, left+w, top+h), le32(len(data)), data)
}

type gfxHarness struct {
	g    *gfxClient
	sent [][]byte
}

func newGfxHarness() *gfxHarness {
	h := &gfxHarness{}
	h.g = newGfxClient(func(b []byte) { h.sent = append(h.sent, b) })
	return h
}

func (h *gfxHarness) feed(t *testing.T, msgs ...[]byte) {
	t.Helper()
	h.g.receive(zgfxRaw(msgs...))
	if h.g.errs > 0 {
		t.Fatalf("graphics errors: %d, first %q", h.g.errs, h.g.firstErr)
	}
}

// pixelAt reads desktop pixel (x, y) out of the rectangles ReadUpdate would
// return — exactly as the relay and the recorder do: 24bpp BGR, bottom-up.
func pixelAt(rects []BitmapRect, x, y int) ([3]byte, bool) {
	var got [3]byte
	found := false
	for _, r := range rects {
		if x < r.X || x >= r.X+r.W || y < r.Y || y >= r.Y+r.H {
			continue
		}
		i := ((r.H-1-(y-r.Y))*r.W + (x - r.X)) * 3
		got, found = [3]byte{r.Data[i], r.Data[i+1], r.Data[i+2]}, true
	}
	return got, found
}

func checkWireShape(t *testing.T, rects []BitmapRect) {
	t.Helper()
	for _, r := range rects {
		if r.BPP != 24 || r.Compressed {
			t.Errorf("rect %+v: want raw 24bpp", r)
		}
		if r.W%4 != 0 {
			t.Errorf("rect at (%d,%d) is %d wide; mstsc shears any width not a multiple of 4", r.X, r.Y, r.W)
		}
		if len(r.Data) != r.W*r.H*3 {
			t.Errorf("rect %dx%d carries %d bytes", r.W, r.H, len(r.Data))
		}
		if len(r.Data) > MaxBitmapPayload {
			t.Errorf("rect of %d bytes exceeds MaxBitmapPayload %d", len(r.Data), MaxBitmapPayload)
		}
	}
}

// THE WHOLE POINT: a frame's pixels come out together at EndFrame — not
// before — at the right place on the desktop, upright, and the frame is
// acknowledged (without the acknowledgement the server stops sending).
func TestAFrameIsDeliveredWholeAtEndFrameAndAcknowledged(t *testing.T) {
	h := newGfxHarness()
	pat := func(x, y int) [3]byte { return [3]byte{byte(x), byte(y), byte(x ^ y)} }
	h.feed(t, createSurface(1, 128, 64), mapSurface(1, 16, 8), startFrame(7),
		uncompressed(1, 4, 2, 100, 50, pat))
	if got := h.g.takeReady(); len(got) != 0 {
		t.Fatalf("%d rects handed over before EndFrame; a half-painted frame is the trickle this replaces", len(got))
	}
	h.feed(t, endFrame(7))
	rects := h.g.takeReady()
	if len(rects) == 0 {
		t.Fatal("nothing handed over at EndFrame")
	}
	checkWireShape(t, rects)
	for _, pt := range [][2]int{{4, 2}, {50, 30}, {103, 51}, {64, 0 + 2}} {
		x, y := pt[0], pt[1]
		got, ok := pixelAt(rects, 16+x, 8+y)
		if !ok {
			t.Errorf("surface pixel (%d,%d) not delivered", x, y)
			continue
		}
		if want := pat(x-4, y-2); got != want {
			t.Errorf("surface pixel (%d,%d) = %v, want %v", x, y, got, want)
		}
	}
	last := h.sent[len(h.sent)-1]
	pdus, err := egfx.Split(last)
	if err != nil || len(pdus) != 1 || pdus[0].Cmd != egfx.CmdFrameAcknowledge {
		t.Fatalf("last message sent %x is not a frame acknowledgement", last)
	}
	if id := binary.LittleEndian.Uint32(pdus[0].Body[4:8]); id != 7 {
		t.Errorf("acknowledged frame %d, want 7", id)
	}
}

// A frame that repaints what the operator already has sends nothing — but is
// still acknowledged. A forced refresh sends everything regardless.
func TestUnchangedPixelsAreNotResentButRefreshResendsAll(t *testing.T) {
	h := newGfxHarness()
	flat := func(int, int) [3]byte { return [3]byte{1, 2, 3} }
	h.feed(t, createSurface(1, 64, 64), mapSurface(1, 0, 0),
		startFrame(1), uncompressed(1, 0, 0, 64, 64, flat), endFrame(1))
	if len(h.g.takeReady()) == 0 {
		t.Fatal("first paint not delivered")
	}
	acks := len(h.sent)
	h.feed(t, startFrame(2), uncompressed(1, 0, 0, 64, 64, flat), endFrame(2))
	if got := h.g.takeReady(); len(got) != 0 {
		t.Errorf("an identical repaint sent %d rects; the operator already has these pixels", len(got))
	}
	if len(h.sent) != acks+1 {
		t.Errorf("identical frame not acknowledged; the server would stall")
	}
	h.feed(t, startFrame(3), uncompressed(1, 10, 10, 2, 2, func(int, int) [3]byte { return [3]byte{9, 9, 9} }), endFrame(3))
	rects := h.g.takeReady()
	if len(rects) == 0 {
		t.Fatal("a changed pixel was not sent")
	}
	if got, _ := pixelAt(rects, 11, 11); got != [3]byte{9, 9, 9} {
		t.Errorf("changed pixel delivered as %v", got)
	}
	h.g.refreshAll()
	rects = h.g.takeReady()
	covered := 0
	for _, r := range rects {
		covered += r.W * r.H
	}
	if covered != 64*64 {
		t.Errorf("refresh covered %d pixels, want the whole 64x64 surface", covered)
	}
}

// Many small region rectangles in one 64x64 cell go out as ONE rectangle; a
// rectangle crossing a cell boundary goes out per cell.
func TestDirtyRectanglesCoalescePerCell(t *testing.T) {
	got := coalesceCells([]surfaceRect{
		{1, egfx.Rect{X: 2, Y: 3, W: 4, H: 4}},
		{1, egfx.Rect{X: 20, Y: 30, W: 5, H: 5}},
		{1, egfx.Rect{X: 2, Y: 3, W: 4, H: 4}}, // painted twice
	})
	if len(got) != 1 || got[0].r != (egfx.Rect{X: 2, Y: 3, W: 23, H: 32}) {
		t.Errorf("one cell: got %+v, want the bounding box 2,3 23x32", got)
	}
	got = coalesceCells([]surfaceRect{{1, egfx.Rect{X: 60, Y: 0, W: 10, H: 2}}})
	if len(got) != 2 || got[0].r != (egfx.Rect{X: 60, Y: 0, W: 4, H: 2}) || got[1].r != (egfx.Rect{X: 64, Y: 0, W: 6, H: 2}) {
		t.Errorf("cell boundary: got %+v", got)
	}
	got = coalesceCells([]surfaceRect{{1, egfx.Rect{X: 0, Y: 0, W: 1, H: 1}}, {2, egfx.Rect{X: 0, Y: 0, W: 1, H: 1}}})
	if len(got) != 2 {
		t.Errorf("two surfaces share a cell index but not pixels: got %+v", got)
	}
}

// A surface whose width is not on the 4-pixel grid still yields only
// 4-aligned widths, by reading real pixels to the LEFT rather than past the
// edge.
func TestAnUnalignedSurfaceEdgeStaysOnTheGrid(t *testing.T) {
	h := newGfxHarness()
	pat := func(x, y int) [3]byte { return [3]byte{byte(x), byte(y), 7} }
	h.feed(t, createSurface(1, 70, 3), mapSurface(1, 0, 0), startFrame(1),
		uncompressed(1, 0, 0, 70, 3, pat), endFrame(1))
	rects := h.g.takeReady()
	checkWireShape(t, rects)
	for _, r := range rects {
		if r.X+r.W > 70 {
			t.Errorf("rect %d..%d reads past the 70-pixel surface", r.X, r.X+r.W)
		}
	}
	if got, ok := pixelAt(rects, 69, 2); !ok || got != pat(69, 2) {
		t.Errorf("edge pixel = %v (%v), want %v", got, ok, pat(69, 2))
	}
}

// Solid fill, a scroll (overlapping surface-to-surface copy) and the surface
// cache all move pixels without a codec; ignoring them leaves stale pixels.
func TestFillScrollAndCacheMovePixels(t *testing.T) {
	h := newGfxHarness()
	rowColour := func(_, y int) [3]byte { return [3]byte{byte(10 * y), 0, 0} }
	h.feed(t, createSurface(1, 8, 4), mapSurface(1, 0, 0), startFrame(1),
		uncompressed(1, 0, 0, 8, 4, rowColour), endFrame(1))
	h.g.takeReady()
	s := h.g.surfaces[1]
	px := func(x, y int) [3]byte {
		o := (y*s.W + x) * 4
		return [3]byte{s.Pix[o], s.Pix[o+1], s.Pix[o+2]}
	}

	// Scroll up by one row: rows 1..3 to y=0. Source and destination overlap.
	h.feed(t, startFrame(2), gfxPDU(egfx.CmdSurfaceToSurface, le16(1, 1), le16(0, 1, 8, 4), le16(1, 0, 0)), endFrame(2))
	for y := 0; y < 3; y++ {
		if got, want := px(3, y), rowColour(0, y+1); got != want {
			t.Errorf("after scroll row %d = %v, want %v", y, got, want)
		}
	}
	if len(h.g.takeReady()) == 0 {
		t.Error("the scroll was not sent to the operator")
	}

	// Solid fill: colour bytes are B, G, R, X.
	h.feed(t, startFrame(3), gfxPDU(egfx.CmdSolidFill, le16(1), []byte{5, 6, 7, 0}, le16(1), le16(2, 2, 4, 3)), endFrame(3))
	if got := px(3, 2); got != [3]byte{5, 6, 7} {
		t.Errorf("filled pixel = %v", got)
	}

	// Cache a 2x1 tile from (2,2), paint it at (6,0); evict, and a later
	// cache-to-surface of that slot paints nothing.
	key := make([]byte, 8)
	h.feed(t, gfxPDU(egfx.CmdSurfaceToCache, le16(1), key, le16(3), le16(2, 2, 4, 3)),
		startFrame(4), gfxPDU(egfx.CmdCacheToSurface, le16(3, 1), le16(1, 6, 0)), endFrame(4))
	if got := px(6, 0); got != [3]byte{5, 6, 7} {
		t.Errorf("cache-to-surface pixel = %v", got)
	}
	h.feed(t, gfxPDU(egfx.CmdEvictCacheEntry, le16(3)),
		startFrame(5), gfxPDU(egfx.CmdCacheToSurface, le16(3, 1), le16(1, 0, 3)), endFrame(5))
	if got := px(0, 3); got == ([3]byte{5, 6, 7}) {
		t.Error("an evicted cache slot still painted")
	}
	if h.g.cacheBytes != 0 {
		t.Errorf("cache accounting %d bytes after eviction, want 0", h.g.cacheBytes)
	}
}

// Sizes come off the wire; a server cannot make the gateway allocate without
// bound.
func TestSurfaceAndCacheAllocationsAreBounded(t *testing.T) {
	h := newGfxHarness()
	h.g.receive(zgfxRaw(createSurface(1, gfxMaxSurfaceSide+1, 10)))
	if h.g.surfaces[1] != nil {
		t.Error("an oversized surface was allocated")
	}
	for id := 2; id < 6; id++ {
		h.g.receive(zgfxRaw(createSurface(id, 4096, 4096))) // 64MB each
	}
	if h.g.surfaceBytes > gfxMaxSurfaceBytes {
		t.Errorf("surfaces hold %d bytes, budget %d", h.g.surfaceBytes, gfxMaxSurfaceBytes)
	}
	// Re-creating a surface id replaces it rather than leaking its budget.
	g := newGfxHarness().g
	for i := 0; i < 50; i++ {
		g.receive(zgfxRaw(createSurface(1, 1000, 1000)))
	}
	if g.surfaces[1] == nil || g.surfaceBytes != 1000*1000*4 {
		t.Errorf("after 50 re-creates: surface=%v bytes=%d", g.surfaces[1] != nil, g.surfaceBytes)
	}
	if err := g.cachePut(gfxMaxCacheSlots+1, egfx.Tile{}); err == nil {
		t.Error("a cache slot past the maximum was accepted")
	}
	g.cacheBytes = gfxMaxCacheBytes - 2
	if err := g.cachePut(1, egfx.Tile{W: 1, H: 1, Pix: make([]byte, 4)}); err == nil {
		t.Error("a tile past the cache budget was accepted")
	}
}

// Whatever a broken or hostile target sends, the reader goroutine survives:
// garbage is counted as errors, never a panic.
func TestGarbageGraphicsTrafficDoesNotPanic(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	h := newGfxHarness()
	h.g.receive(zgfxRaw(createSurface(1, 256, 256), mapSurface(1, 0, 0)))
	cmds := []uint16{egfx.CmdWireToSurface1, egfx.CmdSolidFill, egfx.CmdSurfaceToSurface,
		egfx.CmdSurfaceToCache, egfx.CmdCacheToSurface, egfx.CmdCreateSurface, egfx.CmdEndFrame}
	for i := 0; i < 3000; i++ {
		body := make([]byte, rng.Intn(64))
		rng.Read(body)
		if len(body) >= 2 && rng.Intn(2) == 0 {
			body[0], body[1] = 1, 0 // aim at the real surface
		}
		h.g.receive(zgfxRaw(gfxPDU(cmds[rng.Intn(len(cmds))], body)))
		junk := make([]byte, rng.Intn(80))
		rng.Read(junk)
		h.g.receive(junk)
	}
	h.g.takeReady()
	h.g.refreshAll()
}

func TestParseGraphics(t *testing.T) {
	for _, tc := range []struct {
		in        string
		on, known bool
	}{
		{"", false, true}, {"legacy", false, true}, {" EGFX ", true, true}, {"egfx", true, true},
		{"rdp8", false, false}, {"gfx", false, false},
	} {
		on, known := ParseGraphics(tc.in)
		if on != tc.on || known != tc.known {
			t.Errorf("ParseGraphics(%q) = %v,%v want %v,%v", tc.in, on, known, tc.on, tc.known)
		}
	}
}

// rfxGrey builds a complete RemoteFX message — region, then a tileset of one
// tile with empty components, which decodes to mid grey — the shape Windows
// sends on the pipeline.
func rfxGrey(rx, ry, rw, rh, xIdx, yIdx int) []byte {
	block := func(typ int, body []byte) []byte {
		out := le16(typ)
		out = append(out, le32(6+len(body))...)
		return append(out, body...)
	}
	region := append([]byte{1, 0, 1}, le16(1, rx, ry, rw, rh, 0xCAC1, 1)...)
	tile := append([]byte{0, 0, 0}, le16(xIdx, yIdx, 0, 0, 0)...)
	tb := block(0xCAC3, tile)
	ts := append([]byte{1, 0}, le16(0xCAC2, 0, 4<<10)...)
	ts = append(ts, 1, 0x40)
	ts = append(ts, le16(1)...)
	ts = append(ts, le32(len(tb))...)
	ts = append(ts, 0x66, 0x66, 0x66, 0x66, 0x66)
	ts = append(ts, tb...)
	return append(block(0xCCC6, region), block(0xCCC7, ts)...)
}

func caVideo(id, left, top, right, bottom int, msg []byte) []byte {
	return gfxPDU(egfx.CmdWireToSurface1, le16(id, egfx.CodecCAVideo), []byte{0x20},
		le16(left, top, right, bottom), le32(len(msg)), msg)
}

// WITH a RemoteFX-capable operator, the target's message goes out as it came
// — one codec rectangle, placed on the desktop — carrying the same picture as
// plain pixels for whoever cannot decode it.
func TestRemoteFXIsForwardedAsItCame(t *testing.T) {
	h := newGfxHarness()
	h.g.passRFX = true
	msg := rfxGrey(8, 4, 20, 10, 0, 0)
	h.feed(t, createSurface(1, 256, 128), mapSurface(1, 16, 8), startFrame(1),
		caVideo(1, 64, 32, 128, 96, msg), endFrame(1))
	rects := h.g.takeReady()
	if len(rects) != 1 || rects[0].CodecID == 0 {
		t.Fatalf("got %d rects (%+v); want one codec rectangle", len(rects), rects)
	}
	r := rects[0]
	if !bytes.Equal(r.Data, msg) {
		t.Error("the forwarded bytes are not the target's message")
	}
	if r.X != 16+64 || r.Y != 8+32 || r.W != 64 || r.H != 64 {
		t.Errorf("destination %d,%d %dx%d; want the surface origin plus the message's: 80,40 64x64", r.X, r.Y, r.W, r.H)
	}
	checkWireShape(t, r.Pixels)
	grey := [3]byte{128, 128, 128}
	for _, pt := range [][2]int{{16 + 72, 8 + 36}, {16 + 91, 8 + 45}} {
		if got, ok := pixelAt(r.Pixels, pt[0], pt[1]); !ok || got != grey {
			t.Errorf("plain form at %v = %v (%v), want mid grey", pt, got, ok)
		}
	}
	if _, ok := pixelAt(r.Pixels, 16+64, 8+60); ok {
		t.Error("the plain form covers pixels the message does not paint")
	}
	// The operator now HAS those pixels: repainting them identically sends
	// nothing more.
	h.feed(t, startFrame(2), uncompressed(1, 72, 36, 20, 10, func(int, int) [3]byte { return grey }), endFrame(2))
	if got := h.g.takeReady(); len(got) != 0 {
		t.Errorf("an identical repaint after a forwarded message sent %d rects", len(got))
	}
}

// A frame with a forwarded message AND a plain command sends the message
// first and the bitmaps after, read at the end of the frame — so a fill that
// lands on top of the message's area wins, as it did on the target.
func TestForwardedMessageThenBitmapsInOneFrame(t *testing.T) {
	h := newGfxHarness()
	h.g.passRFX = true
	h.feed(t, createSurface(1, 128, 64), mapSurface(1, 0, 0), startFrame(1),
		caVideo(1, 0, 0, 64, 64, rfxGrey(0, 0, 64, 64, 0, 0)),
		gfxPDU(egfx.CmdSolidFill, le16(1), []byte{1, 2, 3, 0}, le16(1), le16(4, 4, 8, 8)),
		endFrame(1))
	rects := h.g.takeReady()
	if len(rects) < 2 || rects[0].CodecID == 0 {
		t.Fatalf("got %+v; want the codec rectangle first", rects)
	}
	plain := rects[1:]
	for _, r := range plain {
		if r.CodecID != 0 {
			t.Fatal("a second codec rectangle after the bitmaps")
		}
	}
	if got, ok := pixelAt(plain, 5, 5); !ok || got != [3]byte{1, 2, 3} {
		t.Errorf("filled pixel after the message = %v (%v), want the fill", got, ok)
	}
}

// Nothing is forwarded that the operator's client could not place: without a
// RemoteFX operator, on an unmapped surface, or past the surface's edge, the
// message is sent as bitmaps exactly as before.
func TestRemoteFXFallsBackToBitmapsWhenItCannotBeForwarded(t *testing.T) {
	for name, tc := range map[string]struct {
		pass       bool
		mapped     bool
		surfW      int
		left, top  int
		wantCodecs bool
	}{
		"forwarded":         {true, true, 128, 0, 0, true},
		"operator lacks it": {false, true, 128, 0, 0, false},
		"surface unmapped":  {true, false, 128, 0, 0, false},
		"past the edge":     {true, true, 100, 64, 0, false},
	} {
		h := newGfxHarness()
		h.g.passRFX = tc.pass
		msgs := [][]byte{createSurface(1, tc.surfW, 64)}
		if tc.mapped {
			msgs = append(msgs, mapSurface(1, 0, 0))
		}
		msgs = append(msgs, startFrame(1), caVideo(1, tc.left, tc.top, tc.left+64, tc.top+64, rfxGrey(0, 0, 64, 64, 0, 0)), endFrame(1))
		h.g.receive(zgfxRaw(msgs...))
		codecs := 0
		for _, r := range h.g.takeReady() {
			if r.CodecID != 0 {
				codecs++
			}
		}
		if (codecs > 0) != tc.wantCodecs {
			t.Errorf("%s: %d codec rectangles, want any=%v", name, codecs, tc.wantCodecs)
		}
	}
}
