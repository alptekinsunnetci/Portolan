// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftTerm

enum TerminalPhase: Equatable {
    /// terminal.open is running.
    case starting
    case running
    /// The shell ended; the text says why.
    case ended(String)
}

/// One terminal: a SwiftTerm view and the shell behind it in the core. The
/// view lives as long as the model, so the scrollback survives switching
/// sessions, and a restart opens a new shell in the same view.
@MainActor
final class TerminalModel: ObservableObject, Identifiable {
    let id = UUID()
    weak var session: SessionModel?
    @Published private(set) var phase: TerminalPhase = .starting
    /// "user@host", or the title the shell sets (OSC 0/2).
    @Published private(set) var title: String

    /// The terminal ID in the core while a shell runs.
    private(set) var coreID: String? = nil
    let view: TerminalView
    private let proxy = TerminalDelegateProxy()

    // Keystrokes and size changes go to the core one call at a time, in order.
    private var pendingInput: [UInt8] = []
    private var pendingSize: (cols: Int, rows: Int)? = nil
    private var pumping = false

    static let background = NSColor(srgbRed: 0.11, green: 0.11, blue: 0.12, alpha: 1)
    static let foreground = NSColor(srgbRed: 0.90, green: 0.90, blue: 0.90, alpha: 1)

    /// The 16 ANSI colors: the Terminal.app palette of SwiftTerm with a
    /// lighter blue, which is hard to read on the dark background (ls and
    /// most prompts show folders in blue).
    static let palette: [SwiftTerm.Color] = ([
        (0, 0, 0), (194, 54, 33), (37, 188, 36), (173, 173, 39),
        (66, 120, 245), (211, 56, 211), (51, 187, 200), (203, 204, 205),
        (129, 131, 131), (252, 57, 31), (49, 231, 34), (234, 236, 35),
        (110, 160, 255), (249, 53, 248), (20, 240, 240), (233, 235, 235),
    ] as [(UInt16, UInt16, UInt16)]).map { SwiftTerm.Color(red8: $0.0, green8: $0.1, blue8: $0.2) }

    init(session: SessionModel) {
        self.session = session
        self.title = session.title
        let options = TerminalOptions(scrollback: 10_000)
        view = TerminalView(frame: NSRect(x: 0, y: 0, width: 720, height: 440),
                            font: NSFont.monospacedSystemFont(ofSize: 13, weight: .regular),
                            options: options)
        // Option types @, [, |, { and } on Turkish and German keyboards.
        view.optionAsMetaKey = false
        view.nativeBackgroundColor = TerminalModel.background
        view.nativeForegroundColor = TerminalModel.foreground
        view.caretColor = NSColor(srgbRed: 0.75, green: 0.75, blue: 0.75, alpha: 1)
        view.installColors(TerminalModel.palette)
        proxy.owner = self
        view.terminalDelegate = proxy
    }

    var isRunning: Bool {
        return phase == .running || phase == .starting
    }

    var endedText: String? {
        if case .ended(let text) = phase {
            return text
        }
        return nil
    }

    /// Opens a shell in the core for this view.
    func start() {
        guard let session = session, coreID == nil, !session.isClosed else {
            return
        }
        let id = UUID().uuidString
        coreID = id
        phase = .starting
        pendingInput.removeAll()
        pendingSize = nil
        session.registerTerminal(self, coreID: id)
        let term = view.getTerminal()
        let params = TerminalOpenParams(sessionID: session.coreID, terminalID: id, cols: term.cols, rows: term.rows)
        Task {
            do {
                let info: TerminalInfo = try await Core.shared.call("terminal.open", params)
                guard self.coreID == id else {
                    // Closed (or ended) while opening.
                    try? await Core.shared.send("terminal.close", TerminalParams(terminalID: id))
                    return
                }
                if !info.title.isEmpty {
                    self.title = info.title
                }
                self.phase = .running
                // The view may have been resized meanwhile.
                let now = self.view.getTerminal()
                if now.cols != term.cols || now.rows != term.rows {
                    self.pendingSize = (now.cols, now.rows)
                }
                self.pump()
            } catch {
                guard self.coreID == id else {
                    return
                }
                self.coreID = nil
                session.unregisterTerminal(id)
                self.phase = .ended(error.localizedDescription)
                self.note(L("Terminal açılamadı: %@", error.localizedDescription))
            }
        }
    }

