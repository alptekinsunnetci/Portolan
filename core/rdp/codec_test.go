// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import "testing"

// A typo in the config must not leave an operator with a session that cannot
// paint, so an unknown codec name is RLE — the path that always works.
func TestParseCodec(t *testing.T) {
	for _, tc := range []struct {
		in    string
		want  Codec
		known bool
	}{
		{"", CodecRLE, true},
		{"rle", CodecRLE, true},
		{"RLE", CodecRLE, true},
		{" remotefx ", CodecRemoteFX, true},
		{"RemoteFX", CodecRemoteFX, true},
		{"nscodec", CodecRLE, false},
		{"nonsense", CodecRLE, false},
	} {
		got, known := ParseCodec(tc.in)
		if got != tc.want || known != tc.known {
			t.Errorf("%q -> %q/%v, want %q/%v", tc.in, got, known, tc.want, tc.known)
		}
	}
	if CodecRLE.WantsRemoteFX() {
		t.Error("RLE asked for RemoteFX negotiation")
	}
	if !CodecRemoteFX.WantsRemoteFX() {
		t.Error("RemoteFX did not ask for RemoteFX negotiation")
	}
}

// The GUID is the one thing in the capability set that cannot be nearly right:
// a peer matches on all sixteen bytes, and a wrong one means the codec is
// silently never used.
func TestRemoteFXGUIDIsTheSpecValue(t *testing.T) {
	// 76772F12-BD72-4463-AFB3-B73C9C6F7886, written the way a GUID goes on the
	// wire: first three fields little-endian, last eight in order.
	want := []byte{
		0x12, 0x2F, 0x77, 0x76,
		0x72, 0xBD,
		0x63, 0x44,
		0xAF, 0xB3, 0xB7, 0x3C, 0x9C, 0x6F, 0x78, 0x86,
	}
	for i, b := range want {
		if codecGUIDRemoteFX[i] != b {
			t.Fatalf("byte %d is %#02x, want %#02x", i, codecGUIDRemoteFX[i], b)
		}
	}
}

// What we advertise must be readable by the same parser that reads a peer's
// advertisement — if those two drift, the gateway negotiates with itself
// correctly and with nobody else.
func TestOurCodecCapabilityRoundTrips(t *testing.T) {
	id, ok, _ := parseBitmapCodecs(bitmapCodecsCapData())
	if !ok {
		t.Fatal("our own bitmap-codecs capability does not parse as offering RemoteFX")
	}
	if id != codecIDRemoteFX {
		t.Errorf("codec id %d, want %d", id, codecIDRemoteFX)
	}
	if !parseSurfaceCommands(surfaceCommandsCapData()) {
		t.Error("our own surface-commands capability does not accept SET_SURFACE_BITS")
	}
}

// A peer numbers the codecs in ITS capability set, so the id must be read from
// the peer's bytes and not assumed. Here RemoteFX is second and numbered 7.
func TestCodecIDComesFromThePeer(t *testing.T) {
	var other [16]byte
	for i := range other {
		other[i] = byte(i)
	}
	data := []byte{2}
	data = append(data, other[:]...)
	data = append(data, 3, 0, 0) // id 3, no properties
	data = append(data, codecGUIDRemoteFX[:]...)
	data = append(data, 7, 2, 0, 0xAA, 0xBB) // id 7, 2 bytes of properties

	id, ok, _ := parseBitmapCodecs(data)
	if !ok {
		t.Fatal("RemoteFX was not found behind another codec")
	}
	if id != 7 {
		t.Errorf("codec id %d, want the peer's 7", id)
	}
}

// A peer that offers no RemoteFX, or sends something truncated, must be
// reported as "no" rather than guessed at.
func TestCodecNegotiationRefusesWhatItCannotRead(t *testing.T) {
	var other [16]byte
	only := append([]byte{1}, other[:]...)
	only = append(only, 3, 0, 0)
	if _, ok, _ := parseBitmapCodecs(only); ok {
		t.Error("a capability set without RemoteFX was read as offering it")
	}
	for _, bad := range [][]byte{nil, {}, {1}, {1, 0x12, 0x2F}, {2, 0x12}} {
		if _, ok, _ := parseBitmapCodecs(bad); ok {
			t.Errorf("truncated capability %v was accepted", bad)
		}
	}
	if parseSurfaceCommands(nil) || parseSurfaceCommands([]byte{1, 0}) {
		t.Error("a truncated surface-commands capability was accepted")
	}
	if parseSurfaceCommands([]byte{0, 0, 0, 0}) {
		t.Error("a peer that accepts no surface commands was read as accepting them")
	}
}
