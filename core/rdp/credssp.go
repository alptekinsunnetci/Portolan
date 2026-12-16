// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
)

// CredSSP (MS-CSSP) client used when a target selects the Hybrid (NLA) security
// protocol. It runs the SPNEGO/NTLM exchange inside TSRequest structures over
// the already-established TLS channel, proves possession of the channel by
// signing the server's public key, then delivers the credentials in an
// encrypted TSCredentials blob. Implements protocol version 6 with the
// client-nonce public-key binding hash (the CVE-2018-0886 mitigation), which
// current Windows requires.

const credsspVersion = 6

// ErrAuthFailed means the server refused the user name or password during
// Network Level Authentication.
var ErrAuthFailed = errors.New("rdp: the server refused the user name or password")

// CredSSP public-key binding magic strings (MS-CSSP 3.1.5), including the
// trailing NUL that Windows hashes.
var (
	credsspClientToServer = []byte("CredSSP Client-To-Server Binding Hash\x00")
	credsspServerToClient = []byte("CredSSP Server-To-Client Binding Hash\x00")
)

// credsspAuth performs the full CredSSP handshake over conn. pubKey is the DER
// SubjectPublicKeyInfo of the target's TLS certificate (channel binding).
func credsspAuth(conn io.ReadWriter, pubKey []byte, domain, user, password string) error {
	n := newNTLMClient(domain, user, password)

	// 1. Client -> Server: TSRequest{ negoTokens = NTLM NEGOTIATE }.
	if err := writeTSRequest(conn, tsRequest{negoToken: n.negotiate()}); err != nil {
		return fmt.Errorf("credssp: send negotiate: %w", err)
	}

	// 2. Server -> Client: TSRequest{ negoTokens = NTLM CHALLENGE }.
	resp, err := readTSRequest(conn)
	if err != nil {
		return fmt.Errorf("credssp: read challenge: %w", err)
	}
	if resp.errorCode != 0 {
		return fmt.Errorf("credssp: server error %#x at challenge", resp.errorCode)
	}
	if len(resp.negoToken) == 0 {
		return errors.New("credssp: challenge missing NTLM token")
	}
	if err := n.challenge(resp.negoToken); err != nil {
		return err
	}

	// 3. Client -> Server: AUTHENTICATE + sealed pubkey binding hash + nonce.
	clientChallenge := make([]byte, 8)
	if err := randRead(clientChallenge); err != nil {
		return err
	}
	nonce := make([]byte, 32)
	if err := randRead(nonce); err != nil {
		return err
	}
	auth, err := n.authenticate(clientChallenge, nil)
	if err != nil {
		return err
	}
	pubKeyAuth := n.encrypt(bindingHash(credsspClientToServer, nonce, pubKey))
	if err := writeTSRequest(conn, tsRequest{negoToken: auth, pubKeyAuth: pubKeyAuth, clientNonce: nonce}); err != nil {
		return fmt.Errorf("credssp: send authenticate: %w", err)
	}

	// 4. Server -> Client: sealed server-to-client binding hash. Verify it.
	// A server that does not accept the credentials either says so with an
	// NTSTATUS here or, before CredSSP version 3, just closes the connection.
	resp, err = readTSRequest(conn)
	if err != nil {
		return fmt.Errorf("credssp: read pubkey confirm: %w (%w)", ErrAuthFailed, err)
	}
	if resp.errorCode != 0 {
		return fmt.Errorf("credssp: %w (server error %#x)", ErrAuthFailed, resp.errorCode)
	}
	if len(resp.pubKeyAuth) == 0 {
		return errors.New("credssp: server did not confirm the public key")
	}
	got, err := n.decrypt(resp.pubKeyAuth)
	if err != nil {
		return fmt.Errorf("credssp: pubkey confirm: %w", err)
	}
	want := bindingHash(credsspServerToClient, nonce, pubKey)
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return errors.New("credssp: server public-key confirmation mismatch (possible MITM)")
	}

	// 5. Client -> Server: encrypted TSCredentials.
	creds := encodeTSCredentials(domain, user, password)
	if err := writeTSRequest(conn, tsRequest{authInfo: n.encrypt(creds)}); err != nil {
		return fmt.Errorf("credssp: send credentials: %w", err)
	}
	return nil
}

// bindingHash = SHA256(magic || clientNonce || pubKey).
func bindingHash(magic, nonce, pubKey []byte) []byte {
	h := sha256.New()
	h.Write(magic)
	h.Write(nonce)
	h.Write(pubKey)
	return h.Sum(nil)
}

// tsRequest is the subset of MS-CSSP TSRequest we build/consume. Only one
// negoToken is ever present in a single message here.
type tsRequest struct {
	negoToken   []byte
	authInfo    []byte
	pubKeyAuth  []byte
	clientNonce []byte
	errorCode   uint32
}

// encodeTSRequest serialises a TSRequest to DER (MS-CSSP 2.2.1).
func encodeTSRequest(r tsRequest) []byte {
	var body []byte
	body = append(body, derExplicit(0, derInteger(credsspVersion))...) // version
	if len(r.negoToken) > 0 {
		// negoTokens [1] SEQUENCE OF SEQUENCE { negoToken [0] OCTET STRING }.
		inner := derSequence(derExplicit(0, derOctetString(r.negoToken)))
		body = append(body, derExplicit(1, derSequence(inner))...)
	}
	if len(r.authInfo) > 0 {
		body = append(body, derExplicit(2, derOctetString(r.authInfo))...)
	}
	if len(r.pubKeyAuth) > 0 {
		body = append(body, derExplicit(3, derOctetString(r.pubKeyAuth))...)
	}
	if len(r.clientNonce) > 0 {
		body = append(body, derExplicit(5, derOctetString(r.clientNonce))...)
	}
	return derSequence(body)
}

