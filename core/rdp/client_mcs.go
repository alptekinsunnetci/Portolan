// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"unicode/utf16"
)

// This file holds the client-side wire builders/parsers — the mirror of the
// server handshake — used by the relay's RDP client (client.go). Every helper
// reuses the shared primitives (TPKT, X.224, BER/PER, MCS, share, caps).

// --- X.224 negotiation (client) ---

// buildX224CR builds an X.224 Connection Request TPDU carrying userData.
func buildX224CR(userData []byte) []byte {
	li := 6 + len(userData)
	out := make([]byte, 0, 1+li)
	out = append(out, byte(li), x224TypeCR, 0, 0, 0, 0, 0)
	return append(out, userData...)
}

// buildNegRequest builds an RDP_NEG_REQ advertising the requested protocols.
func buildNegRequest(requested Protocol) []byte {
	b := make([]byte, negStructLen)
	b[0] = negTypeRequest
	binary.LittleEndian.PutUint16(b[2:4], negStructLen)
	binary.LittleEndian.PutUint32(b[4:8], uint32(requested))
	return b
}

// negFailure is a typed X.224 negotiation failure so callers can branch on the
// server's failure code (e.g. escalate to Hybrid/CredSSP on HYBRID_REQUIRED).
type negFailure struct{ code uint32 }

func (e negFailure) Error() string {
	return fmt.Sprintf("rdp: negotiation failure code %#x", e.code)
}

// parseNegResponse extracts the selected protocol from an X.224 Connection
// Confirm. It returns a negFailure on a negotiation failure.
func parseNegResponse(payload []byte) (Protocol, error) {
	if len(payload) < 7 || payload[1]&0xF0 != x224TypeCC {
		return 0, fmt.Errorf("rdp: expected Connection Confirm")
	}
	neg := payload[7:]
	if len(neg) < negStructLen {
		// Server accepted without a negotiation response (standard RDP security).
		return ProtocolRDP, nil
	}
	switch neg[0] {
	case negTypeResponse:
		return Protocol(binary.LittleEndian.Uint32(neg[4:8])), nil
	case negTypeFailure:
		return 0, negFailure{code: binary.LittleEndian.Uint32(neg[4:8])}
	default:
		return 0, fmt.Errorf("rdp: unexpected negotiation response type %#x", neg[0])
	}
}

// --- MCS Connect-Initial (client) + GCC Conference Create Request ---

// clientIdent is what the Client Core Data says about this computer.
type clientIdent struct {
	layout uint32 // keyboard layout (KLID); 0 = US
	name   string // computer name; "" = defaultClientName
}

// defaultClientName is sent when the computer has no usable name.
const defaultClientName = "Portolan"

func (id clientIdent) keyboardLayout() uint32 {
	if id.layout == 0 {
		return 0x0409
	}
	return id.layout
}

// clientName is the name cut to the 15 characters the field holds.
func (id clientIdent) clientName() string {
	name := []rune(id.name)
	if len(name) == 0 {
		name = []rune(defaultClientName)
	}
	if len(name) > 15 {
		name = name[:15]
	}
	return string(name)
}

// buildClientConnectGfx additionally says whether this client speaks the RDP 8
// graphics pipeline.
func buildClientConnectGfx(width, height int, selected Protocol, channels []string, depth uint16, gfx bool, ident clientIdent) []byte {
	gcc := buildConferenceCreateRequest(buildClientDataGfx(width, height, selected, channels, depth, gfx, ident))

	// Distinct target/minimum/maximum DomainParameters matching mstsc; strict
	// Windows MCS rejects an over-aggressive minimum (e.g. min == target).
	target := domainParamsSeq(34, 2, 0, 1, 0, 1, 0xffff, 2)
	minimum := domainParamsSeq(1, 1, 1, 1, 0, 1, 0x420, 2)
	maximum := domainParamsSeq(0xffff, 0xfc17, 0xffff, 1, 0, 1, 0xffff, 2)

	var c bytes.Buffer
	berWriteOctetString(&c, []byte{0x01}) // callingDomainSelector
	berWriteOctetString(&c, []byte{0x01}) // calledDomainSelector
	c.WriteByte(0x01)                     // upwardFlag BOOLEAN
	berWriteLength(&c, 1)
	c.WriteByte(0xff)
	c.Write(target)
	c.Write(minimum)
	c.Write(maximum)
	berWriteOctetString(&c, gcc)
	return berWriteApplicationTagBytes(101, c.Bytes())
}

