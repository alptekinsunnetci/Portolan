// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alptekinsunnetci/Portolan/core/i18n"
	"github.com/alptekinsunnetci/Portolan/core/rdp"
)

// RDPSettings are the Remote Desktop options of a connection.
type RDPSettings struct {
	// Width and Height are the desktop size in pixels; zero means 1280×800.
	Width, Height int
	// FastGraphics asks for 16-bit colour without the RDP 8 graphics
	// pipeline: less to decode and to send, for slow links.
	FastGraphics bool
	// KeyboardLayout is the Windows keyboard layout id (KLID); zero is US.
	KeyboardLayout uint32
	// KeyboardISO says the Mac keyboard is an ISO one (see rdp.MacKeyEvent).
	KeyboardISO bool
}

// Desktop size limits. The width is kept a multiple of 4: Windows' own bitmap
// codecs shear a desktop that is not.
const (
	RDPMinWidth  = 640
	RDPMinHeight = 480
	RDPMaxSide   = 8192
)

// RDPDesktopSize clamps a requested desktop size to what servers accept.
func RDPDesktopSize(w, h int) (int, int) {
	if w <= 0 || h <= 0 {
		w, h = 1280, 800
	}
	w = min(max(w, RDPMinWidth), RDPMaxSide) &^ 3
	h = min(max(h, RDPMinHeight), RDPMaxSide)
	return w, h
}

// rdpConnectTimeout bounds connecting (TCP, TLS, NLA and the RDP handshake).
// A certificate question restarts it once answered.
const rdpConnectTimeout = 30 * time.Second

// rdpFrameInterval is the shortest time between two RDPFrame calls.
const rdpFrameInterval = 16 * time.Millisecond

// RDPConn is a Remote Desktop connection: the desktop picture, kept up to date
// by a goroutine reading the server, and the keyboard, mouse and clipboard
// going the other way. It is an FS without files.
type RDPConn struct {
	cli *rdp.Client
	iso bool
	sec string // security protocol, for ServerInfo

	mu sync.Mutex // guards fb
	fb *rdp.Framebuffer

	inMu sync.Mutex // input events go out in order, one batch at a time

	onFrame    func()
	framePend  atomic.Bool
	lastFrame  atomic.Int64 // UnixNano of the last onFrame
	frameTimer atomic.Pointer[time.Timer]

	done      chan struct{}
	closeOnce sync.Once
	closed    atomic.Bool // Close was called
	endMu     sync.Mutex
	endText   string // why the server ended the session ("" = connection lost)
	endFinal  bool   // the server ended it on purpose: do not reconnect
}

// DialRDP connects to a Remote Desktop server and starts reading the desktop.
// A user name of the form DOMAIN\user is split into its domain and user.
func DialRDP(ctx context.Context, cfg Config, opts DialOptions) (*RDPConn, error) {
	w, h := RDPDesktopSize(cfg.RDP.Width, cfg.RDP.Height)
	domain, user := splitDomainUser(cfg.User)
	var prompting atomic.Int32
	tlsCfg := newTrustTLSConfig(cfg, &prompting, opts.CertDecider)
	c := &RDPConn{
		iso:     cfg.RDP.KeyboardISO,
		onFrame: opts.RDPFrame,
		done:    make(chan struct{}),
	}
	clientName, _ := os.Hostname()
	if i := strings.IndexByte(clientName, '.'); i > 0 {
		clientName = clientName[:i]
	}
	depth := 24
	if cfg.RDP.FastGraphics {
		depth = 16
	}
	cli, err := rdp.Dial(ctx, rdp.ClientConfig{
		Addr:           cfg.Addr(),
		Username:       user,
		Password:       cfg.Password,
		Domain:         domain,
		Width:          w,
		Height:         h,
		TLSConfig:      tlsCfg,
		Timeout:        rdpConnectTimeout,
		Graphics:       !cfg.RDP.FastGraphics,
		ColorDepth:     depth,
		KeyboardLayout: cfg.RDP.KeyboardLayout,
		ClientName:     clientName,
		OnClipboard:    opts.RDPClipboard,
	})
	if err != nil {
		return nil, rdpDialError(err)
	}
	c.cli = cli
	c.sec = cli.Security()
	c.fb = rdp.NewFramebuffer(cli.Width(), cli.Height())
	// Caps Lock and Num Lock follow the Mac; Swift sends its state again
	// whenever the desktop gets the keyboard.
	_ = cli.SendSync(rdp.SyncNumLock)
	go c.run()
	return c, nil
}

