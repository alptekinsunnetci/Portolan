// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"testing"
)

// demandActiveBody assembles a server Demand Active body around a capability
// list, so the parser is read with the same bytes a target would send.
func demandActiveBody(caps []byte, count int) []byte {
	src := []byte("RDP\x00")
	var b bytes.Buffer
	writeU32(&b, 0x1234)              // shareId
	writeU16(&b, uint16(len(src)))    // lengthSourceDescriptor
	writeU16(&b, uint16(len(caps)+4)) // lengthCombinedCapabilities
	b.Write(src)
	writeU16(&b, uint16(count))
	writeU16(&b, 0)
	b.Write(caps)
	return b.Bytes()
}

// The gateway must read what the TARGET said, not what it hoped. Everything
// downstream — whether a tile may be forwarded at all — rests on this answer.
func TestParsePeerCodecsFindsRemoteFX(t *testing.T) {
	var caps bytes.Buffer
	caps.Write(capSet(capsetTypeGeneral, generalCapData(false)))
	caps.Write(capSet(capsetTypeSurfaceCommands, surfaceCommandsCapData()))
	caps.Write(capSet(capsetTypeBitmapCodecs, bitmapCodecsCapData()))

	got := parsePeerCodecs(demandActiveBody(caps.Bytes(), 3), demandActiveCapsHeader)
	if got.RemoteFXID != codecIDRemoteFX {
		t.Errorf("RemoteFX id = %d, want %d", got.RemoteFXID, codecIDRemoteFX)
	}
	if !got.SurfaceBits {
		t.Error("surface bits were not detected")
	}
	if !got.RemoteFXUsableAsServer() {
		t.Error("a peer offering both halves was not usable")
	}
}

// Either half alone is useless, and saying yes to half of it would send tiles
// into a client that has nowhere to put them — a blank screen, with nothing in
// any log to say why.
func TestRemoteFXNeedsBothHalves(t *testing.T) {
	codecsOnly := capSet(capsetTypeBitmapCodecs, bitmapCodecsCapData())
	got := parsePeerCodecs(demandActiveBody(codecsOnly, 1), demandActiveCapsHeader)
	if got.RemoteFXID == 0 {
		t.Fatal("the codec set was not read")
	}
	if got.RemoteFXUsableAsServer() {
		t.Error("a peer offering the codec but not surface commands was treated as usable")
	}

	surfOnly := capSet(capsetTypeSurfaceCommands, surfaceCommandsCapData())
	got = parsePeerCodecs(demandActiveBody(surfOnly, 1), demandActiveCapsHeader)
	if got.RemoteFXUsableAsServer() {
		t.Error("a peer offering surface commands but no codec was treated as usable")
	}
}

// A target that says nothing about codecs is every target today. It must come
// back as "no", so the connection stays on the path that always works.
func TestPeerWithoutCodecsIsNotUsable(t *testing.T) {
	var caps bytes.Buffer
	caps.Write(capSet(capsetTypeGeneral, generalCapData(false)))
	caps.Write(capSet(capsetTypeBitmap, bitmapCapData(clientSettings{desktopWidth: 1024, desktopHeight: 768})))
	caps.Write(capSet(capsetTypeOrder, orderCapData()))

	if parsePeerCodecs(demandActiveBody(caps.Bytes(), 3), demandActiveCapsHeader).RemoteFXUsableAsServer() {
		t.Error("a peer that offered no codecs was treated as offering RemoteFX")
	}
}

