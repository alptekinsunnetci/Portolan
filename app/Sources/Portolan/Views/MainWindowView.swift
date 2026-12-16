// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// Root of the main window: init error, unlock screen or the split view.
/// Every sheet of the main window is presented here, one at a time.
@MainActor
struct MainWindowView: View {
    @EnvironmentObject var model: AppModel

    var body: some View {
        rootContent
            .frame(minWidth: 1000, minHeight: 640)
            .sheet(item: sheetBinding) { sheet in
                AppSheetView(sheet: sheet)
                    .environmentObject(model)
            }
    }

    @ViewBuilder
    private var rootContent: some View {
        if let message = model.initError {
            InitErrorView(message: message)
        } else if model.store.locked {
            UnlockView()
        } else {
            MainSplitView()
        }
    }

    private var sheetBinding: Binding<AppSheet?> {
        return Binding<AppSheet?>(
            get: { model.currentSheet },
            set: { _ in
                // Sheets are closed by their own buttons (finishSheet).
            }
        )
    }
}

@MainActor
struct AppSheetView: View {
    let sheet: AppSheet

    var body: some View {
        switch sheet {
        case .prompt(let prompt):
            PromptSheet(prompt: prompt)
        case .credential(let request):
            CredentialSheet(request: request)
        case .profileEditor(let request):
            ProfileEditorView(request: request)
        case .syncRule(let request):
            SyncRuleEditorView(request: request)
        }
    }
}

@MainActor
struct InitErrorView: View {
    let message: String

    var body: some View {
        VStack(spacing: 14) {
            Image(systemName: "exclamationmark.octagon.fill")
                .font(.system(size: 44))
                .foregroundColor(.red)
            Text(L("Program başlatılamadı"))
                .font(.title2)
            Text(verbatim: message)
                .textSelection(.enabled)
                .multilineTextAlignment(.center)
                .frame(maxWidth: 520)
            Button(L("Çıkış")) {
                NSApp.terminate(nil)
            }
        }
        .padding(40)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

@MainActor
struct MainSplitView: View {
    @EnvironmentObject var model: AppModel

    var body: some View {
        NavigationSplitView {
            SidebarView()
                .navigationSplitViewColumnWidth(min: 210, ideal: 260, max: 400)
        } detail: {
            DetailView()
        }
        .toolbar {
            mainToolbar
        }
    }

    @ToolbarContentBuilder
    private var mainToolbar: some ToolbarContent {
        ToolbarItem(placement: .navigation) {
            Button {
                model.newProfile()
            } label: {
                Label(L("Yeni bağlantı…"), systemImage: "plus")
            }
            .help(L("Yeni bağlantı…"))
        }
        ToolbarItem(placement: .primaryAction) {
            Button {
                model.connectSelectedProfile()
            } label: {
                Label(L("Bağlan"), systemImage: "bolt.horizontal.circle")
            }
            .help(L("Seçili bağlantıyı yeni oturumda aç"))
            .disabled(model.selectedProfile == nil)
        }
        ToolbarItem(placement: .primaryAction) {
            if let session = model.selectedSession {
                SessionConnectionButton(session: session)
            } else {
                Button {
                } label: {
                    Label(L("Bağlantıyı kes"), systemImage: "bolt.slash")
                }
                .disabled(true)
            }
        }
        ToolbarItem(placement: .primaryAction) {
            if let session = model.selectedSession {
                SessionTerminalButton(session: session)
            } else {
                Button {
                } label: {
                    Label(L("Terminal"), systemImage: "terminal")
                }
                .disabled(true)
            }
        }
        ToolbarItem(placement: .primaryAction) {
            Button {
                model.closeSelectedSession()
            } label: {
                Label(L("Kapat"), systemImage: "xmark.circle")
            }
            .help(L("Oturumu kapat (⇧⌘W)"))
            .disabled(model.selectedSession == nil)
        }
    }
}

/// Opens a terminal on the session's SSH connection: a window for SFTP
/// sessions, a new tab for SSH sessions.
@MainActor
struct SessionTerminalButton: View {
    @ObservedObject var session: SessionModel

    var body: some View {
        Button {
            session.openTerminal()
        } label: {
            Label(L("Terminal"), systemImage: "terminal")
        }
        .help(session.isTerminalSession ? L("Yeni terminal (⌘T)") : L("Bu bağlantıda terminal aç (⌘T)"))
        .disabled(!session.canOpenTerminal)
    }
}

/// Disconnect or reconnect, depending on the session state.
@MainActor
struct SessionConnectionButton: View {
    @ObservedObject var session: SessionModel

    var body: some View {
        if session.isConnected {
            Button {
                Task { await session.disconnect() }
            } label: {
                Label(L("Bağlantıyı kes"), systemImage: "bolt.slash")
            }
            .help(L("Bağlantıyı kes"))
        } else {
            Button {
                Task { await session.reconnect() }
            } label: {
                Label(L("Yeniden bağlan"), systemImage: "arrow.clockwise.circle")
            }
            .help(L("Yeniden bağlan"))
            .disabled(session.connecting)
        }
    }
}

@MainActor
struct DetailView: View {
    @EnvironmentObject var model: AppModel

    var body: some View {
        if let session = model.selectedSession {
            if session.isRDPSession {
                RDPSessionView(session: session, rdp: session.rdp)
                    .id(session.id)
            } else if session.isTerminalSession {
                TerminalSessionView(session: session)
                    .id(session.id)
            } else {
                SessionView(session: session)
                    .id(session.id)
            }
        } else if let profile = model.selectedProfile {
            ProfileSummaryView(profile: profile)
        } else if let folder = model.selectedFolder {
            FolderSummaryView(path: folder)
        } else {
            WelcomeView()
        }
    }
}

@MainActor
struct WelcomeView: View {
    @EnvironmentObject var model: AppModel

    var body: some View {
        VStack(spacing: 16) {
            Image(systemName: "externaldrive.connected.to.line.below")
                .font(.system(size: 52, weight: .light))
                .foregroundColor(.secondary)
            Text(L("Portolan'a hoş geldiniz"))
                .font(.title)
            Text(L("Soldaki listeden kayıtlı bir bağlantıya çift tıklayarak açın.\nHer oturum kendi aktarım kuyruğu ve eşitleme kurallarıyla çalışır.\nBir klasörü sunucuyla sürekli eşitlemek için oturumu açıp Eşitleme bölümünü kullanın."))
                .multilineTextAlignment(.center)
                .foregroundColor(.secondary)
                .frame(maxWidth: 520)
            Button {
                model.newProfile()
            } label: {
                Label(L("Yeni bağlantı…"), systemImage: "plus")
            }
            .controlSize(.large)
            .keyboardShortcut(.defaultAction)
        }
        .padding(40)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .navigationTitle(Text(verbatim: "Portolan"))
    }
}

@MainActor
struct ProfileSummaryView: View {
    @EnvironmentObject var model: AppModel
    let profile: Profile

    var body: some View {
        VStack(spacing: 14) {
            Image(systemName: profile.protocolID == Proto.rdp ? "display" : "server.rack")
                .font(.system(size: 48, weight: .light))
                .foregroundColor(.secondary)
            Text(verbatim: profile.name)
                .font(.title)
            Text(verbatim: profile.subtitle)
                .foregroundColor(.secondary)
            if !profile.folder.isEmpty {
                Label {
                    Text(verbatim: profile.folder.replacingOccurrences(of: "/", with: " / "))
                } icon: {
                    Image(systemName: "folder")
                }
                .font(.callout)
                .foregroundColor(.secondary)
            }
            if !profile.protocolLabel.isEmpty {
                Text(verbatim: profile.protocolLabel)
                    .font(.caption)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 3)
                    .background(Capsule().fill(Color.secondary.opacity(0.15)))
            }
            if profile.protocolID == Proto.ftp {
                Label(L("FTP şifrelenmez: parola ve dosyalar ağda açık metin olarak gider."), systemImage: "exclamationmark.triangle")
                    .foregroundColor(.orange)
                    .font(.callout)
            }
            HStack(spacing: 12) {
                Button(L("Düzenle…")) {
                    model.editProfile(profile)
                }
                Button(L("Bağlan")) {
                    model.connect(profile)
                }
                .keyboardShortcut(.defaultAction)
            }
            .controlSize(.large)
            .padding(.top, 6)
        }
        .padding(40)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .navigationTitle(Text(verbatim: profile.name))
    }
}

/// The detail of a selected folder: what it holds, and buttons to add to it.
@MainActor
struct FolderSummaryView: View {
    @EnvironmentObject var model: AppModel
    let path: String

