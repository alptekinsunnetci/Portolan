// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import CCore
import SwiftUI

/// Copies desktop pictures out of the core, off the main thread.
enum RDPFrames {
    static let queue = DispatchQueue(label: "net.sunnetci.Portolan.rdp-frames", qos: .userInteractive)

    private static let colorSpace = CGColorSpace(name: CGColorSpace.sRGB) ?? CGColorSpaceCreateDeviceRGB()

    /// The desktop picture of a session (MSC_RDPFrame), or nil when it has
    /// none. capacity is a guess of the size in bytes; a bigger picture is
    /// fetched again with the size the core reports.
    static func copy(sessionID: String, capacity: Int) -> CGImage? {
        var size = max(capacity, 4)
        for _ in 0..<3 {
            var data = Data(count: size)
            var width: Int32 = 0
            var height: Int32 = 0
            let status: Int32 = data.withUnsafeMutableBytes { (raw: UnsafeMutableRawBufferPointer) -> Int32 in
                let bytes = raw.bindMemory(to: UInt8.self)
                return sessionID.withCString { sid -> Int32 in
                    return MSC_RDPFrame(sid, bytes.baseAddress, Int32(bytes.count), &width, &height)
                }
            }
            switch status {
            case 1:
                return image(data, width: Int(width), height: Int(height))
            case -1:
                let need = Int(width) * Int(height) * 4
                guard need > 0 else {
                    return nil
                }
                size = need
            default:
                return nil
            }
        }
        return nil
    }

    /// Wraps B G R A rows (A unused) as an image without copying them again.
    private static func image(_ data: Data, width: Int, height: Int) -> CGImage? {
        guard width > 0, height > 0, let provider = CGDataProvider(data: data as CFData) else {
            return nil
        }
        let info = CGBitmapInfo(rawValue: CGImageAlphaInfo.noneSkipFirst.rawValue | CGBitmapInfo.byteOrder32Little.rawValue)
        return CGImage(width: width, height: height, bitsPerComponent: 8, bitsPerPixel: 32,
                       bytesPerRow: width * 4, space: colorSpace, bitmapInfo: info,
                       provider: provider, decode: nil, shouldInterpolate: true, intent: .defaultIntent)
    }
}

/// The Remote Desktop side of a session: the desktop picture, keyboard and
/// mouse going to the server, and the clipboard both ways.
@MainActor
final class RDPModel: ObservableObject {
    unowned let session: SessionModel
    /// The view that shows the desktop. It belongs to the model, so the
    /// picture stays when another session is shown in between.
    let view: RDPDisplayView
    /// Desktop size in pixels; zero until the first picture.
    @Published private(set) var desktopSize = CGSize.zero
    /// Size of the desktop view in points, as last laid out.
    @Published private(set) var viewSize = CGSize.zero

    /// Input waiting for the call in flight to finish.
    private var pending: [RDPInput] = []
    private var sending = false
    private var fetching = false
    private var fetchAgain = false
    /// NSPasteboard.changeCount of the text last given to (or taken from)
    /// the remote desktop.
    private var pasteboardCount = -1

    /// The most input events one rdp.input call carries.
    private static let batchLimit = 512
    /// Input that waits longer than this many events is dropped (the
    /// connection is gone or very slow).
    private static let pendingLimit = 4000

    init(session: SessionModel) {
        self.session = session
        self.view = RDPDisplayView(frame: NSRect(x: 0, y: 0, width: 800, height: 600))
        self.view.model = self
    }

    // MARK: - Connection

    func didConnect(_ info: SessionInfo) {
        if info.desktopWidth > 0 && info.desktopHeight > 0 {
            desktopSize = CGSize(width: info.desktopWidth, height: info.desktopHeight)
        }
        pending.removeAll()
        // A new connection has an empty remote clipboard of ours.
        pasteboardCount = -1
        view.takeKeyboard()
        if view.hasKeyboard {
            gotKeyboard()
        }
        frameAvailable()
    }

    /// The view was resized. Published later, never during SwiftUI's layout.
    func viewResized(_ size: CGSize) {
        Task {
            if size != self.viewSize {
                self.viewSize = size
            }
        }
    }

    /// The size to ask the server for: the view's, once SwiftUI has laid it
    /// out (it waits a little for that).
    func desktopSizeForOpen() async -> CGSize {
        for _ in 0..<20 {
            let size = view.bounds.size
            if view.window != nil && size.width >= 200 && size.height >= 200 {
                return size
            }
            try? await Task.sleep(nanoseconds: 50_000_000)
        }
        if viewSize.width >= 200 && viewSize.height >= 200 {
            return viewSize
        }
        if let screen = NSScreen.main?.visibleFrame.size {
            return CGSize(width: screen.width * 0.8, height: screen.height * 0.8)
        }
        return CGSize(width: 1280, height: 800)
    }

