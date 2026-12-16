// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit

/// A point of the remote desktop, in its pixels.
struct DesktopPoint: Equatable {
    var x: Int
    var y: Int
}

/// Shows the remote desktop, scaled to fit, and sends what the keyboard and
/// mouse do over it to the server.
///
/// Keys travel as macOS key codes (positions); the Windows keyboard layout
/// turns them into characters. The Mac's own shortcuts work as Mac users
/// expect: Command+key reaches Windows as Ctrl+key (copy, paste, undo…), a
/// Command press on its own opens the Start menu, and a few shortcuts (Quit,
/// Hide, Settings) stay with the Mac.
@MainActor
final class RDPDisplayView: NSView {
    weak var model: RDPModel?

    private let imageLayer = CALayer()
    private var imageSize = CGSize.zero
    private var trackingArea: NSTrackingArea?
    /// The keyboard should go here as soon as the view is in a window.
    private var wantsKeyboard = false

    /// Keys sent down and not up yet (macOS key codes), released when the
    /// view loses the keyboard so that nothing stays pressed on the server.
    private var keysDown = Set<Int>()
    private var buttonsDown = Set<String>()
    private var lastPoint = DesktopPoint(x: 0, y: 0)

    private var commandDown = false
    /// A key was pressed while Command was down (so it was no Start menu tap).
    private var commandUsed = false
    private var commandDownAt = Date.distantPast
    /// Right Ctrl is down on the server on behalf of Command.
    private var ctrlForCommand = false

    private var scrollRemainder = CGPoint.zero

    /// macOS key code of the Ctrl the server gets for Command (right Ctrl,
    /// so a physical left Control is never released by mistake).
    private static let commandCtrlKey = 0x3E
    /// Command shortcuts that stay with the Mac (by key, ignoring the layout).
    private static let macShortcutKeys: Set<Int> = [
        0x0C, // Q: quit
        0x04, // H: hide
        0x2B, // ,: settings
    ]
    /// Device-dependent modifier bits of NSEvent.modifierFlags (IOKit's
    /// NX_DEVICE…KEYMASK), by macOS key code.
    private static let modifierMasks: [Int: UInt] = [
        0x38: 0x0002, // left Shift
        0x3C: 0x0004, // right Shift
        0x3B: 0x0001, // left Control
        0x3E: 0x2000, // right Control
        0x3A: 0x0020, // left Option
        0x3D: 0x0040, // right Option
        0x37: 0x0008, // left Command
        0x36: 0x0010, // right Command
    ]

    override init(frame: NSRect) {
        super.init(frame: frame)
        setUp()
    }

    required init?(coder: NSCoder) {
        super.init(coder: coder)
        setUp()
    }

    private func setUp() {
        wantsLayer = true
        layer?.backgroundColor = NSColor.black.cgColor
        imageLayer.contentsGravity = .resizeAspect
        imageLayer.magnificationFilter = .linear
        imageLayer.minificationFilter = .linear
        // No fade between pictures, no animated resizing.
        imageLayer.actions = ["contents": NSNull(), "bounds": NSNull(), "position": NSNull(), "frame": NSNull()]
        layer?.addSublayer(imageLayer)
    }

    // MARK: - Picture

    func show(_ image: CGImage) {
        imageSize = CGSize(width: image.width, height: image.height)
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        imageLayer.contents = image
        CATransaction.commit()
    }

    override func setFrameSize(_ newSize: NSSize) {
        super.setFrameSize(newSize)
        model?.viewResized(newSize)
    }

    override func layout() {
        super.layout()
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        imageLayer.frame = bounds
        CATransaction.commit()
    }

    /// Where the picture is drawn in the view (scaled to fit, centred).
    private func imageRect() -> CGRect {
        let b = bounds
        guard imageSize.width > 0, imageSize.height > 0, b.width > 0, b.height > 0 else {
            return .zero
        }
        let scale = min(b.width / imageSize.width, b.height / imageSize.height)
        let w = imageSize.width * scale
        let h = imageSize.height * scale
        return CGRect(x: b.minX + (b.width - w) / 2, y: b.minY + (b.height - h) / 2, width: w, height: h)
    }

    /// The desktop pixel under the mouse. Outside the picture it is nil,
    /// unless clamp asks for the nearest edge pixel (while a button is held).
    private func desktopPoint(_ event: NSEvent, clamp: Bool) -> DesktopPoint? {
        let rect = imageRect()
        guard rect.width > 0, rect.height > 0 else {
            return nil
        }
        let p = convert(event.locationInWindow, from: nil)
        // The view is not flipped: y grows upwards, desktop rows downwards.
        var x = (p.x - rect.minX) / rect.width * imageSize.width
        var y = (rect.maxY - p.y) / rect.height * imageSize.height
        let inside = x >= 0 && y >= 0 && x < imageSize.width && y < imageSize.height
        if !inside && !clamp {
            return nil
        }
        x = min(max(x, 0), imageSize.width - 1)
        y = min(max(y, 0), imageSize.height - 1)
        return DesktopPoint(x: Int(x), y: Int(y))
    }

