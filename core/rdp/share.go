// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"encoding/binary"
)

// Share Control Header PDU types (low nibble; high bits carry the version).
const (
	pduTypeDemandActive  = 0x1
	pduTypeConfirmActive = 0x3
	pduTypeDeactivateAll = 0x6
	pduTypeData          = 0x7

	protocolVersionBits = 0x10 // TS_PROTOCOL_VERSION in bits 4..15
)

// Share Data Header pduType2 values.
const (
	pduType2Update          = 2
	pduType2Control         = 20
	pduType2Pointer         = 27
	pduType2Input           = 28
	pduType2Synchronize     = 31
	pduType2RefreshRect     = 33
	pduType2SaveSessionInfo = 38
	pduType2FontList        = 39
	pduType2FontMap         = 40
	pduType2ErrorInfo       = 47
)

// Control PDU actions.
const (
	ctrlActionRequestControl = 1
	ctrlActionGrantedControl = 2
	ctrlActionCooperate      = 4
)

const streamLow = 1

// shareControl wraps body in a Share Control Header.
func shareControl(pduType uint16, source uint16, body []byte) []byte {
	var b bytes.Buffer
	writeU16(&b, uint16(6+len(body)))
	writeU16(&b, pduType|protocolVersionBits)
	writeU16(&b, source)
	b.Write(body)
	return b.Bytes()
}

// parseShareControl returns the PDU type (low nibble) and the body after the
// 6-byte header.
func parseShareControl(payload []byte) (pduType uint16, body []byte, ok bool) {
	if len(payload) < 6 {
		return 0, nil, false
	}
	total := int(binary.LittleEndian.Uint16(payload[0:2]))
	pt := binary.LittleEndian.Uint16(payload[2:4]) & 0x0f
	if total > len(payload) {
		total = len(payload)
	}
	return pt, payload[6:total], true
}

// dataPDU wraps inner in a Share Data Header and a Share Control Header.
func dataPDU(shareID uint32, source uint16, pduType2 byte, inner []byte) []byte {
	var b bytes.Buffer
	writeU32(&b, shareID)
	b.WriteByte(0)         // pad1
	b.WriteByte(streamLow) // streamId
	writeU16(&b, uint16(len(inner)))
	b.WriteByte(pduType2)
	b.WriteByte(0)  // compressedType
	writeU16(&b, 0) // compressedLength
	b.Write(inner)
	return shareControl(pduTypeData, source, b.Bytes())
}

// synchronizePDU builds the Server Synchronize PDU.
func synchronizePDU(shareID uint32, source, targetUser uint16) []byte {
	var inner bytes.Buffer
	writeU16(&inner, 1) // SYNCMSGTYPE_SYNC
	writeU16(&inner, targetUser)
	return dataPDU(shareID, source, pduType2Synchronize, inner.Bytes())
}

// controlPDU builds a Control PDU with the given action.
func controlPDU(shareID uint32, source uint16, action uint16, grantID uint16, controlID uint32) []byte {
	var inner bytes.Buffer
	writeU16(&inner, action)
	writeU16(&inner, grantID)
	writeU32(&inner, controlID)
	return dataPDU(shareID, source, pduType2Control, inner.Bytes())
}

// shareDataType2 extracts the pduType2 byte from a Share Data Header body.
func shareDataType2(body []byte) byte {
	// shareId(4) pad1(1) streamId(1) uncompressedLength(2) pduType2(1) ...
	if len(body) < 9 {
		return 0
	}
	return body[8]
}