    /// The view no longer matches the desktop size (the window was resized).
    var canRefit: Bool {
        guard desktopSize.width > 0, viewSize.width >= 200, viewSize.height >= 200, session.isConnected else {
            return false
        }
        // Servers take no less than 640×480 (see remote.RDPDesktopSize).
        let width = max(viewSize.width, 640)
        let height = max(viewSize.height, 480)
        return abs(width - desktopSize.width) > 16 || abs(height - desktopSize.height) > 16
    }

    /// Connects again with a desktop the size of the view.
    func refit() async {
        await session.restartInCore()
    }

    // MARK: - Picture

    /// The core says the picture changed: fetch it, one fetch at a time.
    func frameAvailable() {
        if fetching {
            fetchAgain = true
            return
        }
        fetching = true
        let id = session.coreID
        let capacity = Int(desktopSize.width * desktopSize.height * 4)
        Task {
            let image = await withCheckedContinuation { (cont: CheckedContinuation<CGImage?, Never>) in
                RDPFrames.queue.async {
                    cont.resume(returning: RDPFrames.copy(sessionID: id, capacity: capacity))
                }
            }
            if let image = image, id == self.session.coreID {
                let size = CGSize(width: image.width, height: image.height)
                if size != self.desktopSize {
                    self.desktopSize = size
                }
                self.view.show(image)
            }
            self.fetching = false
            if self.fetchAgain {
                self.fetchAgain = false
                self.frameAvailable()
            }
        }
    }

    // MARK: - Input

    /// Queues keyboard and mouse events; they are sent in order, with
    /// consecutive moves (and wheel turns) merged while a call is running.
    func send(_ events: [RDPInput]) {
        guard !events.isEmpty, session.isConnected else {
            return
        }
        for e in events {
            if let last = pending.last, last.kind == e.kind {
                if e.kind == RDPInputKind.move {
                    pending[pending.count - 1] = e
                    continue
                }
                if e.kind == RDPInputKind.wheel || e.kind == RDPInputKind.hwheel {
                    var merged = e
                    merged.delta = (last.delta ?? 0) + (e.delta ?? 0)
                    pending[pending.count - 1] = merged
                    continue
                }
            }
            pending.append(e)
        }
        if pending.count > RDPModel.pendingLimit {
            pending.removeFirst(pending.count - RDPModel.pendingLimit)
        }
        pump()
    }

    private func pump() {
        guard !sending, !pending.isEmpty else {
            return
        }
        let batch = Array(pending.prefix(RDPModel.batchLimit))
        pending.removeFirst(batch.count)
        sending = true
        let params = RDPInputParams(sessionID: session.coreID, events: batch)
        Task {
            do {
                try await Core.shared.send("rdp.input", params)
            } catch {
                // The connection is gone; the session shows why. What waits
                // would reach a later connection out of context.
                self.pending.removeAll()
            }
            self.sending = false
            self.pump()
        }
    }

    func ctrlAltDel() {
        view.takeKeyboard()
        send([RDPInput(kind: RDPInputKind.ctrlAltDel)])
    }

    func windowsKey() {
        view.takeKeyboard()
        send([RDPInput(kind: RDPInputKind.windowsKey)])
    }

    /// The desktop got the keyboard: bring the lock keys and the clipboard
    /// up to date with the Mac.
    func gotKeyboard() {
        syncLocks()
        offerClipboard()
    }

    /// Caps Lock as on the Mac; Num Lock on (a Mac has no Num Lock key, and
    /// the keypad should type digits).
    func syncLocks() {
        var toggles = RDPToggle.num
        if NSEvent.modifierFlags.contains(.capsLock) {
            toggles |= RDPToggle.caps
        }
        send([RDPInput(kind: RDPInputKind.sync, toggles: toggles)])
    }

    // MARK: - Clipboard

    /// Offers the Mac clipboard's text to the remote desktop if it changed
    /// since the last time.
    func offerClipboard() {
        guard session.isConnected else {
            return
        }
        let board = NSPasteboard.general
        guard board.changeCount != pasteboardCount else {
            return
        }
        pasteboardCount = board.changeCount
        guard let text = board.string(forType: .string), !text.isEmpty else {
            return
        }
        let params = RDPClipboardParams(sessionID: session.coreID, text: text)
        Task {
            do {
                try await Core.shared.send("rdp.clipboard", params)
            } catch {
                // Not connected or too large: the remote side keeps its clipboard.
            }
        }
    }

    /// Text copied on the remote desktop goes onto the Mac clipboard.
    func remoteClipboard(_ text: String) {
        guard !text.isEmpty else {
            return
        }
        let board = NSPasteboard.general
        board.clearContents()
        board.setString(text, forType: .string)
        pasteboardCount = board.changeCount
    }
}
