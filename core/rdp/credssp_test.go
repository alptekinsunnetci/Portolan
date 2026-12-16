// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"testing"
)

// TestTSRequestRoundTrip encodes a TSRequest with every field we ever set and
// checks it decodes back identically.
func TestTSRequestRoundTrip(t *testing.T) {
	orig := tsRequest{
		negoToken:   []byte("NTLMSSP\x00nego"),
		pubKeyAuth:  bytes.Repeat([]byte{0x11}, 40),
		clientNonce: bytes.Repeat([]byte{0x22}, 32),
	}
	got, err := decodeTSRequest(encodeTSRequest(orig))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !bytes.Equal(got.negoToken, orig.negoToken) {
		t.Errorf("negoToken: got %x want %x", got.negoToken, orig.negoToken)
	}
	if !bytes.Equal(got.pubKeyAuth, orig.pubKeyAuth) {
		t.Errorf("pubKeyAuth mismatch")
	}
	if !bytes.Equal(got.clientNonce, orig.clientNonce) {
		t.Errorf("clientNonce mismatch")
	}
}

// TestTSRequestAuthInfoOnly is the shape of the final (credentials) message.
func TestTSRequestAuthInfoOnly(t *testing.T) {
	orig := tsRequest{authInfo: []byte("sealed-credentials")}
	got, err := decodeTSRequest(encodeTSRequest(orig))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !bytes.Equal(got.authInfo, orig.authInfo) {
		t.Fatalf("authInfo: got %x want %x", got.authInfo, orig.authInfo)
	}
	if got.negoToken != nil || got.pubKeyAuth != nil {
		t.Fatal("unexpected optional fields present")
	}
}

// TestTSRequestErrorCode checks a server error TSRequest ([4] INTEGER) decodes.
func TestTSRequestErrorCode(t *testing.T) {
	// SEQUENCE { [0] version=6, [4] errorCode=0x8009030c }.
	der := derSequence(concat(
		derExplicit(0, derInteger(credsspVersion)),
		derExplicit(4, derInteger(0x8009030c)),
	))
	got, err := decodeTSRequest(der)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.errorCode != 0x8009030c {
		t.Fatalf("errorCode: got %#x want 0x8009030c", got.errorCode)
	}
}

// TestTSRequestReadStream verifies the streaming reader consumes exactly one
// TSRequest and leaves following bytes untouched.
func TestTSRequestReadStream(t *testing.T) {
	first := encodeTSRequest(tsRequest{negoToken: []byte("first-token")})
	trailer := []byte("TRAILER-BYTES")
	r := bytes.NewReader(append(append([]byte{}, first...), trailer...))

	got, err := readTSRequest(r)
	if err != nil {
		t.Fatalf("readTSRequest: %v", err)
	}
	if string(got.negoToken) != "first-token" {
		t.Fatalf("token: got %q", got.negoToken)
	}
	rest := make([]byte, len(trailer))
	if _, err := r.Read(rest); err != nil {
		t.Fatalf("reading trailer: %v", err)
	}
	if !bytes.Equal(rest, trailer) {
		t.Fatalf("reader over-consumed: leftover %q", rest)
	}
}

// TestEncodeTSCredentials checks the credentials blob is valid DER and the
// UTF-16LE password can be recovered by walking the structure.
func TestEncodeTSCredentials(t *testing.T) {
	blob := encodeTSCredentials("CORP", "alice", "s3cr3t!")

	// TSCredentials ::= SEQUENCE { [0] credType, [1] OCTET STRING credentials }.
	seq, _, err := derReadTLV(blob)
	if err != nil || seq.tag != derTagSequence {
		t.Fatalf("outer not a sequence: %v", err)
	}
	fields, err := derChildren(seq.content)
	if err != nil || len(fields) != 2 {
		t.Fatalf("want 2 fields, got %d (%v)", len(fields), err)
	}
	// credType = 1.
	ct, _, _ := derReadTLV(fields[0].content)
	if v, _ := derParseInteger(ct.content); v != 1 {
		t.Fatalf("credType: got %d want 1", v)
	}
	// credentials OCTET STRING wraps TSPasswordCreds.
	credOS, err := innerOctetString(fields[1].content)
	if err != nil {
		t.Fatalf("credentials octet string: %v", err)
	}
	pwSeq, _, err := derReadTLV(credOS)
	if err != nil {
		t.Fatalf("TSPasswordCreds: %v", err)
	}
	pwFields, err := derChildren(pwSeq.content)
	if err != nil || len(pwFields) != 3 {
		t.Fatalf("TSPasswordCreds fields: %d (%v)", len(pwFields), err)
	}
	pwOS, err := innerOctetString(pwFields[2].content)
	if err != nil {
		t.Fatalf("password octet string: %v", err)
	}
	if !bytes.Equal(pwOS, utf16le("s3cr3t!")) {
		t.Fatalf("password mismatch: got %x", pwOS)
	}
}
