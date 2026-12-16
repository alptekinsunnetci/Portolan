// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

#if DEBUG
import AppKit
import SwiftTerm

/// Terminal checks (debug builds only), run by the "terminal" set of
/// ScreenshotTour against tools/demoserver and its simulated shell. Keys are
/// posted as real key events, so they go through SwiftTerm's keyboard
/// handling. Writes terminal.txt with one PASS or FAIL line per check.
@MainActor
enum TerminalTest {
    private static var lines: [String] = []

    static func run(window: NSWindow, session: SessionModel, outputDir: String) async {
        let app = AppModel.shared

        // 1. A terminal window on the SFTP session.
        session.openTerminal()
        guard let controller = await ScreenshotTour.waitFor(seconds: 10, { app.terminalWindows.controllers.last }),
              let termWindow = controller.window else {
            record(false, "terminal window opens", "no window")
            save(outputDir)
            return
        }
        let model = controller.model
        termWindow.setFrame(NSRect(x: 40, y: 60, width: 760, height: 460), display: true)
        termWindow.makeKeyAndOrderFront(nil)
        let prompt = await waitText(model, "demo@example.com")
        record(prompt, "terminal window shows the prompt", tail(model))
        record(model.phase == .running, "terminal is running", "\(model.phase)")
        record(termWindow.title.contains("demo@"), "window title", termWindow.title)
        record(termWindow.firstResponder === model.view, "terminal has the keyboard focus",
               String(describing: termWindow.firstResponder))

        await typeLine(termWindow, "pwd")
        record(await waitText(model, "\n/home/demo\n"), "typing pwd + Return runs it", tail(model))

        await typeLine(termWindow, "echo merhaba-dünya-ğüşİ")
        record(await waitCount(model, "merhaba-dünya-ğüşİ", 2), "UTF-8 typed and shown", tail(model))

        await typeLine(termWindow, "cd /var/www/example.com && ls")
        record(await waitText(model, "hakkımızda.php"), "ls lists the site", tail(model))

        // 2. Resizing the window changes the shell's size.
        termWindow.setFrame(NSRect(x: 40, y: 60, width: 900, height: 520), display: true)
        await ScreenshotTour.pause(1)
        let term = model.view.getTerminal()
        await typeLine(termWindow, "stty size")
        let size = "\(term.rows) \(term.cols)"
        record(await waitText(model, "\n" + size + "\n"), "stty size follows the window (\(size))", tail(model))

        // 3. Lots of output arrives complete and in order.
        await typeLine(termWindow, "seq 20000")
        let seqOK = await waitText(model, "\n19999\n20000\n", seconds: 30)
        record(seqOK, "seq 20000 arrives in order", tail(model))
        await ScreenshotTour.pause(0.5)

        // 4. Control keys.
        await type(termWindow, "abc")
        await pressControl(termWindow, "c")
        record(await waitText(model, "abc^C\n"), "Ctrl-C cancels the line", tail(model))
        await type(termWindow, "xyz")
        await pressKey(termWindow, characters: "\u{7f}", keyCode: 51) // Delete (backspace)
        await pressReturn(termWindow)
        record(await waitText(model, "demosh: xy: command not found"), "Backspace edits the line", tail(model))
        await ScreenshotTour.capture(termWindow, "terminal-window")

        // 5. Exit, then Return restarts the shell in the same window.
        await typeLine(termWindow, "exit 7")
        let ended = await ScreenshotTour.waitFor(seconds: 10, { model.endedText })
        record(ended?.contains("7") ?? false, "exit 7 ends the shell", ended ?? "still \(model.phase)")
        record(session.runningTerminalCount == 0, "no shell left after exit", "\(session.runningTerminalCount)")
        await ScreenshotTour.pause(1)
        await ScreenshotTour.capture(termWindow, "terminal-ended")
        await pressReturn(termWindow)
        let restarted = await ScreenshotTour.waitFor(seconds: 10, { model.phase == .running ? true : nil }) != nil
        record(restarted, "Return restarts the shell", "\(model.phase)")
        record(await waitCount(model, "demo@example.com", 3), "new prompt after restart", tail(model))

        // 6. Closing the window ends the shell.
        termWindow.performClose(nil)
        let gone = await ScreenshotTour.waitFor(seconds: 5, { session.runningTerminalCount == 0 && app.terminalWindows.controllers.isEmpty ? true : nil }) != nil
        record(gone, "closing the window ends the shell", "\(session.runningTerminalCount) shells, \(app.terminalWindows.controllers.count) windows")

        // 7. An SSH (terminal) session.
        await sshSession(window: window)

        save(outputDir)
    }

