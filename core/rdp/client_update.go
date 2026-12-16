// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"encoding/binary"
	"fmt"
	"io"
)

// bitmapFlagCompression is the BITMAP_COMPRESSION bit in TS_BITMAP_DATA.flags.
const bitmapFlagCompression = 0x0001

// Fast-path output update codes (MS-RDPBCGR 2.2.9.1.2.1).
const (
	fastPathUpdateBitmap = 0x1

	// fragmentation field (updateHeader bits 4-5).
	fpFragmentSingle = 0x0
	fpFragmentLast   = 0x1
	fpFragmentFirst  = 0x2
	fpFragmentNext   = 0x3

	// compression field (updateHeader bits 6-7).
	fpCompressionUsed = 0x2
)

// ReadUpdate blocks until the target sends a Bitmap Update (slow-path or
// fast-path), then returns the decoded rectangles (RGB565, the on-wire
// bottom-up order — the same orientation the front-end SendBitmap expects, so
// frames pass straight through). Non-bitmap updates (palette/pointer/orders/
// etc.) are skipped. It returns ErrClientGone when the target disconnects.
func (c *Client) ReadUpdate() ([]BitmapRect, error) {
	for {
		// Finished graphics-pipeline frames first: they are complete pictures,
		// including any that finished during the handshake before anyone was
		// reading.
		if c.gfx != nil {
			if c.refreshWanted.Swap(false) {
				c.gfx.refreshAll()
			}
			if rects := c.gfx.takeReady(); len(rects) > 0 {
				return rects, nil
			}
		}
		fastPath, payload, fpData, err := c.readFrame()
		if err != nil {
			c.debug("rdp client read ended", "error", err.Error())
			return nil, ErrClientGone
		}

		if fastPath {
			rects, perr := c.parseFastPathUpdates(fpData)
			if perr != nil {
				c.debug("rdp client fast-path decode failed", "error", perr.Error())
				continue
			}
			if len(rects) > 0 {
				return rects, nil
			}
			continue
		}

		if len(payload) > 0 && mcsType(payload[0]) == mcsDisconnectUltimatum {
			c.debug("rdp client disconnect ultimatum")
			return nil, ErrClientGone
		}
		chID, data, err := parseSendData(payload)
		if err != nil {
			c.debug("rdp client non-send-data pdu", "mcs_type", mcsType(payload[0]), "len", len(payload))
			continue
		}
		if name, ok := c.vcByID[chID]; ok {
			if c.answerOwnChannel(name, data) {
				if c.gfx != nil {
					if c.refreshWanted.Swap(false) {
						c.gfx.refreshAll()
					}
					if rects := c.gfx.takeReady(); len(rects) > 0 {
						return rects, nil
					}
				}
				continue
			}
			continue // a channel this client does not serve
		}
		pduType, body, ok := parseShareControl(data)
		if !ok {
			c.debug("rdp client non-share pdu", "len", len(data))
			continue
		}
		if pduType == pduTypeDeactivateAll {
			c.debug("rdp client deactivate-all (reactivation incoming)")
			continue
		}
		if pduType == pduTypeDemandActive {
			// Server reactivates after auto-logon: re-run the capability exchange.
			if err := c.reactivate(body); err != nil {
				c.debug("rdp client reactivation failed", "error", err.Error())
				return nil, ErrClientGone
			}
			continue
		}
		if pduType != pduTypeData {
			c.debug("rdp client share pdu", "pdu_type", pduType)
			continue
		}
		t2 := shareDataType2(body)
		if t2 == pduType2ErrorInfo && len(body) >= 16 {
			code := binary.LittleEndian.Uint32(body[12:16])
			c.debug("rdp client error info pdu", "error_code", code)
			if code != 0 {
				c.errorInfo.Store(code)
			}
			continue
		}
		if t2 == pduType2SaveSessionInfo {
			// Logon succeeded; ask the now-active session to paint the desktop.
			c.debug("rdp client save session info (logon) — requesting repaint")
			_ = c.sendShare(refreshRectPDU(c.shareID, c.userChannelID, c.width, c.height))
			continue
		}
		if t2 != pduType2Update {
			c.debug("rdp client data pdu", "pdu_type2", t2)
			continue
		}
		var updateType uint16
		if len(body) >= 14 {
			updateType = binary.LittleEndian.Uint16(body[12:14])
		}
		c.debug("rdp client update pdu", "update_type", updateType)
		rects, err := c.parseBitmapUpdate(body)
		if err != nil {
			c.debug("rdp client bitmap decode failed", "error", err)
			continue
		}
		if len(rects) > 0 {
			return rects, nil
		}
	}
}

