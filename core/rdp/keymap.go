// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import "strings"

// MAC KEYBOARD → RDP SCANCODES.
//
// The app sends the macOS virtual key code of every key (the physical key,
// independent of the layout); the server turns scancodes into characters with
// the keyboard layout this client announced (see KeyboardLayoutForMac). So a
// Turkish Q Mac keyboard typing into a Turkish Q Windows session gets the
// characters printed on its keys, dead keys and AltGr included.

// macScancodes maps macOS virtual key codes (HIToolbox Events.h, kVK_*) to
// PC/XT set 1 scancodes; ext marks the E0-prefixed (extended) keys.
var macScancodes = map[int]struct {
	code uint16
	ext  bool
}{
	0x00: {0x1E, false}, // A
	0x01: {0x1F, false}, // S
	0x02: {0x20, false}, // D
	0x03: {0x21, false}, // F
	0x04: {0x23, false}, // H
	0x05: {0x22, false}, // G
	0x06: {0x2C, false}, // Z
	0x07: {0x2D, false}, // X
	0x08: {0x2E, false}, // C
	0x09: {0x2F, false}, // V
	0x0B: {0x30, false}, // B
	0x0C: {0x10, false}, // Q
	0x0D: {0x11, false}, // W
	0x0E: {0x12, false}, // E
	0x0F: {0x13, false}, // R
	0x10: {0x15, false}, // Y
	0x11: {0x14, false}, // T
	0x12: {0x02, false}, // 1
	0x13: {0x03, false}, // 2
	0x14: {0x04, false}, // 3
	0x15: {0x05, false}, // 4
	0x16: {0x07, false}, // 6
	0x17: {0x06, false}, // 5
	0x18: {0x0D, false}, // =
	0x19: {0x0A, false}, // 9
	0x1A: {0x08, false}, // 7
	0x1B: {0x0C, false}, // -
	0x1C: {0x09, false}, // 8
	0x1D: {0x0B, false}, // 0
	0x1E: {0x1B, false}, // ]
	0x1F: {0x18, false}, // O
	0x20: {0x16, false}, // U
	0x21: {0x1A, false}, // [
	0x22: {0x17, false}, // I
	0x23: {0x19, false}, // P
	0x24: {0x1C, false}, // Return
	0x25: {0x26, false}, // L
	0x26: {0x24, false}, // J
	0x27: {0x28, false}, // '
	0x28: {0x25, false}, // K
	0x29: {0x27, false}, // ;
	0x2A: {0x2B, false}, // \
	0x2B: {0x33, false}, // ,
	0x2C: {0x35, false}, // /
	0x2D: {0x31, false}, // N
	0x2E: {0x32, false}, // M
	0x2F: {0x34, false}, // .
	0x30: {0x0F, false}, // Tab
	0x31: {0x39, false}, // Space
	0x33: {0x0E, false}, // Delete (Backspace)
	0x35: {0x01, false}, // Escape
	0x36: {0x5C, true},  // right Command → right Windows key
	0x37: {0x5B, true},  // Command → left Windows key
	0x38: {0x2A, false}, // Shift
	0x39: {0x3A, false}, // Caps Lock
	0x3A: {0x38, false}, // Option → Alt
	0x3B: {0x1D, false}, // Control
	0x3C: {0x36, false}, // right Shift
	0x3D: {0x38, true},  // right Option → AltGr (right Alt)
	0x3E: {0x1D, true},  // right Control
	0x40: {0x68, false}, // F17
	0x41: {0x53, false}, // keypad .
	0x43: {0x37, false}, // keypad *
	0x45: {0x4E, false}, // keypad +
	0x47: {0x45, false}, // keypad Clear → Num Lock
	0x48: {0x30, true},  // volume up
	0x49: {0x2E, true},  // volume down
	0x4A: {0x20, true},  // mute
	0x4B: {0x35, true},  // keypad /
	0x4C: {0x1C, true},  // keypad Enter
	0x4E: {0x4A, false}, // keypad -
	0x4F: {0x69, false}, // F18
	0x50: {0x6A, false}, // F19
	0x51: {0x59, false}, // keypad =
	0x52: {0x52, false}, // keypad 0
	0x53: {0x4F, false}, // keypad 1
	0x54: {0x50, false}, // keypad 2
	0x55: {0x51, false}, // keypad 3
	0x56: {0x4B, false}, // keypad 4
	0x57: {0x4C, false}, // keypad 5
	0x58: {0x4D, false}, // keypad 6
	0x59: {0x47, false}, // keypad 7
	0x5A: {0x6B, false}, // F20
	0x5B: {0x48, false}, // keypad 8
	0x5C: {0x49, false}, // keypad 9
	0x5D: {0x7D, false}, // JIS ¥
	0x5E: {0x73, false}, // JIS _
	0x5F: {0x7E, false}, // JIS keypad ,
	0x60: {0x3F, false}, // F5
	0x61: {0x40, false}, // F6
	0x62: {0x41, false}, // F7
	0x63: {0x3D, false}, // F3
	0x64: {0x42, false}, // F8
	0x65: {0x43, false}, // F9
	0x66: {0x7B, false}, // JIS Eisu → Muhenkan
	0x67: {0x57, false}, // F11
	0x68: {0x79, false}, // JIS Kana → Henkan
	0x69: {0x64, false}, // F13
	0x6A: {0x67, false}, // F16
	0x6B: {0x65, false}, // F14
	0x6D: {0x44, false}, // F10
	0x6E: {0x5D, true},  // context menu → Applications key
	0x6F: {0x58, false}, // F12
	0x71: {0x66, false}, // F15
	0x72: {0x52, true},  // Help → Insert
	0x73: {0x47, true},  // Home
	0x74: {0x49, true},  // Page Up
	0x75: {0x53, true},  // forward Delete
	0x76: {0x3E, false}, // F4
	0x77: {0x4F, true},  // End
	0x78: {0x3C, false}, // F2
	0x79: {0x51, true},  // Page Down
	0x7A: {0x3B, false}, // F1
	0x7B: {0x4B, true},  // Left
	0x7C: {0x4D, true},  // Right
	0x7D: {0x50, true},  // Down
	0x7E: {0x48, true},  // Up
}