    /// Connects the demo SSH profile and returns its session.
    private static func connectSSH() async -> SessionModel? {
        let app = AppModel.shared
        guard let profile = app.profiles.first(where: { $0.protocolID == Proto.ssh }) else {
            return nil
        }
        app.connect(profile)
        return await ScreenshotTour.waitFor(seconds: 30, { () -> SessionModel? in
            ScreenshotTour.answerSheets()
            return app.sessions.first(where: { $0.profile.id == profile.id && $0.isConnected })
        })
    }

    /// The README picture of an SSH session (ScreenshotTour, set "full").
    static func readmeShot(window: NSWindow) async {
        guard let session = await connectSSH(),
              let terminal = await ScreenshotTour.waitFor(seconds: 10, { session.terminals.first }) else {
            ScreenshotTour.log("no ssh session")
            return
        }
        window.makeKeyAndOrderFront(nil)
        _ = await waitText(terminal, "demo@example.com")
        await ScreenshotTour.pause(0.5)
        await typeLine(window, "cd /var/www/example.com")
        await typeLine(window, "ls -l")
        _ = await waitText(terminal, "sitemap.xml")
        await type(window, "uptime")
        await pressReturn(window)
        _ = await waitText(terminal, "load average")
        await ScreenshotTour.pause(1)
        await ScreenshotTour.capture(window, "terminal")
    }

    private static func sshSession(window: NSWindow) async {
        guard let session = await connectSSH() else {
            record(false, "ssh session connects", "not connected")
            return
        }
        window.makeKeyAndOrderFront(nil)
        guard let first = await ScreenshotTour.waitFor(seconds: 10, { session.terminals.first }) else {
            record(false, "ssh session opens a terminal", "no terminal")
            return
        }
        record(await waitText(first, "demo@example.com"), "ssh session opens a terminal by itself", tail(first))
        record(session.isTerminalSession && session.info?.protocolLabel == "SSH", "session is an SSH session",
               session.info?.subtitle ?? "")
        await ScreenshotTour.pause(0.5)
        record(window.firstResponder === first.view, "embedded terminal has the focus", String(describing: window.firstResponder))
        await typeLine(window, "whoami")
        record(await waitText(first, "\ndemo\n"), "typing in the embedded terminal", tail(first))

        // A second tab, then close it.
        session.openTerminal()
        let second = await ScreenshotTour.waitFor(seconds: 10, { session.terminals.count == 2 ? session.terminals.last : nil })
        if let second = second {
            record(await waitText(second, "demo@example.com"), "second terminal tab", tail(second))
            record(session.selectedTerminal == second.id, "new tab is selected", "")
            session.closeTerminal(second)
            await ScreenshotTour.pause(0.5)
            record(session.terminals.count == 1 && session.runningTerminalCount == 1, "closing a tab",
                   "\(session.terminals.count) tabs, \(session.runningTerminalCount) shells")
        } else {
            record(false, "second terminal tab", "\(session.terminals.count) tabs")
        }

        // Disconnect: the shell ends; reconnect: a new shell in the same tab.
        try? await Core.shared.send("session.disconnect", SessionParams(sessionID: session.coreID))
        let ended = await ScreenshotTour.waitFor(seconds: 10, { first.endedText })
        record(ended != nil, "disconnect ends the shell", ended ?? "\(first.phase)")
        await session.reconnect()
        let back = await ScreenshotTour.waitFor(seconds: 15, { first.phase == .running ? true : nil }) != nil
        record(back, "reconnect starts a new shell", "\(first.phase)")
        record(await waitCount(first, "demo@example.com", 2), "prompt after reconnect", tail(first))

        // For the README.
        await typeLine(window, "clear")
        await ScreenshotTour.pause(0.5)
        await typeLine(window, "cd /var/www/example.com")
        await typeLine(window, "ls -l")
        _ = await waitText(first, "sitemap.xml")
        await ScreenshotTour.pause(1)
        await ScreenshotTour.capture(window, "terminal-ssh")
    }