// rdpDialError makes the errors of a failed connection attempt fit the ones
// the session understands.
func rdpDialError(err error) error {
	switch {
	case errors.Is(err, ErrCertRejected):
		return ErrCertRejected
	case errors.Is(err, rdp.ErrAuthFailed):
		return &LoginError{err: errors.New(i18n.T("sunucu kullanıcı adını veya parolayı kabul etmedi"))}
	case errors.Is(err, rdp.ErrLegacySecurity):
		return errors.New(i18n.T("sunucu yalnızca TLS'siz eski RDP güvenliğini sunuyor; bu desteklenmiyor (sunucuda Uzak Masaüstü güvenlik katmanını \"Anlaşma\" ya da \"SSL\" yapın)"))
	case errors.Is(err, context.Canceled):
		return err
	case errors.Is(err, io.EOF), strings.Contains(err.Error(), "connection reset"):
		return fmt.Errorf(i18n.T("sunucu bağlantıyı kapattı (Uzak Masaüstü kapalı olabilir ya da bu hesaba izin verilmiyor): %w"), err)
	}
	return err
}

// splitDomainUser splits "DOMAIN\user". Other forms (user, user@domain) are
// sent as the user name as they are.
func splitDomainUser(s string) (domain, user string) {
	if i := strings.IndexByte(s, '\\'); i > 0 {
		return s[:i], s[i+1:]
	}
	return "", s
}

// run reads the server until the connection ends.
func (c *RDPConn) run() {
	defer c.finish()
	for {
		rects, err := c.cli.ReadUpdate()
		if err != nil {
			return
		}
		if len(rects) == 0 {
			continue
		}
		c.mu.Lock()
		changed, _ := c.fb.Apply(rects)
		c.mu.Unlock()
		if !changed.Empty() {
			c.frameChanged()
		}
	}
}

// finish records why the connection ended and marks it done.
func (c *RDPConn) finish() {
	if !c.closed.Load() {
		text, final := rdpEndReason(c.cli.ErrorInfo())
		c.endMu.Lock()
		c.endText, c.endFinal = text, final
		c.endMu.Unlock()
	}
	c.Close()
}

// frameChanged calls onFrame, at most once per rdpFrameInterval: the picture
// is read whole, so a burst of updates needs one call, not one per update.
func (c *RDPConn) frameChanged() {
	if c.onFrame == nil || !c.framePend.CompareAndSwap(false, true) {
		return
	}
	wait := rdpFrameInterval - time.Duration(time.Now().UnixNano()-c.lastFrame.Load())
	if wait <= 0 {
		c.fireFrame()
		return
	}
	c.frameTimer.Store(time.AfterFunc(wait, c.fireFrame))
}

func (c *RDPConn) fireFrame() {
	c.lastFrame.Store(time.Now().UnixNano())
	c.framePend.Store(false)
	select {
	case <-c.done:
		return
	default:
	}
	c.onFrame()
}

// CopyFrame copies the desktop picture (Width×Height×4 bytes, BGRA, rows
// top-down) into dst. ok is false when dst is too small; w and h say what is
// needed then.
func (c *RDPConn) CopyFrame(dst []byte) (w, h int, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	w, h = c.fb.W, c.fb.H
	if len(dst) < len(c.fb.Pix) {
		return w, h, false
	}
	copy(dst, c.fb.Pix)
	return w, h, true
}

