// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package egfx

// RLGR — ADAPTIVE RUN-LENGTH / GOLOMB-RICE (MS-RDPRFX 3.1.8.1.7.1)
//
// Two modes alternate on the parameter k: while k > 0 the coder is in
// run-length mode (runs of zero coefficients, then one non-zero value); when k
// reaches 0 it switches to Golomb-Rice mode (values coded directly). Both k and
// the magnitude parameter kr adapt after every symbol, so a decoder that drifts
// by a single update reads every later coefficient wrong — the parameter
// updates below follow the specification's order exactly for that reason.
//
// RLGR1 codes one value per GR symbol; RLGR3 codes two, split by a bit count.

const (
	rlgrKPMax = 80
	rlgrLSGR  = 3
	rlgrUpGR  = 4
	rlgrDnGR  = 6
	rlgrUqGR  = 3
	rlgrDqGR  = 3
)

type rlgrBits struct {
	b   []byte
	pos int // bit position
}

func (r *rlgrBits) left() int { return len(r.b)*8 - r.pos }

func (r *rlgrBits) bit() uint32 {
	v := uint32(r.b[r.pos>>3]>>(7-uint(r.pos&7))) & 1
	r.pos++
	return v
}

func (r *rlgrBits) read(n int) uint32 {
	var v uint32
	for i := 0; i < n; i++ {
		v = v<<1 | r.bit()
	}
	return v
}

// count consumes a run of bits equal to want and returns its length, stopping
// at the first other bit (which it does NOT consume).
func (r *rlgrBits) count(want uint32) int {
	n := 0
	for r.left() > 0 {
		if uint32(r.b[r.pos>>3]>>(7-uint(r.pos&7)))&1 != want {
			break
		}
		r.pos++
		n++
	}
	return n
}

// rlgrDecode fills out from src. Anything the stream does not cover is zero.
func rlgrDecode(mode byte, src []byte, out []int16) {
	for i := range out {
		out[i] = 0
	}
	r := rlgrBits{b: src}
	k, kp := 1, 1<<rlgrLSGR
	kr, krp := 1, 1<<rlgrLSGR
	o := 0

	// grCode reads one Golomb-Rice code with parameter kr and adapts kr. The
	// unary prefix is a run of 1s ended by a 0.
	grCode := func() (uint32, bool) {
		vk := r.count(1)
		if r.left() < 1 {
			return 0, false
		}
		r.pos++ // the terminating 0
		if r.left() < kr {
			return 0, false
		}
		code := r.read(kr) | uint32(vk)<<uint(kr)
		switch {
		case vk == 0:
			krp = max(krp-2, 0)
			kr = krp >> rlgrLSGR
		case vk != 1:
			krp = min(krp+vk, rlgrKPMax)
			kr = krp >> rlgrLSGR
		}
		return code, true
	}

	for r.left() > 0 && o < len(out) {
		if k > 0 {
			// RUN-LENGTH MODE: each leading 0 is a full run of 2^k zeros, and
			// k grows as it goes.
			run := 0
			vk := r.count(0)
			if r.left() < 1 {
				break
			}
			r.pos++ // the terminating 1
			for ; vk > 0; vk-- {
				run += 1 << uint(k)
				kp = min(kp+rlgrUpGR, rlgrKPMax)
				k = kp >> rlgrLSGR
			}
			if r.left() < k {
				break
			}
			run += int(r.read(k))
			if r.left() < 1 {
				break
			}
			sign := r.bit()
			code, ok := grCode()
			if !ok {
				break
			}
			kp = max(kp-rlgrDnGR, 0)
			k = kp >> rlgrLSGR
			mag := int16(code + 1)
			if sign == 1 {
				mag = -mag
			}
			for ; run > 0 && o < len(out); run-- {
				out[o] = 0
				o++
			}
			if o < len(out) {
				out[o] = mag
				o++
			}
			continue
		}

		// GOLOMB-RICE MODE.
		code, ok := grCode()
		if !ok {
			break
		}
		if mode == rlgr1 {
			if code == 0 {
				kp = min(kp+rlgrUqGR, rlgrKPMax)
				k = kp >> rlgrLSGR
				out[o] = 0
			} else {
				kp = max(kp-rlgrDqGR, 0)
				k = kp >> rlgrLSGR
				out[o] = unzigzag(code)
			}
			o++
			continue
		}
		// RLGR3: two values, the first in nIdx bits where nIdx is the bit
		// length of code.
		nIdx := 0
		for c := code; c > 0; c >>= 1 {
			nIdx++
		}
		if r.left() < nIdx {
			break
		}
		val1 := r.read(nIdx)
		val2 := code - val1
		switch {
		case val1 != 0 && val2 != 0:
			kp = max(kp-2*rlgrDqGR, 0)
			k = kp >> rlgrLSGR
		case val1 == 0 && val2 == 0:
			kp = min(kp+2*rlgrUqGR, rlgrKPMax)
			k = kp >> rlgrLSGR
		}
		out[o] = unzigzag(val1)
		o++
		if o < len(out) {
			out[o] = unzigzag(val2)
			o++
		}
	}
}

