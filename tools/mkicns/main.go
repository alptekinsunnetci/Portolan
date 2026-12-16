// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

// mkicns draws the application icon and writes it as an Apple .icns file
// (PNG chunks for every size macOS asks for) and as a 1024×1024 PNG.
//
//	go run ./tools/mkicns [-icns resources/AppIcon.icns] [-png resources/AppIcon.png]
//
// The icon follows the macOS icon grid: an 824×824 rounded square
// (superellipse) centered in the 1024×1024 canvas with a soft drop shadow.
// It shows a portolan chart, after which the app is named: a compass rose
// in a night-blue sea, inside a compass ring with sixteen gold harbours,
// joined by rhumb lines. The 1024 master is drawn with signed distance functions, which
// give analytic anti-aliasing; smaller sizes are area averages of it in
// linear light. Relative paths are relative to the repository root.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const modulePath = "github.com/alptekinsunnetci/Portolan"

// masterSize is the size the icon is drawn at.
const masterSize = 1024

// icnsEntries are the chunks of the .icns file: OSType and pixel size. All
// of them hold PNG data.
var icnsEntries = []struct {
	Type string
	Size int
}{
	{"ic11", 32},   // 16×16@2x
	{"ic12", 64},   // 32×32@2x
	{"ic07", 128},  // 128×128
	{"ic13", 256},  // 128×128@2x
	{"ic08", 256},  // 256×256
	{"ic14", 512},  // 256×256@2x
	{"ic09", 512},  // 512×512
	{"ic10", 1024}, // 512×512@2x
}

func main() {
	icnsPath := flag.String("icns", "resources/AppIcon.icns", "output .icns file")
	pngPath := flag.String("png", "resources/AppIcon.png", "output 1024×1024 PNG (empty: none)")
	rootFlag := flag.String("root", "", "repository root (default: found from the working folder)")
	flag.Parse()

	root := *rootFlag
	if root == "" {
		wd, err := os.Getwd()
		if err == nil {
			root, err = findRoot(wd)
		}
		if err != nil {
			fail(err)
		}
	}
	abs := func(p string) string {
		if filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(root, filepath.FromSlash(p))
	}

	master := render()
	icns, err := buildICNS(master)
	if err != nil {
		fail(err)
	}
	if err := writeFile(abs(*icnsPath), icns); err != nil {
		fail(err)
	}
	fmt.Printf("mkicns: %s (%d bytes)\n", abs(*icnsPath), len(icns))
	if *pngPath != "" {
		data, err := encodePNG(master.downscale(masterSize))
		if err != nil {
			fail(err)
		}
		if err := writeFile(abs(*pngPath), data); err != nil {
			fail(err)
		}
		fmt.Printf("mkicns: %s (%d bytes)\n", abs(*pngPath), len(data))
	}
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "mkicns: %v\n", err)
	os.Exit(1)
}

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// findRoot walks up from dir to the folder whose go.mod declares this
// module.
func findRoot(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for d := dir; ; {
		if data, err := os.ReadFile(filepath.Join(d, "go.mod")); err == nil && moduleOf(string(data)) == modulePath {
			return d, nil
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", fmt.Errorf("repository root not found: no go.mod of module %s in %s or above (use -root)", modulePath, dir)
		}
		d = parent
	}
}

func moduleOf(gomod string) string {
	for _, line := range strings.Split(gomod, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && f[0] == "module" {
			return strings.Trim(f[1], `"`)
		}
	}
	return ""
}

// buildICNS encodes every icnsEntries size of the master as PNG and wraps
// them in an icns container: "icns", total length, then per chunk its
// OSType, its length (including the 8-byte header) and the data; all
// lengths are big-endian.
func buildICNS(master *canvas) ([]byte, error) {
	pngs := map[int][]byte{}
	var body bytes.Buffer
	for _, e := range icnsEntries {
		data, ok := pngs[e.Size]
		if !ok {
			var err error
			if data, err = encodePNG(master.downscale(e.Size)); err != nil {
				return nil, err
			}
			pngs[e.Size] = data
		}
		body.WriteString(e.Type)
		binary.Write(&body, binary.BigEndian, uint32(8+len(data)))
		body.Write(data)
	}
	var out bytes.Buffer
	out.WriteString("icns")
	binary.Write(&out, binary.BigEndian, uint32(8+body.Len()))
	out.Write(body.Bytes())
	return out.Bytes(), nil
}