// DesktopSize is the size of the remote desktop in pixels.
func (c *RDPConn) DesktopSize() (w, h int) { return c.cli.Width(), c.cli.Height() }

// RDP input event kinds (RDPInput.Kind).
const (
	RDPInputKey        = "key"        // KeyCode (macOS virtual key code), Down
	RDPInputMove       = "move"       // X, Y
	RDPInputDown       = "down"       // Button, X, Y
	RDPInputUp         = "up"         // Button, X, Y
	RDPInputWheel      = "wheel"      // Delta (positive scrolls up), X, Y
	RDPInputHWheel     = "hwheel"     // Delta (positive scrolls right), X, Y
	RDPInputSync       = "sync"       // Toggles (rdp.SyncCapsLock | rdp.SyncNumLock ...)
	RDPInputCtrlAltDel = "ctrlAltDel" // the secure attention sequence
	RDPInputWindowsKey = "windowsKey" // the Start menu
)

// RDPInput is one keyboard or mouse event from the app. X and Y are desktop
// pixels.
type RDPInput struct {
	Kind    string
	KeyCode int
	Down    bool
	Button  string
	X, Y    int
	Delta   int
	Toggles uint32
}

// Input sends events to the server in order. Events it does not know (a key
// without a scancode) are skipped.
func (c *RDPConn) Input(events []RDPInput) error {
	c.inMu.Lock()
	defer c.inMu.Unlock()
	var keys []rdp.KeyEvent
	var mice []rdp.MouseEvent
	// Runs of one device go out as one PDU; switching device flushes, so the
	// order of key and mouse events is kept (Shift+click).
	flush := func() error {
		if len(keys) > 0 {
			if err := c.cli.SendKeys(keys); err != nil {
				return err
			}
			keys = keys[:0]
		}
		if len(mice) > 0 {
			if err := c.cli.SendMouse(mice); err != nil {
				return err
			}
			mice = mice[:0]
		}
		return nil
	}
	addKeys := func(k ...rdp.KeyEvent) error {
		if len(mice) > 0 {
			if err := flush(); err != nil {
				return err
			}
		}
		keys = append(keys, k...)
		return nil
	}
	addMice := func(m ...rdp.MouseEvent) error {
		if len(keys) > 0 {
			if err := flush(); err != nil {
				return err
			}
		}
		mice = append(mice, m...)
		return nil
	}
	for _, e := range events {
		var err error
		switch e.Kind {
		case RDPInputKey:
			if k, ok := rdp.MacKeyEvent(e.KeyCode, c.iso, e.Down); ok {
				err = addKeys(k)
			}
		case RDPInputMove:
			err = addMice(rdp.MouseMove(e.X, e.Y))
		case RDPInputDown, RDPInputUp:
			if m, ok := rdp.MouseButton(e.Button, e.Kind == RDPInputDown, e.X, e.Y); ok {
				err = addMice(m)
			}
		case RDPInputWheel, RDPInputHWheel:
			err = addMice(rdp.MouseWheel(e.Delta, e.Kind == RDPInputHWheel, e.X, e.Y)...)
		case RDPInputCtrlAltDel:
			err = addKeys(rdp.CtrlAltDel()...)
		case RDPInputWindowsKey:
			err = addKeys(rdp.WindowsKey()...)
		case RDPInputSync:
			if err = flush(); err == nil {
				err = c.cli.SendSync(e.Toggles)
			}
		}
		if err != nil {
			return err
		}
	}
	return flush()
}

// SetClipboard offers text copied on the Mac to the remote desktop.
func (c *RDPConn) SetClipboard(text string) error { return c.cli.SetClipboardText(text) }

// EndReason says why the server ended the session, if it said so; final is
// true when it was on purpose (a logoff, another connection taking over), so
// connecting again automatically would be wrong.
func (c *RDPConn) EndReason() (text string, final bool) {
	c.endMu.Lock()
	defer c.endMu.Unlock()
	return c.endText, c.endFinal
}

