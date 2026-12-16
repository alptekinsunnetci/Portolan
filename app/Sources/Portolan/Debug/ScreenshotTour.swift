// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

#if DEBUG
import AppKit
import SwiftUI

/// Takes the README screenshots (debug builds only; release builds do not
/// contain this file's code). Started by .github/workflows/screenshots.yml:
///
///     MSC_SCREENSHOTS=<folder> MSC_SCREENSHOT_SET=full|main|unlock|clicks|terminal|about Portolan
///
/// It needs tools/demoserver on 127.0.0.1:2222 (user and password "demo")
/// with its sample site, and example.com pointing at 127.0.0.1.
@MainActor
enum ScreenshotTour {
    private static let env = ProcessInfo.processInfo.environment
    /// Where capture writes; the update test sets it too.
    static var outputDir = ""
    private static let localSite = NSHomeDirectory() + "/Sites/example.com"
    private static let remoteSite = "/var/www/example.com"

    static func startIfRequested() {
        guard let dir = env["MSC_SCREENSHOTS"], !dir.isEmpty else {
            return
        }
        outputDir = dir
        try? FileManager.default.createDirectory(atPath: dir, withIntermediateDirectories: true)
        Task { @MainActor in
            await run(set: env["MSC_SCREENSHOT_SET"] ?? "full")
            log("finished")
            exit(0)
        }
    }

    // MARK: - Scenario

    private static func run(set: String) async {
        let app = AppModel.shared
        let lang = AppLanguage.coreLanguage
        log("set \(set), language \(lang), screen \(NSScreen.main?.frame.size ?? .zero)")
        guard let window = await waitFor(seconds: 15, { mainWindow() }) else {
            log("no main window")
            return
        }
        // The mouse and terminal checks keep the window on the runner's
        // 1024 x 768 screen.
        if set == "clicks" || set == "terminal" {
            place(window, width: 1010, height: 700)
        } else {
            place(window, width: 1280, height: 800)
        }
        await pause(1.5)

        if set == "about" {
            await AboutTest.run(outputDir: outputDir)
            return
        }
        if set == "unlock" {
            await capture(window, "unlock")
            return
        }
        guard await waitFor(seconds: 10, { app.store.locked ? nil : true }) != nil else {
            log("store is locked")
            return
        }
        await seedProfiles()
        guard let profile = app.profiles.first(where: { $0.name == "example.com" }) else {
            log("no demo profile")
            return
        }

        // Connect, answering the password and host key questions.
        app.connect(profile)
        let connected = await waitFor(seconds: 30, { () -> SessionModel? in
            answerSheets()
            guard let s = app.sessions.first, s.isConnected,
                  !s.local.loading, !s.remote.loading,
                  !s.local.rows.isEmpty, !s.remote.rows.isEmpty else {
                return nil
            }
            return s
        })
        guard let session = connected else {
            log("could not connect")
            return
        }
        session.remote.load(remoteSite)
        _ = await waitFor(seconds: 10, { session.remote.path == remoteSite && !session.remote.loading ? true : nil })
        if set == "clicks" {
            await ClickTest.run(window: window, session: session, outputDir: outputDir)
            return
        }
        if set == "terminal" {
            await TerminalTest.run(window: window, session: session, outputDir: outputDir)
            return
        }

        // A few finished transfers, and the sync rule running.
        await enqueue(session, "upload", [localSite + "/index.php", localSite + "/hakkımızda.php",
                                          localSite + "/assets"], remoteSite)
        await enqueue(session, "download", [remoteSite + "/uploads/kampanya-afişi.jpg"], localSite + "/uploads")
        _ = await waitFor(seconds: 20, { session.transfers.count >= 3 && session.activeTransferCount == 0 ? true : nil })
        if let rule = session.profile.syncRules.first {
            do {
                try await Core.shared.send("sync.start", SyncRuleParams(profileID: session.profile.id,
                                                                         sessionID: session.coreID,
                                                                         ruleID: rule.id))
            } catch {
                log("sync.start: \(error.localizedDescription)")
            }
        }
        _ = await waitFor(seconds: 20, { session.runningRuleCount > 0 ? true : nil })
        await pause(3)
        session.remote.load(remoteSite, recordHistory: false, keepSelection: true)
        await pause(1)
        if let entry = session.remote.rows.first(where: { $0.name == "index.php" }) {
            session.remote.selection = [entry.id]
        }
        await pause(1)
        await capture(window, "main-" + lang)
        guard set == "full" else {
            return
        }

        // Sync: a new local file goes up by itself.
        session.bottomTab = .sync
        let page = localSite + "/kampanya.html"
        try? "<h1>Kampanya</h1>\n".write(toFile: page, atomically: true, encoding: .utf8)
        await pause(1)
        session.local.refresh()
        await pause(5)
        await capture(window, "sync")
        session.bottomTab = .transfers

        // Remote editor.
        app.editors.open(session: session, path: remoteSite + "/index.php", name: "index.php")
        if let editor = await waitFor(seconds: 15, { editorWindow(besides: window) }) {
            place(editor, width: 900, height: 560, offset: 140)
            await pause(2)
            await capture(editor, "editor")
            editor.performClose(nil)
            await pause(1)
        } else {
            log("no editor window")
        }

        // An SSH session with its terminal.
        await TerminalTest.readmeShot(window: window)
        app.sidebarSelection = .session(session.id)
        await pause(1)

        // Connection settings.
        app.editProfile(profile)
        if let sheet = await waitFor(seconds: 10, { window.attachedSheet }) {
            await pause(1.5)
            await capture(sheet, "connection")
            if let id = app.currentSheet?.id {
                app.finishSheet(id)
            }
            await pause(1)
        } else {
            log("no profile sheet")
        }

        // Remote Desktop connection settings.
        if let rdp = app.profiles.first(where: { $0.name == "dc01.example.com" }) {
            app.editProfile(rdp)
            if let sheet = await waitFor(seconds: 10, { window.attachedSheet }) {
                await pause(1.5)
                await capture(sheet, "connection-rdp")
                if let id = app.currentSheet?.id {
                    app.finishSheet(id)
                }
                await pause(1)
            } else {
                log("no RDP profile sheet")
            }
        }

        // The next start (MSC_SCREENSHOT_SET=unlock) asks for the master password.
        do {
            try await Core.shared.send("store.setMasterPassword",
                                       MasterPasswordParams(current: nil, new: "demo-master-password"))
        } catch {
            log("setMasterPassword: \(error.localizedDescription)")
        }
    }

