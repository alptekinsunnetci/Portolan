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
            let pid = ProcessInfo.processInfo.processIdentifier
            let bundlePath = Bundle.main.bundleURL.path
            let task = Process()
            task.executableURL = URL(fileURLWithPath: "/bin/sh")
            task.arguments = [
                "-c",
                "while kill -0 \"$1\" 2>/dev/null; do sleep 0.2; done; /usr/bin/open -n \"$2\"",
                "sh",
                String(pid),
                bundlePath,
            ]
            do {
                try task.run()
            } catch {
                Dialogs.error(L("Hata"), error)
                return
            }
            AppDelegate.quitConfirmed = true
            NSApp.terminate(nil)
        }
    }
}