func encodePNG(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// ------------------------------------------------------------------ canvas

// rgba is a premultiplied color in linear light.
type rgba struct{ R, G, B, A float64 }

// canvas is a square image of premultiplied linear-light pixels.
type canvas struct {
	Size int
	Pix  []rgba
}

func srgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func linearToSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

// downscale returns the canvas reduced to size×size by area averaging
// (size must divide the canvas size) as an 8-bit sRGB image.
func (c *canvas) downscale(size int) *image.NRGBA {
	k := c.Size / size
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	n := float64(k * k)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var s rgba
			for dy := 0; dy < k; dy++ {
				row := (y*k + dy) * c.Size
				for dx := 0; dx < k; dx++ {
					p := c.Pix[row+x*k+dx]
					s.R += p.R
					s.G += p.G
					s.B += p.B
					s.A += p.A
				}
			}
			a := s.A / n
			if a <= 0 {
				continue
			}
			to8 := func(v float64) uint8 {
				return uint8(math.Round(255 * math.Min(1, math.Max(0, linearToSRGB(v/n/a)))))
			}
			img.SetNRGBA(x, y, color.NRGBA{to8(s.R), to8(s.G), to8(s.B), uint8(math.Round(255 * math.Min(1, a)))})
		}
	}
	return img
}

// --------------------------------------------------------------- drawing

// vec is a point in canvas pixels (y grows downwards).
type vec struct{ X, Y float64 }

// col is a straight (not premultiplied) sRGB color, 0…1.
type col struct{ R, G, B float64 }

func hex(v uint32) col {
	return col{float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255}
}

func mix(a, b col, t float64) col {
	return col{a.R + (b.R-a.R)*t, a.G + (b.G-a.G)*t, a.B + (b.B-a.B)*t}
}

// paint is a pixel being composited, premultiplied sRGB.
type paint struct{ R, G, B, A float64 }

// over draws color c with coverage/opacity a over p.
func (p *paint) over(c col, a float64) {
	if a <= 0 {
		return
	}
	a = math.Min(a, 1)
	p.R = c.R*a + p.R*(1-a)
	p.G = c.G*a + p.G*(1-a)
	p.B = c.B*a + p.B*(1-a)
	p.A = a + p.A*(1-a)
}

func clamp01(v float64) float64 { return math.Min(1, math.Max(0, v)) }

// coverage turns a signed distance (negative inside) into pixel coverage.
func coverage(d float64) float64 { return clamp01(0.5 - d) }

// blur is the coverage of a shape whose edge is blurred with a Gaussian of
// standard deviation sigma.
func blur(d, sigma float64) float64 { return 0.5 * math.Erfc(d/(sigma*math.Sqrt2)) }

