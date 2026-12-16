// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/alptekinsunnetci/Portolan/core/rdp/egfx"
)

// gfxClient is the gateway's graphics-pipeline client for one target
// connection: it decompresses what the server sends, splits it into PDUs,
// keeps the target's surfaces up to date, acknowledges every frame, and hands
// each finished frame to ReadUpdate as ONE batch of 24bpp rectangles.
//
// It runs entirely on the connection's reader goroutine: receive, takeReady
// and refreshAll are only ever called from ReadUpdate. Other goroutines ask
// for a repaint through Client.refreshWanted, never by touching this.
type gfxClient struct {
	zgfx *egfx.Decompressor
	// send writes a client-to-server graphics message.
	send func([]byte)

	rfx      *egfx.RFXDecoder
	surfaces map[uint16]*egfx.Surface
	origins  map[uint16][2]int // where each mapped surface sits on the desktop
	deskW    int
	deskH    int
	// dirty is what the frame in progress has painted, per surface, in that
	// surface's coordinates; handed over at EndFrame as ONE unit.
	dirty []surfaceRect
	// ready holds finished frames' rectangles until ReadUpdate takes them.
	ready []BitmapRect
	// cache is the server-managed surface cache (SurfaceToCache /
	// CacheToSurface), bounded by gfxMaxCacheBytes.
	cache      map[int]egfx.Tile
	cacheBytes int
	// surfaceBytes bounds what CreateSurface may allocate: the sizes come
	// off the wire.
	surfaceBytes int
	// sent mirrors, per surface, the pixels the operator was last sent, so a
	// cell the server repainted with the same pixels is not sent again.
	sent map[uint16][]byte

	// passRFX forwards the target's RemoteFX messages to the operator as they
	// are (see codedUpdate); coded holds the frame in progress's.
	passRFX bool
	coded   []codedUpdate

	confirmed   egfx.CapsConfirm
	haveConfirm bool
	frames      uint32
	cmds        map[uint16]int
	codecs      map[uint16]int
	codecBytes  map[uint16]int
	errs        int
	firstErr    string
	// What decoding costs, measured where it happens: on the reader
	// goroutine, so it is time the relay spends blocked "waiting for the
	// target" (target_wait_ms) without the target being at fault.
	decodeTotal time.Duration
	decodeWorst time.Duration
	decodeMsgs  int
}

func newGfxClient(send func([]byte)) *gfxClient {
	return &gfxClient{
		zgfx: egfx.NewDecompressor(), send: send,
		rfx: egfx.NewRFXDecoder(), surfaces: map[uint16]*egfx.Surface{}, origins: map[uint16][2]int{},
		cache: map[int]egfx.Tile{}, sent: map[uint16][]byte{},
		cmds: map[uint16]int{}, codecs: map[uint16]int{}, codecBytes: map[uint16]int{},
	}
}

// start opens the conversation: the client speaks first, with its
// capabilities.
func (g *gfxClient) start() { g.send(egfx.CapsAdvertise(gfxCapsFlags)) }

// gfxCapsFlags is advertised with version 8. A variable so the development
// probe can measure what each flag makes the server do.
var gfxCapsFlags uint32 = 0x1 // THINCLIENT: measured to make Windows send ONLY RemoteFX

// Bounds on what the server can make the gateway allocate. The cache budget is
// the one MS-RDPEGFX gives a version-8 client (100MB); the surface budget fits
// two 4K monitors with room to spare.
const (
	gfxMaxCacheSlots   = 4096
	gfxMaxCacheBytes   = 100 << 20
	gfxMaxSurfaceSide  = 8192
	gfxMaxSurfaceBytes = 160 << 20
)

