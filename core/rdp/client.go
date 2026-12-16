// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

import (
	"context"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync/atomic"
	"time"
)

// Client is the RDP-client side used by the relay to connect to a backend
// Windows target. It is the mirror of the server Conn/Session: it negotiates
// security (plain TLS or Hybrid/CredSSP-NLA, whichever the target requires),
// runs CredSSP authentication when the target selects Hybrid, then completes
// the MCS/GCC/capability handshake to "active" and exchanges bitmap updates
// (in) and input events (out).
type Client struct {
	transport     net.Conn
	userChannelID uint16
	ioChannelID   uint16
	shareID       uint32
	channelIDs    []uint16
	width, height int
	log           *slog.Logger
	fragBuf       []byte        // fast-path output fragment reassembly buffer
	rtt           time.Duration // TCP round-trip to the target, sampled at dial

	vcByName map[string]uint16 // static virtual channel name -> id
	vcByID   map[uint16]string // id -> name
	channels []string          // static virtual channels this connection requested

	// clip answers the clipboard channel (clipboard.go).
	clip *clipClient
	// errorInfo is the last Set Error Info PDU code: why the server ends
	// the session (see ErrorInfo).
	errorInfo atomic.Uint32
	// ident is what the Client Core Data says about this client.
	ident clientIdent

	selectedProto Protocol // security protocol the target chose (SSL or Hybrid)

	// codec is what we ASKED for; rfxCodecID is what the target agreed to call
	// RemoteFX, and is 0 when it offered none. The pair is the whole negotiation
	// result: tiles only flow when both are set.
	codec           Codec
	rfxDropLogged   bool // the codec-mismatch drop has been reported once
	colorDepth      uint16
	depthDropLogged bool // a tile at an unusable depth has been reported once
	depthNoteLogged bool // the target choosing its own depth has been reported once
	planarErrLogged bool // an undecodable 32bpp tile has been reported once
	// dvc answers the target's drdynvc traffic (see dvc_client.go). Without it
	// the transport was joined and then ignored, leaving the server's graphics
	// pipeline decision hanging.
	dvc dvcClient
	// gfx is the graphics pipeline, nil unless ClientConfig.Graphics asked for
	// it and the target opened the channel.
	gfx       *gfxClient
	wantGraph bool
	// forwardRFX: see ClientConfig.ForwardRemoteFX.
	forwardRFX bool
	// refreshWanted is raised by Refresh on another goroutine and acted on by
	// the reader, which owns the graphics state.
	refreshWanted atomic.Bool
	// frameMarkers counts the frame boundaries the target has sent, and
	// frameEnded says one closed during the update just parsed. A target that
	// sends none leaves both at zero, and the tab keeps its old behaviour.
	frameMarkers int64
	frameEnded   bool
	rfxCodecID   byte
}

// RemoteFXActive reports whether the target agreed to send RemoteFX. The relay
// asks before it offers the same to the operator's client: forwarding tiles
// nobody is sending is how a blank screen happens.
func (c *Client) RemoteFXActive() bool {
	return c.codec.WantsRemoteFX() && c.rfxCodecID != 0
}

// RFXCodecID is the number the TARGET assigned to RemoteFX, which is the id its
// Surface Bits commands carry.
func (c *Client) RFXCodecID() byte { return c.rfxCodecID }

// channelsFor returns the static virtual channels a connection requests:
// the clipboard always, and the dynamic-channel transport when the graphics
// pipeline is wanted (it runs on a dynamic channel).
func channelsFor(graphics bool) []string {
	ch := []string{"cliprdr"}
	if graphics {
		ch = append(ch, "drdynvc")
	}
	return ch
}

// channelOptions mirrors mstsc's cliprdr CHANNEL_DEF options.
const channelOptions = 0xC0A00000