    // MARK: - Keys

    private static func post(_ window: NSWindow, characters: String, ignoring: String, keyCode: UInt16,
                             flags: NSEvent.ModifierFlags = []) {
        for type in [NSEvent.EventType.keyDown, NSEvent.EventType.keyUp] {
            guard let event = NSEvent.keyEvent(with: type, location: .zero, modifierFlags: flags,
                                               timestamp: ProcessInfo.processInfo.systemUptime,
                                               windowNumber: window.windowNumber, context: nil,
                                               characters: characters, charactersIgnoringModifiers: ignoring,
                                               isARepeat: false, keyCode: keyCode) else {
                continue
            }
            NSApp.postEvent(event, atStart: false)
        }
    }

    private static func type(_ window: NSWindow, _ text: String) async {
        for ch in text {
            let s = String(ch)
            post(window, characters: s, ignoring: s, keyCode: 0)
            await ScreenshotTour.pause(0.02)
        }
    }

    private static func pressReturn(_ window: NSWindow) async {
        post(window, characters: "\r", ignoring: "\r", keyCode: 36)
        await ScreenshotTour.pause(0.1)
    }

    private static func pressKey(_ window: NSWindow, characters: String, keyCode: UInt16) async {
        post(window, characters: characters, ignoring: characters, keyCode: keyCode)
        await ScreenshotTour.pause(0.05)
    }

    private static func pressControl(_ window: NSWindow, _ letter: String) async {
        let code = letter.unicodeScalars.first.map { UInt32($0.value) - 96 } ?? 0
        let control = String(UnicodeScalar(UInt8(code)))
        post(window, characters: control, ignoring: letter, keyCode: 8, flags: [.control])
        await ScreenshotTour.pause(0.1)
    }

    private static func typeLine(_ window: NSWindow, _ text: String) async {
        await type(window, text)
        await pressReturn(window)
    }

    // MARK: - Screen

    /// The terminal's text (scrollback and screen), lines joined with "\n".
    private static func text(_ model: TerminalModel) -> String {
        let data = model.view.getTerminal().getBufferAsData(kind: .normal)
        return String(decoding: data, as: UTF8.self)
    }

    private static func tail(_ model: TerminalModel) -> String {
        let lines = text(model).split(separator: "\n", omittingEmptySubsequences: true)
        return lines.suffix(3).joined(separator: " | ")
    }

    private static func waitText(_ model: TerminalModel, _ want: String, seconds: Double = 10) async -> Bool {
        return await ScreenshotTour.waitFor(seconds: seconds, { text(model).contains(want) ? true : nil }) != nil
    }

    private static func waitCount(_ model: TerminalModel, _ want: String, _ count: Int) async -> Bool {
        return await ScreenshotTour.waitFor(seconds: 10, {
            text(model).components(separatedBy: want).count - 1 >= count ? true : nil
        }) != nil
    }

    private static func record(_ ok: Bool, _ name: String, _ detail: String) {
        let line = (ok ? "PASS " : "FAIL ") + name + ": " + detail
        lines.append(line)
        ScreenshotTour.log(line)
    }

    private static func save(_ dir: String) {
        let path = (dir as NSString).appendingPathComponent("terminal.txt")
        try? (lines.joined(separator: "\n") + "\n").write(toFile: path, atomically: true, encoding: .utf8)
    }
}
#endif