// receive handles one complete server-to-client graphics message.
func (g *gfxClient) receive(msg []byte) {
	start := time.Now()
	defer func() {
		d := time.Since(start)
		g.decodeTotal += d
		g.decodeMsgs++
		g.decodeWorst = max(g.decodeWorst, d)
	}()
	plain, err := g.zgfx.Decompress(msg)
	if err != nil {
		g.fail(err)
		return
	}
	pdus, err := egfx.Split(plain)
	if err != nil {
		g.fail(err)
	}
	for _, p := range pdus {
		g.cmds[p.Cmd]++
		switch p.Cmd {
		case egfx.CmdCapsConfirm:
			if c, err := egfx.ParseCapsConfirm(p.Body); err == nil {
				g.confirmed, g.haveConfirm = c, true
			}
		case egfx.CmdResetGraphics:
			if w, h, err := egfx.ParseResetGraphics(p.Body); err == nil {
				g.deskW, g.deskH = w, h
			}
		case egfx.CmdCreateSurface:
			if c, err := egfx.ParseCreateSurface(p.Body); err == nil {
				g.createSurface(c)
			}
		case egfx.CmdDeleteSurface:
			if id, err := egfx.ParseSurfaceID(p.Body); err == nil {
				if old := g.surfaces[id]; old != nil {
					g.surfaceBytes -= len(old.Pix)
				}
				delete(g.surfaces, id)
				delete(g.origins, id)
				delete(g.sent, id)
			}
		case egfx.CmdMapSurfaceToOutput:
			if m, err := egfx.ParseMapSurfaceToOutput(p.Body); err == nil {
				g.origins[m.SurfaceID] = [2]int{m.X, m.Y}
			}
		case egfx.CmdWireToSurface1:
			w, err := egfx.ParseWireToSurface1(p.Body)
			if err != nil {
				g.fail(err)
				continue
			}
			g.codecs[w.Codec]++
			g.codecBytes[w.Codec] += len(w.Data)
			if err := g.wireToSurface(w); err != nil {
				g.fail(err)
			}
		case egfx.CmdSolidFill:
			f, err := egfx.ParseSolidFill(p.Body)
			if err != nil {
				g.fail(err)
				continue
			}
			if s := g.surfaces[f.SurfaceID]; s != nil {
				for _, r16 := range f.Rects {
					if r, ok := s.Clip(r16); ok {
						s.Fill(r, f.B, f.G, f.R)
						g.mark(f.SurfaceID, r)
					}
				}
			}
		case egfx.CmdSurfaceToSurface:
			c, err := egfx.ParseSurfaceToSurface(p.Body)
			if err != nil {
				g.fail(err)
				continue
			}
			src, dst := g.surfaces[c.Src], g.surfaces[c.Dst]
			if src == nil || dst == nil {
				continue
			}
			r, ok := src.Clip(c.Rect)
			if !ok {
				continue
			}
			// Lifted out first: source and destination overlap on a scroll.
			t := src.Extract(r)
			for _, pt := range c.Points {
				if put, ok := dst.Put(t, pt.X, pt.Y); ok {
					g.mark(c.Dst, put)
				}
			}
		case egfx.CmdSurfaceToCache:
			c, err := egfx.ParseSurfaceToCache(p.Body)
			if err != nil {
				g.fail(err)
				continue
			}
			s := g.surfaces[c.SurfaceID]
			if s == nil {
				continue
			}
			if r, ok := s.Clip(c.Rect); ok {
				if err := g.cachePut(c.Slot, s.Extract(r)); err != nil {
					g.fail(err)
				}
			}
		case egfx.CmdCacheToSurface:
			c, err := egfx.ParseCacheToSurface(p.Body)
			if err != nil {
				g.fail(err)
				continue
			}
			t, ok := g.cache[c.Slot]
			s := g.surfaces[c.SurfaceID]
			if !ok || s == nil {
				continue
			}
			for _, pt := range c.Points {
				if put, ok := s.Put(t, pt.X, pt.Y); ok {
					g.mark(c.SurfaceID, put)
				}
			}
		case egfx.CmdEvictCacheEntry:
			if slot, err := egfx.ParseEvictCacheEntry(p.Body); err == nil {
				g.cacheDrop(slot)
			}
		case egfx.CmdEndFrame:
			// THE FLOW CONTROL. Without this the server stops after a few
			// frames and the picture freezes.
			if id, err := egfx.ParseFrameID(p.Cmd, p.Body); err == nil {
				g.frames++
				// THE WHOLE FRAME, AT ONCE. This is the point of the pipeline:
				// everything the frame painted goes out together, instead of
				// tile by tile as the legacy path trickled it.
				g.endFrame()
				g.send(egfx.FrameAcknowledge(id, g.frames))
			}
		}
	}
}