// channelOptionsFor returns the CHANNEL_DEF options a real mstsc sends for a given
// static virtual channel. Device redirection (rdpdr) is announced WITHOUT ENCRYPT_RDP
// or SHOW_PROTOCOL — only INITIALIZED|COMPRESS_RDP — unlike clipboard; some Windows
// targets treat the rdpdr channel's flags more strictly than cliprdr's, so mirroring
// mstsc exactly avoids the target silently declining device redirection on it.
func channelOptionsFor(name string) uint32 {
	switch name {
	case "rdpdr":
		return 0x80800000 // INITIALIZED | COMPRESS_RDP
	case "rdpsnd":
		return 0xC0000000 // INITIALIZED | ENCRYPT_RDP
	case "drdynvc":
		return 0xC0800000 // INITIALIZED | ENCRYPT_RDP | COMPRESS_RDP
	default:
		return channelOptions // cliprdr: INITIALIZED|ENCRYPT_RDP|COMPRESS_RDP|SHOW_PROTOCOL
	}
}

// Refresh asks the target to repaint the whole screen — used when a backgrounded
// relay tab becomes active again (its dropped updates must be re-sent).
func (c *Client) Refresh() error {
	// Called from the relay's control goroutine while ReadUpdate runs on the
	// reader's. The graphics state belongs to the READER alone — touching the
	// surfaces from here would race the decoder writing them — so this only
	// raises a flag, and the reader repaints the whole held picture the next
	// time it runs (see ReadUpdate).
	//
	// The Refresh Rect still goes to the target in both modes: under the
	// pipeline it is what wakes a reader that is blocked on an idle target.
	if c.wantGraph {
		c.refreshWanted.Store(true)
	}
	return c.sendShare(refreshRectPDU(c.shareID, c.userChannelID, c.width, c.height))
}

// SetClipboardText offers text copied on this computer to the remote desktop.
// Safe to call from any goroutine; before the server's clipboard is ready the
// text is kept and offered then.
func (c *Client) SetClipboardText(text string) error {
	return c.clip.setText(text)
}

// ErrorInfo returns the last error code the server announced (Set Error Info
// PDU, MS-RDPBCGR 2.2.5.1.1), or 0. After ReadUpdate failed it usually says
// why the session ended; see ErrorInfoText.
func (c *Client) ErrorInfo() uint32 { return c.errorInfo.Load() }

// writeChannelPDU sends one virtual channel PDU, split into chunks.
func (c *Client) writeChannelPDU(name string, pdu []byte) error {
	for _, chunk := range channelChunks(pdu, channelChunkLen) {
		if err := c.WriteChannel(name, chunk); err != nil {
			return err
		}
	}
	return nil
}

// WriteChannel sends raw virtual-channel data to the target on the named channel.
func (c *Client) WriteChannel(name string, data []byte) error {
	id, ok := c.vcByName[name]
	if !ok {
		return fmt.Errorf("rdp client: unknown channel %q", name)
	}
	return c.writeMCS(buildSendDataRequest(c.userChannelID, id, data))
}

