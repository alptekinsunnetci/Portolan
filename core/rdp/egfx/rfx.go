// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package egfx

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
)

// REMOTEFX DECODING (MS-RDPRFX)
//
// The one codec this client asks for. Measured against a real Windows server:
// with the THINCLIENT capability flag, the server encodes EVERYTHING as
// RemoteFX — no ClearCodec, no progressive, no cache — so a single decoder is
// the whole job.
//
// A tile is 64x64 and travels as three components (Y, Cb, Cr). Each component
// is entropy-coded (RLGR), quantised per sub-band, and transformed with a
// three-level 5/3 wavelet. Decoding runs that backwards.

// ErrRFX wraps every RemoteFX decoding failure.
var ErrRFX = errors.New("egfx: remotefx")

// RemoteFX block types.
const (
	rfxSync          = 0xCCC0
	rfxCodecVersions = 0xCCC1
	rfxChannels      = 0xCCC2
	rfxContext       = 0xCCC3
	rfxFrameBegin    = 0xCCC4
	rfxFrameEnd      = 0xCCC5
	rfxRegion        = 0xCCC6
	rfxTileset       = 0xCCC7
	rfxTile          = 0xCAC3
)

// Entropy algorithms.
const (
	rlgr1 = 0x01
	rlgr3 = 0x04
)

const tilePixels = 64 * 64

// RFXDecoder holds the state a RemoteFX stream carries between messages.
type RFXDecoder struct {
	mode byte // rlgr1 or rlgr3, from the context or the tileset
	// work is one tile's scratch per worker; see tileset.
	work []*tileWork
}

// tileWork is everything decoding one tile writes to, so tiles can be
// decoded side by side.
type tileWork struct {
	coeffs  [3][tilePixels]int16
	scratch [tilePixels]int16
}

// maxRFXWorkers bounds how many tiles of one message decode at once.
const maxRFXWorkers = 8

// minParallelTiles is the size below which spreading a tileset over workers
// costs more than it saves.
const minParallelTiles = 4

// tileDesc is one tile located in a tileset, validated, not yet decoded.
type tileDesc struct {
	quant [3][10]uint8
	x, y  int
	comp  [3][]byte
}

// NewRFXDecoder returns a decoder. RLGR3 is the default Windows uses.
func NewRFXDecoder() *RFXDecoder { return &RFXDecoder{mode: rlgr3} }

// Rect is a region rectangle relative to the update's origin.
type Rect struct{ X, Y, W, H int }

// Surface is where decoded pixels land: 32-bit BGRX, row-major.
type Surface struct {
	W, H int
	Pix  []byte // len W*H*4
}

// NewSurface allocates a surface.
func NewSurface(w, h int) *Surface {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	return &Surface{W: w, H: h, Pix: make([]byte, w*h*4)}
}

// Decode decodes one RemoteFX message stream onto s at (left, top), touching
// only the pixels inside the stream's region rectangles. It returns those
// rectangles in surface coordinates, which is exactly the dirty region.
func (d *RFXDecoder) Decode(data []byte, s *Surface, left, top int) ([]Rect, error) {
	var region []Rect
	for len(data) > 0 {
		if len(data) < 6 {
			return region, fmt.Errorf("%w: %d trailing bytes", ErrRFX, len(data))
		}
		typ := binary.LittleEndian.Uint16(data[0:2])
		n := int(binary.LittleEndian.Uint32(data[2:6]))
		if n < 6 || n > len(data) {
			return region, fmt.Errorf("%w: block %#04x claims %d bytes, %d present", ErrRFX, typ, n, len(data))
		}
		body := data[6:n]
		data = data[n:]
		switch typ {
		case rfxSync, rfxCodecVersions, rfxChannels, rfxFrameBegin, rfxFrameEnd:
			// Framing only; nothing to keep.
		case rfxContext:
			// codecId, channelId, ctxId, tileSize(2), properties(2).
			if len(body) >= 7 {
				props := binary.LittleEndian.Uint16(body[5:7])
				if et := byte(props >> 9 & 0x0F); et == rlgr1 || et == rlgr3 {
					d.mode = et
				}
			}
		case rfxRegion:
			r, err := parseRegion(body)
			if err != nil {
				return region, err
			}
			region = r
		case rfxTileset:
			if err := d.tileset(body, s, left, top, region); err != nil {
				return region, err
			}
		default:
			// Unknown blocks are skipped by length; that is what the length
			// is for.
		}
	}
	out := make([]Rect, 0, len(region))
	for _, r := range region {
		out = append(out, Rect{X: left + r.X, Y: top + r.Y, W: r.W, H: r.H})
	}
	return out, nil
}