// codedUpdate is one RemoteFX message kept, undecoded, for the operator.
//
// MEASURED: re-encoding what the target sent costs the operator's link 4.4x
// the bytes — 18.6MB where the target sent 4.2MB, over twelve seconds of real
// use — because RemoteFX output is photographic and the bitmap path's RLE
// finds no runs in it. Every message Windows sends on the pipeline is a
// complete, self-contained RemoteFX stream (sync, context, versions, channels,
// frame begin, region, tileset, frame end — measured), which is exactly what a
// RemoteFX-capable client takes in a Surface Bits command. So the operator gets
// the target's own bytes, and the gateway still decodes them for itself:
// recording, shadowing, refresh and every non-codec command need the pixels.
type codedUpdate struct {
	id     uint16
	x, y   int // destination origin on the surface
	w, h   int // destination bound
	data   []byte
	region []egfx.Rect // what the message paints, in surface coordinates
}

// gfxPassCodecID tags a forwarded tile; the operator's leg retags it with the
// id its own client gave RemoteFX.
const gfxPassCodecID = codecIDRemoteFX

// keepCoded decides whether a decoded RemoteFX message can go to the operator
// as it is, and keeps it if so. It cannot when its surface is not on the
// desktop or its destination runs past the surface: the operator's client
// would paint where the gateway cannot account for it.
func (g *gfxClient) keepCoded(w egfx.WireToSurface1, s *egfx.Surface, region []egfx.Rect) bool {
	if !g.passRFX || len(region) == 0 {
		return false
	}
	if _, mapped := g.origins[w.SurfaceID]; !mapped {
		return false
	}
	x, y := w.Dest.Left, w.Dest.Top
	x1, y1 := max(w.Dest.Right, x), max(w.Dest.Bottom, y)
	for _, r := range region {
		x1, y1 = max(x1, r.X+r.W), max(y1, r.Y+r.H)
	}
	if x < 0 || y < 0 || x1 > s.W || y1 > s.H || x1 <= x || y1 <= y {
		return false
	}
	g.coded = append(g.coded, codedUpdate{
		id: w.SurfaceID, x: x, y: y, w: x1 - x, h: y1 - y,
		data: append([]byte(nil), w.Data...), region: region,
	})
	return true
}

// mark records that the frame in progress painted r on a surface.
func (g *gfxClient) mark(id uint16, r egfx.Rect) {
	g.dirty = append(g.dirty, surfaceRect{id: id, r: r})
}

func (g *gfxClient) createSurface(c egfx.CreateSurface) {
	if c.W <= 0 || c.H <= 0 || c.W > gfxMaxSurfaceSide || c.H > gfxMaxSurfaceSide {
		g.fail(fmt.Errorf("egfx: surface %d of %dx%d refused", c.SurfaceID, c.W, c.H))
		return
	}
	if old := g.surfaces[c.SurfaceID]; old != nil {
		g.surfaceBytes -= len(old.Pix)
		delete(g.surfaces, c.SurfaceID)
	}
	delete(g.sent, c.SurfaceID)
	if g.surfaceBytes+c.W*c.H*4 > gfxMaxSurfaceBytes {
		g.fail(fmt.Errorf("egfx: surface %d of %dx%d exceeds the surface budget", c.SurfaceID, c.W, c.H))
		return
	}
	s := egfx.NewSurface(c.W, c.H)
	g.surfaces[c.SurfaceID] = s
	g.surfaceBytes += len(s.Pix)
}

