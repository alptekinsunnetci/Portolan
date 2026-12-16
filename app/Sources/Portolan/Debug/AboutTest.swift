// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

#if DEBUG
import AppKit
import SwiftUI

/// Checks the About and Licenses windows of a debug build and takes their
/// pictures (MSC_SCREENSHOT_SET=about, .github/workflows/clicks.yml).
/// Results go to stderr and to about-<language>.txt (PASS/FAIL lines).
@MainActor
enum AboutTest {
    private static var lines: [String] = []
    private static var outputDir = ""
    private static var language = ""

    static func run(outputDir dir: String) async {
        outputDir = dir
        language = AppLanguage.coreLanguage
        lines = []

        AppDelegate.showAbout()
        guard let about = await ScreenshotTour.waitFor(seconds: 5, { () -> NSWindow? in
            guard let w = AboutWindow.current, w.isVisible else {
                return nil
            }
            return w
        }) else {
            record(false, "about window", "did not open")
            return
        }
        await ScreenshotTour.pause(1.5)
        let size = about.frame.size
        record(true, "about window", "\(Int(size.width)) x \(Int(size.height))")
        // It has to fit the smallest screens Portolan runs on (768 points
        // high, less the menu bar), in every language.
        let width = Int(size.width)
        let height = Int(size.height)
        let fits = (560...700).contains(width) && (450...720).contains(height)
        record(fits, "about size", "\(width) x \(height)")
        record(about.isKeyWindow, "about is key", "")
        record(!AboutInfo.version.isEmpty && !AboutInfo.version.hasPrefix("__"), "version", AboutInfo.versionText)
        record(!AboutInfo.build.isEmpty, "build number", AboutInfo.build)
        record(AboutInfo.system.hasPrefix("macOS "), "system", AboutInfo.system + " · " + AboutInfo.architecture)
        await ScreenshotTour.capture(about, "about-" + language)

        if language == "en" {
            about.appearance = NSAppearance(named: .darkAqua)
            await ScreenshotTour.pause(1)
            await ScreenshotTour.capture(about, "about-dark")
            about.appearance = nil
            await ScreenshotTour.pause(0.5)
        }

        // "Copy version information".
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(AboutInfo.summary, forType: .string)
        let copied = NSPasteboard.general.string(forType: .string) ?? ""
        record(copied.hasPrefix("Portolan " + AboutInfo.version), "summary", copied.replacingOccurrences(of: "\n", with: " | "))

        // The licenses.
        let entries = LicenseCatalog.load()
        record(entries.first?.name == "Portolan" && entries.first?.text.contains("Commons Clause") == true,
               "own license", entries.first.map { "\($0.name), \($0.text.count) characters" } ?? "none")
        for name in ["The Go programming language", "golang.org/x/crypto", "github.com/pkg/sftp", "SwiftTerm"] {
            let entry = entries.first(where: { $0.name == name })
            record(entry != nil && entry?.text.isEmpty == false, "license of \(name)",
                   entry.map { [$0.version, $0.kind].joined(separator: " ") } ?? "missing")
        }
        record(entries.dropFirst().allSatisfy { !$0.kind.isEmpty }, "license kinds",
               entries.map { "\($0.name)=\($0.kind)" }.joined(separator: ", "))

        LicensesWindow.show()
        guard let licenses = await ScreenshotTour.waitFor(seconds: 5, { () -> NSWindow? in
            guard let w = LicensesWindow.current, w.isVisible else {
                return nil
            }
            return w
        }) else {
            record(false, "licenses window", "did not open")
            return
        }
        await ScreenshotTour.pause(1.5)
        record(true, "licenses window", "\(Int(licenses.frame.width)) x \(Int(licenses.frame.height))")
        await ScreenshotTour.capture(licenses, "licenses-" + language)
        licenses.close()
        AboutWindow.close()
        await ScreenshotTour.pause(0.5)
        record(!(AboutWindow.current?.isVisible ?? false), "about closes", "")
    }

    private static func record(_ ok: Bool, _ name: String, _ detail: String) {
        let line = (ok ? "PASS " : "FAIL ") + name + (detail.isEmpty ? "" : ": " + detail)
        lines.append(line)
        ScreenshotTour.log(line)
        guard !outputDir.isEmpty else {
            return
        }
        let path = (outputDir as NSString).appendingPathComponent("about-\(language).txt")
        try? (lines.joined(separator: "\n") + "\n").write(toFile: path, atomically: true, encoding: .utf8)
    }
}
#endif
