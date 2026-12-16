// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"crypto/hmac"
	"crypto/md5" // #nosec G501 -- MD5/HMAC-MD5 is mandated by the NTLMv2 wire protocol (MS-NLMP), not a security choice
	"crypto/rand"
	"crypto/rc4" // #nosec G503 -- RC4 is the NTLM SSPI sealing cipher (MS-NLMP 3.4), fixed by the protocol
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf16"

	//lint:ignore SA1019 MD4 is the NT hash of MS-NLMP (NTOWFv1/v2); NTLM cannot work without it.
	"golang.org/x/crypto/md4" // #nosec G506 -- MD4 is the NT hash primitive (MS-NLMP NTOWF), required for interop
)

// randRead fills b with cryptographically-secure random bytes.
func randRead(b []byte) error {
	_, err := io.ReadFull(rand.Reader, b)
	return err
}

// NTLMv2 (MS-NLMP) client, used by the CredSSP layer (credssp.go) so the relay
// can authenticate to NLA-required Windows targets. Only the NTLMv2 path with
// extended session security is implemented — that is what current Windows
// requires; LM/NTLMv1 are intentionally absent.

// NTLM negotiate flags (MS-NLMP 2.2.2.5).
const (
	ntlmNegotiateUnicode     = 0x00000001
	ntlmRequestTarget        = 0x00000004
	ntlmNegotiateSign        = 0x00000010
	ntlmNegotiateSeal        = 0x00000020
	ntlmNegotiateNTLM        = 0x00000200
	ntlmNegotiateAlwaysSign  = 0x00008000
	ntlmNegotiateExtSecurity = 0x00080000 // NTLMSSP_NEGOTIATE_EXTENDED_SESSIONSECURITY
	ntlmNegotiateVersion     = 0x02000000
	ntlmNegotiate128         = 0x20000000
	ntlmNegotiateKeyExch     = 0x40000000
	ntlmNegotiate56          = 0x80000000
)

// AV_PAIR identifiers (MS-NLMP 2.2.2.1).
const (
	avEOL       = 0x0000
	avTimestamp = 0x0007
	avFlags     = 0x0006
)

var ntlmSignature = []byte("NTLMSSP\x00")

// clientFlags are the flags we advertise and use throughout the exchange.
const clientFlags = ntlmNegotiateUnicode | ntlmRequestTarget | ntlmNegotiateSign |
	ntlmNegotiateSeal | ntlmNegotiateNTLM | ntlmNegotiateAlwaysSign |
	ntlmNegotiateExtSecurity | ntlmNegotiateVersion | ntlmNegotiate128 |
	ntlmNegotiateKeyExch | ntlmNegotiate56

// ntlmClient carries the credentials and the state accumulated across the three
// NTLM messages plus the derived SSPI sealing/signing context.
type ntlmClient struct {
	domain, user, password string

	negotiateMsg []byte // cached type-1 bytes (needed for the MIC)
	challengeMsg []byte // cached type-2 bytes (needed for the MIC)

	serverChallenge [8]byte
	targetInfo      []byte

	exportedSessionKey []byte
	clientSigning      []byte
	serverSigning      []byte
	clientSeal         *rc4.Cipher
	serverSeal         *rc4.Cipher
	clientSeq          uint32
}

func utf16le(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, len(u)*2)
	for i, r := range u {
		binary.LittleEndian.PutUint16(b[i*2:], r)
	}
	return b
}

// newNTLMClient splits "DOMAIN\\user" if the domain is not already set.
func newNTLMClient(domain, user, password string) *ntlmClient {
	if domain == "" {
		if i := strings.IndexAny(user, `\/`); i >= 0 {
			domain, user = user[:i], user[i+1:]
		}
	}
	return &ntlmClient{domain: domain, user: user, password: password}
}

// negotiate builds the NEGOTIATE_MESSAGE (type 1). No domain/workstation
// payload is sent; the trailing VERSION matches the flag we advertise.
func (n *ntlmClient) negotiate() []byte {
	b := make([]byte, 40)
	copy(b, ntlmSignature)
	binary.LittleEndian.PutUint32(b[8:], 1) // MessageType
	binary.LittleEndian.PutUint32(b[12:], clientFlags)
	// DomainNameFields b[16:24] / WorkstationFields b[24:32]: len 0, offset past
	// the header (40).
	binary.LittleEndian.PutUint32(b[20:], 40)
	binary.LittleEndian.PutUint32(b[28:], 40)
	putVersion(b[32:40])
	n.negotiateMsg = b
	return b
}

