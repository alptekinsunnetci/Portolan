// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// This file implements the minimal subset of ASN.1 PER (ALIGNED) and BER
// encodings needed for the MCS/GCC connection sequence (MS-RDPBCGR / T.125 /
// T.124). The byte patterns follow the well-established conventions used by
// FreeRDP and rdpy.

// ---------------------------------------------------------------------------
// PER (ALIGNED) writers
// ---------------------------------------------------------------------------

func perWriteLength(b *bytes.Buffer, n int) {
	if n > 0x7f {
		b.WriteByte(byte(0x80 | (n >> 8)))
		b.WriteByte(byte(n & 0xff))
		return
	}
	b.WriteByte(byte(n))
}

func perWriteChoice(b *bytes.Buffer, choice byte) { b.WriteByte(choice) }
func perWriteSelection(b *bytes.Buffer, sel byte) { b.WriteByte(sel) }
func perWriteNumberOfSet(b *bytes.Buffer, n byte) { b.WriteByte(n) }

// perWriteObjectIdentifier writes a 6-component OID (e.g. {0 0 20 124 0 1}).
func perWriteObjectIdentifier(b *bytes.Buffer, oid [6]byte) {
	perWriteLength(b, 5)
	b.WriteByte((oid[0] << 4) | oid[1])
	b.WriteByte(oid[2])
	b.WriteByte(oid[3])
	b.WriteByte(oid[4])
	b.WriteByte(oid[5])
}

// perWriteNumericString encodes a numeric string (digits packed two per byte).
func perWriteNumericString(b *bytes.Buffer, s string, minValue int) {
	length := len(s)
	mlength := minValue
	if length-minValue >= 0 {
		mlength = length - minValue
	}
	perWriteLength(b, mlength)
	for i := 0; i < length; i += 2 {
		c1 := s[i]
		var c2 byte = 0x30
		if i+1 < length {
			c2 = s[i+1]
		}
		c1 = (c1 - 0x30) & 0x0f
		c2 = (c2 - 0x30) & 0x0f
		b.WriteByte((c1 << 4) | c2)
	}
}

// perWriteOctetStream writes a length-prefixed octet stream.
func perWriteOctetStream(b *bytes.Buffer, data []byte, minValue int) {
	length := len(data)
	mlength := minValue
	if length-minValue >= 0 {
		mlength = length - minValue
	}
	perWriteLength(b, mlength)
	b.Write(data)
}

// ---------------------------------------------------------------------------
// PER reader
// ---------------------------------------------------------------------------

type perReader struct {
	buf []byte
	pos int
}

func newPERReader(b []byte) *perReader { return &perReader{buf: b} }

func (r *perReader) readByte() (byte, error) {
	if r.pos >= len(r.buf) {
		return 0, errTruncated
	}
	v := r.buf[r.pos]
	r.pos++
	return v, nil
}

func (r *perReader) readLength() (int, error) {
	b0, err := r.readByte()
	if err != nil {
		return 0, err
	}
	if b0&0x80 != 0 {
		b1, err := r.readByte()
		if err != nil {
			return 0, err
		}
		return int(b0&0x7f)<<8 | int(b1), nil
	}
	return int(b0), nil
}

var errTruncated = errors.New("rdp: truncated PER/BER data")

// ---------------------------------------------------------------------------
// BER writers (used for MCS Connect-Initial / Connect-Response)
// ---------------------------------------------------------------------------

func berWriteLength(b *bytes.Buffer, n int) {
	if n > 0x7f {
		// Long form. One length-of-length byte suffices below 64 KiB.
		if n > 0xff {
			b.WriteByte(0x82)
			var tmp [2]byte
			binary.BigEndian.PutUint16(tmp[:], uint16(n))
			b.Write(tmp[:])
			return
		}
		b.WriteByte(0x81)
		b.WriteByte(byte(n))
		return
	}
	b.WriteByte(byte(n))
}

func berWriteInteger(b *bytes.Buffer, v uint32) {
	b.WriteByte(0x02) // INTEGER tag
	switch {
	case v <= 0xff:
		berWriteLength(b, 1)
		b.WriteByte(byte(v))
	case v <= 0xffff:
		berWriteLength(b, 2)
		var tmp [2]byte
		binary.BigEndian.PutUint16(tmp[:], uint16(v))
		b.Write(tmp[:])
	default:
		berWriteLength(b, 4)
		var tmp [4]byte
		binary.BigEndian.PutUint32(tmp[:], v)
		b.Write(tmp[:])
	}
}

func berWriteOctetString(b *bytes.Buffer, data []byte) {
	b.WriteByte(0x04) // OCTET STRING tag
	berWriteLength(b, len(data))
	b.Write(data)
}

// berWriteApplicationTag writes a [APPLICATION tag] constructed header with the
// given content length. Tags >= 31 use the multi-byte long form.
func berWriteApplicationTag(b *bytes.Buffer, tag int, length int) {
	if tag >= 0x1f {
		b.WriteByte(0x7f) // APPLICATION | CONSTRUCTED | 0x1f
		b.WriteByte(byte(tag))
	} else {
		b.WriteByte(byte(0x60 | tag))
	}
	berWriteLength(b, length)
}

// berWriteApplicationTagBytes wraps content in an [APPLICATION tag] envelope.
func berWriteApplicationTagBytes(tag int, content []byte) []byte {
	var b bytes.Buffer
	berWriteApplicationTag(&b, tag, len(content))
	b.Write(content)
	return b.Bytes()
}

// ---------------------------------------------------------------------------
// BER reader (used to parse MCS Connect-Initial from the client)
// ---------------------------------------------------------------------------

type berReader struct {
	buf []byte
	pos int
}

func newBERReader(b []byte) *berReader { return &berReader{buf: b} }

func (r *berReader) readByte() (byte, error) {
	if r.pos >= len(r.buf) {
		return 0, errTruncated
	}
	v := r.buf[r.pos]
	r.pos++
	return v, nil
}

// readLength decodes a BER definite length.
func (r *berReader) readLength() (int, error) {
	b0, err := r.readByte()
	if err != nil {
		return 0, err
	}
	if b0&0x80 == 0 {
		return int(b0), nil
	}
	num := int(b0 & 0x7f)
	if num == 0 || num > 4 {
		return 0, fmt.Errorf("rdp: unsupported BER length-of-length %d", num)
	}
	n := 0
	for i := 0; i < num; i++ {
		bn, err := r.readByte()
		if err != nil {
			return 0, err
		}
		n = n<<8 | int(bn)
	}
	return n, nil
}

func perWritePadding(b *bytes.Buffer, n int) { b.Write(make([]byte, n)) }

// perWriteInteger16 writes a 16-bit integer offset by minimum.
func perWriteInteger16(b *bytes.Buffer, v, minimum uint16) {
	var tmp [2]byte
	binary.BigEndian.PutUint16(tmp[:], v-minimum)
	b.Write(tmp[:])
}
