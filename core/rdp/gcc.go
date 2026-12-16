// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"encoding/binary"
)

// t124OID is the T.124 object identifier {0 0 20 124 0 1} used in the GCC
// Conference Create Request/Response.
var t124OID = [6]byte{0, 0, 20, 124, 0, 1}

// Client and server GCC user-data block types (MS-RDPBCGR 2.2.1.3 / 2.2.1.4).
const (
	cbCSCore     = 0xC001
	cbCSSecurity = 0xC002
	cbCSNet      = 0xC003
	cbCSCluster  = 0xC004
	cbCSMonitor  = 0xC005 // TS_UD_CS_MONITOR: real display geometry (DPI-accurate)

	cbSCCore     = 0x0C01
	cbSCSecurity = 0x0C02
	cbSCNet      = 0x0C03
)

// MCS channel identifiers assigned by the server.
const (
	ioChannelID    = 1003 // global I/O channel carrying share PDUs
	firstVCChannel = 1004 // first static virtual channel id
)

// clientSettings holds the fields the gateway needs from the client GCC blocks.
type clientSettings struct {
	desktopWidth  uint16
	desktopHeight uint16
	colorDepth    uint16
	// codec is what this connection asks to carry pixels with (see codec.go).
	// The zero value is CodecRLE, so a settings struct built anywhere else keeps
	// the behaviour the gateway always had.
	codec Codec
}

func writeBlockHeader(b *bytes.Buffer, typ uint16, length int) {
	writeU16(b, typ)
	writeU16(b, uint16(length))
}

func writeU16(b *bytes.Buffer, v uint16) {
	var t [2]byte
	binary.LittleEndian.PutUint16(t[:], v)
	b.Write(t[:])
}

func writeU32(b *bytes.Buffer, v uint32) {
	var t [4]byte
	binary.LittleEndian.PutUint32(t[:], v)
	b.Write(t[:])
}