    private var connections: Int {
        return model.profiles.filter { p in p.folder == path || p.folder.hasPrefix(path + "/") }.count
    }

    private var subfolders: Int {
        return model.folders.filter { f in f.hasPrefix(path + "/") }.count
    }

    var body: some View {
        VStack(spacing: 14) {
            Image(systemName: "folder")
                .font(.system(size: 52, weight: .light))
                .foregroundColor(.accentColor)
            Text(verbatim: AppModel.folderName(path))
                .font(.title)
            if path.contains("/") {
                Text(verbatim: path.replacingOccurrences(of: "/", with: " / "))
                    .foregroundColor(.secondary)
            }
            Text(L("%ld bağlantı, %ld alt klasör", connections, subfolders))
                .foregroundColor(.secondary)
            Text(L("Bağlantıları ve klasörleri sürükleyip bir klasörün üzerine bırakarak taşıyabilirsiniz."))
                .font(.callout)
                .foregroundColor(.secondary)
                .multilineTextAlignment(.center)
                .frame(maxWidth: 420)
            HStack(spacing: 12) {
                Button(L("Yeni alt klasör…")) {
                    Task { await model.newFolder(in: path) }
                }
                Button(L("Bu klasörde yeni bağlantı…")) {
                    model.newProfile(in: path)
                }
                .keyboardShortcut(.defaultAction)
            }
            .controlSize(.large)
            .padding(.top, 6)
        }
        .padding(40)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .navigationTitle(Text(verbatim: AppModel.folderName(path)))
    }
}