func domainParamsSeq(vals ...uint32) []byte {
	var d bytes.Buffer
	for _, v := range vals {
		berWriteInteger(&d, v)
	}
	return wrapBER(0x30, d.Bytes())
}

// buildConferenceCreateRequest wraps clientData in the GCC CCR PER envelope.
func buildConferenceCreateRequest(clientData []byte) []byte {
	var b bytes.Buffer
	perWriteChoice(&b, 0)
	perWriteObjectIdentifier(&b, t124OID)
	perWriteLength(&b, len(clientData)+14)
	perWriteChoice(&b, 0)
	perWriteSelection(&b, 0x08)
	perWriteNumericString(&b, "1", 1)
	perWritePadding(&b, 1)
	perWriteNumberOfSet(&b, 1)
	perWriteChoice(&b, 0xC0)
	perWriteOctetStream(&b, []byte("Duca"), 4) // h221 client key
	perWriteOctetStream(&b, clientData, 0)
	return b.Bytes()
}

// Early capability flags in CS_CORE (MS-RDPBCGR 2.2.1.3.2).
const (
	earlySupportErrInfo   = 0x0001
	earlyWant32BPPSession = 0x0002
	// earlySupportDynvcGFX is what makes a Windows server even TRY to open
	// "Microsoft::Windows::RDS::Graphics". Without it the pipeline is never on
	// the table: measured on a real target, the server opened nine dynamic
	// channels and never asked for the graphics one.
	earlySupportDynvcGFX = 0x0100
)

func buildClientDataGfx(width, height int, selected Protocol, channels []string, depth uint16, gfx bool, ident clientIdent) []byte {
	early := uint16(earlySupportErrInfo)
	supported := uint16(0x0007) // 24 | 16 | 15
	if gfx {
		// The pipeline works in 32bpp. Asking for a 32bpp session is only
		// consistent if 32bpp is also among the supported depths and the high
		// colour depth is 24 (the field cannot say 32; the flag does) —
		// measured: a real Windows server RESET the connection on a CS_CORE
		// that wanted 32bpp but advertised 0x0007, with no error of any kind.
		// MEASURED: a real Windows server RESETS the connection when this
		// flag comes without 32bpp among the supported depths. So asking for
		// the pipeline means advertising 32bpp — and a target WITHOUT the
		// pipeline then falls back to legacy bitmaps at 32bpp.
		early |= earlySupportDynvcGFX
		supported |= 0x0008 // RNS_UD_32BPP_SUPPORT
		if gfxWant32 {
			early |= earlyWant32BPPSession
		}
		if depth < 24 {
			depth = 24
		}
	}
	var core bytes.Buffer
	writeU32(&core, 0x00080004)                    // version (RDP 5.x+)
	writeU16(&core, uint16(width))                 // desktopWidth
	writeU16(&core, uint16(height))                // desktopHeight
	writeU16(&core, 0xCA03)                        // colorDepth (postBeta2: 16bpp)
	writeU16(&core, 0xAA03)                        // SASSequence (RNS_UD_SAS_DEL)
	writeU32(&core, ident.keyboardLayout())        // keyboardLayout (KLID)
	writeU32(&core, 2600)                          // clientBuild
	core.Write(utf16Fixed(ident.clientName(), 32)) // clientName
	writeU32(&core, 4)                             // keyboardType
	writeU32(&core, 0)                             // keyboardSubType
	writeU32(&core, 12)                            // keyboardFunctionKey
	core.Write(make([]byte, 64))                   // imeFileName
	writeU16(&core, 0xCA03)                        // postBeta2ColorDepth
	writeU16(&core, 1)                             // clientProductId
	writeU32(&core, 0)                             // serialNumber
	writeU16(&core, depth)                         // highColorDepth (a request, not a guarantee)
	writeU16(&core, supported)                     // supportedColorDepths
	writeU16(&core, early)                         // earlyCapabilityFlags
	core.Write(make([]byte, 64))                   // clientDigProductId
	core.WriteByte(0)                              // connectionType
	core.WriteByte(0)                              // pad1octet
	writeU32(&core, uint32(selected))              // serverSelectedProtocol

	var sec bytes.Buffer
	writeU32(&sec, 0) // encryptionMethods (TLS → none)
	writeU32(&sec, 0) // extEncryptionMethods

	var net bytes.Buffer
	writeU32(&net, uint32(len(channels))) // channelCount
	for _, name := range channels {
		var nm [8]byte
		copy(nm[:], name)
		net.Write(nm[:])
		writeU32(&net, channelOptionsFor(name)) // per-channel, mirroring mstsc (rdpdr omits ENCRYPT/SHOW_PROTOCOL)
	}

	var out bytes.Buffer
	out.Write(block(cbCSCore, core.Bytes()))
	out.Write(block(cbCSSecurity, sec.Bytes()))
	out.Write(block(cbCSNet, net.Bytes()))
	return out.Bytes()
}