// ClientConfig configures a target connection.
type ClientConfig struct {
	Addr      string
	Username  string
	Password  string
	Domain    string
	Width     int
	Height    int
	TLSConfig *tls.Config
	Timeout   time.Duration
	Log       *slog.Logger
	// KeyboardLayout is the Windows keyboard layout id (KLID) the session
	// should use, e.g. 0x0409 (US) or 0x041F (Turkish Q). Zero means US.
	KeyboardLayout uint32
	// ClientName is the computer name the server shows for this client
	// (at most 15 characters are sent).
	ClientName string
	// OnClipboard receives text copied on the remote desktop. It runs on
	// the goroutine that calls ReadUpdate. Nil turns that direction off.
	OnClipboard func(text string)
	// Codec selects how pixels are carried (see codec.go). Empty is CodecRLE,
	// which is what this client always did.
	Codec Codec
	// Graphics enables the RDP 8 graphics pipeline (MS-RDPEGFX) on this
	// connection: the target sends whole frames instead of trickling legacy
	// bitmap tiles.
	Graphics bool
	// ForwardRemoteFX hands the target's RemoteFX messages over as codec
	// rectangles (with their plain Pixels) instead of decoded bitmaps. Only
	// for an operator whose own connection runs the graphics pipeline.
	ForwardRemoteFX bool
	// ColorDepth is what this client asks the TARGET to render at: 16 (the
	// default) or 24.
	//
	// It is separate from what the gateway sends its own drawn surfaces at,
	// because the consequence differs. Asking a target for 24 means its tiles
	// arrive as 24bpp RLE and are forwarded untouched — and DecodeBitmapRect,
	// which session recording uses, only understands 16. The caller is
	// responsible for not combining the two; see relay.targetDepth.
	ColorDepth int
	// PerfFlags is the Client Info PDU's performanceFlags: what the target is
	// asked NOT to draw (see perf.go). Zero means "draw everything", which is
	// what this client sent before the field existed, so callers that do not set
	// it get PerfDefault instead — the point of the field is that nobody should
	// be paying for full window drag by accident.
	PerfFlags uint32
}

func (c *Client) debug(msg string, args ...any) {
	if c.log != nil {
		c.log.Debug(msg, args...)
	}
}

func (c *Client) writeMCS(data []byte) error {
	buf := make([]byte, 0, len(x224DataHeader)+len(data))
	buf = append(buf, x224DataHeader...)
	buf = append(buf, data...)
	return writeTPKT(c.transport, buf)
}

func (c *Client) readMCS() ([]byte, error) {
	payload, err := readTPKT(c.transport)
	if err != nil {
		return nil, err
	}
	return parseX224Data(payload)
}

func (c *Client) sendShare(pdu []byte) error {
	return c.writeMCS(buildSendDataRequest(c.userChannelID, c.ioChannelID, pdu))
}

// noteFrameMarkers records the frame boundaries seen in one update.
func (c *Client) noteFrameMarkers(begins, ends int) {
	if begins == 0 && ends == 0 {
		return
	}
	first := c.frameMarkers == 0
	c.frameMarkers += int64(begins + ends)
	if ends > 0 {
		c.frameEnded = true
	}
	if first && c.log != nil {
		// Said once, because whether a target delimits its frames decides how
		// this session is forwarded, and the answer is not knowable anywhere
		// else.
		c.log.Info("rdp client: target delimits frames", "begins", begins, "ends", ends)
	}
}

// acceptsDepth reports whether a tile at this depth can be forwarded.
//
// IT ASKS WHAT THIS GATEWAY CAN CARRY, NOT WHAT IT REQUESTED. Keying it on the
// request turned a quality setting into a blank screen: the gateway asked a
// target for 24, the target kept sending 16 — which it is entitled to do — and
// every tile was dropped. A target that declines the depth must degrade to the
// one it chose, not to nothing.
//
// Each tile is self-describing (TS_BITMAP_DATA carries its own bitsPerPixel),
// so forwarding it labelled with the depth it ARRIVED at is always right. Only
// a depth this gateway cannot label at all is refused.
func (c *Client) acceptsDepth(bpp uint16) bool {
	return bpp == 15 || bpp == 16 || bpp == 24 || bpp == 32
}

