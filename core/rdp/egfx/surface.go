// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package egfx

import (
	"encoding/binary"
	"fmt"
)

// THE PIXEL-MOVING COMMANDS (MS-RDPEGFX 2.2.2.4–2.2.2.8)
//
// With the THINCLIENT capability a Windows server encodes NEW pixels as
// RemoteFX, but it may still MOVE pixels it already sent: scroll a window
// (surface-to-surface), clear a region (solid fill), or park a tile and put it
// back later (the surface cache). None of these carry a codec — they are plain
// copies — and a client that ignores them leaves stale pixels on the screen
// exactly where the operator is looking: the old contents of a scrolled list,
// a closed menu still drawn over the desktop.

// Point16 is RDPGFX_POINT16.
type Point16 struct{ X, Y int }

func readPoint16(b []byte) Point16 {
	return Point16{X: int(binary.LittleEndian.Uint16(b[0:2])), Y: int(binary.LittleEndian.Uint16(b[2:4]))}
}

// SolidFill is RDPGFX_SOLIDFILL_PDU.
type SolidFill struct {
	SurfaceID uint16
	B, G, R   byte
	Rects     []Rect16
}

// ParseSolidFill reads it.
func ParseSolidFill(b []byte) (SolidFill, error) {
	if len(b) < 8 {
		return SolidFill{}, fmt.Errorf("egfx: solid fill of %d bytes", len(b))
	}
	f := SolidFill{SurfaceID: binary.LittleEndian.Uint16(b[0:2]), B: b[2], G: b[3], R: b[4]}
	n := int(binary.LittleEndian.Uint16(b[6:8]))
	if len(b)-8 < n*8 {
		return SolidFill{}, fmt.Errorf("egfx: solid fill claims %d rects in %d bytes", n, len(b)-8)
	}
	for i := 0; i < n; i++ {
		f.Rects = append(f.Rects, readRect16(b[8+i*8:]))
	}
	return f, nil
}

// SurfaceToSurface is RDPGFX_SURFACE_TO_SURFACE_PDU.
type SurfaceToSurface struct {
	Src, Dst uint16
	Rect     Rect16
	Points   []Point16
}

// ParseSurfaceToSurface reads it.
func ParseSurfaceToSurface(b []byte) (SurfaceToSurface, error) {
	if len(b) < 14 {
		return SurfaceToSurface{}, fmt.Errorf("egfx: surface-to-surface of %d bytes", len(b))
	}
	c := SurfaceToSurface{
		Src:  binary.LittleEndian.Uint16(b[0:2]),
		Dst:  binary.LittleEndian.Uint16(b[2:4]),
		Rect: readRect16(b[4:12]),
	}
	pts, err := readPoints(b[12:])
	c.Points = pts
	return c, err
}

// SurfaceToCache is RDPGFX_SURFACE_TO_CACHE_PDU.
type SurfaceToCache struct {
	SurfaceID uint16
	Slot      int
	Rect      Rect16
}

// ParseSurfaceToCache reads it.
func ParseSurfaceToCache(b []byte) (SurfaceToCache, error) {
	if len(b) < 20 {
		return SurfaceToCache{}, fmt.Errorf("egfx: surface-to-cache of %d bytes", len(b))
	}
	return SurfaceToCache{
		SurfaceID: binary.LittleEndian.Uint16(b[0:2]),
		// b[2:10] is the cache key, used only for persistent cache import.
		Slot: int(binary.LittleEndian.Uint16(b[10:12])),
		Rect: readRect16(b[12:20]),
	}, nil
}

// CacheToSurface is RDPGFX_CACHE_TO_SURFACE_PDU.
type CacheToSurface struct {
	Slot      int
	SurfaceID uint16
	Points    []Point16
}

// ParseCacheToSurface reads it.
func ParseCacheToSurface(b []byte) (CacheToSurface, error) {
	if len(b) < 6 {
		return CacheToSurface{}, fmt.Errorf("egfx: cache-to-surface of %d bytes", len(b))
	}
	c := CacheToSurface{
		Slot:      int(binary.LittleEndian.Uint16(b[0:2])),
		SurfaceID: binary.LittleEndian.Uint16(b[2:4]),
	}
	pts, err := readPoints(b[4:])
	c.Points = pts
	return c, err
}

// ParseEvictCacheEntry reads RDPGFX_EVICT_CACHE_ENTRY_PDU's slot.
func ParseEvictCacheEntry(b []byte) (int, error) {
	if len(b) < 2 {
		return 0, fmt.Errorf("egfx: evict cache entry of %d bytes", len(b))
	}
	return int(binary.LittleEndian.Uint16(b[0:2])), nil
}

// readPoints reads a u16 count followed by that many RDPGFX_POINT16.
func readPoints(b []byte) ([]Point16, error) {
	if len(b) < 2 {
		return nil, fmt.Errorf("egfx: point list of %d bytes", len(b))
	}
	n := int(binary.LittleEndian.Uint16(b[0:2]))
	if len(b)-2 < n*4 {
		return nil, fmt.Errorf("egfx: %d points in %d bytes", n, len(b)-2)
	}
	out := make([]Point16, n)
	for i := range out {
		out[i] = readPoint16(b[2+i*4:])
	}
	return out, nil
}

// Clip intersects a Rect16 (exclusive right/bottom) with the surface and
// returns it as a Rect; ok is false when nothing is left.
func (s *Surface) Clip(r Rect16) (Rect, bool) {
	x0, y0 := max(r.Left, 0), max(r.Top, 0)
	x1, y1 := min(r.Right, s.W), min(r.Bottom, s.H)
	if x1 <= x0 || y1 <= y0 {
		return Rect{}, false
	}
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, true
}

// Fill paints a rectangle one colour.
func (s *Surface) Fill(r Rect, b, g, red byte) {
	for y := r.Y; y < r.Y+r.H; y++ {
		o := (y*s.W + r.X) * 4
		for x := 0; x < r.W; x++ {
			s.Pix[o], s.Pix[o+1], s.Pix[o+2], s.Pix[o+3] = b, g, red, 0xFF
			o += 4
		}
	}
}

// Tile is a rectangle of pixels lifted off a surface (BGRX, row-major).
type Tile struct {
	W, H int
	Pix  []byte
}

// Extract copies r (already clipped) out of the surface.
func (s *Surface) Extract(r Rect) Tile {
	t := Tile{W: r.W, H: r.H, Pix: make([]byte, r.W*r.H*4)}
	for y := 0; y < r.H; y++ {
		copy(t.Pix[y*r.W*4:(y+1)*r.W*4], s.Pix[((r.Y+y)*s.W+r.X)*4:])
	}
	return t
}

// Put writes a tile with its top-left at (x, y), clipped to the surface, and
// returns the rectangle it touched.
func (s *Surface) Put(t Tile, x, y int) (Rect, bool) {
	r, ok := s.Clip(Rect16{Left: x, Top: y, Right: x + t.W, Bottom: y + t.H})
	if !ok {
		return Rect{}, false
	}
	for row := 0; row < r.H; row++ {
		sy, sx := r.Y-y+row, r.X-x
		copy(s.Pix[((r.Y+row)*s.W+r.X)*4:((r.Y+row)*s.W+r.X+r.W)*4], t.Pix[(sy*t.W+sx)*4:])
	}
	return r, true
}