func parseRegion(b []byte) ([]Rect, error) {
	// codecId, channelId, regionFlags, numRects(2), rects..., regionType(2), numTilesets(2)
	if len(b) < 5 {
		return nil, fmt.Errorf("%w: region of %d bytes", ErrRFX, len(b))
	}
	count := int(binary.LittleEndian.Uint16(b[3:5]))
	p := b[5:]
	if len(p) < count*8 {
		return nil, fmt.Errorf("%w: region claims %d rects in %d bytes", ErrRFX, count, len(p))
	}
	out := make([]Rect, 0, count)
	for i := 0; i < count; i++ {
		q := p[i*8:]
		out = append(out, Rect{
			X: int(binary.LittleEndian.Uint16(q[0:2])),
			Y: int(binary.LittleEndian.Uint16(q[2:4])),
			W: int(binary.LittleEndian.Uint16(q[4:6])),
			H: int(binary.LittleEndian.Uint16(q[6:8])),
		})
	}
	return out, nil
}

// tileset decodes every tile of a TS_RFX_TILESET.
func (d *RFXDecoder) tileset(b []byte, s *Surface, left, top int, region []Rect) error {
	// codecId, channelId, subtype(2), idx(2), properties(2), numQuant, tileSize,
	// numTiles(2), tilesDataSize(4), quantVals[numQuant*5], tiles...
	if len(b) < 16 {
		return fmt.Errorf("%w: tileset of %d bytes", ErrRFX, len(b))
	}
	props := binary.LittleEndian.Uint16(b[6:8])
	if et := byte(props >> 10 & 0x0F); et == rlgr1 || et == rlgr3 {
		d.mode = et
	}
	numQuant := int(b[8])
	numTiles := int(binary.LittleEndian.Uint16(b[10:12]))
	p := b[16:]
	if len(p) < numQuant*5 {
		return fmt.Errorf("%w: %d quant sets in %d bytes", ErrRFX, numQuant, len(p))
	}
	quants := make([][10]uint8, numQuant)
	for i := range quants {
		q := p[i*5:]
		quants[i] = [10]uint8{
			q[0] & 0x0F, q[0] >> 4, // LL3, LH3
			q[1] & 0x0F, q[1] >> 4, // HL3, HH3
			q[2] & 0x0F, q[2] >> 4, // LH2, HL2
			q[3] & 0x0F, q[3] >> 4, // HH2, LH1
			q[4] & 0x0F, q[4] >> 4, // HL1, HH1
		}
	}
	p = p[numQuant*5:]
	// Located and validated first, all of them: decoding then only reads
	// slices already known to be in bounds.
	tiles := make([]tileDesc, 0, numTiles)
	seen := make(map[[2]int]bool, numTiles)
	distinct := true
	for t := 0; t < numTiles; t++ {
		if len(p) < 19 {
			return fmt.Errorf("%w: tile %d truncated", ErrRFX, t)
		}
		if binary.LittleEndian.Uint16(p[0:2]) != rfxTile {
			return fmt.Errorf("%w: tile %d has block type %#04x", ErrRFX, t, binary.LittleEndian.Uint16(p[0:2]))
		}
		n := int(binary.LittleEndian.Uint32(p[2:6]))
		if n < 19 || n > len(p) {
			return fmt.Errorf("%w: tile %d claims %d bytes, %d present", ErrRFX, t, n, len(p))
		}
		tile := p[6:n]
		p = p[n:]
		var td tileDesc
		td.x = int(binary.LittleEndian.Uint16(tile[3:5])) * 64
		td.y = int(binary.LittleEndian.Uint16(tile[5:7])) * 64
		lens := [3]int{
			int(binary.LittleEndian.Uint16(tile[7:9])),
			int(binary.LittleEndian.Uint16(tile[9:11])),
			int(binary.LittleEndian.Uint16(tile[11:13])),
		}
		comp := tile[13:]
		if lens[0]+lens[1]+lens[2] > len(comp) {
			return fmt.Errorf("%w: tile %d components overrun", ErrRFX, t)
		}
		for c := 0; c < 3; c++ {
			qi := int(tile[c])
			if qi >= numQuant {
				return fmt.Errorf("%w: tile %d quant index %d of %d", ErrRFX, t, qi, numQuant)
			}
			td.quant[c] = quants[qi]
			td.comp[c] = comp[:lens[c]]
			comp = comp[lens[c]:]
		}
		pos := [2]int{td.x, td.y}
		if seen[pos] {
			distinct = false
		}
		seen[pos] = true
		tiles = append(tiles, td)
	}
	return d.decodeTiles(tiles, distinct, s, left, top, region)
}

