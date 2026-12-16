// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import "encoding/binary"

// Dynamic Virtual Channels (MS-RDPEDYC) over the static "drdynvc" channel.
// The client side lives in dvc_client.go; this file holds what the wire format
// needs on both ends.

// DVC PDU command codes (high nibble of the first byte).
const (
	dvcCmdCreate       = 0x01
	dvcCmdDataFirst    = 0x02
	dvcCmdData         = 0x03
	dvcCmdClose        = 0x04
	dvcCmdCapabilities = 0x05
)

// readDVCChannelID reads a DVC channel id of the size indicated by cbId (0→1,
// 1→2, 2→4 bytes) and returns it with the remaining bytes.
func readDVCChannelID(b []byte, cbID byte) (uint32, []byte, bool) {
	switch cbID {
	case 0:
		if len(b) < 1 {
			return 0, nil, false
		}
		return uint32(b[0]), b[1:], true
	case 1:
		if len(b) < 2 {
			return 0, nil, false
		}
		return uint32(binary.LittleEndian.Uint16(b[:2])), b[2:], true
	default:
		if len(b) < 4 {
			return 0, nil, false
		}
		return binary.LittleEndian.Uint32(b[:4]), b[4:], true
	}
}
