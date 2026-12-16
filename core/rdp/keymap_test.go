// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import "testing"

func TestMacKeyEvent(t *testing.T) {
	for _, tc := range []struct {
		code      int
		iso       bool
		scan      uint16
		ext, want bool
	}{
		{0x00, false, 0x1E, false, true}, // A
		{0x24, false, 0x1C, false, true}, // Return
		{0x4C, false, 0x1C, true, true},  // keypad Enter
		{0x7B, false, 0x4B, true, true},  // left arrow
		{0x37, false, 0x5B, true, true},  // Command → left Windows
		{0x3D, false, 0x38, true, true},  // right Option → AltGr
		{0x3A, false, 0x38, false, true}, // left Option → Alt
		{0x32, false, 0x29, false, true}, // ANSI ` (left of 1)
		{0x0A, true, 0x29, false, true},  // ISO § (left of 1)
		{0x32, true, 0x56, false, true},  // ISO: the key right of left Shift
		{0x3F, false, 0, false, false},   // Fn: no scancode
	} {
		k, ok := MacKeyEvent(tc.code, tc.iso, true)
		if ok != tc.want || (ok && (k.ScanCode != tc.scan || k.Extended != tc.ext || !k.Down)) {
			t.Errorf("key %#x iso=%v: %+v %v", tc.code, tc.iso, k, ok)
		}
	}
	// Every mapped key has a scancode in range.
	for code, k := range macScancodes {
		if k.code == 0 || k.code > 0x7F {
			t.Errorf("mac key %#x: scancode %#x", code, k.code)
		}
	}
}

func TestKeyboardLayoutForMac(t *testing.T) {
	for id, want := range map[string]uint32{
		"com.apple.keylayout.Turkish-QWERTY-PC": LayoutTurkishQ,
		"com.apple.keylayout.Turkish-QWERTY":    LayoutTurkishQ,
		"com.apple.keylayout.Turkish":           LayoutTurkishF,
		"com.apple.keylayout.German":            LayoutGerman,
		"com.apple.keylayout.SwissGerman":       LayoutSwissGerman,
		"com.apple.keylayout.Russian":           LayoutRussian,
		"com.apple.keylayout.Azeri":             LayoutAzeriLatin,
		"com.apple.keylayout.ABC":               LayoutUS,
		"com.apple.keylayout.British":           LayoutUK,
		"com.apple.inputmethod.SCIM.ITABC":      LayoutUS,
		"":                                      LayoutUS,
	} {
		if got := KeyboardLayoutForMac(id); got != want {
			t.Errorf("%q: %#x, want %#x", id, got, want)
		}
	}
}

func TestMouseEvents(t *testing.T) {
	if m, ok := MouseButton(ButtonLeft, true, 10, 20); !ok || m.Flags != ptrFlagsButton1|ptrFlagsDown || m.X != 10 || m.Y != 20 {
		t.Fatalf("left down: %+v", m)
	}
	if m, ok := MouseButton(ButtonRight, false, -5, 70000); !ok || m.Flags != ptrFlagsButton2 || m.X != 0 || m.Y != 0xFFFF {
		t.Fatalf("right up, clamped: %+v", m)
	}
	if _, ok := MouseButton("x", true, 0, 0); ok {
		t.Fatal("unknown button accepted")
	}
	up := MouseWheel(120, false, 1, 1)
	if len(up) != 1 || up[0].Flags != ptrFlagsWheel|120 {
		t.Fatalf("wheel up: %+v", up)
	}
	down := MouseWheel(-120, false, 1, 1)
	if len(down) != 1 || down[0].Flags != ptrFlagsWheel|ptrFlagsWheelNeg|0x88 {
		t.Fatalf("wheel down: %#x", down[0].Flags)
	}
	big := MouseWheel(600, true, 1, 1)
	if len(big) != 3 || big[0].Flags != ptrFlagsHWheel|255 || big[2].Flags != ptrFlagsHWheel|90 {
		t.Fatalf("big horizontal wheel: %+v", big)
	}
	if len(MouseWheel(0, false, 0, 0)) != 0 {
		t.Fatal("zero wheel sent events")
	}
}