// Malformed input must answer "no". The fallback is RLE, which always works, so
// a parser that is unsure has an obvious safe answer and no excuse for guessing.
func TestMalformedCapabilitiesAnswerNo(t *testing.T) {
	good := demandActiveBody(capSet(capsetTypeBitmapCodecs, bitmapCodecsCapData()), 1)
	for _, bad := range [][]byte{
		nil, {}, {1, 2, 3}, good[:8], good[:len(good)-3],
	} {
		if parsePeerCodecs(bad, demandActiveCapsHeader).RemoteFXUsableAsServer() {
			t.Errorf("malformed body of %d bytes was read as offering RemoteFX", len(bad))
		}
	}

	// A capability whose length field runs past the buffer: the walk has lost
	// its place, and everything after it is noise.
	lying := demandActiveBody(capSet(capsetTypeBitmapCodecs, bitmapCodecsCapData()), 2)
	lying[len(lying)-1] = 0xFF
	parsePeerCodecs(lying, demandActiveCapsHeader) // must not panic
	// A capability claiming a length smaller than its own header would loop.
	short := demandActiveBody([]byte{0x1D, 0x00, 0x01, 0x00}, 1)
	parsePeerCodecs(short, demandActiveCapsHeader)
}

// The two PDUs put their capability list at different offsets. Reading one at
// the other's offset finds plausible garbage rather than failing, so the offset
// is a parameter and this pins that it matters.
func TestConfirmActiveUsesItsOwnOffset(t *testing.T) {
	caps := capSet(capsetTypeBitmapCodecs, bitmapCodecsCapData())
	src := []byte("MSTSC\x00")
	var b bytes.Buffer
	writeU32(&b, 0x1234)              // shareId
	writeU16(&b, 0x03EA)              // originatorId — the extra field
	writeU16(&b, uint16(len(src)))    // lengthSourceDescriptor
	writeU16(&b, uint16(len(caps)+4)) // lengthCombinedCapabilities
	b.Write(src)
	writeU16(&b, 1)
	writeU16(&b, 0)
	b.Write(caps)

	if got := parsePeerCodecs(b.Bytes(), confirmActiveCapsHeader); got.RemoteFXID != codecIDRemoteFX {
		t.Errorf("Confirm Active parsed at its own offset gave id %d", got.RemoteFXID)
	}
	if got := parsePeerCodecs(b.Bytes(), demandActiveCapsHeader); got.RemoteFXUsableAsServer() {
		t.Error("reading a Confirm Active at the Demand Active offset reported a usable codec")
	}
}

// Negotiation that silently does nothing is the hardest kind to diagnose: the
// operator sees the same slow session, and nothing says the codec was asked for
// and refused. The client records the answer either way.
func TestClientRecordsWhatTheTargetOffered(t *testing.T) {
	var caps bytes.Buffer
	caps.Write(capSet(capsetTypeSurfaceCommands, surfaceCommandsCapData()))
	caps.Write(capSet(capsetTypeBitmapCodecs, bitmapCodecsCapData()))
	accepting := demandActiveBody(caps.Bytes(), 2)
	refusing := demandActiveBody(capSet(capsetTypeGeneral, generalCapData(false)), 1)

	// Asked for and offered.
	c := &Client{codec: CodecRemoteFX}
	c.noteTargetCodecs(accepting)
	if !c.RemoteFXActive() || c.RFXCodecID() != codecIDRemoteFX {
		t.Errorf("RemoteFX not recorded: active=%v id=%d", c.RemoteFXActive(), c.RFXCodecID())
	}

	// Asked for and refused — the connection stays on bitmap updates.
	c = &Client{codec: CodecRemoteFX}
	c.noteTargetCodecs(refusing)
	if c.RemoteFXActive() {
		t.Error("a target that offered nothing was recorded as accepting RemoteFX")
	}

	// Not asked for: a target that offers it anyway must not switch us over,
	// because the operator's side was never told either.
	c = &Client{codec: CodecRLE}
	c.noteTargetCodecs(accepting)
	if c.RemoteFXActive() || c.RFXCodecID() != 0 {
		t.Error("RemoteFX was adopted without being configured")
	}
}

