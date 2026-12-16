// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package egfx

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/rand"
	"strings"
	"testing"
)

// WHAT CAN BE PROVED WITHOUT A WINDOWS SERVER.
//
// The decoder can only be checked against real traffic on a real target. Two
// things can be checked here, and between them they catch the mistakes that
// would otherwise only show up as a garbled screen:
//
//   - the TABLE: a prefix code that is not prefix-free decodes ambiguously, and
//     the match rows are self-checking — every distance base is the previous
//     base plus 2^(previous value bits);
//   - the MECHANICS: literals, back-references (including ones that overlap
//     what they produce), unencoded runs, padding, segments, history.

// --- the table ---

func code(t token) string {
	var b strings.Builder
	for i := int(t.prefixLen) - 1; i >= 0; i-- {
		if t.prefixCode>>uint(i)&1 == 1 {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
	}
	return b.String()
}

func TestTheTokenCodeIsPrefixFree(t *testing.T) {
	for i, a := range tokenTable {
		for j, b := range tokenTable {
			if i == j {
				continue
			}
			ca, cb := code(a), code(b)
			if strings.HasPrefix(cb, ca) {
				t.Errorf("code %s (row %d) is a prefix of %s (row %d): the stream would decode ambiguously",
					ca, i, cb, j)
			}
		}
	}
}

func TestTheMatchDistanceBasesChain(t *testing.T) {
	var prev *token
	for i := range tokenTable {
		tk := &tokenTable[i]
		if !tk.match {
			continue
		}
		if prev != nil {
			if want := prev.valueBase + 1<<prev.valueBits; tk.valueBase != want {
				t.Errorf("match base %d after %d+2^%d; want %d — a row of the table is mistranscribed",
					tk.valueBase, prev.valueBase, prev.valueBits, want)
			}
		}
		prev = tk
	}
	if tokenTable[1].valueBase != 0 {
		t.Error("the first match row must start at distance 0, the unencoded-run escape")
	}
}

// Every byte value must be encodable, or the server could not send it: the
// 8-bit literal row covers all 256, and the short literals are only shortcuts.
func TestEveryByteHasALiteral(t *testing.T) {
	if tk := tokenTable[0]; tk.match || tk.valueBits != 8 || tk.prefixLen != 1 {
		t.Fatalf("row 0 is not the 8-bit literal escape: %+v", tk)
	}
}

// --- a test-only encoder over the same table ---

type bitWriter struct {
	buf   []byte
	nbits int
}

func (w *bitWriter) put(v uint32, n uint) {
	for i := int(n) - 1; i >= 0; i-- {
		if w.nbits%8 == 0 {
			w.buf = append(w.buf, 0)
		}
		if v>>uint(i)&1 == 1 {
			w.buf[len(w.buf)-1] |= 1 << (7 - uint(w.nbits%8))
		}
		w.nbits++
	}
}

func (w *bitWriter) align() {
	for w.nbits%8 != 0 {
		w.nbits++
	}
}

// finish returns the segment body: the bits plus the trailing padding byte.
func (w *bitWriter) finish() []byte {
	pad := (8 - w.nbits%8) % 8
	return append(append([]byte(nil), w.buf...), byte(pad))
}

func shortLiteral(b byte) (token, bool) {
	for _, t := range tokenTable[1:] {
		if !t.match && t.valueBits == 0 && byte(t.valueBase) == b {
			return t, true
		}
	}
	return token{}, false
}

func (w *bitWriter) literal(b byte) {
	if t, ok := shortLiteral(b); ok {
		w.put(t.prefixCode, t.prefixLen)
		return
	}
	w.put(0, 1)
	w.put(uint32(b), 8)
}

func (w *bitWriter) match(distance, length int) {
	var t token
	for _, c := range tokenTable {
		if c.match && uint32(distance) >= c.valueBase && uint32(distance) < c.valueBase+1<<c.valueBits {
			t = c
		}
	}
	w.put(t.prefixCode, t.prefixLen)
	w.put(uint32(distance)-t.valueBase, t.valueBits)
	if length == 3 {
		w.put(0, 1)
		return
	}
	count, extra := 4, uint(2)
	w.put(1, 1)
	for length >= count*2 {
		w.put(1, 1)
		count *= 2
		extra++
	}
	w.put(0, 1)
	w.put(uint32(length-count), extra)
}

func (w *bitWriter) unencoded(raw []byte) {
	w.put(tokenTable[1].prefixCode, tokenTable[1].prefixLen) // distance base 0
	w.put(0, tokenTable[1].valueBits)                        // + 0 = distance 0
	w.put(uint32(len(raw)), 15)
	w.align()
	for _, b := range raw {
		w.put(uint32(b), 8)
	}
}

func single(body []byte, compressed bool) []byte {
	h := byte(comprTypeRDP8)
	if compressed {
		h |= packetCompressed
	}
	return append([]byte{segmentedSingle, h}, body...)
}

// --- the mechanics ---

func TestARawSegmentPassesThroughAndEntersTheHistory(t *testing.T) {
	d := NewDecompressor()
	got, err := d.Decompress(single([]byte("hello, history"), false))
	if err != nil || string(got) != "hello, history" {
		t.Fatalf("raw segment = %q, %v", got, err)
	}
	// A later compressed segment that refers back into the RAW one. Skipping
	// raw segments in the history would make this read the wrong bytes.
	var w bitWriter
	w.match(len("hello, history"), 5) // "hello"
	got, err = d.Decompress(single(w.finish(), true))
	if err != nil || string(got) != "hello" {
		t.Errorf("reference into a raw segment = %q, %v; want \"hello\"", got, err)
	}
}

func TestLiteralsOfEveryKind(t *testing.T) {
	var w bitWriter
	var want []byte
	for b := 0; b < 256; b++ { // every byte, through both the escape and the shortcuts
		w.literal(byte(b))
		want = append(want, byte(b))
	}
	got, err := NewDecompressor().Decompress(single(w.finish(), true))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("literals round-trip wrong at byte %d", firstDiff(got, want))
	}
}