// wireToSurface decodes one encoded update onto its surface.
func (g *gfxClient) wireToSurface(w egfx.WireToSurface1) error {
	s := g.surfaces[w.SurfaceID]
	if s == nil {
		return nil
	}
	tw, th := w.Dest.Right-w.Dest.Left, w.Dest.Bottom-w.Dest.Top
	switch w.Codec {
	case egfx.CodecCAVideo:
		rects, err := g.rfx.Decode(w.Data, s, w.Dest.Left, w.Dest.Top)
		if err == nil && g.keepCoded(w, s, rects) {
			return nil
		}
		for _, r := range rects {
			g.mark(w.SurfaceID, r)
		}
		return err
	case egfx.CodecUncompressed:
		if tw <= 0 || th <= 0 || tw > gfxMaxSurfaceSide || th > gfxMaxSurfaceSide || len(w.Data) < tw*th*4 {
			return fmt.Errorf("egfx: uncompressed %dx%d with %d bytes", tw, th, len(w.Data))
		}
		// XRGB/ARGB little-endian is B, G, R, A in memory: already BGRX. The
		// fourth byte is forced opaque, as every other path writes it: a
		// painted pixel must never equal an unpainted (all-zero) one, or the
		// "already sent" check would skip it.
		t := egfx.Tile{W: tw, H: th, Pix: append([]byte(nil), w.Data[:tw*th*4]...)}
		for i := 3; i < len(t.Pix); i += 4 {
			t.Pix[i] = 0xFF
		}
		g.putTile(w.SurfaceID, s, t, w.Dest.Left, w.Dest.Top)
		return nil
	case egfx.CodecPlanar:
		bgr, err := decodePlanar32(w.Data, tw, th)
		if err != nil {
			return err
		}
		// The pipeline stores planar rows top-down (legacy bitmaps are the
		// ones stored bottom-up), so stored order is screen order here.
		t := egfx.Tile{W: tw, H: th, Pix: make([]byte, tw*th*4)}
		for i := 0; i < tw*th; i++ {
			t.Pix[i*4], t.Pix[i*4+1], t.Pix[i*4+2], t.Pix[i*4+3] = bgr[i*3], bgr[i*3+1], bgr[i*3+2], 0xFF
		}
		g.putTile(w.SurfaceID, s, t, w.Dest.Left, w.Dest.Top)
		return nil
	}
	// A codec this client did not advertise for (ClearCodec, AVC). Counted in
	// the stats; with THINCLIENT a Windows server has not been seen to send one.
	return nil
}

func (g *gfxClient) putTile(id uint16, s *egfx.Surface, t egfx.Tile, x, y int) {
	if r, ok := s.Put(t, x, y); ok {
		g.mark(id, r)
	}
}

func (g *gfxClient) cachePut(slot int, t egfx.Tile) error {
	if slot < 0 || slot > gfxMaxCacheSlots {
		return fmt.Errorf("egfx: cache slot %d out of range", slot)
	}
	g.cacheDrop(slot)
	if g.cacheBytes+len(t.Pix) > gfxMaxCacheBytes {
		return fmt.Errorf("egfx: cache budget exceeded at slot %d", slot)
	}
	g.cache[slot] = t
	g.cacheBytes += len(t.Pix)
	return nil
}

func (g *gfxClient) cacheDrop(slot int) {
	if old, ok := g.cache[slot]; ok {
		g.cacheBytes -= len(old.Pix)
		delete(g.cache, slot)
	}
}