// readFrame reads one wire frame from the target. RDP multiplexes two framings
// on the same stream: slow-path TPKT (first byte == 3) carrying MCS PDUs, and
// fast-path output (first byte's low 2 bits == 0). It returns either the MCS
// payload (slow-path) or the fast-path update bytes.
func (c *Client) readFrame() (fastPath bool, mcs []byte, fpData []byte, err error) {
	var first [1]byte
	if _, err = io.ReadFull(c.transport, first[:]); err != nil {
		return false, nil, nil, err
	}

	if first[0] == tpktVersion {
		var rest [3]byte // reserved(1) + length(2)
		if _, err = io.ReadFull(c.transport, rest[:]); err != nil {
			return false, nil, nil, err
		}
		total := int(binary.BigEndian.Uint16(rest[1:3]))
		if total < tpktHeaderLen {
			return false, nil, nil, fmt.Errorf("rdp: short TPKT length %d", total)
		}
		payload := make([]byte, total-tpktHeaderLen)
		if _, err = io.ReadFull(c.transport, payload); err != nil {
			return false, nil, nil, err
		}
		m, e := parseX224Data(payload)
		if e != nil {
			return false, nil, nil, e
		}
		return false, m, nil, nil
	}

	// Fast-path output PDU. first[0] is fpOutputHeader: action (bits 0-1, == 0
	// here), flags (bits 6-7). Under TLS there is no FIPS info; a data signature
	// is only present if a secure-checksum/encryption flag is set.
	flags := first[0] >> 6
	var lb [1]byte
	if _, err = io.ReadFull(c.transport, lb[:]); err != nil {
		return false, nil, nil, err
	}
	headerLen := 2
	total := int(lb[0])
	if lb[0]&0x80 != 0 {
		var lb2 [1]byte
		if _, err = io.ReadFull(c.transport, lb2[:]); err != nil {
			return false, nil, nil, err
		}
		total = int(lb[0]&0x7f)<<8 | int(lb2[0])
		headerLen = 3
	}
	if total < headerLen {
		return false, nil, nil, fmt.Errorf("rdp: short fast-path length %d", total)
	}
	rest := make([]byte, total-headerLen)
	if _, err = io.ReadFull(c.transport, rest); err != nil {
		return false, nil, nil, err
	}
	if flags != 0 && len(rest) >= 8 {
		rest = rest[8:] // drop dataSignature (not expected under TLS)
	}
	return true, nil, rest, nil
}

// parseFastPathUpdates walks the TS_FP_UPDATE entries in a fast-path output PDU
// and returns the bitmap rectangles, reassembling fragmented updates.
func (c *Client) parseFastPathUpdates(p []byte) ([]BitmapRect, error) {
	var rects []BitmapRect
	for len(p) >= 3 {
		updateHeader := p[0]
		updateCode := updateHeader & 0x0F
		fragmentation := (updateHeader >> 4) & 0x03
		compression := (updateHeader >> 6) & 0x03
		idx := 1
		if compression == fpCompressionUsed {
			if len(p) < idx+1 {
				break
			}
			idx++ // compressionFlags (bulk MPPC — not negotiated, so skip)
		}
		if len(p) < idx+2 {
			break
		}
		size := int(binary.LittleEndian.Uint16(p[idx : idx+2]))
		idx += 2
		if len(p) < idx+size {
			break
		}
		updateData := p[idx : idx+size]
		p = p[idx+size:]

		var full []byte
		switch fragmentation {
		case fpFragmentSingle:
			full = updateData
		case fpFragmentFirst:
			c.fragBuf = append(c.fragBuf[:0], updateData...)
			continue
		case fpFragmentNext:
			c.fragBuf = append(c.fragBuf, updateData...)
			continue
		case fpFragmentLast:
			c.fragBuf = append(c.fragBuf, updateData...)
			full = c.fragBuf
		}

		switch updateCode {
		case fastPathUpdateBitmap:
			// Fast-path bitmap updateData is [updateType][numberRectangles][rects]
			// — the same layout as the slow-path body after the Share Data Header.
			r, err := c.parseBitmapUpdateData(full)
			if err != nil {
				return rects, err
			}
			rects = append(rects, r...)
		case fastPathUpdateSurfaceCmds:
			r, err := c.parseSurfaceCommands(full)
			if err != nil {
				// A stream we cannot walk is not a reason to drop the session:
				// the target keeps sending, and the next frame may parse. It IS a
				// reason to say so, because silent loss here is a frozen screen.
				c.debug("rdp client: surface commands unparsed", "error", err.Error())
			}
			rects = append(rects, r...)
		}
	}
	return rects, nil
}

