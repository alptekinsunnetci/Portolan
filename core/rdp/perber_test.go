// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"testing"
)

// TestPERLengthRoundTrip locks in correct PER length encoding across the 1-byte
// / 2-byte boundary. The 2-byte aligned form only spans 0..0x3FFF; values at or
// above that need fragmentation, which the gateway avoids by keeping PDUs small.
func TestPERLengthRoundTrip(t *testing.T) {
	for _, n := range []int{0, 1, 127, 128, 255, 1000, 16383} {
		var b bytes.Buffer
		perWriteLength(&b, n)
		got, err := newPERReader(b.Bytes()).readLength()
		if err != nil || got != n {
			t.Fatalf("PER length round-trip n=%d got=%d err=%v", n, got, err)
		}
	}
}

// TestMaxBitmapPayloadWithinPERLimit guards the invariant that a single Bitmap
// Update PDU (pixel data + framing) stays in the 2-byte PER length form, so the
// MCS Send Data Indication length never mis-encodes.
func TestMaxBitmapPayloadWithinPERLimit(t *testing.T) {
	const framingOverhead = 32 // share control + share data + update + rect headers
	if MaxBitmapPayload+framingOverhead >= 0x4000 {
		t.Fatalf("MaxBitmapPayload %d + overhead exceeds PER 2-byte limit (0x3FFF)", MaxBitmapPayload)
	}
}
