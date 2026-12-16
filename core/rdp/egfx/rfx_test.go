// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package egfx

import (
	"encoding/binary"
	"math/rand"
	"testing"
)

// The encoder subtracts 128<<5 from Y and keeps five fractional bits, so an
// all-zero component triple is mid grey — and nothing else.
func TestYCbCrZeroIsMidGrey(t *testing.T) {
	if r, g, b := ycbcrToRGB(0, 0, 0); r != 128 || g != 128 || b != 128 {
		t.Errorf("ycbcrToRGB(0,0,0) = %d,%d,%d, want 128,128,128", r, g, b)
	}
	// Full scale clips rather than wrapping: a wrapped white is black.
	if r, g, b := ycbcrToRGB(127<<5+31, 0, 0); r != 255 || g != 255 || b != 255 {
		t.Errorf("bright Y = %d,%d,%d, want clipped white", r, g, b)
	}
	if r, g, b := ycbcrToRGB(-128<<5-100, 0, 0); r != 0 || g != 0 || b != 0 {
		t.Errorf("dark Y = %d,%d,%d, want clipped black", r, g, b)
	}
	// Positive Cr pushes red up and green down; positive Cb pushes blue up.
	r, g, _ := ycbcrToRGB(0, 0, 40<<5)
	if r <= 128 || g >= 128 {
		t.Errorf("Cr>0 gave r=%d g=%d", r, g)
	}
	if _, _, b := ycbcrToRGB(0, 40<<5, 0); b <= 128 {
		t.Errorf("Cb>0 gave b=%d", b)
	}
}

// A tile with only a DC (LL3) value reconstructs flat: the inverse wavelet
// must neither leak energy into neighbouring pixels nor lose it at the edges
// (the edge mirroring is where a lifting implementation usually goes wrong).
func TestIDWTOfAFlatLL3IsFlat(t *testing.T) {
	var b, tmp [tilePixels]int16
	for i := 4032; i < tilePixels; i++ {
		b[i] = 300
	}
	idwt(&b, &tmp)
	for i, v := range b {
		if v != 300 {
			t.Fatalf("pixel %d = %d, want 300 everywhere", i, v)
		}
	}
}

func TestDequantiseShiftsEachBandByItsFactor(t *testing.T) {
	var b [tilePixels]int16
	for i := range b {
		b[i] = 1
	}
	// LL3 LH3 HL3 HH3 LH2 HL2 HH2 LH1 HL1 HH1
	dequantise(&b, [10]uint8{6, 7, 8, 9, 10, 11, 12, 13, 14, 1})
	for _, tc := range []struct {
		name string
		at   int
		want int16
	}{
		{"HL1", 0, 1 << 13}, {"LH1", 1024, 1 << 12}, {"HH1", 2048, 1},
		{"HL2", 3072, 1 << 10}, {"LH2", 3328, 1 << 9}, {"HH2", 3584, 1 << 11},
		{"HL3", 3840, 1 << 7}, {"LH3", 3904, 1 << 6}, {"HH3", 3968, 1 << 8},
		{"LL3", 4032, 1 << 5},
	} {
		if b[tc.at] != tc.want {
			t.Errorf("%s = %d, want %d", tc.name, b[tc.at], tc.want)
		}
	}
}

func TestUnzigzag(t *testing.T) {
	for code, want := range map[uint32]int16{0: 0, 1: -1, 2: 1, 3: -2, 4: 2, 255: -128} {
		if got := unzigzag(code); got != want {
			t.Errorf("unzigzag(%d) = %d, want %d", code, got, want)
		}
	}
}

// An empty bitstream is all-zero coefficients — and an all-zero tile is the
// mid-grey of TestYCbCrZeroIsMidGrey.
func TestRLGROfNothingIsZero(t *testing.T) {
	out := make([]int16, tilePixels)
	for i := range out {
		out[i] = 99
	}
	for _, mode := range []byte{rlgr1, rlgr3} {
		rlgrDecode(mode, nil, out)
		for i, v := range out {
			if v != 0 {
				t.Fatalf("mode %d: coefficient %d = %d after an empty stream", mode, i, v)
			}
		}
	}
}

// rfxBlock frames one RemoteFX block.
func rfxBlock(typ uint16, body []byte) []byte {
	out := binary.LittleEndian.AppendUint16(nil, typ)
	out = binary.LittleEndian.AppendUint32(out, uint32(6+len(body)))
	return append(out, body...)
}