    private static func seedProfiles() async {
        let app = AppModel.shared
        guard !app.profiles.contains(where: { $0.name == "example.com" }) else {
            return
        }
        var site = Profile()
        site.name = "example.com"
        site.protocolID = Proto.sftp
        site.host = "example.com"
        site.port = 2222
        site.user = "demo"
        site.localDir = localSite
        site.remoteDir = remoteSite
        var rule = SyncRule()
        rule.localDir = localSite
        rule.remoteDir = remoteSite
        rule.excludes = "*.tmp; .git; node_modules"
        rule.autoStart = false
        site.syncRules = [rule]

        var shop = Profile()
        shop.name = "shop.example.com"
        shop.protocolID = Proto.ftps
        shop.host = "shop.example.com"
        shop.user = "shop"

        var blog = Profile()
        blog.name = "blog.example.com"
        blog.protocolID = Proto.ftp
        blog.host = "blog.example.com"
        blog.user = "blog"

        var staging = Profile()
        staging.name = "staging.example.com"
        staging.protocolID = Proto.sftp
        staging.host = "staging.example.com"
        staging.user = "deploy"
        staging.authType = AuthKind.key
        staging.keyPath = NSHomeDirectory() + "/.ssh/id_ed25519"

        var shell = Profile()
        shell.name = "example.com (SSH)"
        shell.protocolID = Proto.ssh
        shell.host = "example.com"
        shell.port = 2222
        shell.user = "demo"

        let names = demoNames()
        var dc = Profile()
        dc.name = "dc01.example.com"
        dc.protocolID = Proto.rdp
        dc.host = "dc01.example.com"
        dc.port = 3389
        dc.user = "EXAMPLE\\" + names.admin
        dc.rdpResolution = "1920x1080"
        dc.rdpKeyboard = names.keyboard

        var rds = Profile()
        rds.name = "rds.example.com"
        rds.protocolID = Proto.rdp
        rds.host = "rds.example.com"
        rds.port = 3389
        rds.user = "EXAMPLE\\" + names.office

        // Saved connections sorted into folders.
        site.folder = names.sites
        shell.folder = names.sites
        staging.folder = names.sites
        blog.folder = names.sites + "/" + names.archive
        shop.folder = names.shop
        dc.folder = names.windows
        rds.folder = names.windows

        for p in [site, shell, shop, blog, staging, dc, rds] {
            do {
                let _: Profile = try await Core.shared.call("profiles.save", ProfileParams(profile: p))
            } catch {
                log("profiles.save \(p.name): \(error.localizedDescription)")
            }
        }
        await app.reloadProfiles()
    }