    /// Opens a new shell after the old one ended.
    func restart() {
        guard coreID == nil else {
            return
        }
        view.feed(text: "\r\n")
        start()
    }

    /// Ends the shell; the view stays (for windows that close right after).
    func close() {
        guard let id = coreID else {
            return
        }
        coreID = nil
        session?.unregisterTerminal(id)
        phase = .ended(L("Terminal kapatıldı."))
        Task { try? await Core.shared.send("terminal.close", TerminalParams(terminalID: id)) }
    }

    // MARK: - From the core

    func receive(_ data: Data) {
        guard !data.isEmpty else {
            return
        }
        view.feed(byteArray: ArraySlice([UInt8](data)))
    }

    func ended(_ text: String) {
        guard let id = coreID else {
            return
        }
        coreID = nil
        session?.unregisterTerminal(id)
        pendingInput.removeAll()
        pendingSize = nil
        phase = .ended(text.isEmpty ? L("Oturum sona erdi.") : text)
        note(text.isEmpty ? L("Oturum sona erdi.") : text)
    }

    /// Prints a dim line of the app's own into the terminal.
    private func note(_ text: String) {
        view.feed(text: "\r\n\u{1b}[0;2m[" + text + "]\u{1b}[0m\r\n")
    }

    // MARK: - From the view

    fileprivate func input(_ bytes: ArraySlice<UInt8>) {
        guard coreID != nil else {
            // Return after the shell ended starts a new one.
            if case .ended = phase, bytes.last == 13, session?.isConnected == true {
                restart()
            }
            return
        }
        pendingInput.append(contentsOf: bytes)
        pump()
    }

    fileprivate func resized(cols: Int, rows: Int) {
        guard coreID != nil else {
            return
        }
        pendingSize = (cols, rows)
        pump()
    }

    fileprivate func titleChanged(_ newTitle: String) {
        let t = newTitle.trimmingCharacters(in: .whitespacesAndNewlines)
        if !t.isEmpty {
            title = t
        }
    }

    /// Sends what is pending, one call at a time: the core must get the
    /// writes of a terminal in order, and Core.call runs calls in parallel.
    private func pump() {
        guard !pumping, coreID != nil, phase == .running else {
            return
        }
        pumping = true
        Task {
            while let id = self.coreID, self.phase == .running {
                if let size = self.pendingSize {
                    self.pendingSize = nil
                    try? await Core.shared.send("terminal.resize",
                                                TerminalResizeParams(terminalID: id, cols: size.cols, rows: size.rows))
                    continue
                }
                if self.pendingInput.isEmpty {
                    break
                }
                let chunk = Data(self.pendingInput)
                self.pendingInput.removeAll(keepingCapacity: true)
                do {
                    try await Core.shared.send("terminal.write", TerminalWriteParams(terminalID: id, data: chunk))
                } catch {
                    // The shell is ending; its "terminalClosed" event follows.
                    break
                }
            }
            self.pumping = false
        }
    }
}

/// SwiftTerm's delegate. It is not bound to the main actor, so it is a
/// separate object; SwiftTerm calls it on the main thread.
final class TerminalDelegateProxy: NSObject, TerminalViewDelegate {
    weak var owner: TerminalModel?

    func send(source: TerminalView, data: ArraySlice<UInt8>) {
        MainActor.assumeIsolated {
            owner?.input(data)
        }
    }

    func sizeChanged(source: TerminalView, newCols: Int, newRows: Int) {
        MainActor.assumeIsolated {
            owner?.resized(cols: newCols, rows: newRows)
        }
    }

    func setTerminalTitle(source: TerminalView, title: String) {
        MainActor.assumeIsolated {
            owner?.titleChanged(title)
        }
    }

    func hostCurrentDirectoryUpdate(source: TerminalView, directory: String?) {}

    func scrolled(source: TerminalView, position: Double) {}

    func rangeChanged(source: TerminalView, startY: Int, endY: Int) {}
}
