// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// chunk is one entry of an icns file.
type chunk struct {
	Type string
	Data []byte
}

// parseICNS walks the chunks of an icns file.
func parseICNS(t *testing.T, data []byte) []chunk {
	t.Helper()
	if len(data) < 8 || string(data[:4]) != "icns" {
		t.Fatalf("no icns header")
	}
	if n := binary.BigEndian.Uint32(data[4:8]); int(n) != len(data) {
		t.Fatalf("header length %d, file length %d", n, len(data))
	}
	var out []chunk
	for off := 8; off < len(data); {
		if off+8 > len(data) {
			t.Fatalf("truncated chunk header at %d", off)
		}
		n := int(binary.BigEndian.Uint32(data[off+4 : off+8]))
		if n < 8 || off+n > len(data) {
			t.Fatalf("bad chunk length %d at %d", n, off)
		}
		out = append(out, chunk{string(data[off : off+4]), data[off+8 : off+n]})
		off += n
	}
	return out
}

// checkICNS checks that every expected chunk is there, holds a PNG and has
// the right size.
func checkICNS(t *testing.T, data []byte) {
	t.Helper()
	chunks := parseICNS(t, data)
	if len(chunks) != len(icnsEntries) {
		t.Fatalf("%d chunks, want %d", len(chunks), len(icnsEntries))
	}
	for i, e := range icnsEntries {
		c := chunks[i]
		if c.Type != e.Type {
			t.Errorf("chunk %d is %q, want %q", i, c.Type, e.Type)
		}
		if !bytes.HasPrefix(c.Data, []byte("\x89PNG\r\n\x1a\n")) {
			t.Errorf("%s: not PNG data", c.Type)
			continue
		}
		img, err := png.Decode(bytes.NewReader(c.Data))
		if err != nil {
			t.Errorf("%s: %v", c.Type, err)
			continue
		}
		if b := img.Bounds(); b.Dx() != e.Size || b.Dy() != e.Size {
			t.Errorf("%s: %v, want %d×%d", c.Type, b, e.Size, e.Size)
		}
	}
}

func TestICNS(t *testing.T) {
	master := render()
	data, err := buildICNS(master)
	if err != nil {
		t.Fatal(err)
	}
	checkICNS(t, data)

	img := master.downscale(masterSize)
	alpha := func(x, y int) uint8 { return img.NRGBAAt(x, y).A }
	// Transparent margin and corners, opaque body.
	for _, p := range [][2]int{{0, 0}, {1023, 0}, {0, 1023}, {1023, 1023}, {512, 40}, {40, 512}, {120, 120}} {
		if a := alpha(p[0], p[1]); a != 0 {
			t.Errorf("pixel %v: alpha %d, want transparent", p, a)
		}
	}
	for _, p := range [][2]int{{512, 120}, {120, 512}, {512, 900}, {200, 200}, {512, 512}} {
		if a := alpha(p[0], p[1]); a != 255 {
			t.Errorf("pixel %v: alpha %d, want opaque", p, a)
		}
	}
	// The rose: north coral, the lit half of south cream, the hub gold;
	// the sea blue.
	if c := img.NRGBAAt(505, 300); c.R < 220 || c.B > 140 {
		t.Errorf("north point pixel %v is not coral", c)
	}
	if c := img.NRGBAAt(520, 700); c.R < 230 || c.G < 220 || c.B < 190 {
		t.Errorf("south point pixel %v is not cream", c)
	}
	if c := img.NRGBAAt(512, 512); c.R < 220 || c.G < 170 || c.B > 140 {
		t.Errorf("hub pixel %v is not gold", c)
	}
	if c := img.NRGBAAt(470, 140); c.B < 120 || c.R > 80 || int(c.B)-int(c.R) < 60 {
		t.Errorf("sea pixel %v is not blue", c)
	}
	// A drop shadow below the body, none above.
	if a := alpha(512, 930); a == 0 || a > 128 {
		t.Errorf("shadow below the body: alpha %d", a)
	}
	if a := alpha(512, 94); a > 16 {
		t.Errorf("shadow above the body: alpha %d", a)
	}
}

func TestDownscaleAveragesArea(t *testing.T) {
	c := &canvas{Size: 4, Pix: make([]rgba, 16)}
	// Left half opaque white, right half transparent.
	for y := 0; y < 4; y++ {
		for x := 0; x < 2; x++ {
			c.Pix[y*4+x] = rgba{1, 1, 1, 1}
		}
	}
	img := c.downscale(1)
	if got := img.NRGBAAt(0, 0); got.R != 255 || got.A != 128 {
		t.Errorf("average = %v, want white at half alpha (no dark fringe)", got)
	}
	img = c.downscale(2)
	if a, b := img.NRGBAAt(0, 1), img.NRGBAAt(1, 1); a.A != 255 || b.A != 0 {
		t.Errorf("2×2 = %v %v", a, b)
	}
}

func TestRoundPolygon(t *testing.T) {
	// A square rounded with radius 10 has its corners cut, its edge middles
	// untouched.
	sq := newShape(roundPolygon([]corner{{vec{0, 0}, 10}, {vec{100, 0}, 10}, {vec{100, 100}, 10}, {vec{0, 100}, 10}}))
	if d := sq.sd(vec{50, 50}); d > -49.9 || d < -50.1 {
		t.Errorf("center distance %v, want -50", d)
	}
	if d := sq.sd(vec{50, 0}); d < -0.01 || d > 0.01 {
		t.Errorf("edge distance %v, want 0", d)
	}
	// The corner point itself is now outside by about 10·(√2−1).
	if d := sq.sd(vec{0, 0}); d < 4 || d > 4.3 {
		t.Errorf("corner distance %v, want ≈4.14", d)
	}
}

// TestCommittedIcon checks resources/AppIcon.icns, if it exists.
func TestCommittedIcon(t *testing.T) {
	path := filepath.Join("..", "..", "resources", "AppIcon.icns")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("resources/AppIcon.icns not generated yet")
	}
	if err != nil {
		t.Fatal(err)
	}
	checkICNS(t, data)
	f, err := os.Open(filepath.Join("..", "..", "resources", "AppIcon.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != masterSize || cfg.Height != masterSize {
		t.Errorf("AppIcon.png is %d×%d", cfg.Width, cfg.Height)
	}
}
