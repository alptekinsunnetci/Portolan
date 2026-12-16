// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package egfx

import (
	"encoding/binary"
	"fmt"
)

// RDPGFX PDUs (MS-RDPEGFX 2.2.2). Every message on the graphics channel starts
// with an 8-byte RDPGFX_HEADER; one decompressed segment may carry several.

// Command ids.
const (
	CmdWireToSurface1           = 0x0001
	CmdWireToSurface2           = 0x0002
	CmdDeleteEncodingCtx        = 0x0003
	CmdSolidFill                = 0x0004
	CmdSurfaceToSurface         = 0x0005
	CmdSurfaceToCache           = 0x0006
	CmdCacheToSurface           = 0x0007
	CmdEvictCacheEntry          = 0x0008
	CmdCreateSurface            = 0x0009
	CmdDeleteSurface            = 0x000A
	CmdStartFrame               = 0x000B
	CmdEndFrame                 = 0x000C
	CmdFrameAcknowledge         = 0x000D
	CmdResetGraphics            = 0x000E
	CmdMapSurfaceToOutput       = 0x000F
	CmdCacheImportOffer         = 0x0010
	CmdCacheImportReply         = 0x0011
	CmdCapsAdvertise            = 0x0012
	CmdCapsConfirm              = 0x0013
	CmdMapSurfaceToWindow       = 0x0015
	CmdQoEFrameAck              = 0x0016
	CmdMapSurfaceToScaledOutput = 0x0017
	CmdMapSurfaceToScaledWindow = 0x0018
)

// Codec ids carried by WireToSurface.
const (
	CodecUncompressed = 0x0000
	CodecCAVideo      = 0x0003 // RemoteFX
	CodecClearCodec   = 0x0008
	CodecProgressive  = 0x0009
	CodecPlanar       = 0x000A
	CodecAVC420       = 0x000B
	CodecAlpha        = 0x000C
	CodecAVC444       = 0x000E
	CodecAVC444v2     = 0x000F
)

// CapVersion8 is the capability set this client advertises.
//
// Deliberately the OLDEST one. Every later version lets the server choose H.264
// (AVC420/AVC444) or progressive RemoteFX, and neither can be decoded here in
// pure Go. Version 8 limits the server to codecs that can: uncompressed,
// planar, ClearCodec and RemoteFX. A newer version would be "better" only for a
// client that can decode what it unlocks.
const CapVersion8 = 0x00080004

// headerLen is the size of RDPGFX_HEADER.
const headerLen = 8

// maxPDU bounds a single PDU. A full 4K 32bpp uncompressed frame is ~33MB; a
// length beyond this is a stream that has lost its place.
const maxPDU = 64 << 20

// PDU is one parsed graphics message: its command and its body (header
// stripped).
type PDU struct {
	Cmd  uint16
	Body []byte
}

// Split walks a decompressed buffer into its PDUs.
func Split(b []byte) ([]PDU, error) {
	var out []PDU
	for len(b) > 0 {
		if len(b) < headerLen {
			return out, fmt.Errorf("egfx: %d trailing bytes, too short for a header", len(b))
		}
		cmd := binary.LittleEndian.Uint16(b[0:2])
		n := binary.LittleEndian.Uint32(b[4:8])
		if n < headerLen || n > maxPDU || int(n) > len(b) {
			return out, fmt.Errorf("egfx: PDU %#04x claims %d bytes, %d present", cmd, n, len(b))
		}
		out = append(out, PDU{Cmd: cmd, Body: b[headerLen:n]})
		b = b[n:]
	}
	return out, nil
}

// header writes an RDPGFX_HEADER for a body of n bytes.
func header(cmd uint16, n int) []byte {
	h := make([]byte, headerLen, headerLen+n)
	binary.LittleEndian.PutUint16(h[0:], cmd)
	binary.LittleEndian.PutUint16(h[2:], 0) // flags
	binary.LittleEndian.PutUint32(h[4:], uint32(headerLen+n))
	return h
}