// An overlapping match — distance shorter than length — is how a run of one
// byte is encoded, and it only works if the copy goes byte by byte.
func TestAnOverlappingMatchRepeatsItsSource(t *testing.T) {
	var w bitWriter
	w.literal('a')
	w.literal('b')
	w.match(2, 10) // "ababababab"
	got, err := NewDecompressor().Decompress(single(w.finish(), true))
	if err != nil || string(got) != "ab"+"ababababab" {
		t.Errorf("overlapping match = %q, %v", got, err)
	}
}

func TestMatchLengthsAcrossEveryForm(t *testing.T) {
	for _, n := range []int{3, 4, 7, 8, 15, 16, 31, 32, 255, 256, 1000, 4096} {
		var w bitWriter
		w.literal('x')
		w.match(1, n)
		got, err := NewDecompressor().Decompress(single(w.finish(), true))
		if err != nil {
			t.Fatalf("length %d: %v", n, err)
		}
		if len(got) != 1+n || strings.Trim(string(got), "x") != "" {
			t.Errorf("length %d decoded to %d bytes", n, len(got))
		}
	}
}

func TestAnUnencodedRunIsByteAligned(t *testing.T) {
	var w bitWriter
	w.literal('A') // leave the stream mid-byte, so the alignment is exercised
	w.unencoded([]byte{0xDE, 0xAD, 0xBE, 0xEF})
	w.literal('Z')
	got, err := NewDecompressor().Decompress(single(w.finish(), true))
	if err != nil || !bytes.Equal(got, []byte{'A', 0xDE, 0xAD, 0xBE, 0xEF, 'Z'}) {
		t.Errorf("unencoded run = %x, %v", got, err)
	}
}