// A reactivation re-runs the capability exchange, and a target may answer
// differently. The recorded result has to follow, or the gateway forwards tiles
// to a session that stopped expecting them.
func TestReactivationUpdatesTheRecordedCodec(t *testing.T) {
	var caps bytes.Buffer
	caps.Write(capSet(capsetTypeSurfaceCommands, surfaceCommandsCapData()))
	caps.Write(capSet(capsetTypeBitmapCodecs, bitmapCodecsCapData()))

	c := &Client{codec: CodecRemoteFX}
	c.noteTargetCodecs(demandActiveBody(caps.Bytes(), 2))
	if !c.RemoteFXActive() {
		t.Fatal("setup: RemoteFX should be active")
	}
	c.noteTargetCodecs(demandActiveBody(capSet(capsetTypeGeneral, generalCapData(false)), 1))
	if c.RemoteFXActive() {
		t.Error("a reactivation that dropped the codec left it recorded as active")
	}
}

// serverStyleCodecs is what a real Windows target advertises: the same codec
// GUIDs a client sends, with every id 0. The id in TS_BITMAPCODEC belongs to
// the client, so a server has nothing to put there.
func serverStyleCodecs() []byte {
	out := []byte{4}
	for _, g := range [][16]byte{codecGUIDNSCodec, codecGUIDRemoteFX, codecGUIDIgnore, codecGUIDImageRemoteFX} {
		out = append(out, g[:]...)
		out = append(out, 0, 0, 0) // id 0, no properties
	}
	return out
}

// THE BUG THIS TEST EXISTS FOR, read off a real target's wire.
//
// Every Windows server advertises RemoteFX with codec id 0, because the id is
// the client's to assign. The gateway is the CLIENT to a target, and it treated
// id 0 as "did not offer" — so it concluded that every Windows server refused
// RemoteFX, logged exactly that, and quietly stayed on bitmap updates forever.
//
// Receiving is allowed on the GUID; the id the tiles will carry is the
// gateway's own.
func TestATargetOffersRemoteFXWithIDZero(t *testing.T) {
	var caps bytes.Buffer
	caps.Write(capSet(capsetTypeGeneral, generalCapData(false)))
	caps.Write(capSet(capsetTypeSurfaceCommands, surfaceCommandsCapData()))
	caps.Write(capSet(capsetTypeBitmapCodecs, serverStyleCodecs()))
	got := parsePeerCodecs(demandActiveBody(caps.Bytes(), 3), demandActiveCapsHeader)

	if !got.RemoteFXOffered {
		t.Fatal("a target advertising the RemoteFX GUID was read as not offering it")
	}
	if got.RemoteFXID != 0 {
		t.Errorf("the target's id came back as %d; a server sends 0", got.RemoteFXID)
	}
	if !got.RemoteFXUsableAsClient() {
		t.Error("the gateway refused to RECEIVE RemoteFX from a target that offers it")
	}
	// The other direction stays strict: tiles the gateway sends must be tagged
	// with the receiver's own id, and there is no id here to tag them with.
	if got.RemoteFXUsableAsServer() {
		t.Error("the gateway would send tiles tagged with codec id 0")
	}
	// Every GUID on that wire must be named, or a log of a real negotiation is
	// unreadable where it matters most.
	if names := got.AdvertisedNames(); names != "nscodec:0 remotefx:0 ignore:0 remotefx-image:0" {
		t.Errorf("advertised codecs rendered as %q", names)
	}
}

// A client that offers the codec but numbers it 0 is not following the
// specification, and there is nothing to tag an outgoing tile with. Dropping to
// RLE is the only safe answer.
func TestAClientNumberingRemoteFXZeroGetsRLE(t *testing.T) {
	var caps bytes.Buffer
	caps.Write(capSet(capsetTypeSurfaceCommands, surfaceCommandsCapData()))
	caps.Write(capSet(capsetTypeBitmapCodecs, serverStyleCodecs()))
	got := parsePeerCodecs(demandActiveBody(caps.Bytes(), 2), demandActiveCapsHeader)
	if got.RemoteFXUsableAsServer() {
		t.Error("a client that numbered RemoteFX 0 was treated as able to receive tiles")
	}
}