// endFrame hands the finished frame to ReadUpdate: the forwarded RemoteFX
// messages first, in the order they arrived, then bitmaps for everything else
// the frame painted. The bitmaps are read from the surfaces as they stand at
// the END of the frame, so sending them last is always right — whatever a
// RemoteFX message drew that a later command changed, the bitmap corrects.
func (g *gfxClient) endFrame() {
	// The plain part is judged against what the operator had BEFORE this
	// frame, so it is worked out before the forwarded messages update that
	// record. When both kinds share a frame the plain part is forced: a
	// forwarded message may have painted over a cell the record still calls
	// unchanged.
	plain := g.frameRects(g.dirty, len(g.coded) > 0)
	for _, c := range g.coded {
		o, mapped := g.origins[c.id]
		if !mapped || g.surfaces[c.id] == nil {
			continue
		}
		reg := make([]surfaceRect, 0, len(c.region))
		for _, r := range c.region {
			reg = append(reg, surfaceRect{id: c.id, r: r})
		}
		g.ready = append(g.ready, BitmapRect{
			X: o[0] + c.x, Y: o[1] + c.y, W: c.w, H: c.h,
			Data: c.data, CodecID: gfxPassCodecID,
			// Forced: the operator WILL have these pixels after decoding the
			// message, so the record of what was sent must say so too.
			Pixels: g.frameRects(reg, true),
		})
	}
	g.ready = append(g.ready, plain...)
	g.dirty = g.dirty[:0]
	g.coded = g.coded[:0]
}

func (g *gfxClient) fail(err error) {
	g.errs++
	if g.firstErr == "" {
		g.firstErr = err.Error()
	}
}

func (g *gfxClient) stats() string {
	var b strings.Builder
	if g.haveConfirm {
		fmt.Fprintf(&b, "confirmed version=%#08x flags=%#x; ", g.confirmed.Version, g.confirmed.Flags)
	} else {
		b.WriteString("NO caps confirm; ")
	}
	fmt.Fprintf(&b, "frames=%d", g.frames)
	keys := make([]int, 0, len(g.cmds))
	for k := range g.cmds {
		keys = append(keys, int(k))
	}
	sort.Ints(keys)
	b.WriteString("; pdus:")
	for _, k := range keys {
		fmt.Fprintf(&b, " %s=%d", egfx.CmdName(uint16(k)), g.cmds[uint16(k)])
	}
	keys = keys[:0]
	for k := range g.codecs {
		keys = append(keys, int(k))
	}
	sort.Ints(keys)
	b.WriteString("; codecs:")
	for _, k := range keys {
		fmt.Fprintf(&b, " %s=%d(%dKB)", egfx.CodecName(uint16(k)), g.codecs[uint16(k)], g.codecBytes[uint16(k)]/1024)
	}
	if g.decodeMsgs > 0 {
		fmt.Fprintf(&b, "; decode mean=%v worst=%v over %d messages",
			(g.decodeTotal / time.Duration(g.decodeMsgs)).Round(time.Microsecond),
			g.decodeWorst.Round(time.Microsecond), g.decodeMsgs)
	}
	if g.errs > 0 {
		fmt.Fprintf(&b, "; ERRORS=%d first=%q", g.errs, g.firstErr)
	}
	return b.String()
}

// SetGraphicsCapsFlags is for the development probe only.
func SetGraphicsCapsFlags(f uint32) { gfxCapsFlags = f }

// snapshot composites every mapped surface into one desktop-sized BGRX image.
func (g *gfxClient) snapshot() (w, h int, pix []byte) {
	w, h = g.deskW, g.deskH
	if w <= 0 || h <= 0 {
		return 0, 0, nil
	}
	pix = make([]byte, w*h*4)
	for id, s := range g.surfaces {
		o, ok := g.origins[id]
		if !ok {
			continue
		}
		for y := 0; y < s.H && o[1]+y < h; y++ {
			if o[1]+y < 0 {
				continue
			}
			n := min(s.W, w-o[0])
			if n <= 0 {
				continue
			}
			copy(pix[((o[1]+y)*w+o[0])*4:], s.Pix[y*s.W*4:(y*s.W+n)*4])
		}
	}
	return w, h, pix
}

