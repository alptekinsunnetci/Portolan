// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"encoding/binary"
)

// MCS DomainMCSPDU choice values (T.125). The first PDU byte is choice<<2,
// with the low bits set when optional fields are present.
const (
	mcsErectDomainRequest  = 1
	mcsDisconnectUltimatum = 8
	mcsAttachUserRequest   = 10
	mcsAttachUserConfirm   = 11
	mcsChannelJoinRequest  = 14
	mcsChannelJoinConfirm  = 15
	mcsSendDataRequest     = 25
	mcsSendDataIndication  = 26
)

// mcsType returns the DomainMCSPDU choice encoded in the first byte.
func mcsType(b byte) int { return int(b >> 2) }

// parseSendData returns the channel id and user payload of a Send Data
// Request/Indication PDU.
func parseSendData(payload []byte) (channelID uint16, data []byte, err error) {
	// byte0 + initiator(2) + channelId(2) + dataPriority(1) + length(PER).
	if len(payload) < 7 {
		return 0, nil, errTruncated
	}
	channelID = binary.BigEndian.Uint16(payload[3:5])
	r := newPERReader(payload[6:])
	length, err := r.readLength()
	if err != nil {
		return 0, nil, err
	}
	if r.pos+length > len(r.buf) {
		// Be tolerant: return whatever remains.
		return channelID, r.buf[r.pos:], nil
	}
	return channelID, r.buf[r.pos : r.pos+length], nil
}

func wrapBER(tag byte, content []byte) []byte {
	var b bytes.Buffer
	b.WriteByte(tag)
	berWriteLength(&b, len(content))
	b.Write(content)
	return b.Bytes()
}
