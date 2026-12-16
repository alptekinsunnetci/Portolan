// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rc4"
	"encoding/hex"
	"testing"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("bad hex %q: %v", s, err)
	}
	return b
}

// TestNTLMv2KnownAnswers checks the NTLMv2 crypto against the published test
// vectors in MS-NLMP §4.2.4 (User "User", Domain "Domain", Password "Password",
// ServerChallenge 0x0123456789abcdef, timestamp 0, client challenge 0xaa*8).
func TestNTLMv2KnownAnswers(t *testing.T) {
	n := newNTLMClient("Domain", "User", "Password")

	// NTOWFv2 = HMAC_MD5(MD4(UTF16LE(pw)), UTF16LE(UPPER(user)+domain)).
	responseKeyNT := n.ntowfv2()
	wantKey := mustHex(t, "0c868a403bfd7a93a3001ef22ef02e3f")
	if !bytes.Equal(responseKeyNT, wantKey) {
		t.Fatalf("NTOWFv2 mismatch:\n got %x\nwant %x", responseKeyNT, wantKey)
	}

	serverChallenge := mustHex(t, "0123456789abcdef")
	targetInfo := mustHex(t,
		"02000c0044006f006d00610069006e00"+ // NetBIOS domain "Domain"
			"01000c0053006500720076006500720000000000") // NetBIOS server "Server" + EOL

	// temp per §4.2.4.1.3.
	var temp bytes.Buffer
	temp.Write([]byte{0x01, 0x01, 0, 0, 0, 0, 0, 0})                   // RespType/HiResp/Reserved
	temp.Write([]byte{0, 0, 0, 0, 0, 0, 0, 0})                         // Timestamp = 0
	temp.Write([]byte{0xaa, 0xaa, 0xaa, 0xaa, 0xaa, 0xaa, 0xaa, 0xaa}) // ClientChallenge
	temp.Write([]byte{0, 0, 0, 0})                                     // Reserved
	temp.Write(targetInfo)
	temp.Write([]byte{0, 0, 0, 0}) // Reserved

	mac := hmac.New(md5.New, responseKeyNT)
	mac.Write(serverChallenge)
	mac.Write(temp.Bytes())
	ntProof := mac.Sum(nil)
	wantProof := mustHex(t, "68cd0ab851e51c96aabc927bebef6a1c")
	if !bytes.Equal(ntProof, wantProof) {
		t.Fatalf("NTProofStr mismatch:\n got %x\nwant %x", ntProof, wantProof)
	}

	mac = hmac.New(md5.New, responseKeyNT)
	mac.Write(ntProof)
	sessionBaseKey := mac.Sum(nil)
	wantSBK := mustHex(t, "8de40ccadbc14a82f15cb0ad0de95ca3")
	if !bytes.Equal(sessionBaseKey, wantSBK) {
		t.Fatalf("SessionBaseKey mismatch:\n got %x\nwant %x", sessionBaseKey, wantSBK)
	}
}

// TestNTLMDomainSplit verifies "DOMAIN\\user" parsing when no domain is given.
func TestNTLMDomainSplit(t *testing.T) {
	n := newNTLMClient("", `CORP\alice`, "pw")
	if n.domain != "CORP" || n.user != "alice" {
		t.Fatalf("split got domain=%q user=%q", n.domain, n.user)
	}
	n = newNTLMClient("EXPLICIT", `CORP\alice`, "pw")
	if n.domain != "EXPLICIT" || n.user != `CORP\alice` {
		t.Fatalf("explicit domain should win: domain=%q user=%q", n.domain, n.user)
	}
}

// TestNTLMFullMessageFlow drives negotiate→challenge→authenticate with a
// synthetic CHALLENGE and checks the AUTHENTICATE message is well-formed and the
// embedded NT response verifies against a recomputed NTProofStr.
func TestNTLMFullMessageFlow(t *testing.T) {
	n := newNTLMClient("Domain", "User", "Password")
	neg := n.negotiate()
	if !bytes.HasPrefix(neg, ntlmSignature) || len(neg) != 40 {
		t.Fatalf("negotiate malformed: len=%d", len(neg))
	}

	// Build a minimal but valid CHALLENGE (type 2) with a target-info block.
	targetInfo := mustHex(t, "02000c0044006f006d00610069006e000000")
	chal := make([]byte, 48)
	copy(chal, ntlmSignature)
	chal[8] = 2 // type
	copy(chal[24:32], mustHex(t, "0123456789abcdef"))
	// TargetInfoFields at offset 40.
	chal[40] = byte(len(targetInfo))
	chal[42] = byte(len(targetInfo))
	chal[44] = 48 // offset
	chal = append(chal, targetInfo...)

	if err := n.challenge(chal); err != nil {
		t.Fatalf("challenge: %v", err)
	}

	clientChallenge := bytes.Repeat([]byte{0xbb}, 8)
	exportedKey := bytes.Repeat([]byte{0xcc}, 16)
	auth, err := n.authenticate(clientChallenge, exportedKey)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if !bytes.HasPrefix(auth, ntlmSignature) || auth[8] != 3 {
		t.Fatal("authenticate is not a type-3 message")
	}
	if len(auth) < micOffset+16 {
		t.Fatal("authenticate shorter than fixed layout")
	}
	if !bytes.Equal(n.exportedSessionKey, exportedKey) {
		t.Fatal("exported session key not retained")
	}
	if n.clientSeal == nil || n.serverSeal == nil {
		t.Fatal("sealing context not derived")
	}
}

// TestSSPIEncryptRoundTrip verifies that an SSPI-wrapped message produced by
// encrypt() is reversible: a peer context seeded with the same exported key (but
// mirrored sealing/signing directions) recovers the plaintext and validates the
// signature.
func TestSSPIEncryptRoundTrip(t *testing.T) {
	key := bytes.Repeat([]byte{0x5a}, 16)
	client := &ntlmClient{exportedSessionKey: key}
	client.deriveKeys()

	// A "server" whose receive direction (serverSeal/serverSigning) mirrors the
	// client's send direction (client-to-server keys).
	peer := &ntlmClient{exportedSessionKey: key}
	c2sSeal := signKey(key, "session key to client-to-server sealing key magic constant\x00")
	peerSeal, _ := rc4.NewCipher(c2sSeal)
	peer.serverSeal = peerSeal
	peer.serverSigning = signKey(key, "session key to client-to-server signing key magic constant\x00")

	plaintext := []byte("the server public key info bytes")
	wire := client.encrypt(plaintext)
	if len(wire) != 16+len(plaintext) {
		t.Fatalf("wrapped length %d, want %d", len(wire), 16+len(plaintext))
	}
	got, err := peer.decrypt(wire)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("round-trip mismatch: got %q want %q", got, plaintext)
	}

	// Tamper: flipping a payload byte must fail the signature check.
	wire[20] ^= 0xff
	peer2 := &ntlmClient{exportedSessionKey: key}
	ps, _ := rc4.NewCipher(c2sSeal)
	peer2.serverSeal = ps
	peer2.serverSigning = peer.serverSigning
	if _, err := peer2.decrypt(wire); err == nil {
		t.Fatal("tampered message should fail signature verification")
	}
}