// unzigzag maps code = 2*|v| - (v<0) back to v.
func unzigzag(code uint32) int16 {
	if code&1 == 1 {
		return -int16((code + 1) >> 1)
	}
	return int16(code >> 1)
}

// INVERSE DWT — three levels of the 5/3 (LeGall) wavelet, innermost first.
//
// Each level's four sub-bands sit in the buffer as HL, LH, HH, LL; the result
// of one level becomes the LL band of the next, which is why the levels are
// decoded at offsets 3840 (8x8 bands), 3072 (16x16) and 0 (32x32).
func idwt(b *[tilePixels]int16, tmp *[tilePixels]int16) {
	idwtLevel(b[3840:], tmp[:], 8)
	idwtLevel(b[3072:], tmp[:], 16)
	idwtLevel(b[0:], tmp[:], 32)
}

func idwtLevel(buf, tmp []int16, w int) {
	total := w << 1
	hl := buf[0 : w*w]
	lh := buf[w*w : 2*w*w]
	hh := buf[2*w*w : 3*w*w]
	ll := buf[3*w*w : 4*w*w]
	lDst := tmp[0 : w*total]
	hDst := tmp[w*total : 2*w*total]
	idwtHoriz(ll, hl, lDst, w)
	idwtHoriz(lh, hh, hDst, w)
	idwtVert(lDst, hDst, buf[:total*total], w)
}

// idwtHoriz reconstructs rows: l and h are w x w, dst is w rows of 2w.
func idwtHoriz(l, h, dst []int16, w int) {
	for y := 0; y < w; y++ {
		lr, hr, dr := l[y*w:], h[y*w:], dst[y*2*w:]
		for n := 0; n < w; n++ {
			hp := hr[n]
			if n > 0 {
				hp = hr[n-1]
			}
			dr[2*n] = lr[n] - ((hp + hr[n] + 1) >> 1)
		}
		for n := 0; n < w-1; n++ {
			dr[2*n+1] = (hr[n] << 1) + ((dr[2*n] + dr[2*n+2]) >> 1)
		}
		n := w - 1
		dr[2*n+1] = (hr[n] << 1) + dr[2*n]
	}
}

// idwtVert reconstructs columns: l and h are w rows of 2w, dst is 2w x 2w.
func idwtVert(l, h, dst []int16, w int) {
	total := w << 1
	// Even rows.
	for n := 0; n < w; n++ {
		for x := 0; x < total; x++ {
			hp := h[n*total+x]
			if n > 0 {
				hp = h[(n-1)*total+x]
			}
			dst[(2*n)*total+x] = l[n*total+x] - ((hp + h[n*total+x] + 1) >> 1)
		}
	}
	// Odd rows.
	for n := 0; n < w; n++ {
		for x := 0; x < total; x++ {
			below := dst[(2*n)*total+x] // the last row mirrors
			if n < w-1 {
				below = dst[(2*n+2)*total+x]
			}
			dst[(2*n+1)*total+x] = (h[n*total+x] << 1) + ((dst[(2*n)*total+x] + below) >> 1)
		}
	}
}