// answerOwnChannel handles a virtual channel this client answers itself rather
// than relaying, and reports whether it did. drdynvc is one: its data is never
// relayed (the operator's client has its own dynamic channels with the
// gateway), so the only correct behaviour is to answer it here.
//
// Called from the handshake loop as well as from ReadUpdate, because Windows
// sends the Capabilities Request during connection finalization — before the
// relay has a handler — and that is exactly the message that must not go
// unanswered.
func (c *Client) answerOwnChannel(name string, data []byte) bool {
	if name == "cliprdr" {
		c.clip.handle(data)
		return true
	}
	if name != "drdynvc" {
		return false
	}
	c.dvc.acceptGfx = c.wantGraph && !gfxDeclineForProbe
	wasOpen := c.dvc.gfxOpen
	replies, gfx := c.dvc.handle(data)
	for _, reply := range replies {
		if err := c.WriteChannel("drdynvc", reply); err != nil {
			c.debug("rdp client: drdynvc reply failed", "error", err.Error())
			return true
		}
		c.logDVCReply(reply)
	}
	// The graphics channel just opened: the client speaks first.
	if !wasOpen && c.dvc.gfxOpen {
		c.gfx = newGfxClient(func(msg []byte) {
			if err := c.WriteChannel("drdynvc", c.dvc.gfxData(msg)); err != nil {
				c.debug("rdp client: graphics write failed", "error", err.Error())
			}
		})
		// The target's RemoteFX goes to the operator untouched when the
		// operator's own connection runs the graphics pipeline — the one path
		// a real mstsc accepts it on (see gfx_server.go).
		c.gfx.passRFX = c.forwardRFX
		if c.log != nil {
			c.log.Info("rdp client: opened the graphics pipeline channel",
				"remotefx_to_operator", c.gfx.passRFX)
		}
		c.gfx.start()
	}
	for _, msg := range gfx {
		if c.gfx != nil {
			c.gfx.receive(msg)
		}
	}
	return true
}

// logDVCReply says, once per item, what this client told the target.
func (c *Client) logDVCReply(reply []byte) {
	if c.log == nil || len(reply) < 9 {
		return
	}
	switch reply[8] >> 4 { // past the 8-byte CHANNEL_PDU_HEADER
	case dvcCmdCapabilities:
		c.log.Info("rdp client: answered the target's dynamic-channel capabilities")
	case dvcCmdCreate:
		if n := len(c.dvc.declined); n > 0 && !c.dvc.gfxJustOpened(reply) {
			// Each name is worth seeing once: it is the target saying which
			// subsystem was waiting on this client.
			c.log.Info("rdp client: declined a dynamic channel from the target",
				"channel", c.dvc.declined[n-1])
		}
	}
}

// GraphicsStats summarises the graphics pipeline on this connection for a
// diagnostic line, or "" when the pipeline is not in use.
func (c *Client) GraphicsStats() string {
	if c.gfx == nil {
		return ""
	}
	return c.gfx.stats()
}

// GraphicsSnapshot composites the graphics pipeline's surfaces into a BGRX
// desktop image — for the development probe, to LOOK at what was decoded.
func (c *Client) GraphicsSnapshot() (w, h int, pix []byte) {
	if c.gfx == nil {
		return 0, 0, nil
	}
	return c.gfx.snapshot()
}

// UsesFrameMarkers reports whether the target has ever delimited a frame. Until
// it has, nothing may be held back waiting for a boundary that is not coming.
func (c *Client) UsesFrameMarkers() bool { return c.frameMarkers > 0 }

// TakeFrameEnd reports whether a frame closed since it was last called, and
// clears the flag.
func (c *Client) TakeFrameEnd() bool {
	e := c.frameEnded
	c.frameEnded = false
	return e
}

// Width/Height report the negotiated desktop size.
func (c *Client) Width() int  { return c.width }
func (c *Client) Height() int { return c.height }

// RTT reports the round-trip latency to the target (sampled at the TCP dial — a
// stable estimate of network distance for the quality indicator).
func (c *Client) RTT() time.Duration { return c.rtt }

// Close terminates the target connection.
func (c *Client) Close() error {
	if c.transport != nil {
		return c.transport.Close()
	}
	return nil
}