func block(typ uint16, data []byte) []byte {
	var b bytes.Buffer
	writeBlockHeader(&b, typ, len(data)+4)
	b.Write(data)
	return b.Bytes()
}

func utf16Fixed(s string, total int) []byte {
	buf := make([]byte, total)
	enc := utf16.Encode([]rune(s))
	for i, u := range enc {
		if 2*i+1 >= total {
			break
		}
		binary.LittleEndian.PutUint16(buf[2*i:], u)
	}
	return buf
}

// parseConnectResponse extracts the I/O channel id (and any virtual channel
// ids) from the MCS Connect-Response.
func parseConnectResponse(payload []byte) (ioChannel uint16, channels []uint16, err error) {
	r := newBERReader(payload)
	t0, _ := r.readByte()
	t1, e := r.readByte()
	if e != nil || t0 != 0x7f || t1 != 0x66 {
		return 0, nil, fmt.Errorf("rdp: not an MCS Connect-Response")
	}
	if _, err = r.readLength(); err != nil {
		return 0, nil, err
	}
	readField := func() ([]byte, error) {
		if _, err := r.readByte(); err != nil { // tag
			return nil, err
		}
		l, err := r.readLength()
		if err != nil {
			return nil, err
		}
		if r.pos+l > len(r.buf) {
			return nil, errTruncated
		}
		c := r.buf[r.pos : r.pos+l]
		r.pos += l
		return c, nil
	}
	for i := 0; i < 3; i++ { // result, calledConnectId, domainParameters
		if _, err = readField(); err != nil {
			return 0, nil, err
		}
	}
	gcc, err := readField() // userData
	if err != nil {
		return 0, nil, err
	}
	return parseServerData(gcc)
}