// surfaceRect is a dirty rectangle in one surface's own coordinates.
type surfaceRect struct {
	id uint16
	r  egfx.Rect
}

// takeReady hands over every finished frame's rectangles.
func (g *gfxClient) takeReady() []BitmapRect {
	out := g.ready
	g.ready = nil
	return out
}

// refreshAll queues the whole of every mapped surface as a frame. The gateway
// holds the target's full picture, so a tab coming back to the front is
// repainted from here — no round trip to the target, and no waiting for it to
// decide something changed.
func (g *gfxClient) refreshAll() {
	var all []surfaceRect
	for id, s := range g.surfaces {
		if _, ok := g.origins[id]; ok {
			all = append(all, surfaceRect{id: id, r: egfx.Rect{W: s.W, H: s.H}})
		}
	}
	// Forced: the operator's screen was painted over by something else (the
	// gateway's own console, another tab), so "unchanged since last sent" no
	// longer means "already on screen".
	g.ready = append(g.ready, g.frameRects(all, true)...)
}

// frameRects turns a frame's dirty rectangles into 24bpp bitmap rectangles for
// the operator's client, read from the surfaces as they stand at EndFrame.
//
// Two rules from the legacy path carry over and are not optional:
//   - the WIDTH of every rectangle is a multiple of 4, because mstsc's RLE
//     decoder shears anything else; the X span is widened to the 4-pixel grid,
//     which reads correct pixels from the surface rather than inventing any;
//   - no rectangle exceeds MaxBitmapPayload, so a large one is cut into bands.
func (g *gfxClient) frameRects(dirty []surfaceRect, force bool) []BitmapRect {
	var out []BitmapRect
	for _, c := range coalesceCells(dirty) {
		s := g.surfaces[c.id]
		o, mapped := g.origins[c.id]
		if s == nil || !mapped {
			continue
		}
		if !g.changed(c.id, s, c.r) && !force {
			continue
		}
		x0, y0 := max(c.r.X, 0), max(c.r.Y, 0)
		x1, y1 := min(c.r.X+c.r.W, s.W), min(c.r.Y+c.r.H, s.H)
		x0 &^= 3
		x1 = min((x1+3)&^3, s.W)
		if r := (x1 - x0) & 3; r != 0 {
			// The surface edge is off the grid: widen to the LEFT instead,
			// still reading real pixels. Only a surface narrower than 4
			// pixels cannot be aligned, and goes out as it is.
			x0 = max(x0-(4-r), 0)
		}
		if x1 <= x0 || y1 <= y0 {
			continue
		}
		w := x1 - x0
		rows := max(MaxBitmapPayload/(w*3), 1)
		for by := y0; by < y1; by += rows {
			bh := min(rows, y1-by)
			data := make([]byte, 0, w*bh*3)
			for y := by + bh - 1; y >= by; y-- { // bottom-up, as RDP bitmaps are
				row := s.Pix[(y*s.W+x0)*4 : (y*s.W+x1)*4]
				for i := 0; i < len(row); i += 4 {
					data = append(data, row[i], row[i+1], row[i+2]) // B, G, R
				}
			}
			out = append(out, BitmapRect{
				X: o[0] + x0, Y: o[1] + by, W: w, H: bh, Data: data, BPP: 24,
			})
		}
	}
	return out
}

// changed reports whether r on surface id differs from what the operator was
// last sent, and records it as sent.
//
// MEASURED: for its first seconds a Windows desktop repaints the WHOLE screen
// frame after frame — twelve full-screen RemoteFX updates for one idle
// desktop, ~2.7MB each once decoded — most of it identical to the frame
// before. Re-sending it costs the operator's link everything the pipeline
// saved.
func (g *gfxClient) changed(id uint16, s *egfx.Surface, r egfx.Rect) bool {
	shadow := g.sent[id]
	if len(shadow) != len(s.Pix) {
		shadow = make([]byte, len(s.Pix))
		g.sent[id] = shadow
		g.copyRect(shadow, s, r)
		return true
	}
	x0, y0 := max(r.X, 0), max(r.Y, 0)
	x1, y1 := min(r.X+r.W, s.W), min(r.Y+r.H, s.H)
	diff := false
	for y := y0; y < y1 && !diff; y++ {
		a, b := (y*s.W+x0)*4, (y*s.W+x1)*4
		diff = !bytes.Equal(s.Pix[a:b], shadow[a:b])
	}
	if diff {
		g.copyRect(shadow, s, r)
	}
	return diff
}