// CapsAdvertise builds RDPGFX_CAPS_ADVERTISE_PDU offering only version 8.
//
// Client-to-server PDUs travel uncompressed: ZGFX wraps only what the server
// sends.
func CapsAdvertise(flags uint32) []byte {
	body := make([]byte, 0, 14)
	body = binary.LittleEndian.AppendUint16(body, 1) // capsSetCount
	body = binary.LittleEndian.AppendUint32(body, CapVersion8)
	body = binary.LittleEndian.AppendUint32(body, 4) // capsDataLength
	body = binary.LittleEndian.AppendUint32(body, flags)
	return append(header(CmdCapsAdvertise, len(body)), body...)
}

// FrameAcknowledge builds RDPGFX_FRAME_ACKNOWLEDGE_PDU.
//
// THIS IS THE FLOW CONTROL. The server stops sending once it has a number of
// frames in flight that the client has not acknowledged, so a client that
// forgets to acknowledge does not get a slow picture — it gets a frozen one.
func FrameAcknowledge(frameID, totalDecoded uint32) []byte {
	body := make([]byte, 0, 12)
	body = binary.LittleEndian.AppendUint32(body, 0) // queueDepth: unavailable
	body = binary.LittleEndian.AppendUint32(body, frameID)
	body = binary.LittleEndian.AppendUint32(body, totalDecoded)
	return append(header(CmdFrameAcknowledge, len(body)), body...)
}

// CapsConfirm is the server's chosen capability set.
type CapsConfirm struct {
	Version uint32
	Flags   uint32
}

// ParseCapsConfirm reads RDPGFX_CAPS_CONFIRM_PDU.
func ParseCapsConfirm(b []byte) (CapsConfirm, error) {
	if len(b) < 8 {
		return CapsConfirm{}, fmt.Errorf("egfx: caps confirm of %d bytes", len(b))
	}
	c := CapsConfirm{Version: binary.LittleEndian.Uint32(b[0:4])}
	if n := binary.LittleEndian.Uint32(b[4:8]); n >= 4 && len(b) >= 12 {
		c.Flags = binary.LittleEndian.Uint32(b[8:12])
	}
	return c, nil
}

// Rect16 is RDPGFX_RECT16: right and bottom are EXCLUSIVE.
type Rect16 struct{ Left, Top, Right, Bottom int }

func readRect16(b []byte) Rect16 {
	return Rect16{
		Left:   int(binary.LittleEndian.Uint16(b[0:2])),
		Top:    int(binary.LittleEndian.Uint16(b[2:4])),
		Right:  int(binary.LittleEndian.Uint16(b[4:6])),
		Bottom: int(binary.LittleEndian.Uint16(b[6:8])),
	}
}

// WireToSurface1 is one encoded update for a surface.
type WireToSurface1 struct {
	SurfaceID   uint16
	Codec       uint16
	PixelFormat byte
	Dest        Rect16
	Data        []byte
}

// ParseWireToSurface1 reads RDPGFX_WIRE_TO_SURFACE_PDU_1.
func ParseWireToSurface1(b []byte) (WireToSurface1, error) {
	if len(b) < 17 {
		return WireToSurface1{}, fmt.Errorf("egfx: wire-to-surface of %d bytes", len(b))
	}
	w := WireToSurface1{
		SurfaceID:   binary.LittleEndian.Uint16(b[0:2]),
		Codec:       binary.LittleEndian.Uint16(b[2:4]),
		PixelFormat: b[4],
		Dest:        readRect16(b[5:13]),
	}
	n := binary.LittleEndian.Uint32(b[13:17])
	if int64(n) > int64(len(b)-17) {
		return WireToSurface1{}, fmt.Errorf("egfx: wire-to-surface claims %d bytes, %d present", n, len(b)-17)
	}
	w.Data = b[17 : 17+n]
	return w, nil
}

// StartFrame and EndFrame carry the frame id the acknowledgement must echo.
func ParseFrameID(cmd uint16, b []byte) (uint32, error) {
	off := 0
	if cmd == CmdStartFrame {
		off = 4 // timestamp first
	}
	if len(b) < off+4 {
		return 0, fmt.Errorf("egfx: frame PDU %#04x of %d bytes", cmd, len(b))
	}
	return binary.LittleEndian.Uint32(b[off : off+4]), nil
}