// putVersion writes a plausible OS version blob (Windows 10 build) into an
// 8-byte VERSION field (MS-NLMP 2.2.2.10).
func putVersion(v []byte) {
	v[0] = 10 // major
	v[1] = 0  // minor
	binary.LittleEndian.PutUint16(v[2:], 19041)
	v[4], v[5], v[6] = 0, 0, 0
	v[7] = 0x0f // NTLMRevisionCurrent
}

// challenge parses the CHALLENGE_MESSAGE (type 2) and stashes the pieces needed
// to build the response.
func (n *ntlmClient) challenge(msg []byte) error {
	if len(msg) < 48 || subtle.ConstantTimeCompare(msg[:8], ntlmSignature) != 1 {
		return errors.New("ntlm: malformed CHALLENGE message")
	}
	if binary.LittleEndian.Uint32(msg[8:]) != 2 {
		return errors.New("ntlm: expected CHALLENGE (type 2)")
	}
	copy(n.serverChallenge[:], msg[24:32])
	// TargetInfoFields at offset 40: len(2), maxlen(2), offset(4).
	tiLen := int(binary.LittleEndian.Uint16(msg[40:]))
	tiOff := int(binary.LittleEndian.Uint32(msg[44:]))
	if tiLen > 0 {
		if tiOff < 0 || tiOff+tiLen > len(msg) {
			return errors.New("ntlm: CHALLENGE TargetInfo out of range")
		}
		n.targetInfo = append([]byte(nil), msg[tiOff:tiOff+tiLen]...)
	}
	n.challengeMsg = append([]byte(nil), msg...)
	return nil
}

// ntowfv2 = HMAC_MD5(MD4(UTF16LE(password)), UTF16LE(upper(user) + domain)).
func (n *ntlmClient) ntowfv2() []byte {
	h := md4.New() // #nosec G406 -- NT hash = MD4(UTF16LE(password)) per MS-NLMP
	h.Write(utf16le(n.password))
	ntHash := h.Sum(nil)
	mac := hmac.New(md5.New, ntHash)
	mac.Write(utf16le(strings.ToUpper(n.user) + n.domain))
	return mac.Sum(nil)
}

// avTimestamp returns the server's MsvAvTimestamp if present, else now.
func (n *ntlmClient) avTimestamp() []byte {
	for i := 0; i+4 <= len(n.targetInfo); {
		id := binary.LittleEndian.Uint16(n.targetInfo[i:])
		l := int(binary.LittleEndian.Uint16(n.targetInfo[i+2:]))
		i += 4
		if id == avEOL {
			break
		}
		if id == avTimestamp && l == 8 && i+8 <= len(n.targetInfo) {
			return append([]byte(nil), n.targetInfo[i:i+8]...)
		}
		i += l
	}
	ts := make([]byte, 8)
	// Windows FILETIME: 100ns ticks since 1601-01-01.
	ft := uint64(time.Now().UTC().UnixNano()/100) + 116444736000000000
	binary.LittleEndian.PutUint64(ts, ft)
	return ts
}

// targetInfoWithMIC returns the server target info with the MsvAvFlags 0x02 bit
// (MIC present) set, so the server accepts our AUTHENTICATE MIC.
func (n *ntlmClient) targetInfoWithMIC() []byte {
	out := make([]byte, 0, len(n.targetInfo)+8)
	found := false
	for i := 0; i+4 <= len(n.targetInfo); {
		id := binary.LittleEndian.Uint16(n.targetInfo[i:])
		l := int(binary.LittleEndian.Uint16(n.targetInfo[i+2:]))
		if id == avEOL {
			if !found {
				var f [8]byte
				binary.LittleEndian.PutUint16(f[0:], avFlags)
				binary.LittleEndian.PutUint16(f[2:], 4)
				binary.LittleEndian.PutUint32(f[4:], 0x00000002)
				out = append(out, f[:]...)
			}
			out = append(out, n.targetInfo[i:i+4]...) // EOL
			break
		}
		if id == avFlags && l == 4 && i+8 <= len(n.targetInfo) {
			flags := binary.LittleEndian.Uint32(n.targetInfo[i+4:]) | 0x00000002
			var f [8]byte
			binary.LittleEndian.PutUint16(f[0:], avFlags)
			binary.LittleEndian.PutUint16(f[2:], 4)
			binary.LittleEndian.PutUint32(f[4:], flags)
			out = append(out, f[:]...)
			found = true
		} else {
			out = append(out, n.targetInfo[i:i+4+l]...)
		}
		i += 4 + l
	}
	return out
}