// Dial connects to the target and completes the handshake to an active session.
//
// Security negotiation is progressive: it advertises plain TLS (RDP Security)
// FIRST, so a target that does not mandate NLA presents its own interactive
// Windows logon screen — the user reaches the desktop/login prompt without the
// gateway having to authenticate up front, and a wrong password is handled by
// the target (not a hard gateway failure). Only when the target explicitly
// refuses with HYBRID_REQUIRED_BY_SERVER does it reconnect and escalate to
// Hybrid/CredSSP (NLA), using the supplied credentials. This means NLA is used
// only where the target genuinely requires it — never forced on every server.
func Dial(ctx context.Context, cfg ClientConfig) (*Client, error) {
	if cfg.Width <= 0 {
		cfg.Width = 1024
	}
	if cfg.Height <= 0 {
		cfg.Height = 768
	}
	if cfg.PerfFlags == 0 {
		cfg.PerfFlags = PerfDefault
	}
	tlsConf := cfg.TLSConfig
	if tlsConf == nil {
		// Self-signed targets are expected, so chain verification stays off; the
		// cert is instead pinned by fingerprint (TOFU) via VerifyConnection when a
		// store is wired (always the case in production — see app.SetHostKeys).
		// #nosec G402 -- CA verification is intentionally replaced by TOFU pinning.
		tlsConf = &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}
	}

	c, err := dialWith(ctx, cfg, tlsConf, ProtocolSSL)
	var nf negFailure
	if errors.As(err, &nf) && nf.code == failHybridRequiredByServer {
		// Target mandates Network Level Authentication: reconnect advertising
		// Hybrid and run CredSSP with the provided credentials.
		if cfg.Log != nil {
			cfg.Log.Debug("rdp client: target requires NLA, escalating to Hybrid/CredSSP", "addr", cfg.Addr)
		}
		c, err = dialWith(ctx, cfg, tlsConf, ProtocolSSL|ProtocolHybrid)
	}
	if errors.As(err, &nf) && (nf.code == failSSLNotAllowedByServer || nf.code == failSSLCertNotOnServer) {
		err = fmt.Errorf("%w (%w)", ErrLegacySecurity, err)
	}
	return c, err
}

// ErrLegacySecurity means the server offers only Standard RDP Security, the
// pre-TLS encryption this client does not speak.
var ErrLegacySecurity = errors.New("rdp: the server offers only Standard RDP Security, without TLS")

// Security names the security protocol the server chose: "TLS", or "NLA"
// when the user was authenticated before the session started (CredSSP).
func (c *Client) Security() string {
	if c.selectedProto == ProtocolHybrid {
		return "NLA"
	}
	return "TLS"
}