// decodeTSRequest parses a DER TSRequest.
func decodeTSRequest(b []byte) (tsRequest, error) {
	var r tsRequest
	seq, _, err := derReadTLV(b)
	if err != nil {
		return r, err
	}
	if seq.tag != derTagSequence {
		return r, errors.New("credssp: TSRequest is not a SEQUENCE")
	}
	fields, err := derChildren(seq.content)
	if err != nil {
		return r, err
	}
	for _, f := range fields {
		switch derContextTag(f.tag) {
		case 1: // negoTokens
			r.negoToken, err = firstNegoToken(f.content)
			if err != nil {
				return r, err
			}
		case 2:
			r.authInfo, err = innerOctetString(f.content)
		case 3:
			r.pubKeyAuth, err = innerOctetString(f.content)
		case 4:
			var v uint32
			if el, _, e := derReadTLV(f.content); e == nil {
				v, err = derParseInteger(el.content)
			}
			r.errorCode = v
		case 5:
			r.clientNonce, err = innerOctetString(f.content)
		}
		if err != nil {
			return r, err
		}
	}
	return r, nil
}

// innerOctetString unwraps a single OCTET STRING from a context field's content.
func innerOctetString(content []byte) ([]byte, error) {
	el, _, err := derReadTLV(content)
	if err != nil {
		return nil, err
	}
	if el.tag != derTagOctetString {
		return nil, errors.New("credssp: expected OCTET STRING")
	}
	return el.content, nil
}

// firstNegoToken extracts the first negoToken OCTET STRING from a NegoData
// SEQUENCE OF SEQUENCE { negoToken [0] OCTET STRING }.
func firstNegoToken(content []byte) ([]byte, error) {
	outer, _, err := derReadTLV(content) // SEQUENCE OF
	if err != nil {
		return nil, err
	}
	items, err := derChildren(outer.content)
	if err != nil || len(items) == 0 {
		return nil, errors.New("credssp: empty NegoData")
	}
	inner, err := derChildren(items[0].content) // SEQUENCE { negoToken [0] ... }
	if err != nil || len(inner) == 0 {
		return nil, errors.New("credssp: malformed NegoData item")
	}
	return innerOctetString(inner[0].content)
}

// encodeTSCredentials wraps password credentials (credType 1) as DER.
func encodeTSCredentials(domain, user, password string) []byte {
	pw := derSequence(
		concat(
			derExplicit(0, derOctetString(utf16le(domain))),
			derExplicit(1, derOctetString(utf16le(user))),
			derExplicit(2, derOctetString(utf16le(password))),
		),
	)
	return derSequence(concat(
		derExplicit(0, derInteger(1)), // credType = TSPasswordCreds
		derExplicit(1, derOctetString(pw)),
	))
}

func concat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// writeTSRequest length-prefixes nothing; TLS record framing plus the DER
// self-describing length are sufficient. It writes the whole DER blob.
func writeTSRequest(w io.Writer, r tsRequest) error {
	_, err := w.Write(encodeTSRequest(r))
	return err
}

// readTSRequest reads exactly one DER TSRequest. It first reads the SEQUENCE
// tag+length header to learn the total size, then the remaining body.
func readTSRequest(r io.Reader) (tsRequest, error) {
	// Read tag + first length byte.
	head := make([]byte, 2)
	if _, err := io.ReadFull(r, head); err != nil {
		return tsRequest{}, err
	}
	if head[0] != derTagSequence {
		return tsRequest{}, fmt.Errorf("credssp: expected SEQUENCE, got %#x", head[0])
	}
	var contentLen int
	var lenBytes []byte
	if head[1]&0x80 == 0 {
		contentLen = int(head[1])
	} else {
		n := int(head[1] & 0x7f)
		if n == 0 || n > 4 {
			return tsRequest{}, errors.New("credssp: bad TSRequest length")
		}
		lenBytes = make([]byte, n)
		if _, err := io.ReadFull(r, lenBytes); err != nil {
			return tsRequest{}, err
		}
		for _, c := range lenBytes {
			contentLen = contentLen<<8 | int(c)
		}
	}
	// Cap before allocating: contentLen is a wire-supplied DER length (up to 4 bytes →
	// ~4 GB). TSRequests are small (NTLM messages are well under 64 KB); a hostile NLA
	// target announcing a giant length would otherwise OOM the gateway before any read.
	const maxTSRequest = 256 * 1024
	if contentLen < 0 || contentLen > maxTSRequest {
		return tsRequest{}, fmt.Errorf("credssp: TSRequest too large (%d bytes)", contentLen)
	}
	body := make([]byte, contentLen)
	if _, err := io.ReadFull(r, body); err != nil {
		return tsRequest{}, err
	}
	full := append(append([]byte{head[0], head[1]}, lenBytes...), body...)
	return decodeTSRequest(full)
}

// runCredSSP is the entry point invoked from the client handshake once TLS is up
// and the server selected Hybrid. It derives the channel-binding public key from
// the TLS connection state.
func runCredSSP(tconn *tls.Conn, domain, user, password string) error {
	st := tconn.ConnectionState()
	if len(st.PeerCertificates) == 0 {
		return errors.New("credssp: target presented no certificate for channel binding")
	}
	pubKey := st.PeerCertificates[0].RawSubjectPublicKeyInfo
	return credsspAuth(tconn, pubKey, domain, user, password)
}