// authenticate builds the AUTHENTICATE_MESSAGE (type 3) and finalises the
// sealing/signing context. clientChallenge and exportedKey are injected so tests
// can pin them; pass nil in production for random values.
func (n *ntlmClient) authenticate(clientChallenge, exportedKey []byte) ([]byte, error) {
	responseKeyNT := n.ntowfv2()
	timestamp := n.avTimestamp()
	ti := n.targetInfoWithMIC()

	if len(clientChallenge) != 8 {
		return nil, fmt.Errorf("ntlm: client challenge must be 8 bytes")
	}

	// temp = RespType(1) HiResp(1) Reserved(6) Timestamp(8) ClientChal(8)
	//        Reserved(4) TargetInfo Reserved(4)
	temp := make([]byte, 0, 28+len(ti)+4)
	temp = append(temp, 0x01, 0x01, 0, 0, 0, 0, 0, 0)
	temp = append(temp, timestamp...)
	temp = append(temp, clientChallenge...)
	temp = append(temp, 0, 0, 0, 0)
	temp = append(temp, ti...)
	temp = append(temp, 0, 0, 0, 0)

	// NTProofStr = HMAC_MD5(ResponseKeyNT, ServerChallenge || temp).
	mac := hmac.New(md5.New, responseKeyNT)
	mac.Write(n.serverChallenge[:])
	mac.Write(temp)
	ntProof := mac.Sum(nil)
	ntChallengeResponse := append(append([]byte(nil), ntProof...), temp...)

	// SessionBaseKey = HMAC_MD5(ResponseKeyNT, NTProofStr).
	mac = hmac.New(md5.New, responseKeyNT)
	mac.Write(ntProof)
	sessionBaseKey := mac.Sum(nil)

	// LMv2 response: HMAC_MD5(ResponseKeyNT, ServerChallenge||ClientChallenge) || ClientChallenge.
	mac = hmac.New(md5.New, responseKeyNT)
	mac.Write(n.serverChallenge[:])
	mac.Write(clientChallenge)
	lmResponse := append(mac.Sum(nil), clientChallenge...)

	// Key exchange: encrypt a fresh ExportedSessionKey under the SessionBaseKey.
	if len(exportedKey) == 0 {
		exportedKey = make([]byte, 16)
		if err := randRead(exportedKey); err != nil {
			return nil, err
		}
	}
	n.exportedSessionKey = exportedKey
	rc, err := rc4.NewCipher(sessionBaseKey) // #nosec G405 -- RC4 key-exchange per MS-NLMP 3.4.5.1
	if err != nil {
		return nil, err
	}
	encryptedRandomSessionKey := make([]byte, 16)
	rc.XORKeyStream(encryptedRandomSessionKey, exportedKey)

	msg := n.assembleType3(lmResponse, ntChallengeResponse, encryptedRandomSessionKey, make([]byte, 16))

	// MIC = HMAC_MD5(ExportedSessionKey, negotiate || challenge || auth(mic=0)).
	mac = hmac.New(md5.New, exportedKey)
	mac.Write(n.negotiateMsg)
	mac.Write(n.challengeMsg)
	mac.Write(msg)
	mic := mac.Sum(nil)
	copy(msg[micOffset:micOffset+16], mic)

	n.deriveKeys()
	return msg, nil
}

// micOffset is the byte offset of the 16-byte MIC in our type-3 layout:
// header(64) + version(8) = 72.
const micOffset = 72