// dialWith performs one full connect attempt advertising the given security
// protocol(s): TCP dial, X.224 negotiation, TLS upgrade, optional CredSSP, and
// the MCS/capability handshake. It is called once for the SSL-first attempt and,
// if the target demands NLA, again with Hybrid added.
func dialWith(ctx context.Context, cfg ClientConfig, tlsConf *tls.Config, requested Protocol) (*Client, error) {
	d := net.Dialer{Timeout: cfg.Timeout}
	dialStart := time.Now()
	raw, err := d.DialContext(ctx, "tcp", cfg.Addr)
	if err != nil {
		return nil, fmt.Errorf("rdp client: dial %s: %w", cfg.Addr, err)
	}
	rtt := time.Since(dialStart) // TCP handshake ≈ one round-trip to the target
	ok := false
	defer func() {
		if !ok {
			_ = raw.Close()
		}
	}()
	if cfg.Timeout > 0 {
		// Bound the WHOLE connect (TCP + TLS + RDP handshake) to Timeout from the
		// start, so an unreachable/slow target fails within ~Timeout, not 2×.
		_ = raw.SetDeadline(dialStart.Add(cfg.Timeout))
	}

	depth := uint16(16)
	if cfg.ColorDepth == 24 {
		depth = 24
	}
	c := &Client{width: cfg.Width, height: cfg.Height, log: cfg.Log, rtt: rtt, codec: cfg.Codec, colorDepth: depth, wantGraph: cfg.Graphics, forwardRFX: cfg.ForwardRemoteFX}
	c.channels = channelsFor(cfg.Graphics)
	c.ident = clientIdent{layout: cfg.KeyboardLayout, name: cfg.ClientName}
	c.clip = &clipClient{got: cfg.OnClipboard, write: func(pdu []byte) error { return c.writeChannelPDU("cliprdr", pdu) }}

	// 1. X.224 negotiation. Advertise the requested security. Dial calls this with
	// SSL first (so NLA-optional targets show their own logon screen) and escalates
	// to SSL|Hybrid only if the target answers HYBRID_REQUIRED_BY_SERVER.
	if err := writeTPKT(raw, buildX224CR(buildNegRequest(requested))); err != nil {
		return nil, fmt.Errorf("rdp client: send CR: %w", err)
	}
	cc, err := readTPKT(raw)
	if err != nil {
		return nil, fmt.Errorf("rdp client: read CC: %w", err)
	}
	selected, err := parseNegResponse(cc)
	if err != nil {
		return nil, err
	}
	switch {
	case selected.Has(ProtocolHybrid):
		c.selectedProto = ProtocolHybrid
		c.debug("rdp client negotiated Hybrid (NLA)")
	case selected.Has(ProtocolSSL):
		c.selectedProto = ProtocolSSL
		c.debug("rdp client negotiated TLS")
	default:
		return nil, fmt.Errorf("%w (selected %#x)", ErrLegacySecurity, uint32(selected))
	}

	// 2. TLS upgrade. Verifying the certificate may ask the user, which can
	// take longer than the whole connect may: the clock restarts once the
	// question is answered.
	if cfg.Timeout > 0 && tlsConf.VerifyConnection != nil {
		verify := tlsConf.VerifyConnection
		tlsConf = tlsConf.Clone()
		tlsConf.VerifyConnection = func(cs tls.ConnectionState) error {
			err := verify(cs)
			_ = raw.SetDeadline(time.Now().Add(cfg.Timeout))
			return err
		}
	}
	tconn := tls.Client(raw, tlsConf)
	if err := tconn.HandshakeContext(ctx); err != nil {
		return nil, fmt.Errorf("rdp client: TLS handshake: %w", err)
	}
	c.transport = tconn
	c.debug("rdp client TLS established")

	// 2b. CredSSP/NLA: authenticate before MCS when the target requires it.
	if c.selectedProto == ProtocolHybrid {
		if err := runCredSSP(tconn, cfg.Domain, cfg.Username, cfg.Password); err != nil {
			return nil, fmt.Errorf("rdp client: %w", err)
		}
		c.debug("rdp client CredSSP/NLA complete")
	}

	if err := c.handshake(cfg); err != nil {
		return nil, err
	}
	_ = c.transport.SetDeadline(time.Time{})
	ok = true
	return c, nil
}