// maxBitmapDimension bounds a single bitmap rectangle's width/height. Real RDP
// updates never exceed the desktop size; rejecting larger values prevents a
// misaligned/garbage stream from triggering a huge rleDecompress allocation.
const maxBitmapDimension = 8192

// parseBitmapUpdate decodes a slow-path PDUTYPE2_UPDATE body (Share Data Header,
// then the bitmap update data) into bitmap rectangles.
func (c *Client) parseBitmapUpdate(body []byte) ([]BitmapRect, error) {
	if len(body) < 12 {
		return nil, errTruncated
	}
	return c.parseBitmapUpdateData(body[12:]) // skip Share Data Header
}

// parseBitmapUpdateData decodes [updateType(2)][numberRectangles(2)][rects], the
// payload shared by slow-path (after the Share Data Header) and fast-path (the
// raw update data) bitmap updates.
func (c *Client) parseBitmapUpdateData(p []byte) ([]BitmapRect, error) {
	if len(p) < 4 {
		return nil, errTruncated
	}
	if binary.LittleEndian.Uint16(p[0:2]) != updateTypeBitmap {
		return nil, nil
	}
	return c.decodeBitmapRects(p[2:]) // skip updateType
}

// decodeBitmapRects decodes [numberRectangles(2)][TS_BITMAP_DATA...], the
// payload shared by slow-path (after updateType) and fast-path (directly)
// bitmap updates. Tiles are forwarded at whatever depth this connection asked
// the target for, and headerless compressed data (we advertise
// NO_BITMAP_COMPRESSION_HDR).
func (c *Client) decodeBitmapRects(p []byte) ([]BitmapRect, error) {
	if len(p) < 2 {
		return nil, errTruncated
	}
	num := int(binary.LittleEndian.Uint16(p[0:2]))
	p = p[2:]

	var rects []BitmapRect
	for r := 0; r < num; r++ {
		if len(p) < 18 {
			break
		}
		destLeft := int(binary.LittleEndian.Uint16(p[0:2]))
		destTop := int(binary.LittleEndian.Uint16(p[2:4]))
		width := int(binary.LittleEndian.Uint16(p[8:10]))
		height := int(binary.LittleEndian.Uint16(p[10:12]))
		bpp := binary.LittleEndian.Uint16(p[12:14])
		flags := binary.LittleEndian.Uint16(p[14:16])
		blen := int(binary.LittleEndian.Uint16(p[16:18]))
		if len(p) < 18+blen {
			break
		}
		raw := p[18 : 18+blen]
		p = p[18+blen:]

		// Guard against a misaligned/garbage stream: bogus geometry would make
		// rleDecompress allocate enormous buffers. Stop parsing this PDU.
		if width <= 0 || height <= 0 || width > maxBitmapDimension || height > maxBitmapDimension {
			return rects, fmt.Errorf("rdp: bogus bitmap geometry %dx%d", width, height)
		}
		// Only a depth this gateway cannot label is refused; see acceptsDepth.
		// Dropping SILENTLY is how a blank screen gets no explanation, so the
		// refusal is said once.
		if !c.acceptsDepth(bpp) {
			if !c.depthDropLogged && c.log != nil {
				c.depthDropLogged = true
				head := raw
				if len(head) > 8 {
					head = head[:8]
				}
				c.log.Info("rdp client: dropping target tiles at a colour depth this gateway cannot carry",
					"got", bpp, "requested", c.colorDepth, "flags", fmt.Sprintf("%#04x", flags),
					"w", width, "h", height, "len", len(raw), "head", fmt.Sprintf("%x", head))
			}
			continue
		}
		// Said once when the target chose a depth other than the one asked for:
		// that is the target's right, and it explains why a session configured
		// for true colour is not in true colour.
		if bpp != c.colorDepth && !c.depthNoteLogged && c.log != nil {
			c.depthNoteLogged = true
			c.log.Info("rdp client: target is rendering at its own colour depth",
				"got", bpp, "requested", c.colorDepth)
		}

		// Forward the tile as-is: compressed tiles keep their RLE stream (the
		// relay re-sends it to the front without a decompress+recompress), raw
		// tiles carry their pixels. raw aliases the read buffer, so copy it.
		// 32bpp arrives when the graphics pipeline was asked for and the
		// target does not have it (see planar.go). It is converted here to the
		// raw 24bpp the rest of the gateway forwards and records, so nothing
		// downstream has to know a fallback happened.
		if bpp == 32 {
			var bgr []byte
			if flags&bitmapFlagCompression != 0 {
				var perr error
				if bgr, perr = decodePlanar32(raw, width, height); perr != nil {
					if !c.planarErrLogged && c.log != nil {
						c.planarErrLogged = true
						c.log.Info("rdp client: dropping 32bpp target tiles it cannot decode", "error", perr.Error())
					}
					continue
				}
			} else {
				if len(raw) < width*height*4 {
					continue
				}
				bgr = make([]byte, width*height*3)
				for i := 0; i < width*height; i++ {
					bgr[i*3], bgr[i*3+1], bgr[i*3+2] = raw[i*4], raw[i*4+1], raw[i*4+2]
				}
			}
			rects = append(rects, BitmapRect{X: destLeft, Y: destTop, W: width, H: height, Data: bgr, BPP: 24})
			continue
		}
		rects = append(rects, BitmapRect{
			X: destLeft, Y: destTop, W: width, H: height,
			Data:       append([]byte(nil), raw...),
			Compressed: flags&bitmapFlagCompression != 0,
			BPP:        int(bpp),
		})
	}
	return rects, nil
}

