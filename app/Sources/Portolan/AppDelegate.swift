// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    /// Set when the user already agreed to quit (e.g. restarting for a new language).
    static var quitConfirmed = false
    private var askingToQuit = false

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSWindow.allowsAutomaticWindowTabbing = false
        #if DEBUG
        ScreenshotTour.startIfRequested()
        #endif
        Updater.shared.start()
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        return false
    }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        if AppDelegate.quitConfirmed {
            return .terminateNow
        }
        if askingToQuit {
            return .terminateCancel
        }
        askingToQuit = true
        Task { @MainActor in
            let ok = await AppModel.shared.confirmQuit()
            self.askingToQuit = false
            NSApp.reply(toApplicationShouldTerminate: ok)
        }
        return .terminateLater
    }

    // MARK: - About

    static var appVersion: String {
        let info = Bundle.main.infoDictionary
        let short = info?["CFBundleShortVersionString"] as? String ?? ""
        if !short.isEmpty {
            return short
        }
        let core = AppModel.shared.coreVersion
        return core.isEmpty ? "1.0" : core
    }

    static func showAbout() {
        let credits = NSMutableAttributedString()
        let paragraph = NSMutableParagraphStyle()
        paragraph.alignment = .center
        let baseAttributes: [NSAttributedString.Key: Any] = [
            .font: NSFont.systemFont(ofSize: 11),
            .foregroundColor: NSColor.labelColor,
            .paragraphStyle: paragraph,
        ]
        credits.append(NSAttributedString(string: L("Çoklu oturum destekli SFTP / FTP / FTPS istemcisi, SSH terminali ve Uzak Masaüstü (RDP) istemcisi: aktarım kuyruğu, uzak dosya düzenleme ve otomatik klasör eşitleme.") + "\n\n",
                                          attributes: baseAttributes))
        credits.append(NSAttributedString(string: "© 2026 Alptekin Sünnetci\n", attributes: baseAttributes))
        var linkAttributes = baseAttributes
        if let url = URL(string: "https://alptekin.sunnetci.net") {
            linkAttributes[.link] = url
        }
        credits.append(NSAttributedString(string: "https://alptekin.sunnetci.net", attributes: linkAttributes))

        NSApp.orderFrontStandardAboutPanel(options: [
            NSApplication.AboutPanelOptionKey.credits: credits,
            NSApplication.AboutPanelOptionKey.applicationVersion: appVersion,
        ])
        NSApp.activate(ignoringOtherApps: true)
    }

    static func openProjectPage() {
        if let url = URL(string: "https://alptekin.sunnetci.net") {
            NSWorkspace.shared.open(url)
        }
    }

    // MARK: - Restart

    /// Quits (after the usual questions) and starts the app again once this
    /// process has exited.
    static func restart() {
        Task { @MainActor in
            let ok = await AppModel.shared.confirmQuit()
            guard ok else {
                return
            }
            do {
                try AppDelegate.relaunch()
            } catch {
                Dialogs.error(L("Hata"), error)
            }
        }
    }

    /// Quits without asking and opens the app bundle again once this
    /// process has exited; then deletes the given folders (an update leaves
    /// the old app in one). Only folders an update created are deleted.
    static func relaunch(removing folders: [String] = []) throws {
        let safe = folders.filter { path in
            path.hasPrefix("/") && (path as NSString).lastPathComponent.contains("Portolan-update-")
        }
        let pid = ProcessInfo.processInfo.processIdentifier
        let task = Process()
        task.executableURL = URL(fileURLWithPath: "/bin/sh")
        task.arguments = [
            "-c",
            "pid=$1; app=$2; shift 2; while kill -0 \"$pid\" 2>/dev/null; do sleep 0.2; done; /usr/bin/open -n \"$app\"; [ $# -eq 0 ] || /bin/rm -rf -- \"$@\"",
            "sh",
            String(pid),
            Bundle.main.bundleURL.path,
        ] + safe
        try task.run()
        AppDelegate.quitConfirmed = true
        NSApp.terminate(nil)
    }
}