func (c *Client) handshake(cfg ClientConfig) error {
	// 3. MCS Connect-Initial -> Connect-Response. Echo the negotiated protocol.
	proto := c.selectedProto
	if proto == 0 {
		proto = ProtocolSSL
	}
	ci := buildClientConnectGfx(c.width, c.height, proto, c.channels, c.colorDepth, c.wantGraph, c.ident)
	c.debug("rdp client connect-initial sent", "len", len(ci), "hex", hex.EncodeToString(ci))
	if err := c.writeMCS(ci); err != nil {
		return fmt.Errorf("rdp client: connect-initial: %w", err)
	}
	cr, err := c.readMCS()
	if err != nil {
		return fmt.Errorf("rdp client: read connect-response: %w", err)
	}
	io, channels, err := parseConnectResponse(cr)
	if err != nil {
		return err
	}
	c.ioChannelID = io
	c.channelIDs = channels
	c.vcByName = map[string]uint16{}
	c.vcByID = map[uint16]string{}
	for i, name := range c.channels {
		if i < len(channels) {
			c.vcByName[name] = channels[i]
			c.vcByID[channels[i]] = name
		}
	}
	c.debug("rdp client connect-response", "io_channel", io, "requested", c.channels, "joined", len(channels))
	if c.log != nil { // diagnostic: did the TARGET accept the rdpdr channel we requested?
		joined := make([]string, 0, len(c.vcByName))
		for n := range c.vcByName {
			joined = append(joined, n)
		}
		c.log.Debug("rdp target channels", "requested", c.channels, "accepted", joined)
	}

	// 4. Erect Domain + Attach User.
	if err := c.writeMCS(buildErectDomainRequest()); err != nil {
		return err
	}
	if err := c.writeMCS(buildAttachUserRequest()); err != nil {
		return err
	}
	au, err := c.readMCS()
	if err != nil {
		return fmt.Errorf("rdp client: read attach-user: %w", err)
	}
	userID, err := parseAttachUserConfirm(au)
	if err != nil {
		return err
	}
	c.userChannelID = userID
	c.debug("rdp client attached", "user_channel", userID)

	// 5. Channel joins: user channel, I/O channel, then virtual channels.
	joinIDs := append([]uint16{userID, c.ioChannelID}, c.channelIDs...)
	for _, ch := range joinIDs {
		if err := c.writeMCS(buildChannelJoinRequest(userID, ch)); err != nil {
			return err
		}
		cj, err := c.readMCS()
		if err != nil {
			return fmt.Errorf("rdp client: read channel-join %d: %w", ch, err)
		}
		if err := parseChannelJoinConfirm(cj); err != nil {
			return err
		}
	}
	c.debug("rdp client channels joined")

	// 6. Client Info (auto-logon credentials).
	if err := c.writeMCS(buildSendDataRequest(userID, c.ioChannelID,
		buildClientInfo(cfg.Domain, cfg.Username, cfg.Password, cfg.PerfFlags))); err != nil {
		return err
	}
	c.debug("rdp client info sent")

	// 7. Read licensing, then Demand Active (extract shareId).
	shareID, err := c.readUntilDemandActive()
	if err != nil {
		return err
	}
	c.shareID = shareID
	c.debug("rdp client demand active received", "share_id", shareID)

	// 8. Confirm Active + client finalization.
	settings := clientSettings{desktopWidth: uint16(c.width), desktopHeight: uint16(c.height), colorDepth: c.colorDepth, codec: c.codec}
	if err := c.sendShare(buildConfirmActive(shareID, userID, settings)); err != nil {
		return err
	}
	if err := c.sendFinalization(); err != nil {
		return err
	}
	if err := c.readUntilFontMap(); err != nil {
		return err
	}
	c.debug("rdp client session active")

	// Request a full-screen repaint so servers that wait for a client request
	// send the initial desktop.
	if err := c.sendShare(refreshRectPDU(c.shareID, c.userChannelID, c.width, c.height)); err != nil {
		return err
	}
	c.debug("rdp client refresh rect sent")
	return nil
}

func (c *Client) readUntilDemandActive() (uint32, error) {
	for i := 0; i < 16; i++ {
		payload, err := c.readMCS()
		if err != nil {
			return 0, fmt.Errorf("rdp client: read pre-active: %w", err)
		}
		chID, data, err := parseSendData(payload)
		if err != nil {
			continue
		}
		if name, ok := c.vcByID[chID]; ok {
			if c.answerOwnChannel(name, data) {
				continue
			}
			continue // a channel this client does not serve
		}
		pduType, body, ok := parseShareControl(data)
		if !ok {
			continue // licensing or other non-share PDU
		}
		if pduType == pduTypeDemandActive {
			if id, ok := parseDemandActive(body); ok {
				c.noteTargetCodecs(body)
				return id, nil
			}
		}
	}
	return 0, fmt.Errorf("rdp client: no Demand Active received")
}

func (c *Client) sendFinalization() error {
	if err := c.sendShare(synchronizePDU(c.shareID, c.userChannelID, 1002)); err != nil {
		return err
	}
	if err := c.sendShare(controlPDU(c.shareID, c.userChannelID, ctrlActionCooperate, 0, 0)); err != nil {
		return err
	}
	if err := c.sendShare(controlPDU(c.shareID, c.userChannelID, ctrlActionRequestControl, 0, 0)); err != nil {
		return err
	}
	return c.sendShare(fontListPDU(c.shareID, c.userChannelID))
}

