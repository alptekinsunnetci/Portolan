// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit

/// Answer to "files already exist at the target".
enum ConflictChoice {
    case overwrite
    case skip
    case differentSizeOnly
    case cancel
}

/// AppKit alerts shown as window-modal sheets. AppKit queues sheets on a
/// window, so these never collide with each other; they attach to the
/// top-most sheet when one is open, so they are always visible.
@MainActor
enum Dialogs {
    /// The window an alert attaches to: the key (or main) window, or the
    /// sheet currently shown on it.
    static func hostWindow(_ preferred: NSWindow? = nil) -> NSWindow? {
        var window: NSWindow? = preferred ?? NSApp.keyWindow ?? NSApp.mainWindow
        if window == nil {
            window = NSApp.windows.first(where: { $0.isVisible && $0.canBecomeMain })
        }
        var guardCount = 0
        while let sheet = window?.attachedSheet, guardCount < 8 {
            window = sheet
            guardCount += 1
        }
        return window
    }

    /// Shows the alert as a sheet (or app-modal without a window) and waits.
    static func run(_ alert: NSAlert, window: NSWindow? = nil) async -> NSApplication.ModalResponse {
        guard let host = hostWindow(window), host.isVisible else {
            return alert.runModal()
        }
        return await withCheckedContinuation { (cont: CheckedContinuation<NSApplication.ModalResponse, Never>) in
            alert.beginSheetModal(for: host) { response in
                cont.resume(returning: response)
            }
        }
    }

    /// Makes the button react to Escape.
    static func makeCancel(_ button: NSButton) {
        button.keyEquivalent = "\u{1b}"
    }

    /// Shows an error or information message; does not wait.
    static func show(_ title: String, _ message: String, style: NSAlert.Style = .warning, window: NSWindow? = nil) {
        let alert = NSAlert()
        alert.alertStyle = style
        alert.messageText = title
        alert.informativeText = message
        alert.addButton(withTitle: L("Tamam"))
        Task { @MainActor in
            _ = await Dialogs.run(alert, window: window)
        }
    }

    static func error(_ title: String, _ error: Error, window: NSWindow? = nil) {
        show(title, error.localizedDescription, style: .warning, window: window)
    }

    /// Asks a yes/no question. Returns true for the confirm button.
    static func confirm(title: String, message: String, confirm: String,
                        destructive: Bool = false, style: NSAlert.Style = .warning,
                        window: NSWindow? = nil) async -> Bool {
        let alert = NSAlert()
        alert.alertStyle = style
        alert.messageText = title
        alert.informativeText = message
        let ok = alert.addButton(withTitle: confirm)
        if destructive {
            ok.hasDestructiveAction = true
        }
        let cancel = alert.addButton(withTitle: L("İptal"))
        makeCancel(cancel)
        let response = await run(alert, window: window)
        return response == .alertFirstButtonReturn
    }

    /// Asks for one line of text. Returns nil when canceled.
    static func input(title: String, message: String, initial: String = "",
                      placeholder: String = "", confirm: String,
                      window: NSWindow? = nil) async -> String? {
        let alert = NSAlert()
        alert.alertStyle = .informational
        alert.messageText = title
        alert.informativeText = message
        alert.addButton(withTitle: confirm)
        let cancel = alert.addButton(withTitle: L("İptal"))
        makeCancel(cancel)
        let field = NSTextField(frame: NSRect(x: 0, y: 0, width: 300, height: 24))
        field.stringValue = initial
        field.placeholderString = placeholder
        alert.accessoryView = field
        alert.window.initialFirstResponder = field
        let response = await run(alert, window: window)
        guard response == .alertFirstButtonReturn else {
            return nil
        }
        return field.stringValue
    }

    /// Asks what to do with names that already exist at the target.
    static func conflict(names: [String], upload: Bool, window: NSWindow? = nil) async -> ConflictChoice {
        let shown = names.prefix(12).joined(separator: "\n")
        var list = shown
        if names.count > 12 {
            list += "\n" + L("… ve %ld dosya daha", names.count - 12)
        }
        let alert = NSAlert()
        alert.alertStyle = .warning
        alert.messageText = L("Dosyalar zaten var")
        if upload {
            alert.informativeText = L("Şu dosyalar sunucuda zaten var:\n\n%@", list)
        } else {
            alert.informativeText = L("Şu dosyalar bilgisayarda zaten var:\n\n%@", list)
        }
        alert.addButton(withTitle: L("Üzerine yaz"))
        alert.addButton(withTitle: L("Atla"))
        alert.addButton(withTitle: L("Yalnızca farklı boyuttakileri"))
        let cancel = alert.addButton(withTitle: L("İptal"))
        makeCancel(cancel)
        let response = await run(alert, window: window)
        switch response {
        case .alertFirstButtonReturn:
            return .overwrite
        case .alertSecondButtonReturn:
            return .skip
        case .alertThirdButtonReturn:
            return .differentSizeOnly
        default:
            return .cancel
        }
    }
}
