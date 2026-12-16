// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// Menu bar commands.
@MainActor
struct AppCommands: Commands {
    @ObservedObject var model: AppModel

    private var mainCommandsDisabled: Bool {
        return model.store.locked || model.initError != nil
    }

    private var fileCommandsDisabled: Bool {
        return mainCommandsDisabled || model.editorIsKey || model.selectedSession == nil
            || model.selectedSession?.hasFilePanes == false
    }

    private var terminalDisabled: Bool {
        guard !mainCommandsDisabled, let s = model.selectedSession else {
            return true
        }
        return !Proto.isSSH(s.info?.protocolID ?? s.profile.protocolID)
    }

    var body: some Commands {
        CommandGroup(replacing: .appInfo) {
            Button(L("Portolan hakkında")) {
                AppDelegate.showAbout()
            }
            Button(L("Güncellemeleri denetle…")) {
                Updater.shared.checkNow()
            }
        }

        CommandGroup(replacing: .newItem) {
            Button(L("Yeni bağlantı…")) {
                model.newProfile()
            }
            .keyboardShortcut("n", modifiers: [.command])
            .disabled(mainCommandsDisabled)

            Button(L("Yeni bağlantı klasörü…")) {
                Task { await model.newFolder(in: model.selectedFolder ?? "") }
            }
            .keyboardShortcut("n", modifiers: [.command, .shift])
            .disabled(mainCommandsDisabled)

            Button(L("Bağlan")) {
                model.connectSelectedProfile()
            }
            .keyboardShortcut("o", modifiers: [.command])
            .disabled(mainCommandsDisabled || model.selectedProfile == nil)

            Button(L("Yeni terminal")) {
                model.openTerminalForSelectedSession()
            }
            .keyboardShortcut("t", modifiers: [.command])
            .disabled(terminalDisabled)
        }

        CommandGroup(replacing: .saveItem) {
            Button(L("Pencereyi kapat")) {
                NSApp.keyWindow?.performClose(nil)
            }
            .keyboardShortcut("w", modifiers: [.command])

            Button(L("Kaydet")) {
                NSApp.sendAction(#selector(EditorWindowController.saveDocument(_:)), to: nil, from: nil)
            }
            .keyboardShortcut("s", modifiers: [.command])
            .disabled(!model.editorIsKey)

            Divider()

            Button(L("Oturumu kapat")) {
                model.closeSelectedSession()
            }
            .keyboardShortcut("w", modifiers: [.command, .shift])
            .disabled(mainCommandsDisabled || model.selectedSession == nil)
        }

        TextEditingCommands()

        CommandGroup(after: .pasteboard) {
            Divider()
            Button(L("Seçilenleri aç")) {
                model.selectedSession?.openFocusedSelection()
            }
            .keyboardShortcut(.downArrow, modifiers: [.command])
            .disabled(fileCommandsDisabled || model.selectedSession?.focusedPane == nil)
            Button(L("Seçilenleri sil…")) {
                model.selectedSession?.deleteFocusedSelection()
            }
            .keyboardShortcut(.delete, modifiers: [.command])
            .disabled(fileCommandsDisabled || model.selectedSession?.focusedPane == nil)
        }

        CommandGroup(after: .toolbar) {
            Button(L("Yenile")) {
                model.selectedSession?.refreshFocusedPane()
            }
            .keyboardShortcut("r", modifiers: [.command])
            .disabled(fileCommandsDisabled)

            Toggle(L("Gizli dosyaları göster"), isOn: $model.showHiddenLocal)
                .keyboardShortcut(".", modifiers: [.command, .shift])
                .disabled(model.editorIsKey)

            Divider()
        }

        CommandGroup(replacing: .help) {
            Button(L("Proje sayfası")) {
                AppDelegate.openProjectPage()
            }
        }
    }
}