// parseSurfaceCommands turns a target's SET_SURFACE_BITS commands into
// rectangles carrying the codec payload untouched.
//
// Tiles are only accepted for the codec this connection negotiated. A target
// that sends some other codec id is sending something we never agreed to
// forward, and passing it on would name a codec the operator's client did not
// agree to either — two wrong assumptions producing one blank screen.
func (c *Client) parseSurfaceCommands(data []byte) ([]BitmapRect, error) {
	stream, err := parseSurfaceCommandStream(data)
	// THE TARGET SAYS WHERE ITS PICTURE ENDS, and the gateway used to throw
	// that away. Recorded here so the tab can forward a whole frame at once
	// instead of a fragment per PDU (see noteFrameMarkers).
	c.noteFrameMarkers(stream.FrameBegins, stream.FrameEnds)
	out := make([]BitmapRect, 0, len(stream.Bits))
	for _, cmd := range stream.Bits {
		if c.rfxCodecID == 0 || cmd.CodecID != c.rfxCodecID {
			// AT INFO, ONCE. Dropping tiles is how a negotiated codec turns
			// into a blank screen, and a blank screen with only a debug line
			// behind it is the hardest failure in this whole path to diagnose.
			// Once per connection, because a frame is many tiles.
			if !c.rfxDropLogged && c.log != nil {
				c.rfxDropLogged = true
				c.log.Info("rdp client: dropping surface tiles with an unexpected codec id",
					"got", cmd.CodecID, "expected", c.rfxCodecID)
			}
			continue
		}
		x, y, w, h := cmd.Rect()
		if w <= 0 || h <= 0 || w > maxBitmapDimension || h > maxBitmapDimension {
			c.debug("rdp client: dropping a surface tile with an impossible rect", "w", w, "h", h)
			continue
		}
		out = append(out, BitmapRect{
			X: x, Y: y, W: w, H: h,
			Data:    cmd.Data,
			CodecID: cmd.CodecID,
		})
	}
	return out, err
}