// Mac key codes whose meaning depends on the keyboard's physical type.
const (
	macKeyISOSection = 0x0A // § on ISO keyboards
	macKeyANSIGrave  = 0x32 // ` on ANSI keyboards
)

// Scancodes of the two keys macOS swaps on ISO keyboards.
const (
	scancodeGrave  = 0x29 // the key left of 1
	scancodeOEM102 = 0x56 // the extra ISO key right of left Shift
)

// MacKeyEvent turns a macOS virtual key code into a scancode event. iso is
// true for an ISO keyboard (most European Macs), where macOS reports the key
// left of 1 as kVK_ISO_Section and the key right of left Shift as
// kVK_ANSI_Grave — the other way round from where a PC has them. ok is false
// for keys RDP has no scancode for (Fn, for one).
func MacKeyEvent(keyCode int, iso, down bool) (KeyEvent, bool) {
	switch keyCode {
	case macKeyISOSection, macKeyANSIGrave:
		code := uint16(scancodeGrave)
		if (keyCode == macKeyISOSection) != iso {
			code = scancodeOEM102
		}
		return KeyEvent{Down: down, ScanCode: code}, true
	}
	k, ok := macScancodes[keyCode]
	if !ok {
		return KeyEvent{}, false
	}
	return KeyEvent{Down: down, ScanCode: k.code, Extended: k.ext}, true
}

// CtrlAltDel is the key sequence of the secure attention keys.
func CtrlAltDel() []KeyEvent {
	return []KeyEvent{
		{Down: true, ScanCode: 0x1D},
		{Down: true, ScanCode: 0x38},
		{Down: true, ScanCode: 0x53, Extended: true},
		{Down: false, ScanCode: 0x53, Extended: true},
		{Down: false, ScanCode: 0x38},
		{Down: false, ScanCode: 0x1D},
	}
}

// WindowsKey is a press of the (left) Windows key, which opens the Start menu.
func WindowsKey() []KeyEvent {
	return []KeyEvent{
		{Down: true, ScanCode: 0x5B, Extended: true},
		{Down: false, ScanCode: 0x5B, Extended: true},
	}
}

// Keyboard layout ids (KLID) for the layouts KeyboardLayoutForMac knows.
const (
	LayoutUS          = 0x00000409
	LayoutUSIntl      = 0x00020409
	LayoutUK          = 0x00000809
	LayoutTurkishQ    = 0x0000041F
	LayoutTurkishF    = 0x0001041F
	LayoutGerman      = 0x00000407
	LayoutSwissGerman = 0x00000807
	LayoutAustrian    = 0x00000C07
	LayoutRussian     = 0x00000419
	LayoutAzeriLatin  = 0x0000042C
	LayoutFrench      = 0x0000040C
	LayoutSwissFrench = 0x0000100C
	LayoutBelgian     = 0x0000080C
	LayoutCanadianFr  = 0x00001009
	LayoutSpanish     = 0x0000040A
	LayoutLatinAm     = 0x0000080A
	LayoutItalian     = 0x00000410
	LayoutPortuguese  = 0x00000816
	LayoutBrazilian   = 0x00000416
	LayoutDutch       = 0x00000413
	LayoutSwedish     = 0x0000041D
	LayoutNorwegian   = 0x00000414
	LayoutDanish      = 0x00000406
	LayoutFinnish     = 0x0000040B
	LayoutPolish      = 0x00000415
	LayoutCzech       = 0x00000405
	LayoutHungarian   = 0x0000040E
	LayoutGreek       = 0x00000408
	LayoutUkrainian   = 0x00000422
	LayoutJapanese    = 0x00000411
)

