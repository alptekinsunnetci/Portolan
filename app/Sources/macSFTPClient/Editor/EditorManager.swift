// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit

/// Keeps the open editor windows.
@MainActor
final class EditorManager {
    private(set) var controllers: [EditorWindowController] = []
    /// Remote files being opened, to ignore double requests.
    private var opening = Set<String>()

    private func key(_ session: SessionModel, _ path: String) -> String {
        return session.id.uuidString + "\u{0}" + path
    }

    /// Opens a remote file in an editor window, or brings its window forward.
    func open(session: SessionModel, path: String, name: String) {
        if let existing = controllers.first(where: { c in c.session === session && c.path == path }) {
            existing.window?.makeKeyAndOrderFront(nil)
            return
        }
        let k = key(session, path)
        guard !opening.contains(k) else {
            return
        }
        opening.insert(k)
        session.appendLocalLog(L("Düzenlemek için açılıyor: %@", path))
        Task {
            defer { self.opening.remove(k) }
            await AppModel.shared.loadEncodingsIfNeeded()
            do {
                let doc: EditorDoc = try await Core.shared.call("editor.open",
                                                                EditorOpenParams(sessionID: session.coreID, path: path, encoding: nil))
                if session.isClosed {
                    try? await Core.shared.send("editor.close", DocParams(docID: doc.docID))
                    return
                }
                self.show(doc: doc, session: session)
            } catch let error as CoreError {
                switch error.code {
                case .binary, .tooLarge:
                    Dialogs.show(L("Düzenle"), error.message, style: .informational)
                default:
                    session.appendLocalLog(L("Açılamadı: %@: %@", path, error.message))
                    Dialogs.show(L("Düzenle"), L("%@ açılamadı:\n%@", name, error.message))
                }
            } catch {
                Dialogs.show(L("Düzenle"), L("%@ açılamadı:\n%@", name, error.localizedDescription))
            }
        }
    }

    private func show(doc: EditorDoc, session: SessionModel) {
        let controller = EditorWindowController(doc: doc, session: session, manager: self,
                                                encodings: AppModel.shared.encodings)
        if let last = controllers.last?.window, let window = controller.window {
            window.setFrameTopLeftPoint(NSPoint(x: last.frame.minX + 24, y: last.frame.maxY - 24))
        } else {
            controller.window?.center()
        }
        controllers.append(controller)
        controller.showWindow(nil)
        controller.window?.makeKeyAndOrderFront(nil)
    }

    func editorDidClose(_ controller: EditorWindowController) {
        controllers.removeAll(where: { c in c === controller })
        editorKeyChanged(false)
    }

    func editorKeyChanged(_ isKey: Bool) {
        let anyKey = controllers.contains(where: { c in c.window?.isKeyWindow ?? false })
        AppModel.shared.editorIsKey = isKey || anyKey
    }

    func dirtyCount(of session: SessionModel) -> Int {
        return controllers.filter { c in c.session === session && c.isDirty }.count
    }

    /// Closes the editors of a session, asking about unsaved changes.
    /// Returns false when the user canceled.
    func closeEditors(of session: SessionModel) async -> Bool {
        let list = controllers.filter { c in c.session === session }
        for c in list where c.isDirty {
            let ok = await c.askToSave()
            if !ok {
                return false
            }
        }
        for c in list {
            c.forceCloseWindow()
        }
        return true
    }

    /// Asks about every editor with unsaved changes before quitting.
    func closeAllEditorsForQuit() async -> Bool {
        for c in controllers where c.isDirty {
            let ok = await c.askToSave()
            if !ok {
                return false
            }
        }
        for c in controllers {
            c.forceCloseWindow()
        }
        return true
    }

    /// Updates window titles after a session got its info.
    func refreshTitles() {
        for c in controllers {
            c.updateTitle()
        }
    }
}