// parseServerData walks the server GCC data blocks (after the "McDn" key) and
// returns the SC_NET I/O channel id and virtual channel ids.
func parseServerData(gcc []byte) (uint16, []uint16, error) {
	idx := bytes.Index(gcc, []byte("McDn"))
	if idx < 0 {
		return ioChannelID, nil, nil
	}
	rd := newPERReader(gcc[idx+4:])
	if _, err := rd.readLength(); err != nil {
		return ioChannelID, nil, nil
	}
	blocks := rd.buf[rd.pos:]
	io := uint16(ioChannelID)
	var chans []uint16
	for len(blocks) >= 4 {
		typ := binary.LittleEndian.Uint16(blocks[0:2])
		length := int(binary.LittleEndian.Uint16(blocks[2:4]))
		if length < 4 || length > len(blocks) {
			break
		}
		if typ == cbSCNet && length >= 8 {
			data := blocks[4:length]
			io = binary.LittleEndian.Uint16(data[0:2])
			count := int(binary.LittleEndian.Uint16(data[2:4]))
			for i := 0; i < count && 4+2*i+2 <= len(data); i++ {
				chans = append(chans, binary.LittleEndian.Uint16(data[4+2*i:]))
			}
		}
		blocks = blocks[length:]
	}
	return io, chans, nil
}

// --- MCS domain PDUs (client) ---

func buildErectDomainRequest() []byte {
	return []byte{byte(mcsErectDomainRequest << 2), 0x01, 0x00, 0x01, 0x00}
}

func buildAttachUserRequest() []byte {
	return []byte{byte(mcsAttachUserRequest << 2)}
}

func parseAttachUserConfirm(payload []byte) (uint16, error) {
	if len(payload) < 4 || mcsType(payload[0]) != mcsAttachUserConfirm {
		return 0, fmt.Errorf("rdp: expected Attach User Confirm")
	}
	return binary.BigEndian.Uint16(payload[2:4]) + 1001, nil
}

func buildChannelJoinRequest(initiator, channel uint16) []byte {
	var b bytes.Buffer
	b.WriteByte(byte(mcsChannelJoinRequest << 2))
	perWriteInteger16(&b, initiator, 1001)
	perWriteInteger16(&b, channel, 0)
	return b.Bytes()
}

func parseChannelJoinConfirm(payload []byte) error {
	if len(payload) < 2 || mcsType(payload[0]) != mcsChannelJoinConfirm {
		return fmt.Errorf("rdp: expected Channel Join Confirm")
	}
	return nil
}

// buildSendDataRequest frames data as an MCS Send Data Request from the client.
func buildSendDataRequest(initiator, channelID uint16, data []byte) []byte {
	var b bytes.Buffer
	b.WriteByte(byte(mcsSendDataRequest << 2))
	perWriteInteger16(&b, initiator, 1001)
	perWriteInteger16(&b, channelID, 0)
	b.WriteByte(0x70)
	perWriteLength(&b, len(data))
	b.Write(data)
	return b.Bytes()
}

// --- Client Info PDU (credential injection / auto-logon) ---

// Client Info flags (MS-RDPBCGR 2.2.1.11.1.1).
const (
	infoMouse             = 0x00000001
	infoDisableCtrlAltDel = 0x00000002
	infoAutoLogon         = 0x00000008
	infoUnicode           = 0x00000010
	infoMaximizeShell     = 0x00000020
	infoEnableWindowsKey  = 0x00000100
)

func buildClientInfo(domain, username, password string, perfFlags uint32) []byte {
	var b bytes.Buffer
	// Basic Security Header.
	writeU16(&b, 0x0040) // flags = SEC_INFO_PKT
	writeU16(&b, 0)      // flagsHi

	dom := utf16z(domain)
	usr := utf16z(username)
	pwd := utf16z(password)

	writeU32(&b, 0) // CodePage
	writeU32(&b, infoMouse|infoDisableCtrlAltDel|infoAutoLogon|infoUnicode|infoMaximizeShell|infoEnableWindowsKey)
	writeU16(&b, uint16(len(dom)-2)) // cbDomain (excludes null terminator)
	writeU16(&b, uint16(len(usr)-2)) // cbUserName
	writeU16(&b, uint16(len(pwd)-2)) // cbPassword
	writeU16(&b, 0)                  // cbAlternateShell
	writeU16(&b, 0)                  // cbWorkingDir
	b.Write(dom)
	b.Write(usr)
	b.Write(pwd)
	writeU16(&b, 0) // AlternateShell (null)
	writeU16(&b, 0) // WorkingDir (null)

	// TS_EXTENDED_INFO_PACKET (RDP 5+).
	writeU16(&b, 2)            // clientAddressFamily = AF_INET
	writeU16(&b, 2)            // cbClientAddress
	writeU16(&b, 0)            // clientAddress (null)
	writeU16(&b, 2)            // cbClientDir
	writeU16(&b, 0)            // clientDir (null)
	b.Write(make([]byte, 172)) // clientTimeZone (TS_TIME_ZONE_INFORMATION)
	writeU32(&b, 0)            // clientSessionId
	writeU32(&b, perfFlags)    // performanceFlags: what the target need not draw (perf.go)
	return b.Bytes()
}