// decodeTiles decodes a tileset's tiles, side by side when it is worth it.
//
// MEASURED: one message is ~15ms of decoding on a single core, spent on the
// connection's reader goroutine — so it is latency the operator sees, booked
// as "waiting for the target". The tiles of a message are independent (each
// carries its own three components and paints its own 64x64 square), so they
// decode in parallel. Two tiles at the SAME position would paint the same
// pixels in an order that then depends on scheduling: such a tileset decodes
// in order instead.
func (d *RFXDecoder) decodeTiles(tiles []tileDesc, distinct bool, s *Surface, left, top int, region []Rect) error {
	workers := min(runtime.GOMAXPROCS(0), maxRFXWorkers, len(tiles))
	if !distinct || len(tiles) < minParallelTiles {
		workers = 1
	}
	for len(d.work) < workers {
		d.work = append(d.work, &tileWork{})
	}
	mode := d.mode
	if workers <= 1 {
		for _, t := range tiles {
			d.work[0].decode(mode, t, s, left, top, region)
		}
		return nil
	}
	var (
		next     atomic.Int64
		wg       sync.WaitGroup
		mu       sync.Mutex
		panicked error
	)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(tw *tileWork) {
			defer wg.Done()
			// A worker that panicked must not take the process with it: this
			// goroutine is outside every recover the connection has. The
			// message fails; the session and every other one carry on.
			defer func() {
				if r := recover(); r != nil {
					mu.Lock()
					panicked = fmt.Errorf("%w: tile decoder panicked: %v", ErrRFX, r)
					mu.Unlock()
				}
			}()
			for {
				i := int(next.Add(1) - 1)
				if i >= len(tiles) {
					return
				}
				tw.decode(mode, tiles[i], s, left, top, region)
			}
		}(d.work[w])
	}
	wg.Wait()
	return panicked
}

// decode turns one tile into pixels on the surface.
func (tw *tileWork) decode(mode byte, t tileDesc, s *Surface, left, top int, region []Rect) {
	for c := 0; c < 3; c++ {
		tw.component(mode, t.comp[c], &tw.coeffs[c], t.quant[c])
	}
	tw.paint(s, left+t.x, top+t.y, left, top, region)
}

// component decodes one 64x64 component into coefficients, then pixels.
func (tw *tileWork) component(mode byte, src []byte, out *[tilePixels]int16, q [10]uint8) {
	rlgrDecode(mode, src, out[:])
	// LL3 is the last 64 coefficients and is coded as differences.
	for i := tilePixels - 63; i < tilePixels; i++ {
		out[i] += out[i-1]
	}
	dequantise(out, q)
	idwt(out, &tw.scratch)
}

// dequantise scales each sub-band back up. Bands sit in the coefficient array
// as HL1 LH1 HH1 (1024 each), HL2 LH2 HH2 (256), HL3 LH3 HH3 LL3 (64).
func dequantise(b *[tilePixels]int16, q [10]uint8) {
	band := func(off, n int, factor uint8) {
		if factor <= 1 {
			return // a factor of 1 is a shift of 0
		}
		s := factor - 1
		for i := off; i < off+n; i++ {
			b[i] <<= s
		}
	}
	// q order: LL3 LH3 HL3 HH3 LH2 HL2 HH2 LH1 HL1 HH1
	band(0, 1024, q[8])    // HL1
	band(1024, 1024, q[7]) // LH1
	band(2048, 1024, q[9]) // HH1
	band(3072, 256, q[5])  // HL2
	band(3328, 256, q[4])  // LH2
	band(3584, 256, q[6])  // HH2
	band(3840, 64, q[2])   // HL3
	band(3904, 64, q[1])   // LH3
	band(3968, 64, q[3])   // HH3
	band(4032, 64, q[0])   // LL3
}

// paint converts a decoded tile to BGRX and writes the part of it inside the
// region (rects relative to originX/originY) onto the surface.
func (tw *tileWork) paint(s *Surface, tx, ty, originX, originY int, region []Rect) {
	for _, r := range region {
		x0, y0 := max(tx, originX+r.X), max(ty, originY+r.Y)
		x1, y1 := min(tx+64, originX+r.X+r.W), min(ty+64, originY+r.Y+r.H)
		x0, y0 = max(x0, 0), max(y0, 0)
		x1, y1 = min(x1, s.W), min(y1, s.H)
		for y := y0; y < y1; y++ {
			row := (y - ty) * 64
			o := (y*s.W + x0) * 4
			for x := x0; x < x1; x++ {
				i := row + (x - tx)
				r, g, b := ycbcrToRGB(tw.coeffs[0][i], tw.coeffs[1][i], tw.coeffs[2][i])
				s.Pix[o], s.Pix[o+1], s.Pix[o+2], s.Pix[o+3] = b, g, r, 0xFF
				o += 4
			}
		}
	}
}

// ycbcrToRGB is RemoteFX's fixed-point conversion. The encoder stores Y with
// 128<<5 subtracted and every component with five fractional bits.
func ycbcrToRGB(y16, cb16, cr16 int16) (r, g, b byte) {
	y := (int64(y16) + 4096) << 16
	cb, cr := int64(cb16), int64(cr16)
	rv := int16((y+cr*91916)>>16) >> 5
	gv := int16((y-cb*22526-cr*46818)>>16) >> 5
	bv := int16((y+cb*115992)>>16) >> 5
	return clip8(rv), clip8(gv), clip8(bv)
}

func clip8(v int16) byte {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return byte(v)
}
