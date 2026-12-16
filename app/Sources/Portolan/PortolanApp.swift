// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import SwiftUI

@main
@MainActor
struct PortolanApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var appDelegate
    @StateObject private var model = AppModel.shared

    init() {
        // Before AppModel reads its preferences.
        Migration.copyDefaults()
    }

    var body: some Scene {
        Window(Text(verbatim: "Portolan"), id: "main") {
            MainWindowView()
                .environmentObject(model)
        }
        .defaultSize(width: 1240, height: 780)
        .commands {
            AppCommands(model: model)
        }

        Settings {
            SettingsView()
                .environmentObject(model)
        }
    }
}