    /// Folder and user names of the demo connections, in the app's
    /// language, and the matching Windows keyboard layout.
    private static func demoNames() -> (sites: String, archive: String, shop: String, windows: String,
                                        admin: String, office: String, keyboard: String) {
        switch AppLanguage.coreLanguage {
        case "tr":
            return ("Web siteleri", "Arşiv", "Mağaza", "Windows sunucuları", "yonetici", "muhasebe", "0000041F")
        case "de":
            return ("Websites", "Archiv", "Shop", "Windows-Server", "admin", "buchhaltung", "00000407")
        case "ru":
            return ("Сайты", "Архив", "Магазин", "Серверы Windows", "admin", "buhgalteriya", "00000419")
        case "az":
            return ("Veb saytlar", "Arxiv", "Mağaza", "Windows serverləri", "admin", "muhasibat", "0000042C")
        default:
            return ("Websites", "Archive", "Shop", "Windows servers", "admin", "accounting", "00000409")
        }
    }

    /// Answers the password and host key sheets the way a user would.
    static func answerSheets() {
        let app = AppModel.shared
        guard let sheet = app.currentSheet else {
            return
        }
        switch sheet {
        case .credential(let request):
            app.finishSheet(sheet.id)
            request.completion(("demo", false))
        case .prompt(let prompt):
            app.answerPrompt(prompt, accept: true)
        default:
            break
        }
    }

    private static func enqueue(_ session: SessionModel, _ direction: String, _ sources: [String], _ target: String) async {
        let params = TransferParams(sessionID: session.coreID, direction: direction, sources: sources,
                                    targetDir: target, skip: nil, skipSameSize: nil)
        do {
            let _: EnqueueResult = try await Core.shared.call("transfer.enqueue", params)
        } catch {
            log("transfer.enqueue: \(error.localizedDescription)")
        }
    }

    // MARK: - Windows

    private static func mainWindow() -> NSWindow? {
        return NSApp.windows.first(where: { w in
            w.isVisible && w.sheetParent == nil && !(w is NSPanel)
                && !(w.windowController is EditorWindowController)
                && !(w.windowController is TerminalWindowController)
        })
    }

    static func editorWindow(besides main: NSWindow) -> NSWindow? {
        return NSApp.windows.first(where: { w in
            w !== main && w.isVisible && w.windowController is EditorWindowController
        })
    }

    private static func place(_ window: NSWindow, width: CGFloat, height: CGFloat, offset: CGFloat = 0) {
        guard let screen = window.screen ?? NSScreen.main else {
            return
        }
        // The runner's screen is small (1024 x 768); the window may extend
        // below it, screencapture -l still gets all of it.
        let area = screen.visibleFrame
        let frame = NSRect(x: area.minX + 10 + offset, y: area.maxY - 10 - height - offset,
                           width: width, height: height)
        window.setFrame(frame, display: true, animate: false)
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
        log("window frame \(window.frame)")
    }

    // MARK: - Capturing

    /// Saves <name>.png with screencapture (window with its shadow) and
    /// <name>-view.png drawn by AppKit, in case the first one is blank.
    static func capture(_ window: NSWindow, _ name: String) async {
        window.displayIfNeeded()
        let path = (outputDir as NSString).appendingPathComponent(name + ".png")
        let number = window.windowNumber
        let status = await Task.detached { () -> Int32 in
            let p = Process()
            p.executableURL = URL(fileURLWithPath: "/usr/sbin/screencapture")
            p.arguments = ["-x", "-l\(number)", path]
            do {
                try p.run()
                p.waitUntilExit()
                return p.terminationStatus
            } catch {
                return -1
            }
        }.value
        log("\(name): screencapture exit \(status)")

        if let view = window.contentView?.superview ?? window.contentView,
           let rep = view.bitmapImageRepForCachingDisplay(in: view.bounds) {
            view.cacheDisplay(in: view.bounds, to: rep)
            if let data = rep.representation(using: .png, properties: [:]) {
                let viewPath = (outputDir as NSString).appendingPathComponent(name + "-view.png")
                try? data.write(to: URL(fileURLWithPath: viewPath))
            }
        }
    }

    // MARK: - Helpers

    static func waitFor<T>(seconds: Double, _ check: @MainActor () -> T?) async -> T? {
        let deadline = Date().addingTimeInterval(seconds)
        while Date() < deadline {
            if let value = check() {
                return value
            }
            await pause(0.25)
        }
        return nil
    }

    static func pause(_ seconds: Double) async {
        try? await Task.sleep(nanoseconds: UInt64(seconds * 1_000_000_000))
    }

    static func log(_ text: String) {
        FileHandle.standardError.write(Data(("[screenshots] " + text + "\n").utf8))
    }
}
#endif