// rdpEndReason explains the server's Set Error Info code (MS-RDPBCGR
// 2.2.5.1.1). Codes not listed give a generic text with the number.
func rdpEndReason(code uint32) (text string, final bool) {
	switch code {
	case 0:
		return "", false
	case 0x1:
		return i18n.T("Oturum, sunucuda bir yönetici tarafından kesildi."), true
	case 0x2:
		return i18n.T("Oturum, sunucuda bir yönetici tarafından kapatıldı."), true
	case 0x3:
		return i18n.T("Oturum uzun süre boşta kaldığı için kesildi."), true
	case 0x4:
		return i18n.T("Oturum açma süresi doldu."), true
	case 0x5:
		return i18n.T("Aynı kullanıcıyla başka bir yerden bağlanıldığı için oturum kesildi."), true
	case 0x6:
		return i18n.T("Sunucunun belleği yetmedi."), false
	case 0x7:
		return i18n.T("Sunucu bağlantıyı reddetti."), true
	case 0x9:
		return i18n.T("Bu kullanıcının Uzak Masaüstü ile bağlanma izni yok."), true
	case 0xA:
		return i18n.T("Sunucu, kimlik bilgilerinin yeniden girilmesini istedi."), true
	case 0xB:
		return i18n.T("Oturum, sunucuda kullanıcı tarafından kesildi."), true
	case 0xC:
		return i18n.T("Oturum kapatıldı (kullanıcı oturumu kapattı)."), true
	}
	if code >= 0x100 && code < 0x1000 {
		// Licensing and protocol errors: retrying will not help either.
		return i18n.Tf("Sunucu oturumu bir hatayla sonlandırdı (kod %#x).", code), true
	}
	return i18n.Tf("Sunucu oturumu sonlandırdı (kod %#x).", code), false
}

// Close ends the connection. It never waits for the network.
func (c *RDPConn) Close() error {
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		if t := c.frameTimer.Load(); t != nil {
			t.Stop()
		}
		_ = c.cli.Close()
		close(c.done)
	})
	return nil
}

// Done is closed once the connection is gone.
func (c *RDPConn) Done() <-chan struct{} { return c.done }

func (c *RDPConn) Protocol() string { return ProtoRDP }
func (c *RDPConn) Caps() Caps       { return Caps{} }

// ServerInfo describes the session: "1280×800 · NLA".
func (c *RDPConn) ServerInfo() string {
	w, h := c.DesktopSize()
	return fmt.Sprintf("%d×%d · %s", w, h, c.sec)
}

func (c *RDPConn) Getwd() (string, error)                { return "", ErrUnsupported }
func (c *RDPConn) RealPath(string) (string, error)       { return "", ErrUnsupported }
func (c *RDPConn) ReadDir(string) ([]os.FileInfo, error) { return nil, ErrUnsupported }
func (c *RDPConn) Stat(string) (os.FileInfo, error)      { return nil, ErrUnsupported }
func (c *RDPConn) Lstat(string) (os.FileInfo, error)     { return nil, ErrUnsupported }
func (c *RDPConn) Mkdir(string) error                    { return ErrUnsupported }
func (c *RDPConn) Remove(string) error                   { return ErrUnsupported }
func (c *RDPConn) RemoveDir(string) error                { return ErrUnsupported }
func (c *RDPConn) Rename(_, _ string) error              { return ErrUnsupported }
func (c *RDPConn) Chmod(string, os.FileMode) error       { return ErrUnsupported }
func (c *RDPConn) SetModTime(string, time.Time) error    { return ErrUnsupported }

func (c *RDPConn) Upload(context.Context, string, io.Reader, int64) error {
	return ErrUnsupported
}

func (c *RDPConn) Download(context.Context, string, io.Writer) error {
	return ErrUnsupported
}
