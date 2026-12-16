// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import "bytes"

// Capability set type identifiers (MS-RDPBCGR 2.2.7).
const (
	capsetTypeGeneral        = 0x0001
	capsetTypeBitmap         = 0x0002
	capsetTypeOrder          = 0x0003
	capsetTypePointer        = 0x0008
	capsetTypeShare          = 0x0009
	capsetTypeColorCache     = 0x000A
	capsetTypeInput          = 0x000D
	capsetTypeFont           = 0x000E
	capsetTypeVirtualChannel = 0x0014
)

// capSet prepends the 4-byte capability header (type + total length) to data.
func capSet(typ uint16, data []byte) []byte {
	var b bytes.Buffer
	writeU16(&b, typ)
	writeU16(&b, uint16(len(data)+4))
	b.Write(data)
	return b.Bytes()
}

// buildCapabilitySets returns the concatenated capability sets and their count.
// The gateway renders via slow-path bitmap updates only (no drawing orders), so
// the order set advertises no orders. clientMode tailors the General set for the
// relay client (which connects to a target): it advertises fast-path output and
// Refresh Rect support so modern Windows targets actually emit graphics and
// honor our repaint requests.
func buildCapabilitySets(s clientSettings, source uint16, clientMode bool) ([]byte, int) {
	var out bytes.Buffer
	count := 0
	add := func(b []byte) { out.Write(b); count++ }

	add(capSet(capsetTypeGeneral, generalCapData(clientMode)))
	add(capSet(capsetTypeBitmap, bitmapCapData(s)))
	add(capSet(capsetTypeOrder, orderCapData()))
	add(capSet(capsetTypePointer, pointerCapData()))
	add(capSet(capsetTypeInput, inputCapData()))
	add(capSet(capsetTypeVirtualChannel, virtualChannelCapData()))
	add(capSet(capsetTypeShare, shareCapData(source)))
	add(capSet(capsetTypeColorCache, colorCacheCapData()))
	add(capSet(capsetTypeFont, fontCapData()))

	// Codec negotiation, only when asked for. These two sets are what carries
	// RemoteFX: the codec list says what we understand, and the surface-commands
	// set says we can receive it — advertising one without the other negotiates
	// nothing. Sending them unconditionally would change every existing session
	// on upgrade, which is exactly what the codec setting exists to avoid.
	if s.codec.WantsRemoteFX() {
		add(capSet(capsetTypeSurfaceCommands, surfaceCommandsCapData()))
		add(capSet(capsetTypeBitmapCodecs, bitmapCodecsCapData()))
		// As the SERVER, also say how large a fragmented update we may send.
		// A RemoteFX frame does not fit one fast-path PDU, and a client
		// reassembles a fragmented update only up to the MaxRequestSize it
		// agreed to; past it, mstsc drops the connection with protocol error
		// 0x1204 — which is how forwarded RemoteFX first met a real mstsc.
		// The client answers with its own limit (Session.clientMultifragMax).
		if !clientMode {
			var mf bytes.Buffer
			writeU32(&mf, serverMultifragMax)
			add(capSet(capsetTypeMultifragmentUpdate, mf.Bytes()))
		}
	}

	return out.Bytes(), count
}

// serverMultifragMax is the MaxRequestSize the gateway offers its clients: room
// for a full RemoteFX frame at the largest desktop the gateway accepts.
const serverMultifragMax = 8 << 20

func generalCapData(clientMode bool) []byte {
	extraFlags := uint16(0x0400) // NO_BITMAP_COMPRESSION_HDR
	var refreshRect, suppressOutput byte
	if clientMode {
		// FASTPATH_OUTPUT_SUPPORTED: modern Windows targets only emit graphics
		// via fast-path output; without this they stay silent after logon.
		extraFlags |= 0x0001
		refreshRect = 1    // we send Refresh Rect PDUs to drive repaints
		suppressOutput = 1 // we may toggle output suppression
	}

	var d bytes.Buffer
	writeU16(&d, 1)          // osMajorType = WINDOWS
	writeU16(&d, 3)          // osMinorType = WINDOWS NT
	writeU16(&d, 0x0200)     // protocolVersion
	writeU16(&d, 0)          // pad2octetsA
	writeU16(&d, 0)          // generalCompressionTypes
	writeU16(&d, extraFlags) // extraFlags
	writeU16(&d, 0)          // updateCapabilityFlag
	writeU16(&d, 0)          // remoteUnshareFlag
	writeU16(&d, 0)          // generalCompressionLevel
	d.WriteByte(refreshRect)
	d.WriteByte(suppressOutput)
	return d.Bytes()
}

