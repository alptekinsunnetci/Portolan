// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

// Package rdp implements the server side of the RDP wire protocol that the
// gateway presents to mstsc: TPKT framing, X.224/COTP connection negotiation
// (selecting TLS security, NLA disabled), and — in later phases — MCS/GCC,
// capability exchange and the bitmap output / input event loop.
package rdp

import (
	"encoding/binary"
	"fmt"
	"io"
)

const (
	tpktVersion   = 3
	tpktHeaderLen = 4
	tpktMaxLen    = 0xFFFF
)

// readTPKT reads one TPKT-framed packet and returns its payload (the bytes
// after the 4-byte header). It validates the version and declared length.
func readTPKT(r io.Reader) ([]byte, error) {
	var hdr [tpktHeaderLen]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	if hdr[0] != tpktVersion {
		return nil, fmt.Errorf("rdp: bad TPKT version %d", hdr[0])
	}
	total := int(binary.BigEndian.Uint16(hdr[2:4]))
	if total < tpktHeaderLen {
		return nil, fmt.Errorf("rdp: short TPKT length %d", total)
	}
	payload := make([]byte, total-tpktHeaderLen)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, fmt.Errorf("rdp: read TPKT payload: %w", err)
	}
	return payload, nil
}

// writeTPKT frames payload with a TPKT header and writes it in a single call.
func writeTPKT(w io.Writer, payload []byte) error {
	total := tpktHeaderLen + len(payload)
	if total > tpktMaxLen {
		return fmt.Errorf("rdp: TPKT payload too large (%d bytes)", len(payload))
	}
	buf := make([]byte, total)
	buf[0] = tpktVersion
	buf[1] = 0
	binary.BigEndian.PutUint16(buf[2:4], uint16(total))
	copy(buf[tpktHeaderLen:], payload)
	if _, err := w.Write(buf); err != nil {
		return fmt.Errorf("rdp: write TPKT: %w", err)
	}
	return nil
}