// KeyboardLayoutForMac picks the Windows keyboard layout matching a macOS
// input source id such as "com.apple.keylayout.Turkish-QWERTY-PC". Unknown
// sources (and input methods without a layout of their own) give US.
func KeyboardLayoutForMac(sourceID string) uint32 {
	id := strings.ToLower(sourceID)
	if i := strings.LastIndexByte(id, '.'); i >= 0 {
		id = id[i+1:]
	}
	has := func(s string) bool { return strings.Contains(id, s) }
	switch {
	case has("turkish"):
		if has("qwerty") {
			return LayoutTurkishQ
		}
		return LayoutTurkishF
	case has("azeri"):
		return LayoutAzeriLatin
	case has("swissgerman"), id == "swiss german", has("swiss-german"):
		return LayoutSwissGerman
	case has("swissfrench"), has("swiss-french"):
		return LayoutSwissFrench
	case has("austrian"):
		return LayoutAustrian
	case has("german"):
		return LayoutGerman
	case has("ukrainian"):
		return LayoutUkrainian
	case has("russian"):
		return LayoutRussian
	case has("canadian"):
		return LayoutCanadianFr
	case has("belgian"):
		return LayoutBelgian
	case has("french"):
		return LayoutFrench
	case has("latinamerican"):
		return LayoutLatinAm
	case has("spanish"):
		return LayoutSpanish
	case has("italian"):
		return LayoutItalian
	case has("brazilian"):
		return LayoutBrazilian
	case has("portuguese"):
		return LayoutPortuguese
	case has("dutch"):
		return LayoutDutch
	case has("swedish"):
		return LayoutSwedish
	case has("norwegian"):
		return LayoutNorwegian
	case has("danish"):
		return LayoutDanish
	case has("finnish"):
		return LayoutFinnish
	case has("polish"):
		return LayoutPolish
	case has("czech"):
		return LayoutCzech
	case has("hungarian"):
		return LayoutHungarian
	case has("greek"):
		return LayoutGreek
	case has("british"), has("irish"):
		return LayoutUK
	case has("usinternational"):
		return LayoutUSIntl
	case strings.Contains(strings.ToLower(sourceID), "kotoeri"), has("japanese"):
		return LayoutJapanese
	}
	return LayoutUS
}

// Pointer event flags (MS-RDPBCGR 2.2.8.1.1.3.1.1.3).
const (
	ptrFlagsHWheel   = 0x0400
	ptrFlagsWheel    = 0x0200
	ptrFlagsWheelNeg = 0x0100
	ptrFlagsMove     = 0x0800
	ptrFlagsDown     = 0x8000
	ptrFlagsButton1  = 0x1000 // left
	ptrFlagsButton2  = 0x2000 // right
	ptrFlagsButton3  = 0x4000 // middle
)

// Mouse buttons for MouseButton.
const (
	ButtonLeft   = "left"
	ButtonRight  = "right"
	ButtonMiddle = "middle"
)

func clampCoord(v int) uint16 {
	return uint16(min(max(v, 0), 0xFFFF))
}

// MouseMove is a pointer move to (x, y).
func MouseMove(x, y int) MouseEvent {
	return MouseEvent{Flags: ptrFlagsMove, X: clampCoord(x), Y: clampCoord(y)}
}

// MouseButton presses or releases a button at (x, y). ok is false for an
// unknown button name.
func MouseButton(button string, down bool, x, y int) (MouseEvent, bool) {
	var flags uint16
	switch button {
	case ButtonLeft:
		flags = ptrFlagsButton1
	case ButtonRight:
		flags = ptrFlagsButton2
	case ButtonMiddle:
		flags = ptrFlagsButton3
	default:
		return MouseEvent{}, false
	}
	if down {
		flags |= ptrFlagsDown
	}
	return MouseEvent{Flags: flags, X: clampCoord(x), Y: clampCoord(y)}, true
}

// MouseWheel turns the wheel by delta at (x, y): positive scrolls up (or,
// horizontal, right), in the units Windows uses (120 per notch). Large
// deltas become several events, since one carries at most 255.
func MouseWheel(delta int, horizontal bool, x, y int) []MouseEvent {
	var out []MouseEvent
	base := uint16(ptrFlagsWheel)
	if horizontal {
		base = ptrFlagsHWheel
	}
	for delta != 0 && len(out) < 64 {
		step := min(max(delta, -255), 255)
		delta -= step
		flags := base
		if step < 0 {
			// The rotation is a 9-bit two's complement value.
			flags |= ptrFlagsWheelNeg | uint16(512+step)&0xFF
		} else {
			flags |= uint16(step)
		}
		out = append(out, MouseEvent{Flags: flags, X: clampCoord(x), Y: clampCoord(y)})
	}
	return out
}

// Toggle key states for SendSync.
const (
	SyncScrollLock = 0x1
	SyncNumLock    = 0x2
	SyncCapsLock   = 0x4
	SyncKanaLock   = 0x8
)