func bitmapCapData(s clientSettings) []byte {
	var d bytes.Buffer
	// preferredBitsPerPixel — what THIS half of the gateway wants, server or
	// client. Both halves read it from the same field, and they must: a client
	// half that asked CS_CORE for 24 and then advertised 16 here contradicted
	// itself, and the target answered the quieter of the two.
	bpp := uint16(16)
	switch s.colorDepth {
	case 24:
		bpp = 24
	case 32:
		bpp = 32
	}
	writeU16(&d, bpp)
	writeU16(&d, 1) // receive1BitPerPixel
	writeU16(&d, 1) // receive4BitsPerPixel
	writeU16(&d, 1) // receive8BitsPerPixel
	writeU16(&d, s.desktopWidth)
	writeU16(&d, s.desktopHeight)
	writeU16(&d, 0) // pad2octets
	writeU16(&d, 1) // desktopResizeFlag
	writeU16(&d, 1) // bitmapCompressionFlag (must be 1)
	d.WriteByte(0)  // highColorFlags
	d.WriteByte(0)  // drawingFlags
	writeU16(&d, 1) // multipleRectangleSupport (must be 1)
	writeU16(&d, 0) // pad2octetsB
	return d.Bytes()
}

func orderCapData() []byte {
	var d bytes.Buffer
	d.Write(make([]byte, 16)) // terminalDescriptor
	writeU32(&d, 0)           // pad4octetsA
	writeU16(&d, 1)           // desktopSaveXGranularity
	writeU16(&d, 20)          // desktopSaveYGranularity
	writeU16(&d, 0)           // pad2octetsA
	writeU16(&d, 1)           // maximumOrderLevel
	writeU16(&d, 0)           // numberFonts
	writeU16(&d, 0x002A)      // orderFlags = NEGOTIATE | ZEROBOUNDSDELTAS | COLORINDEX
	d.Write(make([]byte, 32)) // orderSupport (none — bitmap updates only)
	writeU16(&d, 0)           // textFlags
	writeU16(&d, 0)           // orderSupportExFlags
	writeU32(&d, 0)           // pad4octetsB
	writeU32(&d, 0)           // desktopSaveSize
	writeU16(&d, 0)           // pad2octetsC
	writeU16(&d, 0)           // pad2octetsD
	writeU16(&d, 0)           // textANSICodePage
	writeU16(&d, 0)           // pad2octetsE
	return d.Bytes()
}

func pointerCapData() []byte {
	var d bytes.Buffer
	writeU16(&d, 1)  // colorPointerFlag
	writeU16(&d, 20) // colorPointerCacheSize
	writeU16(&d, 21) // pointerCacheSize
	return d.Bytes()
}

func inputCapData() []byte {
	var d bytes.Buffer
	// inputFlags = SCANCODES | MOUSEX | UNICODE | MOUSE_HWHEEL. HWHEEL lets the
	// client send the sideways wheel (a two-finger swipe), which the database
	// manager's grid scrolls its columns with; without it mstsc never sends it.
	writeU16(&d, 0x0115)
	writeU16(&d, 0)           // pad2octetsA
	writeU32(&d, 0)           // keyboardLayout
	writeU32(&d, 0)           // keyboardType
	writeU32(&d, 0)           // keyboardSubType
	writeU32(&d, 0)           // keyboardFunctionKey
	d.Write(make([]byte, 64)) // imeFileName
	return d.Bytes()
}

func virtualChannelCapData() []byte {
	var d bytes.Buffer
	writeU32(&d, 0)    // flags = VCCAPS_NO_COMPR
	writeU32(&d, 1600) // VCChunkSize
	return d.Bytes()
}

func shareCapData(source uint16) []byte {
	var d bytes.Buffer
	writeU16(&d, source) // nodeId
	writeU16(&d, 0)      // pad2octets
	return d.Bytes()
}

func colorCacheCapData() []byte {
	var d bytes.Buffer
	writeU16(&d, 6) // colorTableCacheSize
	writeU16(&d, 0) // pad2octets
	return d.Bytes()
}

func fontCapData() []byte {
	var d bytes.Buffer
	writeU16(&d, 1) // fontSupportFlags = FONTSUPPORT_FONTLIST
	writeU16(&d, 0) // pad2octets
	return d.Bytes()
}
