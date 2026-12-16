// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import "strings"

// PERFORMANCE FLAGS
//
// The Client Info PDU carries a performanceFlags field (MS-RDPBCGR
// 2.2.1.11.1.1.1) telling the target what to stop drawing. This client sent
// ZERO, which means "draw everything": wallpaper, menu animations, cursor
// shadows, and — the expensive one — full window drag, where moving a window
// repaints its entire contents on every mouse step.
//
// That matters more here than in most RDP clients. The gateway negotiates no
// bitmap codec with the target, so every update arrives as a slow-path
// RLE-compressed bitmap. The effects above are exactly the ones that generate
// large, continuous bitmap traffic, and the operator pays for all of it twice:
// once from the target to the gateway, once from the gateway to their screen.
//
// The default below turns off what costs bandwidth and changes nothing an
// administrator needs. Theming is deliberately LEFT ON: disabling it makes
// Windows fall back to the classic look, which is a jarring change to put on
// somebody's screen for a saving they did not ask for. Font smoothing is left
// off, since it inflates text updates; an operator who wants it can say so.
const (
	PerfDisableWallpaper         = 0x00000001
	PerfDisableFullWindowDrag    = 0x00000002
	PerfDisableMenuAnimations    = 0x00000004
	PerfDisableTheming           = 0x00000008
	PerfDisableCursorShadow      = 0x00000020
	PerfDisableCursorSettings    = 0x00000040
	PerfEnableFontSmoothing      = 0x00000080
	PerfEnableDesktopComposition = 0x00000100
)

// PerfDefault is what a target is asked for when nothing says otherwise.
const PerfDefault = PerfDisableWallpaper |
	PerfDisableFullWindowDrag |
	PerfDisableMenuAnimations |
	PerfDisableCursorShadow

// PerfProfiles are the named sets an operator chooses between.
//
// "lan" is what the client did before this existed, kept so a deployment that
// relies on it can say so explicitly rather than discovering the change.
var PerfProfiles = map[string]uint32{
	"lan":      0, // draw everything, as before
	"balanced": PerfDefault,
	"low":      PerfDefault | PerfDisableTheming | PerfDisableCursorSettings,
}

// ParsePerfProfile resolves a profile name. An unknown or empty name is
// "balanced": the question "which profile did they mean?" has no safe guess,
// but the cost of guessing wrong here is cosmetic, and the cost of defaulting
// to "draw everything" is the thing being fixed.
func ParsePerfProfile(name string) (uint32, bool) {
	v, ok := PerfProfiles[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return PerfDefault, false
	}
	return v, true
}

// PerfProfileNames lists the profiles in the order a UI should offer them.
func PerfProfileNames() []string { return []string{"balanced", "low", "lan"} }
