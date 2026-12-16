// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"encoding/binary"
	"testing"
)

// performanceFlags sits at the very end of the Client Info PDU, after the
// 172-byte time zone and the session id. Reading it back from the bytes is the
// only way to know the target is actually being told.
func perfFlagsOf(info []byte) uint32 {
	if len(info) < 4 {
		return 0
	}
	return binary.LittleEndian.Uint32(info[len(info)-4:])
}

// The client sent zero — "draw everything", including full window drag, which
// repaints a window's whole contents on every mouse step. Over a slow-path
// bitmap link that is the single most expensive thing a Windows desktop can be
// asked to do.
func TestClientInfoCarriesThePerformanceFlags(t *testing.T) {
	info := buildClientInfo("CORP", "svc", "pw", PerfDefault)
	got := perfFlagsOf(info)
	if got != PerfDefault {
		t.Fatalf("performanceFlags = %#08x, want %#08x", got, PerfDefault)
	}
	for _, f := range []struct {
		name string
		bit  uint32
	}{
		{"wallpaper", PerfDisableWallpaper},
		{"full window drag", PerfDisableFullWindowDrag},
		{"menu animations", PerfDisableMenuAnimations},
		{"cursor shadow", PerfDisableCursorShadow},
	} {
		if got&f.bit == 0 {
			t.Errorf("the default does not disable %s", f.name)
		}
	}
	// Theming stays on: turning it off drops Windows to the classic look, which
	// is a visible change to put on somebody's screen for a saving they did not
	// ask for.
	if got&PerfDisableTheming != 0 {
		t.Error("the default disables theming, which changes how the desktop looks")
	}
	// Font smoothing is an ENABLE bit and inflates text updates.
	if got&PerfEnableFontSmoothing != 0 {
		t.Error("the default enables font smoothing")
	}
}

// An operator who wants the old behaviour has to be able to ask for it by name
// rather than discovering the change.
func TestProfiles(t *testing.T) {
	if v, ok := ParsePerfProfile("lan"); !ok || v != 0 {
		t.Errorf(`"lan" = %#x (ok=%v), want 0 — draw everything, as before`, v, ok)
	}
	if v, _ := ParsePerfProfile("balanced"); v != PerfDefault {
		t.Errorf(`"balanced" = %#x, want the default`, v)
	}
	low, _ := ParsePerfProfile("low")
	if low&PerfDisableTheming == 0 || low&PerfDisableCursorSettings == 0 {
		t.Errorf(`"low" = %#x, want theming and cursor settings off too`, low)
	}
	// Unknown names fall back to the default rather than to "draw everything":
	// a typo must not quietly restore the problem.
	v, ok := ParsePerfProfile("nonsense")
	if ok {
		t.Error("an unknown profile reported itself as known")
	}
	if v != PerfDefault {
		t.Errorf("an unknown profile resolved to %#x, want the default", v)
	}
	if v, ok := ParsePerfProfile(""); ok || v != PerfDefault {
		t.Errorf("an empty profile resolved to %#x (ok=%v), want the default", v, ok)
	}
	if v, _ := ParsePerfProfile("  BALANCED  "); v != PerfDefault {
		t.Error("profile names are not trimmed or case-folded")
	}
}

// The field is the last four bytes of the packet, so a change to the extended
// info block that forgets to keep it last would silently send the flags as
// something else entirely.
func TestPerformanceFlagsAreTheLastField(t *testing.T) {
	a := buildClientInfo("", "u", "p", 0)
	b := buildClientInfo("", "u", "p", 0xDEADBEEF)
	if len(a) != len(b) {
		t.Fatalf("the packet length changed with the flags: %d vs %d", len(a), len(b))
	}
	for i := 0; i < len(a)-4; i++ {
		if a[i] != b[i] {
			t.Fatalf("byte %d differs; performanceFlags is not the last field", i)
		}
	}
	if perfFlagsOf(b) != 0xDEADBEEF {
		t.Fatalf("read back %#x", perfFlagsOf(b))
	}
}