// A message with one region and one tile whose components are empty decodes
// to a mid-grey tile, clipped to the region, at the tile's position plus the
// update's origin — and reports exactly the region as dirty.
func TestDecodeOneTileClippedToItsRegion(t *testing.T) {
	region := []byte{1, 0, 1}                            // codecId, channelId, regionFlags
	region = binary.LittleEndian.AppendUint16(region, 1) // numRects
	region = binary.LittleEndian.AppendUint16(region, 8)
	region = binary.LittleEndian.AppendUint16(region, 4)
	region = binary.LittleEndian.AppendUint16(region, 20)
	region = binary.LittleEndian.AppendUint16(region, 10)
	region = append(region, 0xC1, 0xCA, 1, 0) // regionType, numTilesets

	tile := []byte{0, 0, 0}                          // quant indices
	tile = binary.LittleEndian.AppendUint16(tile, 0) // xIdx
	tile = binary.LittleEndian.AppendUint16(tile, 0) // yIdx
	tile = append(tile, 0, 0, 0, 0, 0, 0)            // three empty components
	tileBlock := rfxBlock(rfxTile, tile)

	ts := []byte{1, 0}                                // codecId, channelId
	ts = binary.LittleEndian.AppendUint16(ts, 0xCAC2) // subtype
	ts = binary.LittleEndian.AppendUint16(ts, 0)      // idx
	ts = binary.LittleEndian.AppendUint16(ts, 4<<10)  // properties: RLGR3
	ts = append(ts, 1, 0x40)                          // numQuant, tileSize
	ts = binary.LittleEndian.AppendUint16(ts, 1)      // numTiles
	ts = binary.LittleEndian.AppendUint32(ts, uint32(len(tileBlock)))
	ts = append(ts, 0x66, 0x66, 0x66, 0x66, 0x66) // one quant set
	ts = append(ts, tileBlock...)

	msg := append(rfxBlock(rfxRegion, region), rfxBlock(rfxTileset, ts)...)
	s := NewSurface(200, 100)
	rects, err := NewRFXDecoder().Decode(msg, s, 64, 32)
	if err != nil {
		t.Fatal(err)
	}
	if len(rects) != 1 || rects[0] != (Rect{X: 72, Y: 36, W: 20, H: 10}) {
		t.Errorf("dirty = %+v, want the region at the origin: 72,36 20x10", rects)
	}
	at := func(x, y int) [4]byte {
		o := (y*s.W + x) * 4
		return [4]byte(s.Pix[o : o+4])
	}
	// Inside the region: decoded (mid grey, opaque). Inside the tile but
	// outside the region: untouched — the tile is 64x64, the region is not.
	if got := at(72, 36); got != ([4]byte{128, 128, 128, 0xFF}) {
		t.Errorf("pixel inside the region = %v, want opaque mid grey", got)
	}
	if got := at(91, 45); got != ([4]byte{128, 128, 128, 0xFF}) {
		t.Errorf("last pixel inside the region = %v", got)
	}
	for _, pt := range [][2]int{{64, 32}, {92, 36}, {72, 46}, {127, 95}} {
		if got := at(pt[0], pt[1]); got != ([4]byte{}) {
			t.Errorf("pixel %v outside the region was painted: %v", pt, got)
		}
	}
}

func TestDecodeMalformedStreamsFailWithoutPanicking(t *testing.T) {
	s := NewSurface(64, 64)
	d := NewRFXDecoder()
	for name, msg := range map[string][]byte{
		"short header":   {1, 2, 3},
		"length too big": rfxBlock(rfxRegion, nil)[:5],
		"region rects":   rfxBlock(rfxRegion, []byte{1, 0, 1, 50, 0}),
		"tileset short":  rfxBlock(rfxTileset, []byte{1, 0}),
	} {
		if _, err := d.Decode(msg, s, 0, 0); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	rng := rand.New(rand.NewSource(3))
	for i := 0; i < 3000; i++ {
		body := make([]byte, rng.Intn(120))
		rng.Read(body)
		typ := []uint16{rfxRegion, rfxTileset, rfxContext, rfxTile, 0x1234}[rng.Intn(5)]
		_, _ = d.Decode(rfxBlock(typ, body), s, rng.Intn(80)-8, rng.Intn(80)-8)
		junk := make([]int16, tilePixels)
		rlgrDecode(byte(1+3*rng.Intn(2)), body, junk)
	}
}

// Decoding tiles side by side must give exactly what decoding them in order
// gives. Random component bytes make every tile different, so a tile painted
// with another's coefficients — shared scratch between workers — shows up.
func TestParallelTileDecodeMatchesSequential(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	var tiles []tileDesc
	for y := 0; y < 4; y++ {
		for x := 0; x < 6; x++ {
			var td tileDesc
			td.x, td.y = x*64, y*64
			for c := 0; c < 3; c++ {
				td.quant[c] = [10]uint8{6, 6, 6, 6, 7, 7, 8, 8, 8, 9}
				b := make([]byte, 40+rng.Intn(400))
				rng.Read(b)
				td.comp[c] = b
			}
			tiles = append(tiles, td)
		}
	}
	region := []Rect{{X: 0, Y: 0, W: 6 * 64, H: 4 * 64}}
	seq, par := NewSurface(6*64, 4*64), NewSurface(6*64, 4*64)
	if err := NewRFXDecoder().decodeTiles(tiles, false, seq, 0, 0, region); err != nil {
		t.Fatal(err)
	}
	d := NewRFXDecoder()
	for i := 0; i < 5; i++ {
		if err := d.decodeTiles(tiles, true, par, 0, 0, region); err != nil {
			t.Fatal(err)
		}
		for j := range seq.Pix {
			if seq.Pix[j] != par.Pix[j] {
				t.Fatalf("round %d: byte %d differs between parallel and sequential decoding", i, j)
			}
		}
	}
}