func smoothstep(e0, e1, x float64) float64 {
	t := clamp01((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

// sdSquircle is the signed distance to a square of half size h around c
// whose corners are superellipse quadrants (|x|^n + |y|^n = r^n) of extent
// r: straight sides that flow into the corners without the kink of a
// circular arc, like Apple's continuous corners. In the corners the
// distance is first-order corrected by the gradient, which is accurate near
// the edge, where anti-aliasing and shadows need it.
func sdSquircle(p, c vec, h, r, n float64) float64 {
	x, y := math.Abs(p.X-c.X), math.Abs(p.Y-c.Y)
	qx, qy := x-(h-r), y-(h-r)
	if qx <= 0 || qy <= 0 {
		return math.Max(x, y) - h
	}
	f := math.Pow(math.Pow(qx, n)+math.Pow(qy, n), 1/n)
	g := math.Pow(f, 1-n) * math.Hypot(math.Pow(qx, n-1), math.Pow(qy, n-1))
	return (f - r) / g
}

// sdRoundBox is the signed distance to a rectangle with corner radius r.
func sdRoundBox(p vec, x0, y0, x1, y1, r float64) float64 {
	cx, cy := (x0+x1)/2, (y0+y1)/2
	qx := math.Abs(p.X-cx) - ((x1-x0)/2 - r)
	qy := math.Abs(p.Y-cy) - ((y1-y0)/2 - r)
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
}

// sdPolygon is the signed distance to a simple polygon.
func sdPolygon(p vec, v []vec) float64 {
	d := (p.X-v[0].X)*(p.X-v[0].X) + (p.Y-v[0].Y)*(p.Y-v[0].Y)
	s := 1.0
	for i, j := 0, len(v)-1; i < len(v); j, i = i, i+1 {
		ex, ey := v[j].X-v[i].X, v[j].Y-v[i].Y
		wx, wy := p.X-v[i].X, p.Y-v[i].Y
		t := clamp01((wx*ex + wy*ey) / (ex*ex + ey*ey))
		bx, by := wx-ex*t, wy-ey*t
		d = math.Min(d, bx*bx+by*by)
		c1, c2, c3 := p.Y >= v[i].Y, p.Y < v[j].Y, ex*wy > ey*wx
		if (c1 && c2 && c3) || (!c1 && !c2 && !c3) {
			s = -s
		}
	}
	return s * math.Sqrt(d)
}

// shape is a polygon with its bounding box.
type shape struct {
	v              []vec
	x0, y0, x1, y1 float64
}

func newShape(v []vec) shape {
	s := shape{v: v, x0: math.Inf(1), y0: math.Inf(1), x1: math.Inf(-1), y1: math.Inf(-1)}
	for _, p := range v {
		s.x0, s.y0 = math.Min(s.x0, p.X), math.Min(s.y0, p.Y)
		s.x1, s.y1 = math.Max(s.x1, p.X), math.Max(s.y1, p.Y)
	}
	return s
}

// sd is the signed distance to the polygon. Far from its bounding box the
// distance to the box is returned instead: nothing drawn here depends on
// distances that large (the widest shadow fades out well before).
func (s shape) sd(p vec) float64 {
	dx := math.Max(math.Max(s.x0-p.X, p.X-s.x1), 0)
	dy := math.Max(math.Max(s.y0-p.Y, p.Y-s.y1), 0)
	if d := math.Hypot(dx, dy); d > 96 {
		return d
	}
	return sdPolygon(p, s.v)
}

// corner is a polygon vertex rounded with radius R.
type corner struct {
	P vec
	R float64
}

// roundPolygon replaces every corner by a circular arc of its radius that
// touches both edges, for convex and concave corners alike, and returns the
// resulting outline as a dense polygon.
func roundPolygon(cs []corner) []vec {
	var out []vec
	for i, c := range cs {
		a, b := cs[(i+len(cs)-1)%len(cs)].P, cs[(i+1)%len(cs)].P
		u := unit(vec{a.X - c.P.X, a.Y - c.P.Y})
		v := unit(vec{b.X - c.P.X, b.Y - c.P.Y})
		half := math.Acos(math.Max(-1, math.Min(1, u.X*v.X+u.Y*v.Y))) / 2
		if c.R <= 0 || half < 1e-6 {
			out = append(out, c.P)
			continue
		}
		t := c.R / math.Tan(half) // corner to the tangent points
		m := c.R / math.Sin(half) // corner to the arc center
		bis := unit(vec{u.X + v.X, u.Y + v.Y})
		ctr := vec{c.P.X + bis.X*m, c.P.Y + bis.Y*m}
		t1 := vec{c.P.X + u.X*t, c.P.Y + u.Y*t}
		t2 := vec{c.P.X + v.X*t, c.P.Y + v.Y*t}
		a1 := math.Atan2(t1.Y-ctr.Y, t1.X-ctr.X)
		a2 := math.Atan2(t2.Y-ctr.Y, t2.X-ctr.X)
		for a2-a1 > math.Pi {
			a2 -= 2 * math.Pi
		}
		for a1-a2 > math.Pi {
			a2 += 2 * math.Pi
		}
		const steps = 16
		for s := 0; s <= steps; s++ {
			a := a1 + (a2-a1)*float64(s)/steps
			out = append(out, vec{ctr.X + c.R*math.Cos(a), ctr.Y + c.R*math.Sin(a)})
		}
	}
	return out
}

func unit(v vec) vec {
	l := math.Hypot(v.X, v.Y)
	return vec{v.X / l, v.Y / l}
}

// Geometry of the 1024 master: a portolan chart. A compass rose lies in a
// night-blue sea inside a compass ring; rhumb lines run out from it and
// between sixteen gold harbours on the ring, as on the medieval sea charts
// the app is named after (the harbours are the servers it connects).
var (
	center    = vec{512, 512}
	bodyHalf  = 412.0 // the body is 824×824
	bodyTop   = center.Y - bodyHalf
	bodyColor = [2]col{hex(0x1F5C9E), hex(0x0A1836)} // top, bottom

	ringR  = 328.0                 // the compass ring
	ports  = ringPoints(16, ringR) // the harbours, north first
	chords = chordList(ports)      // a rhumb line between every two harbours
	rays   = rayList(32, 560.0)    // rhumb lines from the middle to the edge
	points = rosePoints()          // the rose, drawn in this order
	roseR  = 300.0                 // the longest point
)

// ringPoints returns n points on a circle of radius r around the center,
// clockwise from north.
func ringPoints(n int, r float64) []vec {
	out := make([]vec, n)
	for i := range out {
		a := -math.Pi/2 + 2*math.Pi*float64(i)/float64(n)
		out[i] = vec{center.X + r*math.Cos(a), center.Y + r*math.Sin(a)}
	}
	return out
}

type segment struct{ A, B vec }

func chordList(p []vec) []segment {
	var out []segment
	for i := range p {
		for j := i + 1; j < len(p); j++ {
			out = append(out, segment{p[i], p[j]})
		}
	}
	return out
}

func rayList(n int, r float64) []segment {
	var out []segment
	for _, p := range ringPoints(n, r) {
		out = append(out, segment{center, p})
	}
	return out
}

func sdSegment(p vec, s segment) float64 {
	ax, ay := p.X-s.A.X, p.Y-s.A.Y
	bx, by := s.B.X-s.A.X, s.B.Y-s.A.Y
	t := clamp01((ax*bx + ay*by) / (bx*bx + by*by))
	return math.Hypot(ax-bx*t, ay-by*t)
}

// rosePoint is one point of the compass rose: a kite from the middle to
// its tip, its left half lit and its right half in shade.
type rosePoint struct {
	kite, light shape
	lit, shaded col
}

// rosePoints builds the 32-wind rose: 16 small points, then the 8 half
// winds in sky blue, then the 4 main winds in cream and gold, north in
// coral, as portolan charts mark north.
func rosePoints() []rosePoint {
	var out []rosePoint
	add := func(deg, length, side float64, lit, shaded col) {
		a := (deg - 90) * math.Pi / 180
		at := func(angle, r float64) vec {
			return vec{center.X + r*math.Cos(angle), center.Y + r*math.Sin(angle)}
		}
		tip := at(a, length)
		left := at(a-math.Pi/4, side)
		right := at(a+math.Pi/4, side)
		out = append(out, rosePoint{
			kite:  newShape([]vec{center, left, tip, right}),
			light: newShape([]vec{center, left, tip}),
			lit:   lit, shaded: shaded,
		})
	}
	for i := 0; i < 8; i++ {
		add(22.5+45*float64(i), 150, 34, hex(0x6F93C4), hex(0x44679A))
	}
	for i := 0; i < 4; i++ {
		add(45+90*float64(i), 212, 52, hex(0xA5E1FF), hex(0x3B8FD0))
	}
	for i := 0; i < 4; i++ {
		lit, shaded := hex(0xFFF5E1), hex(0xE2B467)
		if i == 0 {
			lit, shaded = hex(0xFF8F6B), hex(0xDE4A2E)
		}
		add(90*float64(i), roseR, 66, lit, shaded)
	}
	return out
}

func sdBody(p vec) float64 { return sdSquircle(p, center, bodyHalf, 270, 3) }

// sdRose is the distance to the whole rose (for its shadow).
func sdRose(p vec) float64 {
	d := math.Inf(1)
	for _, rp := range points {
		d = math.Min(d, rp.kite.sd(p))
	}
	return math.Min(d, math.Hypot(p.X-center.X, p.Y-center.Y)-hubR)
}

const hubR = 34.0

// bodyAt is the color of the sea at p: a vertical gradient, lighter around
// the rose.
func bodyAt(p vec) col {
	c := mix(bodyColor[0], bodyColor[1], smoothstep(bodyTop, bodyTop+2*bodyHalf, p.Y))
	glow := 1 - smoothstep(0, 470, math.Hypot(p.X-center.X, p.Y-(center.Y-30)))
	return mix(c, hex(0x2C77C4), 0.38*glow)
}

// stroke is the coverage of a line of width w at distance d from its middle.
func stroke(d, w float64) float64 { return coverage(math.Abs(d) - w/2) }

// shade draws one pixel of the 1024 master at p (pixel center).
func shade(p vec) paint {
	var px paint
	black := col{0, 0, 0}

	// Drop shadow of the body in the transparent margin: a wide soft one
	// and a tight one where the body "touches" the ground.
	px.over(black, 0.30*blur(sdBody(vec{p.X, p.Y - 12}), 16))
	px.over(black, 0.18*blur(sdBody(vec{p.X, p.Y - 3}), 3))

	dBody := sdBody(p)
	cBody := coverage(dBody)
	if cBody == 0 {
		return px
	}
	var in paint // everything inside the body, clipped to it at the end
	in.over(bodyAt(p), 1)
	r := math.Hypot(p.X-center.X, p.Y-center.Y)

	// Rhumb lines, colored by wind as on the charts: the 8 main winds in
	// cream, the 8 half winds in green, the 16 quarter winds in red; and
	// fainter ones between the harbours.
	for i, s := range rays {
		c, a := hex(0xF3E4C6), 0.30
		switch {
		case i%4 == 2:
			c, a = hex(0x6EE7B7), 0.26
		case i%2 == 1:
			c, a = hex(0xFCA5A5), 0.20
		}
		in.over(c, a*stroke(sdSegment(p, s), 2.6))
	}
	for _, s := range chords {
		in.over(hex(0x9FD0F5), 0.08*stroke(sdSegment(p, s), 2))
	}

	// The compass ring: a strong outer circle and a thin inner one.
	cream := hex(0xF3E4C6)
	in.over(cream, 0.9*stroke(r-ringR, 7))
	in.over(cream, 0.45*stroke(r-(ringR-16), 2.5))

	// The harbours: gold beads on the ring with a soft glow.
	gold := hex(0xF7C75A)
	for _, q := range ports {
		d := math.Hypot(p.X-q.X, p.Y-q.Y)
		in.over(gold, 0.30*blur(d-13, 9))
		in.over(hex(0x0B1E4F), coverage(d-15))
		in.over(gold, coverage(d-11))
	}

	// Shadow of the rose on the sea.
	in.over(hex(0x050C1E), 0.55*blur(sdRose(vec{p.X, p.Y - 14}), 15))

	// The rose: each point in shade, then its lit half.
	for _, rp := range points {
		if c := coverage(rp.kite.sd(p)); c > 0 {
			in.over(rp.shaded, c)
			in.over(rp.lit, coverage(rp.light.sd(p)))
		}
	}

	// The hub.
	in.over(hex(0x0B1E4F), coverage(r-hubR))
	in.over(cream, stroke(r-(hubR-6), 6))
	in.over(gold, coverage(r-11))

	// A light rim along the top edge and a darker one along the bottom.
	t := smoothstep(bodyTop, bodyTop+2*bodyHalf, p.Y)
	rim := clamp01(1 + dBody/5)
	in.over(col{1, 1, 1}, 0.30*rim*(1-t)*(1-t))
	in.over(hex(0x050C1E), 0.40*rim*t*t)

	px.over(col{in.R / in.A, in.G / in.A, in.B / in.A}, cBody*in.A)
	return px
}

// render draws the 1024 master, rows spread over all CPUs.
func render() *canvas {
	c := &canvas{Size: masterSize, Pix: make([]rgba, masterSize*masterSize)}
	rows := make(chan int, masterSize)
	for y := 0; y < masterSize; y++ {
		rows <- y
	}
	close(rows)
	var wg sync.WaitGroup
	for i := 0; i < runtime.NumCPU(); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for y := range rows {
				c.renderRow(y)
			}
		}()
	}
	wg.Wait()
	return c
}

// renderRow draws row y of the master, converting to linear light.
func (c *canvas) renderRow(y int) {
	for x := 0; x < masterSize; x++ {
		s := shade(vec{float64(x) + 0.5, float64(y) + 0.5})
		if s.A <= 0 {
			continue
		}
		a := math.Min(1, s.A)
		c.Pix[y*masterSize+x] = rgba{
			srgbToLinear(clamp01(s.R/s.A)) * a,
			srgbToLinear(clamp01(s.G/s.A)) * a,
			srgbToLinear(clamp01(s.B/s.A)) * a,
			a,
		}
	}
}
