// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package config

import (
	"bytes"
	"testing"
)

// Files sealed before the app was renamed from macSFTPClient to Portolan
// carry the old name in their additional data; they must still open.
func TestSealedFileFromBeforeRename(t *testing.T) {
	salt := bytes.Repeat([]byte{7}, 16)
	key := deriveKey("parola", salt, kdfParams{Time: 1, Memory: 8 * 1024, Threads: 1})
	gcm, err := newGCM(key)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, gcm.NonceSize())
	plain := []byte(`{"profiles":[]}`)
	d := &sealedData{
		KDF: kdfArgon2id, Time: 1, Memory: 8 * 1024, Threads: 1, Salt: salt, Nonce: nonce,
		Data: gcm.Seal(nil, nonce, plain, []byte("macSFTPClient/sessions/v2 argon2id t=1 m=8192 p=1")),
	}
	_, got, err := d.open("parola")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("open = %q, want %q", got, plain)
	}
}
