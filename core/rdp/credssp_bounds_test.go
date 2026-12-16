// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"testing"
)

// TestReadTSRequestRejectsOversizeLength: a TSRequest whose DER SEQUENCE announces a
// huge length must be rejected before allocating the body — otherwise a hostile NLA
// target can drive a ~4 GB allocation and OOM the gateway during the handshake.
// (The happy path is covered by TestTSRequestReadStream.)
func TestReadTSRequestRejectsOversizeLength(t *testing.T) {
	// SEQUENCE, long-form length: 0x84 = 4 length bytes, then 0x7FFFFFFF (~2 GB).
	hdr := []byte{derTagSequence, 0x84, 0x7f, 0xff, 0xff, 0xff}
	if _, err := readTSRequest(bytes.NewReader(hdr)); err == nil {
		t.Fatal("expected oversized TSRequest length to be rejected, got nil error")
	}
}
