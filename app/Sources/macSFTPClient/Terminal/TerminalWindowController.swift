// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import Combine
import SwiftUI

/// A window with a terminal on the SSH connection of an SFTP session.
@MainActor
final class TerminalWindowController: NSWindowController, NSWindowDelegate {
    let model: TerminalModel
    weak var session: SessionModel?
    weak var manager: TerminalWindowManager?
    private var titleWatch: AnyCancellable?

    init(session: SessionModel, manager: TerminalWindowManager) {
        let model = TerminalModel(session: session)
        self.model = model
        self.session = session
        self.manager = manager

        let window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 820, height: 520),
                              styleMask: [.titled, .closable, .miniaturizable, .resizable],
                              backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.minSize = NSSize(width: 360, height: 200)
        window.tabbingMode = .disallowed
        window.backgroundColor = TerminalModel.background
        super.init(window: window)
        window.delegate = self
        window.contentView = NSHostingView(rootView: TerminalPane(model: model, session: session, onClose: { [weak self] in
            self?.window?.performClose(nil)
        }))
        updateTitle()
        // $title sends before the value changes: read it a moment later.
        titleWatch = model.$title.sink { [weak self] _ in
            Task { @MainActor [weak self] in
                self?.updateTitle()
            }
        }
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) is not used")
    }

    func updateTitle() {
        let t = model.title.isEmpty ? (session?.title ?? "") : model.title
        window?.title = L("%@ — Terminal", t)
    }

    func start() {
        model.start()
    }

    /// Closes the window without asking (the session is closing).
    func forceCloseWindow() {
        model.close()
        window?.close()
    }

    func windowShouldClose(_ sender: NSWindow) -> Bool {
        return true
    }

    func windowWillClose(_ notification: Notification) {
        model.close()
        titleWatch = nil
        manager?.windowDidClose(self)
    }
}

/// Keeps the terminal windows of the SFTP sessions.
@MainActor
final class TerminalWindowManager {
    private(set) var controllers: [TerminalWindowController] = []

    func open(session: SessionModel) {
        let controller = TerminalWindowController(session: session, manager: self)
        if let last = controllers.last?.window, let window = controller.window {
            window.setFrameTopLeftPoint(NSPoint(x: last.frame.minX + 24, y: last.frame.maxY - 24))
        } else {
            controller.window?.center()
        }
        controllers.append(controller)
        controller.showWindow(nil)
        controller.window?.makeKeyAndOrderFront(nil)
        controller.start()
    }

    func windowDidClose(_ controller: TerminalWindowController) {
        controllers.removeAll(where: { c in c === controller })
    }

    func runningCount(of session: SessionModel) -> Int {
        return controllers.filter { c in c.session === session && c.model.isRunning }.count
    }

    var runningCount: Int {
        return controllers.filter { c in c.model.isRunning }.count
    }

    func closeWindows(of session: SessionModel) {
        for c in controllers where c.session === session {
            c.forceCloseWindow()
        }
    }
}