// noteTargetCodecs records what the target offered, and says so.
//
// It says so at INFO, like the front-end half in applyClientCaps. It used to
// log at debug, which defeated the whole point: a session where the operator's
// client negotiated RemoteFX and the TARGET refused it behaves exactly like one
// with no codec at all, and the only line that would have explained why was
// invisible at the level operators actually run. Both halves are needed for a
// single tile to be forwarded, so both halves have to be legible together.
func (c *Client) noteTargetCodecs(demandBody []byte) {
	if !c.codec.WantsRemoteFX() {
		return
	}
	peer := parsePeerCodecs(demandBody, demandActiveCapsHeader)
	// OUR id, not the target's. Against a target the gateway is the client, and
	// a Surface Bits command carries the client's number — which is the one the
	// gateway put in its own Confirm Active.
	if peer.RemoteFXUsableAsClient() {
		c.rfxCodecID = codecIDRemoteFX
	} else {
		c.rfxCodecID = 0
	}
	if c.log != nil {
		c.log.Info("rdp target codec negotiation",
			"remotefx_active", c.rfxCodecID != 0,
			"expect_codec_id", c.rfxCodecID,
			"codec_offered", peer.RemoteFXOffered,
			"surface_bits", peer.SurfaceBits,
			"target_offers", peer.AdvertisedNames())
	}
}

// reactivate handles the server's post-logon deactivation-reactivation
// sequence: after auto-logon the server tears down the share and issues a fresh
// Demand Active for the real session. We re-confirm the capabilities, repeat
// finalization, and request a repaint so the desktop is sent.
func (c *Client) reactivate(demandBody []byte) error {
	id, ok := parseDemandActive(demandBody)
	if !ok {
		return fmt.Errorf("rdp client: bad reactivation Demand Active")
	}
	c.shareID = id
	c.noteTargetCodecs(demandBody)
	c.debug("rdp client reactivation: re-confirming", "share_id", id)
	settings := clientSettings{desktopWidth: uint16(c.width), desktopHeight: uint16(c.height), colorDepth: c.colorDepth, codec: c.codec}
	if err := c.sendShare(buildConfirmActive(id, c.userChannelID, settings)); err != nil {
		return err
	}
	if err := c.sendFinalization(); err != nil {
		return err
	}
	if err := c.readUntilFontMap(); err != nil {
		return err
	}
	c.debug("rdp client reactivation complete")
	return c.sendShare(refreshRectPDU(c.shareID, c.userChannelID, c.width, c.height))
}

func (c *Client) readUntilFontMap() error {
	for i := 0; i < 16; i++ {
		payload, err := c.readMCS()
		if err != nil {
			return fmt.Errorf("rdp client: read finalization: %w", err)
		}
		chID, data, err := parseSendData(payload)
		if err != nil {
			continue
		}
		if name, ok := c.vcByID[chID]; ok {
			// Finalization is where Windows sends the drdynvc Capabilities
			// Request, so this is the place it most needs answering.
			if c.answerOwnChannel(name, data) {
				continue
			}
			continue // a channel this client does not serve
		}
		pduType, body, ok := parseShareControl(data)
		if !ok || pduType != pduTypeData {
			continue
		}
		if shareDataType2(body) == pduType2FontMap {
			return nil
		}
	}
	return fmt.Errorf("rdp client: no Font Map received")
}

// gfxDeclineForProbe makes the client refuse the graphics channel while still
// advertising it — how the development probe stands in for a target that does
// not have the pipeline, to prove the fallback still paints.
var gfxDeclineForProbe bool

// SetGraphicsDeclineForProbe is for the development probe only.
func SetGraphicsDeclineForProbe(v bool) { gfxDeclineForProbe = v }