    // MARK: - Focus

    override var acceptsFirstResponder: Bool { true }

    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }

    var hasKeyboard: Bool {
        guard let window = window else {
            return false
        }
        return window.isKeyWindow && window.firstResponder === self
    }

    /// Gives the desktop the keyboard, now or once the view is in a window.
    func takeKeyboard() {
        wantsKeyboard = true
        focusWhenShown()
    }

    private func focusWhenShown() {
        guard wantsKeyboard, window != nil else {
            return
        }
        DispatchQueue.main.async { [weak self] in
            guard let self = self, self.wantsKeyboard, let window = self.window else {
                return
            }
            self.wantsKeyboard = false
            if window.firstResponder !== self {
                window.makeFirstResponder(self)
            }
        }
    }

    override func becomeFirstResponder() -> Bool {
        let ok = super.becomeFirstResponder()
        if ok && window?.isKeyWindow == true {
            model?.gotKeyboard()
        }
        return ok
    }

    override func resignFirstResponder() -> Bool {
        releaseAll()
        return super.resignFirstResponder()
    }

    override func viewWillMove(toWindow newWindow: NSWindow?) {
        super.viewWillMove(toWindow: newWindow)
        if let old = window {
            releaseAll()
            NotificationCenter.default.removeObserver(self, name: NSWindow.didBecomeKeyNotification, object: old)
            NotificationCenter.default.removeObserver(self, name: NSWindow.didResignKeyNotification, object: old)
        }
        if let new = newWindow {
            NotificationCenter.default.addObserver(self, selector: #selector(windowBecameKey(_:)),
                                                   name: NSWindow.didBecomeKeyNotification, object: new)
            NotificationCenter.default.addObserver(self, selector: #selector(windowResignedKey(_:)),
                                                   name: NSWindow.didResignKeyNotification, object: new)
        }
    }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        focusWhenShown()
    }

    @objc private func windowBecameKey(_ note: Notification) {
        if window?.firstResponder === self {
            model?.gotKeyboard()
        }
    }

    @objc private func windowResignedKey(_ note: Notification) {
        releaseAll()
    }

    /// Lets go of every key and button held on the server.
    private func releaseAll() {
        var events: [RDPInput] = []
        for code in keysDown.sorted() {
            events.append(RDPInput(kind: RDPInputKind.key, keyCode: code, down: false))
        }
        for button in buttonsDown.sorted() {
            events.append(RDPInput(kind: RDPInputKind.up, button: button, x: lastPoint.x, y: lastPoint.y))
        }
        keysDown.removeAll()
        buttonsDown.removeAll()
        commandDown = false
        commandUsed = false
        ctrlForCommand = false
        scrollRemainder = .zero
        model?.send(events)
    }

    // MARK: - Mouse

    override func updateTrackingAreas() {
        super.updateTrackingAreas()
        if let old = trackingArea {
            removeTrackingArea(old)
        }
        let area = NSTrackingArea(rect: .zero,
                                  options: [.mouseMoved, .activeInKeyWindow, .inVisibleRect],
                                  owner: self, userInfo: nil)
        addTrackingArea(area)
        trackingArea = area
    }

    override func mouseMoved(with event: NSEvent) { move(event) }
    override func mouseDragged(with event: NSEvent) { move(event) }
    override func rightMouseDragged(with event: NSEvent) { move(event) }
    override func otherMouseDragged(with event: NSEvent) { move(event) }

    private func move(_ event: NSEvent) {
        guard let p = desktopPoint(event, clamp: !buttonsDown.isEmpty), p != lastPoint else {
            return
        }
        lastPoint = p
        model?.send([RDPInput(kind: RDPInputKind.move, x: p.x, y: p.y)])
    }

    override func mouseDown(with event: NSEvent) {
        window?.makeFirstResponder(self)
        button(RDPButton.left, down: true, event)
    }

    override func mouseUp(with event: NSEvent) {
        button(RDPButton.left, down: false, event)
    }

    override func rightMouseDown(with event: NSEvent) {
        window?.makeFirstResponder(self)
        button(RDPButton.right, down: true, event)
    }

    override func rightMouseUp(with event: NSEvent) {
        button(RDPButton.right, down: false, event)
    }

    override func otherMouseDown(with event: NSEvent) {
        guard event.buttonNumber == 2 else {
            return
        }
        window?.makeFirstResponder(self)
        button(RDPButton.middle, down: true, event)
    }

    override func otherMouseUp(with event: NSEvent) {
        guard event.buttonNumber == 2 else {
            return
        }
        button(RDPButton.middle, down: false, event)
    }

    private func button(_ name: String, down: Bool, _ event: NSEvent) {
        guard let p = desktopPoint(event, clamp: true) else {
            return
        }
        if down {
            buttonsDown.insert(name)
        } else if buttonsDown.remove(name) == nil {
            return // pressed before the view had the mouse
        }
        lastPoint = p
        model?.send([RDPInput(kind: down ? RDPInputKind.down : RDPInputKind.up, button: name, x: p.x, y: p.y)])
    }

    override func scrollWheel(with event: NSEvent) {
        guard let p = desktopPoint(event, clamp: true) else {
            return
        }
        // Windows counts 120 per wheel notch. A trackpad reports points:
        // about 40 of them make a notch.
        let factor: CGFloat = event.hasPreciseScrollingDeltas ? 3 : 120
        scrollRemainder.y += event.scrollingDeltaY * factor
        scrollRemainder.x += event.scrollingDeltaX * factor
        let vertical = Int(scrollRemainder.y.rounded(.towardZero))
        let horizontal = Int(scrollRemainder.x.rounded(.towardZero))
        scrollRemainder.y -= CGFloat(vertical)
        scrollRemainder.x -= CGFloat(horizontal)
        if event.phase == .ended || event.momentumPhase == .ended {
            scrollRemainder = .zero
        }
        var events: [RDPInput] = []
        if vertical != 0 {
            events.append(RDPInput(kind: RDPInputKind.wheel, x: p.x, y: p.y, delta: vertical))
        }
        if horizontal != 0 {
            // macOS reports a scroll to the left as positive.
            events.append(RDPInput(kind: RDPInputKind.hwheel, x: p.x, y: p.y, delta: -horizontal))
        }
        model?.send(events)
    }

    // MARK: - Keyboard

    private func key(_ code: Int, down: Bool) {
        if down {
            keysDown.insert(code)
        } else if keysDown.remove(code) == nil {
            return
        }
        model?.send([RDPInput(kind: RDPInputKind.key, keyCode: code, down: down)])
    }

    override func keyDown(with event: NSEvent) {
        if event.modifierFlags.contains(.command) {
            _ = commandShortcut(event)
            return
        }
        key(Int(event.keyCode), down: true)
    }

    override func keyUp(with event: NSEvent) {
        key(Int(event.keyCode), down: false)
    }

    override func performKeyEquivalent(with event: NSEvent) -> Bool {
        guard event.type == .keyDown, hasKeyboard, event.modifierFlags.contains(.command) else {
            return super.performKeyEquivalent(with: event)
        }
        if commandShortcut(event) {
            return true
        }
        return super.performKeyEquivalent(with: event)
    }

    /// Sends Command+key as Ctrl+key. Returns false for the shortcuts that
    /// stay with the Mac.
    private func commandShortcut(_ event: NSEvent) -> Bool {
        let code = Int(event.keyCode)
        let flags = event.modifierFlags
        if RDPDisplayView.macShortcutKeys.contains(code) || flags.contains(.control) {
            return false
        }
        commandUsed = true
        if !ctrlForCommand {
            key(RDPDisplayView.commandCtrlKey, down: true)
            ctrlForCommand = true
        }
        // macOS sends no key-up while Command is held, so the key is
        // pressed and released at once; holding it repeats the press.
        key(code, down: true)
        key(code, down: false)
        return true
    }

    override func flagsChanged(with event: NSEvent) {
        let code = Int(event.keyCode)
        let flags = event.modifierFlags
        switch code {
        case 0x39:
            // Caps Lock: the Mac keeps its state; the server follows it.
            model?.syncLocks()
        case 0x37, 0x36:
            commandChanged(down: flags.contains(.command))
        default:
            guard let mask = RDPDisplayView.modifierMasks[code] else {
                return // Fn and other keys Windows does not have
            }
            key(code, down: flags.rawValue & mask != 0)
        }
    }

    private func commandChanged(down: Bool) {
        if down {
            if !commandDown {
                commandDown = true
                commandUsed = false
                commandDownAt = Date()
            }
            return
        }
        guard commandDown else {
            return
        }
        commandDown = false
        if ctrlForCommand {
            ctrlForCommand = false
            key(RDPDisplayView.commandCtrlKey, down: false)
        } else if !commandUsed && Date().timeIntervalSince(commandDownAt) < 0.6 {
            // Command pressed on its own: the Windows key.
            model?.send([RDPInput(kind: RDPInputKind.windowsKey)])
        }
        commandUsed = false
    }
}
