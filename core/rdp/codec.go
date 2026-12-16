// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"encoding/hex"
	"strings"
)

// CODEC SELECTION
//
// The gateway has always carried pixels one way: slow-path Bitmap Updates at
// 16bpp, compressed with RDP's own run-length encoding. That is the oldest
// drawing path in the protocol. It is excellent on flat colour and close to
// useless on photographs, gradients and dense text, which is most of a modern
// Windows desktop.
//
// This is the seam for carrying them another way. The important property is
// that it is a SEAM and not a rewrite: RLE stays exactly as it was, is still
// the default, and anything new has to earn its place by being selected.
//
// THE PASS-THROUGH IDEA
//
// The gateway is an RDP client to the target and an RDP server to the operator,
// and it already forwards the target's RLE stream without decoding it. The same
// trick is what makes RemoteFX tractable here: if BOTH legs negotiate RemoteFX,
// the encoded tiles can be forwarded untouched, and the gateway never has to
// implement the wavelet transform or the entropy coder at all. What the gateway
// draws itself — the tab bar, the console, the picker — stays on Bitmap
// Updates, which is legal alongside Surface Commands and is what the overlay
// path already does.
//
// So the codec setting selects what is NEGOTIATED, not what is computed.

// Codec identifies a way of carrying pixels.
type Codec string

const (
	// CodecRLE is slow-path Bitmap Updates with RDP's run-length encoding. The
	// only path before this existed, and the default: it needs nothing from the
	// client beyond the base protocol.
	CodecRLE Codec = "rle"
	// CodecRemoteFX negotiates RemoteFX (MS-RDPRFX) with both the target and the
	// operator's client and forwards the encoded tiles between them. It falls
	// back to RLE for any connection where either side does not confirm it, so
	// selecting it can cost nothing but cannot break a session that cannot use
	// it.
	CodecRemoteFX Codec = "remotefx"
)

// CodecNames lists the selectable codecs in the order a UI should offer them.
func CodecNames() []string { return []string{string(CodecRLE), string(CodecRemoteFX)} }

// ParseCodec resolves a configured name. An unknown name is RLE: the fallback
// has to be the path that always works, because a typo in a config file must
// not leave an operator with a session that cannot paint.
func ParseCodec(name string) (Codec, bool) {
	switch Codec(strings.ToLower(strings.TrimSpace(name))) {
	case CodecRLE, "":
		return CodecRLE, true
	case CodecRemoteFX:
		return CodecRemoteFX, true
	}
	return CodecRLE, false
}

// WantsRemoteFX reports whether this codec asks for RemoteFX negotiation.
func (c Codec) WantsRemoteFX() bool { return c == CodecRemoteFX }

// --- MS-RDPRFX / MS-RDPBCGR constants ---

// Capability set types that carry codec negotiation. Neither was sent before.
const (
	capsetTypeSurfaceCommands = 0x001C // TS_SURFCMDS_CAPABILITYSET
	// TS_MULTIFRAGMENTUPDATE_CAPABILITYSET: how large a fast-path update split
	// over several PDUs the client will reassemble.
	capsetTypeMultifragmentUpdate = 0x001A
	capsetTypeBitmapCodecs        = 0x001D // TS_BITMAPCODECS_CAPABILITYSET
)

// cmdSetSurfaceBits is the Surface Commands flag for SURFCMD_SET_SURFACE_BITS,
// the command RemoteFX tiles arrive in.
const cmdSetSurfaceBits = 0x00000002

// codecGUIDRemoteFX is CODEC_GUID_REMOTEFX, 16 bytes on the wire in the
// mixed-endian layout a GUID uses: the first three fields little-endian, the
// last eight bytes in order.
//
//	76772F12-BD72-4463-AFB3-B73C9C6F7886
var codecGUIDRemoteFX = [16]byte{
	0x12, 0x2F, 0x77, 0x76, // Data1, little-endian
	0x72, 0xBD, // Data2
	0x63, 0x44, // Data3
	0xAF, 0xB3, 0xB7, 0x3C, 0x9C, 0x6F, 0x78, 0x86, // Data4
}

// The other bitmap codec GUIDs a client may advertise. The gateway does not
// negotiate these — they are here so a connection can SAY what it was offered.
//
// The reason that is worth code: the browser tab receives JPEG from Chromium and
// currently decodes it, re-encodes the pixels as interleaved RLE, and sends ~4x
// the bytes Chromium handed us (measured: 292KB in, 1.22MB out for one
// full-page frame). Whether any cheaper carriage is available depends entirely
// on what the operator's client advertises, and that was unanswerable from a
// log. Only GUIDs this code is sure of are named; an unknown one prints as hex,
// which is enough to identify it against the spec without pretending to know
// what it is.
var (
	// CA8D1BB9-000F-154F-589F-AE2D1A87E2D6
	codecGUIDNSCodec = [16]byte{
		0xB9, 0x1B, 0x8D, 0xCA,
		0x0F, 0x00,
		0x4F, 0x15,
		0x58, 0x9F, 0xAE, 0x2D, 0x1A, 0x87, 0xE2, 0xD6,
	}
	// 9C4351A6-3535-42AE-910C-CDFCE5760B58 — CODEC_GUID_IGNORE. Read off the
	// wire from a real Windows target, which advertises it alongside the rest.
	codecGUIDIgnore = [16]byte{
		0xA6, 0x51, 0x43, 0x9C,
		0x35, 0x35,
		0xAE, 0x42,
		0x91, 0x0C, 0xCD, 0xFC, 0xE5, 0x76, 0x0B, 0x58,
	}
	// 2744CCD4-9D8A-4E74-803C-0ECBEEA19C54 — RemoteFX in "image mode"
	codecGUIDImageRemoteFX = [16]byte{
		0xD4, 0xCC, 0x44, 0x27,
		0x8A, 0x9D,
		0x74, 0x4E,
		0x80, 0x3C, 0x0E, 0xCB, 0xEE, 0xA1, 0x9C, 0x54,
	}
)

// codecName names a GUID for a log line, falling back to its hex. Naming only
// what is certain keeps the log honest: an unknown codec must look unknown.
func codecName(guid [16]byte) string {
	switch guid {
	case codecGUIDRemoteFX:
		return "remotefx"
	case codecGUIDImageRemoteFX:
		return "remotefx-image"
	case codecGUIDNSCodec:
		return "nscodec"
	case codecGUIDIgnore:
		return "ignore"
	}
	return "unknown(" + hex.EncodeToString(guid[:]) + ")"
}

// Fast-path update type carrying Surface Commands.
const fastPathUpdateSurfaceCmds = 0x04

// Surface command types (MS-RDPBCGR 2.2.9.2).
const (
	surfaceCmdSetBits = 0x0001
	// surfaceCmdFrameMarker is the ONE command type for both ends of a frame
	// (MS-RDPBCGR 2.2.9.2.3): cmdType u16, frameAction u16, frameId u32. An
	// earlier version had 0x0004 and 0x0005 as separate types, which is not in
	// the specification — harmless while both were only skipped, and wrong the
	// moment anything needs to tell a frame's BEGINNING from its END.
	surfaceCmdFrameMarker = 0x0004
	surfaceCmdSetBitsNS   = 0x0006 // SET_SURFACE_BITS without a bitmap codec header
)

// Frame marker actions.
const (
	frameActionBegin = 0x0000
	frameActionEnd   = 0x0001
)