// CmdName names a command for a log line.
func CmdName(c uint16) string {
	switch c {
	case CmdWireToSurface1:
		return "WireToSurface1"
	case CmdWireToSurface2:
		return "WireToSurface2"
	case CmdDeleteEncodingCtx:
		return "DeleteEncodingContext"
	case CmdSolidFill:
		return "SolidFill"
	case CmdSurfaceToSurface:
		return "SurfaceToSurface"
	case CmdSurfaceToCache:
		return "SurfaceToCache"
	case CmdCacheToSurface:
		return "CacheToSurface"
	case CmdEvictCacheEntry:
		return "EvictCacheEntry"
	case CmdCreateSurface:
		return "CreateSurface"
	case CmdDeleteSurface:
		return "DeleteSurface"
	case CmdStartFrame:
		return "StartFrame"
	case CmdEndFrame:
		return "EndFrame"
	case CmdResetGraphics:
		return "ResetGraphics"
	case CmdMapSurfaceToOutput:
		return "MapSurfaceToOutput"
	case CmdCacheImportReply:
		return "CacheImportReply"
	case CmdCapsConfirm:
		return "CapsConfirm"
	case CmdMapSurfaceToWindow:
		return "MapSurfaceToWindow"
	case CmdMapSurfaceToScaledOutput:
		return "MapSurfaceToScaledOutput"
	default:
		return fmt.Sprintf("cmd%#04x", c)
	}
}

// CodecName names a codec for a log line.
func CodecName(c uint16) string {
	switch c {
	case CodecUncompressed:
		return "uncompressed"
	case CodecCAVideo:
		return "remotefx"
	case CodecClearCodec:
		return "clearcodec"
	case CodecProgressive:
		return "progressive"
	case CodecPlanar:
		return "planar"
	case CodecAVC420:
		return "avc420"
	case CodecAlpha:
		return "alpha"
	case CodecAVC444:
		return "avc444"
	case CodecAVC444v2:
		return "avc444v2"
	default:
		return fmt.Sprintf("codec%#04x", c)
	}
}

// CreateSurface is RDPGFX_CREATE_SURFACE_PDU.
type CreateSurface struct {
	SurfaceID uint16
	W, H      int
	Format    byte
}

// ParseCreateSurface reads it.
func ParseCreateSurface(b []byte) (CreateSurface, error) {
	if len(b) < 7 {
		return CreateSurface{}, fmt.Errorf("egfx: create surface of %d bytes", len(b))
	}
	return CreateSurface{
		SurfaceID: binary.LittleEndian.Uint16(b[0:2]),
		W:         int(binary.LittleEndian.Uint16(b[2:4])),
		H:         int(binary.LittleEndian.Uint16(b[4:6])),
		Format:    b[6],
	}, nil
}

// MapSurfaceToOutput is RDPGFX_MAP_SURFACE_TO_OUTPUT_PDU: where a surface's
// pixels appear on the desktop.
type MapSurfaceToOutput struct {
	SurfaceID uint16
	X, Y      int
}

// ParseMapSurfaceToOutput reads it.
func ParseMapSurfaceToOutput(b []byte) (MapSurfaceToOutput, error) {
	if len(b) < 12 {
		return MapSurfaceToOutput{}, fmt.Errorf("egfx: map surface of %d bytes", len(b))
	}
	return MapSurfaceToOutput{
		SurfaceID: binary.LittleEndian.Uint16(b[0:2]),
		X:         int(binary.LittleEndian.Uint32(b[4:8])),
		Y:         int(binary.LittleEndian.Uint32(b[8:12])),
	}, nil
}

// ParseResetGraphics returns the new desktop size.
func ParseResetGraphics(b []byte) (w, h int, err error) {
	if len(b) < 8 {
		return 0, 0, fmt.Errorf("egfx: reset graphics of %d bytes", len(b))
	}
	return int(binary.LittleEndian.Uint32(b[0:4])), int(binary.LittleEndian.Uint32(b[4:8])), nil
}

// ParseSurfaceID reads the leading surface id of DeleteSurface and friends.
func ParseSurfaceID(b []byte) (uint16, error) {
	if len(b) < 2 {
		return 0, fmt.Errorf("egfx: surface PDU of %d bytes", len(b))
	}
	return binary.LittleEndian.Uint16(b[0:2]), nil
}