// utf16z encodes s as little-endian UTF-16 with a null terminator.
func utf16z(s string) []byte {
	enc := utf16.Encode([]rune(s))
	out := make([]byte, 0, len(enc)*2+2)
	var tmp [2]byte
	for _, u := range enc {
		binary.LittleEndian.PutUint16(tmp[:], u)
		out = append(out, tmp[0], tmp[1])
	}
	return append(out, 0, 0)
}

// --- Confirm Active + Demand Active parse ---

// parseDemandActive returns the shareId carried in a Demand Active PDU body.
func parseDemandActive(body []byte) (uint32, bool) {
	if len(body) < 4 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(body[0:4]), true
}

// buildConfirmActive builds the client's Confirm Active PDU echoing shareID and
// advertising the client capability sets.
func buildConfirmActive(shareID uint32, source uint16, s clientSettings) []byte {
	caps, count := buildCapabilitySets(s, source, true)
	src := []byte("MSTSC\x00") // sourceDescriptor, as mstsc sends it

	var body bytes.Buffer
	writeU32(&body, shareID)
	writeU16(&body, 0x03EA) // originatorId (server channel)
	writeU16(&body, uint16(len(src)))
	writeU16(&body, uint16(len(caps)+4))
	body.Write(src)
	writeU16(&body, uint16(count))
	writeU16(&body, 0) // pad2octets
	body.Write(caps)

	return shareControl(pduTypeConfirmActive, source, body.Bytes())
}

// refreshRectPDU asks the server to repaint a region (the whole screen here),
// which triggers the initial desktop on servers that wait for a client request.
func refreshRectPDU(shareID uint32, source uint16, w, h int) []byte {
	var inner bytes.Buffer
	inner.WriteByte(1)            // numberOfAreas
	inner.Write([]byte{0, 0, 0})  // pad3octets
	writeU16(&inner, 0)           // left
	writeU16(&inner, 0)           // top
	writeU16(&inner, uint16(w-1)) // right (inclusive)
	writeU16(&inner, uint16(h-1)) // bottom (inclusive)
	return dataPDU(shareID, source, pduType2RefreshRect, inner.Bytes())
}

// fontListPDU builds the client Font List PDU that triggers the server Font Map.
func fontListPDU(shareID uint32, source uint16) []byte {
	var inner bytes.Buffer
	writeU16(&inner, 0)      // numberFonts
	writeU16(&inner, 0)      // totalNumFonts
	writeU16(&inner, 0x0003) // listFlags = FIRST | LAST
	writeU16(&inner, 0x0032) // entrySize
	return dataPDU(shareID, source, pduType2FontList, inner.Bytes())
}

// gfxWant32 says whether a graphics-pipeline client also asks for a 32bpp
// session. OFF, and measured to be safe off: a real Windows server ran the
// pipeline identically without it. Asking for 32bpp is what turns a target
// WITHOUT the pipeline into a blank screen — it falls back to legacy bitmaps
// at 32bpp, which this gateway cannot carry. At 24 the fallback still paints.
var gfxWant32 = false

// SetGraphicsWant32 is for the development probe only.
func SetGraphicsWant32(v bool) { gfxWant32 = v }
