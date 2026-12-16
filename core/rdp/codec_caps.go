// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import "bytes"

// The two capability sets RemoteFX needs. Neither was ever sent, which is why
// every target fell back to Bitmap Updates whatever it was capable of.

// surfaceCommandsCapData is TS_SURFCMDS_CAPABILITYSET (MS-RDPBCGR 2.2.7.2.9).
//
// RemoteFX tiles do not arrive as Bitmap Updates; they arrive inside Surface
// Commands. Without this set the peer has nowhere to put them, so advertising
// the codec alone achieves nothing.
func surfaceCommandsCapData() []byte {
	var d bytes.Buffer
	writeU32(&d, cmdSetSurfaceBits) // cmdFlags
	writeU32(&d, 0)                 // reserved
	return d.Bytes()
}

// bitmapCodecsCapData is TS_BITMAPCODECS_CAPABILITYSET (MS-RDPBCGR 2.2.7.2.10)
// advertising exactly one codec: RemoteFX.
//
// codecID is the number that will appear in every Surface Bits command that
// carries this codec, and the peer chooses it from this list. 0 is reserved for
// "none", so the first real codec is 1.
//
// The capability property is left EMPTY. A client may send an empty
// TS_RFX_CLNT_CAPS_CONTAINER, and the server then picks the parameters and
// announces them inside the codec stream itself (TS_RFX_CONTEXT). Since this
// gateway forwards that stream rather than interpreting it, having no opinion
// here is not laziness — it is the only position consistent with not decoding.
func bitmapCodecsCapData() []byte {
	var d bytes.Buffer
	d.WriteByte(1) // bitmapCodecCount
	d.Write(codecGUIDRemoteFX[:])
	d.WriteByte(codecIDRemoteFX) // codecID
	writeU16(&d, 0)              // codecPropertiesLength (none)
	return d.Bytes()
}

// codecIDRemoteFX is the id this gateway assigns to RemoteFX in the capability
// set above, and the id it expects back in Surface Bits commands.
const codecIDRemoteFX = 1

// advertisedCodec is one entry of a peer's bitmap codec capability set.
type advertisedCodec struct {
	Name string
	ID   byte
}

// parseBitmapCodecs reads a peer's TS_BITMAPCODECS_CAPABILITYSET. It reports
// whether RemoteFX was OFFERED, the id that came with it, and every codec the
// peer advertised.
//
// **Offered and the id are separate answers, and conflating them cost this
// feature its whole point.** In TS_BITMAPCODEC the id is assigned by the
// CLIENT: a server sends 0. Observed on the wire — mstsc advertises
// "nscodec:1 remotefx-image:5 remotefx:3", while a real Windows target
// advertises the same four codecs with every id 0. Treating id 0 as "did not
// offer" meant the gateway, which is the CLIENT to a target, concluded that
// every Windows server refused RemoteFX.
//
// The full list is returned because the gateway previously stopped at the first
// RemoteFX match and discarded the rest, which made "what can this peer
// actually decode" unanswerable from a log.
func parseBitmapCodecs(data []byte) (id byte, offered bool, all []advertisedCodec) {
	if len(data) < 1 {
		return 0, false, nil
	}
	count := int(data[0])
	p := data[1:]
	for i := 0; i < count; i++ {
		// 16-byte GUID + 1-byte id + 2-byte property length
		if len(p) < 19 {
			return id, offered, all
		}
		var guid [16]byte
		copy(guid[:], p[:16])
		codecID := p[16]
		propLen := int(p[17]) | int(p[18])<<8
		if len(p) < 19+propLen {
			return id, offered, all
		}
		all = append(all, advertisedCodec{Name: codecName(guid), ID: codecID})
		if guid == codecGUIDRemoteFX && !offered {
			id, offered = codecID, true
		}
		p = p[19+propLen:]
	}
	return id, offered, all
}

// imageRemoteFXID returns the id a peer gave CODEC_GUID_IMAGE_REMOTEFX in its
// TS_BITMAPCODECS_CAPABILITYSET, or 0.
func imageRemoteFXID(data []byte) byte {
	if len(data) < 1 {
		return 0
	}
	count := int(data[0])
	p := data[1:]
	for i := 0; i < count && len(p) >= 19; i++ {
		var guid [16]byte
		copy(guid[:], p[:16])
		propLen := int(p[17]) | int(p[18])<<8
		if len(p) < 19+propLen {
			return 0
		}
		if guid == codecGUIDImageRemoteFX {
			return p[16]
		}
		p = p[19+propLen:]
	}
	return 0
}

// parseSurfaceCommands reports whether a peer's TS_SURFCMDS_CAPABILITYSET
// accepts SET_SURFACE_BITS. A peer that advertises the codec but not the
// command cannot receive a tile.
func parseSurfaceCommands(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	flags := uint32(data[0]) | uint32(data[1])<<8 | uint32(data[2])<<16 | uint32(data[3])<<24
	return flags&cmdSetSurfaceBits != 0
}