// assembleType3 lays out the AUTHENTICATE message. Fixed header is 64 bytes,
// followed by VERSION(8), MIC(16), then the payload at offset 88.
func (n *ntlmClient) assembleType3(lm, nt, encKey, mic []byte) []byte {
	const payloadOffset = 88 // 64 header + 8 version + 16 mic
	domain := utf16le(n.domain)
	user := utf16le(n.user)

	header := make([]byte, payloadOffset)
	copy(header, ntlmSignature)
	binary.LittleEndian.PutUint32(header[8:], 3) // MessageType

	var payload []byte
	off := payloadOffset
	putField := func(fieldOff int, data []byte) {
		binary.LittleEndian.PutUint16(header[fieldOff:], uint16(len(data)))   // #nosec G115
		binary.LittleEndian.PutUint16(header[fieldOff+2:], uint16(len(data))) // #nosec G115
		binary.LittleEndian.PutUint32(header[fieldOff+4:], uint32(off))       // #nosec G115
		payload = append(payload, data...)
		off += len(data)
	}
	putField(12, lm)     // LmChallengeResponse
	putField(20, nt)     // NtChallengeResponse
	putField(28, domain) // DomainName
	putField(36, user)   // UserName
	putField(44, nil)    // Workstation
	putField(52, encKey) // EncryptedRandomSessionKey
	binary.LittleEndian.PutUint32(header[60:], clientFlags)
	putVersion(header[64:72])
	copy(header[72:88], mic)

	return append(header, payload...)
}

// deriveKeys computes the SSPI signing keys and sealing RC4 ciphers.
func (n *ntlmClient) deriveKeys() {
	n.clientSigning = signKey(n.exportedSessionKey, "session key to client-to-server signing key magic constant\x00")
	n.serverSigning = signKey(n.exportedSessionKey, "session key to server-to-client signing key magic constant\x00")
	ck := signKey(n.exportedSessionKey, "session key to client-to-server sealing key magic constant\x00")
	sk := signKey(n.exportedSessionKey, "session key to server-to-client sealing key magic constant\x00")
	n.clientSeal, _ = rc4.NewCipher(ck) // #nosec G405 -- NTLM SSPI sealing cipher (MS-NLMP 3.4.2)
	n.serverSeal, _ = rc4.NewCipher(sk) // #nosec G405 -- NTLM SSPI sealing cipher (MS-NLMP 3.4.2)
}

func signKey(sessionKey []byte, magic string) []byte {
	h := md5.New() // #nosec G401 -- NTLM signing/sealing key derivation (MS-NLMP 3.4.5.2)
	h.Write(sessionKey)
	h.Write([]byte(magic))
	return h.Sum(nil)
}

// encrypt implements SSPI EncryptMessage for the CredSSP wrap: it seals the
// plaintext and produces the 16-byte MessageSignature (MS-NLMP 3.4.4.2 with
// key-exchange, 3.4.3). The RC4 stream is stateful across calls.
func (n *ntlmClient) encrypt(plaintext []byte) []byte {
	seq := n.clientSeq
	n.clientSeq++
	sealed := make([]byte, len(plaintext))
	n.clientSeal.XORKeyStream(sealed, plaintext)

	var seqb [4]byte
	binary.LittleEndian.PutUint32(seqb[:], seq)
	mac := hmac.New(md5.New, n.clientSigning)
	mac.Write(seqb[:])
	mac.Write(plaintext)
	checksum := mac.Sum(nil)[:8]
	// NEGOTIATE_KEY_EXCH: the checksum is sealed with the same RC4 stream.
	n.clientSeal.XORKeyStream(checksum, checksum)

	sig := make([]byte, 16)
	binary.LittleEndian.PutUint32(sig[0:], 1) // version
	copy(sig[4:12], checksum)
	copy(sig[12:16], seqb[:])
	return append(sig, sealed...)
}

// decrypt verifies and unseals a server EncryptMessage output (16-byte
// signature followed by sealed data).
func (n *ntlmClient) decrypt(msg []byte) ([]byte, error) {
	if len(msg) < 16 {
		return nil, errors.New("ntlm: short SSPI message")
	}
	sig, sealed := msg[:16], msg[16:]
	plain := make([]byte, len(sealed))
	n.serverSeal.XORKeyStream(plain, sealed)

	seqb := sig[12:16]
	mac := hmac.New(md5.New, n.serverSigning)
	mac.Write(seqb)
	mac.Write(plain)
	want := mac.Sum(nil)[:8]

	got := make([]byte, 8)
	n.serverSeal.XORKeyStream(got, sig[4:12]) // undo the sealed checksum
	if subtle.ConstantTimeCompare(want, got) != 1 {
		return nil, errors.New("ntlm: SSPI signature mismatch (tampered or bad key)")
	}
	return plain, nil
}