func (g *gfxClient) copyRect(dst []byte, s *egfx.Surface, r egfx.Rect) {
	x0, y0 := max(r.X, 0), max(r.Y, 0)
	x1, y1 := min(r.X+r.W, s.W), min(r.Y+r.H, s.H)
	for y := y0; y < y1; y++ {
		a, b := (y*s.W+x0)*4, (y*s.W+x1)*4
		copy(dst[a:b], s.Pix[a:b])
	}
}

// gfxCell is the grid dirty rectangles are gathered on: RemoteFX's own tile.
const gfxCell = 64

// coalesceCells folds a frame's dirty rectangles onto a 64-pixel grid: within
// each cell, everything painted becomes ONE rectangle — the bounding box of
// what touched that cell.
//
// MEASURED: Windows describes a first paint as ~2,000 small region rectangles
// (text runs, icon edges), many overlapping, many inside the same tile. Sent
// as they come, that is 2,000 bitmap headers and 2,000 compressions for a
// picture of ~260 tiles. Bounding per cell caps a full screen at one rectangle
// per tile, while a caret blink still goes out as the few pixels it is: a cell
// is only as big as what was painted in it.
func coalesceCells(dirty []surfaceRect) []surfaceRect {
	type key struct {
		id     uint16
		cx, cy int
	}
	box := map[key][4]int{} // x0, y0, x1, y1
	var order []key
	for _, d := range dirty {
		if d.r.W <= 0 || d.r.H <= 0 {
			continue
		}
		x1, y1 := d.r.X+d.r.W, d.r.Y+d.r.H
		for cy := max(d.r.Y, 0) / gfxCell; cy*gfxCell < y1; cy++ {
			for cx := max(d.r.X, 0) / gfxCell; cx*gfxCell < x1; cx++ {
				// The part of d inside this cell.
				bx0, by0 := max(d.r.X, cx*gfxCell), max(d.r.Y, cy*gfxCell)
				bx1, by1 := min(x1, (cx+1)*gfxCell), min(y1, (cy+1)*gfxCell)
				k := key{d.id, cx, cy}
				if b, ok := box[k]; ok {
					box[k] = [4]int{min(b[0], bx0), min(b[1], by0), max(b[2], bx1), max(b[3], by1)}
					continue
				}
				box[k] = [4]int{bx0, by0, bx1, by1}
				order = append(order, k)
			}
		}
	}
	// Top to bottom, left to right: the order a picture is read in, and a
	// stable one, so the same frame always produces the same updates.
	sort.Slice(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if a.id != b.id {
			return a.id < b.id
		}
		if a.cy != b.cy {
			return a.cy < b.cy
		}
		return a.cx < b.cx
	})
	out := make([]surfaceRect, 0, len(order))
	for _, k := range order {
		b := box[k]
		out = append(out, surfaceRect{id: k.id, r: egfx.Rect{X: b[0], Y: b[1], W: b[2] - b[0], H: b[3] - b[1]}})
	}
	return out
}

// ParseGraphics reads session.rdp_graphics: "legacy" (or empty) and "egfx".
// An unknown name reports false and means legacy — the path that has always
// painted — so a typo can never leave an operator with a blank target.
func ParseGraphics(name string) (on, known bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "legacy":
		return false, true
	case "egfx":
		return true, true
	}
	return false, false
}
