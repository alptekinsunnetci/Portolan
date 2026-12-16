// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestLiveDesktop connects to a real RDP server and saves what it shows as a
// PNG, once with the graphics pipeline and once per legacy colour depth. It
// runs only when RDP_LIVE_ADDR is set (host:port); RDP_LIVE_USER,
// RDP_LIVE_PASSWORD and RDP_LIVE_DOMAIN are optional (a server without NLA
// shows its logon screen), RDP_LIVE_OUT names the folder for the pictures.
//
//	RDP_LIVE_ADDR=127.0.0.1:3389 go test -run TestLiveDesktop -v ./core/rdp
func TestLiveDesktop(t *testing.T) {
	addr := os.Getenv("RDP_LIVE_ADDR")
	if addr == "" {
		t.Skip("RDP_LIVE_ADDR not set")
	}
	out := os.Getenv("RDP_LIVE_OUT")
	if out == "" {
		out = t.TempDir()
	}
	cases := []struct {
		name     string
		graphics bool
		depth    int
	}{
		{"egfx", true, 24},
		{"legacy16", false, 16},
		{"legacy24", false, 24},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			cli, err := Dial(ctx, ClientConfig{
				Addr: addr, Username: os.Getenv("RDP_LIVE_USER"), Password: os.Getenv("RDP_LIVE_PASSWORD"),
				Domain: os.Getenv("RDP_LIVE_DOMAIN"), Width: 1024, Height: 768, Timeout: 15 * time.Second,
				Graphics: tc.graphics, ColorDepth: tc.depth, KeyboardLayout: LayoutTurkishQ, ClientName: "live-test",
			})
			if err != nil {
				t.Fatalf("dial: %v", err)
			}
			defer cli.Close()
			fb := NewFramebuffer(cli.Width(), cli.Height())
			depths := map[int]int{}
			total, skipped := 0, 0
			deadline := time.Now().Add(6 * time.Second)
			go func() {
				<-time.After(time.Until(deadline))
				cli.Close()
			}()
			for time.Now().Before(deadline) {
				rects, err := cli.ReadUpdate()
				if err != nil {
					break
				}
				for _, r := range rects {
					depths[r.BPP]++
				}
				_, s := fb.Apply(rects)
				total += len(rects)
				skipped += s
			}
			t.Logf("%s: %d rectangles (by depth %v), %d skipped, error info %#x", tc.name, total, depths, skipped, cli.ErrorInfo())
			if total == 0 {
				t.Fatal("the server sent no picture")
			}
			if skipped > 0 {
				t.Errorf("%d tiles could not be decoded", skipped)
			}
			img := image.NewRGBA(image.Rect(0, 0, fb.W, fb.H))
			for i := 0; i < fb.W*fb.H; i++ {
				img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = fb.Pix[i*4+2], fb.Pix[i*4+1], fb.Pix[i*4], 0xFF
			}
			f, err := os.Create(filepath.Join(out, tc.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
		})
	}
}