// Distances in the wide match rows reach far back into the history. The
// history spans calls, which is what a real channel relies on.
func TestTheHistorySpansCallsAndReachesFar(t *testing.T) {
	d := NewDecompressor()
	rng := rand.New(rand.NewSource(1))
	far := make([]byte, 40000)
	rng.Read(far)
	// Fed in raw chunks under the per-segment limit.
	for off := 0; off < len(far); off += 30000 {
		end := min(off+30000, len(far))
		if _, err := d.Decompress(single(far[off:end], false)); err != nil {
			t.Fatal(err)
		}
	}
	var w bitWriter
	w.match(len(far), 64) // the first 64 bytes, 40000 back — a 15-bit-row distance
	got, err := d.Decompress(single(w.finish(), true))
	if err != nil || !bytes.Equal(got, far[:64]) {
		t.Errorf("far reference = %x..., %v", got[:min(8, len(got))], err)
	}
}

func TestMultipartSegmentsConcatenate(t *testing.T) {
	var w bitWriter
	for _, b := range []byte("second") {
		w.literal(b)
	}
	parts := [][]byte{
		append([]byte{comprTypeRDP8}, []byte("first-")...),
		append([]byte{comprTypeRDP8 | packetCompressed}, w.finish()...),
	}
	in := []byte{segmentedMultipart}
	in = binary.LittleEndian.AppendUint16(in, uint16(len(parts)))
	in = binary.LittleEndian.AppendUint32(in, uint32(len("first-second")))
	for _, p := range parts {
		in = binary.LittleEndian.AppendUint32(in, uint32(len(p)))
		in = append(in, p...)
	}
	got, err := NewDecompressor().Decompress(in)
	if err != nil || string(got) != "first-second" {
		t.Errorf("multipart = %q, %v", got, err)
	}
}

// Padding bits are not data. A decoder that read them would emit phantom
// literals at the end of every segment whose length is not a multiple of 8.
func TestPaddingIsNotDecoded(t *testing.T) {
	var w bitWriter
	w.literal(0x00) // 5 bits; the padding byte will say 3
	got, err := NewDecompressor().Decompress(single(w.finish(), true))
	if err != nil || !bytes.Equal(got, []byte{0x00}) {
		t.Errorf("one short literal decoded to %x, %v", got, err)
	}
}

// --- hostile input ---

// The stream comes off the network. Nothing in it may panic the gateway or
// allocate without bound, and every failure must say it was ZGFX.
func TestMalformedStreamsFailCleanly(t *testing.T) {
	var reachBack bitWriter
	reachBack.match(50, 3) // 50 back into an empty history
	cases := map[string][]byte{
		"empty":               {},
		"unknown descriptor":  {0x77, 0x04},
		"empty single":        {segmentedSingle},
		"wrong compressor":    {segmentedSingle, 0x01, 'x'},
		"no padding byte":     {segmentedSingle, comprTypeRDP8 | packetCompressed},
		"padding over 7":      {segmentedSingle, comprTypeRDP8 | packetCompressed, 0xFF, 9},
		"reach before start":  single(reachBack.finish(), true),
		"short multipart":     {segmentedMultipart, 1, 0},
		"multipart overclaim": {segmentedMultipart, 1, 0, 0xFF, 0xFF, 0xFF, 0x7F},
		"segment overclaim":   {segmentedMultipart, 1, 0, 1, 0, 0, 0, 0xFF, 0xFF, 0, 0},
	}
	for name, in := range cases {
		_, err := NewDecompressor().Decompress(in)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if !errors.Is(err, ErrZGFX) {
			t.Errorf("%s: error %v does not wrap ErrZGFX", name, err)
		}
	}
	// And random garbage never panics.
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 2000; i++ {
		b := make([]byte, rng.Intn(64)+2)
		rng.Read(b)
		b[0] = segmentedSingle
		b[1] = comprTypeRDP8 | packetCompressed
		_, _ = NewDecompressor().Decompress(b)
	}
}

func firstDiff(a, b []byte) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}
