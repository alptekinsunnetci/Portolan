// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"errors"
	"fmt"
)

// X.224 (COTP) TPDU type codes (high nibble of the type byte).
const (
	x224TypeCR = 0xE0 // Connection Request
	x224TypeCC = 0xD0 // Connection Confirm
	x224TypeDT = 0xF0 // Data
)

// x224DataHeader is the fixed 3-byte COTP Data TPDU header (LI=2, DT, EOT) that
// precedes every MCS PDU once the connection is established.
var x224DataHeader = []byte{0x02, x224TypeDT, 0x80}

var errShortX224 = errors.New("rdp: short X.224 TPDU")

// parseX224Data validates a Data TPDU header and returns the MCS payload after
// it. Used once the connection is established.
func parseX224Data(payload []byte) ([]byte, error) {
	if len(payload) < 3 {
		return nil, errShortX224
	}
	if payload[1]&0xF0 != x224TypeDT {
		return nil, fmt.Errorf("rdp: expected DT, got type %#x", payload[1]&0xF0)
	}
	return payload[3:], nil
}
