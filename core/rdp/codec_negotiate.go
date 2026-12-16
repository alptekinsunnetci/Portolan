// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"encoding/binary"
	"strconv"
	"strings"
)

// Reading a peer's capability sets out of a Demand Active / Confirm Active PDU.
//
// The gateway only ever needed the shareId from these, so the capability list
// was skipped entirely. Codec negotiation is the first thing that depends on
// what the OTHER side said, and the answer decides whether a single tile may be
// forwarded: offering RemoteFX to the operator while the target is still
// sending bitmaps paints nothing at all.

// peerCodecs is what a peer's capability list says about carrying pixels.
type peerCodecs struct {
	// RemoteFXOffered reports that the peer named the RemoteFX GUID. This, not
	// the id, is what says the peer understands the codec.
	RemoteFXOffered bool
	// RemoteFXID is the number that came with it. In TS_BITMAPCODEC the id is
	// the CLIENT's to assign and a SERVER sends 0, so this is meaningful only
	// when the peer is a client — see the two Usable methods below.
	RemoteFXID byte
	// RemoteFXImageID is the id the peer gave RemoteFX in IMAGE mode
	// (CODEC_GUID_IMAGE_REMOTEFX), 0 when it named none. Image mode is a
	// separate codec to the client: every message carries its own headers.
	RemoteFXImageID byte
	// MultifragMax is the peer's TS_MULTIFRAGMENTUPDATE MaxRequestSize, 0 when
	// it sent none.
	MultifragMax uint32
	// SurfaceBits reports whether the peer accepts SET_SURFACE_BITS, which is
	// the command the tiles arrive in. A peer that advertises the codec but not
	// the command cannot receive one.
	SurfaceBits bool
	// Advertised is every codec the peer named, for the log. Diagnostics only:
	// nothing is negotiated from this field.
	Advertised []advertisedCodec
}

// AdvertisedNames renders Advertised for a log line ("remotefx:3 nscodec:1").
func (p peerCodecs) AdvertisedNames() string {
	if len(p.Advertised) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(p.Advertised))
	for _, c := range p.Advertised {
		parts = append(parts, c.Name+":"+strconv.Itoa(int(c.ID)))
	}
	return strings.Join(parts, " ")
}

// WHICH SIDE OF THE CONNECTION WE ARE ON DECIDES WHAT "USABLE" MEANS.
//
// The codec id in a Surface Bits command is always the CLIENT's number, because
// the client is the one that has to decode the tile. So:
//
//   - talking to the operator's client, the gateway is the SERVER. It will tag
//     the tiles it sends, so it needs the client's id and that id cannot be 0.
//   - talking to a target, the gateway is the CLIENT. The target will tag tiles
//     with the id the GATEWAY advertised, and the target's own id field is 0 by
//     specification — requiring it to be non-zero rejected every Windows
//     server, which is exactly what happened until this was split in two.
//
// Both rules still require SurfaceBits: a peer that advertises the codec but
// not the command it travels in cannot carry a tile either way.

// RemoteFXUsableAsServer reports whether the gateway may SEND RemoteFX tiles to
// this peer, which requires the peer's own non-zero id to tag them with.
func (p peerCodecs) RemoteFXUsableAsServer() bool {
	return p.RemoteFXOffered && p.RemoteFXID != 0 && p.SurfaceBits
}

// RemoteFXUsableAsClient reports whether the gateway may RECEIVE RemoteFX tiles
// from this peer. The peer's id is ignored on purpose: a server sends 0, and
// the tiles will carry the id the gateway itself advertised.
func (p peerCodecs) RemoteFXUsableAsClient() bool {
	return p.RemoteFXOffered && p.SurfaceBits
}

// capsOffset is where the capability list starts inside each PDU body. The two
// headers differ, which is why this is a parameter and not a constant: reading
// a Confirm Active at the Demand Active's offset finds plausible-looking
// garbage rather than failing.
const (
	demandActiveCapsHeader  = 4 + 2 + 2 // shareID + lengthSourceDescriptor + lengthCombinedCapabilities
	confirmActiveCapsHeader = 4 + 2 + 2 + 2
)

// parsePeerCodecs walks the capability sets in a Demand Active (server → us) or
// Confirm Active (client → us) body and reports what it found about codecs.
//
// Anything malformed returns "no codecs": the fallback is RLE, which always
// works, so a parse that is unsure must never answer yes.
func parsePeerCodecs(body []byte, header int) peerCodecs {
	var out peerCodecs
	if len(body) < header+2 {
		return out
	}
	srcLen := int(binary.LittleEndian.Uint16(body[header-4:]))
	p := body[header:]
	if len(p) < srcLen+4 {
		return out
	}
	p = p[srcLen:]
	count := int(binary.LittleEndian.Uint16(p[0:]))
	p = p[4:] // numberCapabilities + pad2octets

	for i := 0; i < count; i++ {
		if len(p) < 4 {
			return out
		}
		typ := binary.LittleEndian.Uint16(p[0:])
		length := int(binary.LittleEndian.Uint16(p[2:]))
		// A length that does not cover its own header, or runs past the buffer,
		// means the walk has lost its place; everything after it is noise.
		if length < 4 || length > len(p) {
			return out
		}
		data := p[4:length]
		switch typ {
		case capsetTypeBitmapCodecs:
			id, offered, all := parseBitmapCodecs(data)
			out.Advertised = all
			out.RemoteFXOffered = offered
			out.RemoteFXID = id
			out.RemoteFXImageID = imageRemoteFXID(data)
		case capsetTypeMultifragmentUpdate:
			if len(data) >= 4 {
				out.MultifragMax = binary.LittleEndian.Uint32(data[0:4])
			}
		case capsetTypeSurfaceCommands:
			out.SurfaceBits = parseSurfaceCommands(data)
		}
		p = p[length:]
	}
	return out
}
