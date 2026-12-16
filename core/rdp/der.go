// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Minimal DER (ASN.1 Distinguished Encoding Rules) encoder/parser, just enough
// for the CredSSP TSRequest structures (MS-CSSP 2.2.1). We hand-roll it rather
// than lean on encoding/asn1 because CredSSP relies on precise presence/absence
// of OPTIONAL context-tagged fields, which the stdlib marshaller does not give
// fine control over. Only the shapes we actually emit/consume are supported.

const (
	derTagInteger      = 0x02
	derTagOctetString  = 0x04
	derTagSequence     = 0x30 // universal SEQUENCE, constructed
	derContextClass    = 0xA0 // context-specific | constructed; OR with the tag number
	derContextClassMax = 0x1E // we only ever use single-byte context tags 0..30
)

// derLength encodes a DER definite-form length.
func derLength(n int) []byte {
	if n < 0x80 {
		return []byte{byte(n)}
	}
	var tmp [8]byte
	binary.BigEndian.PutUint64(tmp[:], uint64(n)) // #nosec G115 -- lengths are small, non-negative
	i := 0
	for i < 8 && tmp[i] == 0 {
		i++
	}
	body := tmp[i:]
	return append([]byte{0x80 | byte(len(body))}, body...)
}

// derTLV builds a tag-length-value triple around content.
func derTLV(tag byte, content []byte) []byte {
	out := make([]byte, 0, 2+len(content))
	out = append(out, tag)
	out = append(out, derLength(len(content))...)
	return append(out, content...)
}

// derExplicit wraps content in a context-specific constructed [tagNo] element.
func derExplicit(tagNo int, content []byte) []byte {
	if tagNo < 0 || tagNo > derContextClassMax {
		panic("der: context tag out of range")
	}
	return derTLV(derContextClass|byte(tagNo), content)
}

// derSequence wraps content in a universal SEQUENCE.
func derSequence(content []byte) []byte { return derTLV(derTagSequence, content) }

// derOctetString encodes an OCTET STRING.
func derOctetString(b []byte) []byte { return derTLV(derTagOctetString, b) }

// derInteger encodes a non-negative INTEGER in the minimal number of bytes.
func derInteger(v uint32) []byte {
	var tmp [4]byte
	binary.BigEndian.PutUint32(tmp[:], v)
	i := 0
	for i < 3 && tmp[i] == 0 {
		i++
	}
	body := tmp[i:]
	// If the high bit is set the value would look negative; prepend a zero.
	if body[0]&0x80 != 0 {
		body = append([]byte{0x00}, body...)
	}
	return derTLV(derTagInteger, body)
}

// derElement is one parsed tag-length-value.
type derElement struct {
	tag     byte
	content []byte
}

// derReadTLV reads one TLV from the front of b, returning it plus the remainder.
func derReadTLV(b []byte) (derElement, []byte, error) {
	if len(b) < 2 {
		return derElement{}, nil, errors.New("der: truncated tag/length")
	}
	tag := b[0]
	b = b[1:]
	l := int(b[0])
	b = b[1:]
	if l&0x80 != 0 {
		n := l & 0x7f
		if n == 0 || n > 4 || len(b) < n {
			return derElement{}, nil, fmt.Errorf("der: bad long-form length (n=%d)", n)
		}
		l = 0
		for i := 0; i < n; i++ {
			l = l<<8 | int(b[i])
		}
		b = b[n:]
	}
	if l < 0 || len(b) < l {
		return derElement{}, nil, fmt.Errorf("der: length %d exceeds %d remaining", l, len(b))
	}
	return derElement{tag: tag, content: b[:l]}, b[l:], nil
}

// derChildren splits a constructed element's content into its child TLVs.
func derChildren(content []byte) ([]derElement, error) {
	var out []derElement
	for len(content) > 0 {
		el, rest, err := derReadTLV(content)
		if err != nil {
			return nil, err
		}
		out = append(out, el)
		content = rest
	}
	return out, nil
}

// derContextTag returns the tag number for a context-specific element, or -1.
func derContextTag(tag byte) int {
	if tag&0xC0 != 0x80 { // must be context class (bit8=1, bit7=0)
		return -1
	}
	return int(tag & 0x1f)
}

// derParseInteger decodes a (small, non-negative) INTEGER content as uint32.
func derParseInteger(content []byte) (uint32, error) {
	if len(content) == 0 || len(content) > 5 {
		return 0, fmt.Errorf("der: bad integer length %d", len(content))
	}
	var v uint64
	for _, c := range content {
		v = v<<8 | uint64(c)
	}
	return uint32(v), nil // #nosec G115 -- HRESULT/version fit in 32 bits
}
