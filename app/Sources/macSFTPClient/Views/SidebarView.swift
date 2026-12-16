// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

@MainActor
struct SidebarView: View {
    @EnvironmentObject var model: AppModel

    var body: some View {
        List(selection: $model.sidebarSelection) {
            // The section stays even when empty: inserting it above the
            // saved connections would scroll its header out of sight.
            Section {
                if model.sessions.isEmpty {
                    Text(L("Açık oturum yok"))
                        .foregroundColor(.secondary)
                } else {
                    ForEach(model.sessions) { session in
                        SessionRow(session: session)
                            .tag(SidebarItem.session(session.id))
                    }
                }
            } header: {
                Text(L("Açık oturumlar"))
            }
            Section {
                ForEach(model.profiles) { profile in
                    ProfileRow(profile: profile)
                        .tag(SidebarItem.profile(profile.id))
                }
            } header: {
                Text(L("Kayıtlı bağlantılar"))
            }
        }
        .listStyle(.sidebar)
        .contextMenu(forSelectionType: SidebarItem.self, menu: { items in
            SidebarMenu(model: model, items: items)
        }, primaryAction: { items in
            primaryAction(items)
        })
        .overlay(alignment: .bottom) {
            if model.profiles.isEmpty && model.sessions.isEmpty {
                Text(L("Kayıtlı bağlantı yok. Yeni bağlantı eklemek için + düğmesini kullanın."))
                    .font(.callout)
                    .foregroundColor(.secondary)
                    .multilineTextAlignment(.center)
                    .padding()
            }
        }
    }

    private func primaryAction(_ items: Set<SidebarItem>) {
        guard items.count == 1, let item = items.first else {
            return
        }
        switch item {
        case .profile(let id):
            if let profile = model.profile(id: id) {
                model.connect(profile)
            }
        case .session(let id):
            model.sidebarSelection = .session(id)
        }
    }
}

@MainActor
struct SidebarMenu: View {
    @ObservedObject var model: AppModel
    let items: Set<SidebarItem>

    var body: some View {
        if items.count == 1, let item = items.first {
            switch item {
            case .profile(let id):
                if let profile = model.profile(id: id) {
                    ProfileMenu(model: model, profile: profile)
                }
            case .session(let id):
                if let session = model.sessions.first(where: { s in s.id == id }) {
                    SessionMenu(model: model, session: session)
                }
            }
        }
    }
}

@MainActor
struct ProfileMenu: View {
    @ObservedObject var model: AppModel
    let profile: Profile

    var body: some View {
        Button(L("Bağlan")) {
            model.connect(profile)
        }
        Divider()
        Button(L("Düzenle…")) {
            model.editProfile(profile)
        }
        Button(L("Çoğalt…")) {
            model.duplicateProfile(profile)
        }
        Divider()
        Button(L("Sil…")) {
            Task { await model.deleteProfile(profile) }
        }
    }
}

@MainActor
struct SessionMenu: View {
    @ObservedObject var model: AppModel
    @ObservedObject var session: SessionModel

    var body: some View {
        if session.isConnected {
            Button(L("Bağlantıyı kes")) {
                Task { await session.disconnect() }
            }
        } else {
            Button(L("Yeniden bağlan")) {
                Task { await session.reconnect() }
            }
            .disabled(session.connecting)
        }
        if session.canOpenTerminal {
            Button(L("Yeni terminal")) {
                session.openTerminal()
            }
        }
        Button(L("Aynı bağlantıyla yeni oturum")) {
            model.connect(model.profile(id: session.profile.id) ?? session.profile)
        }
        Divider()
        Button(L("Oturumu kapat")) {
            Task { await model.close(session) }
        }
    }
}

@MainActor
struct SessionRow: View {
    @ObservedObject var session: SessionModel

    var body: some View {
        HStack(spacing: 8) {
            ZStack {
                Circle()
                    .fill(session.statusColor)
                    .frame(width: 9, height: 9)
                if session.connecting {
                    ProgressView()
                        .controlSize(.mini)
                        .scaleEffect(0.6)
                        .frame(width: 14, height: 14)
                }
            }
            .frame(width: 14)
            VStack(alignment: .leading, spacing: 1) {
                Text(verbatim: session.title)
                    .lineLimit(1)
                Text(verbatim: session.statusText)
                    .font(.caption)
                    .foregroundColor(.secondary)
                    .lineLimit(1)
            }
            Spacer(minLength: 0)
            if session.activeTransferCount > 0 {
                Text(verbatim: String(session.activeTransferCount))
                    .font(.caption2)
                    .padding(.horizontal, 5)
                    .padding(.vertical, 1)
                    .background(Capsule().fill(Color.accentColor.opacity(0.25)))
                    .help(L("Aktarım: %ld", session.activeTransferCount))
            }
        }
        .padding(.vertical, 2)
        .help(session.subtitle)
    }
}

@MainActor
struct ProfileRow: View {
    let profile: Profile

    static func icon(_ proto: String) -> String {
        switch proto {
        case Proto.sftp: return "lock.fill"
        case Proto.ssh: return "terminal"
        case Proto.ftp: return "network"
        default: return "lock.shield"
        }
    }

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: ProfileRow.icon(profile.protocolID))
                .foregroundColor(profile.protocolID == Proto.ftp ? .orange : .secondary)
                .frame(width: 14)
            VStack(alignment: .leading, spacing: 1) {
                Text(verbatim: profile.name)
                    .lineLimit(1)
                Text(verbatim: profile.subtitle)
                    .font(.caption)
                    .foregroundColor(.secondary)
                    .lineLimit(1)
            }
            Spacer(minLength: 0)
            if !profile.protocolLabel.isEmpty {
                Text(verbatim: profile.protocolLabel)
                    .font(.caption2)
                    .foregroundColor(.secondary)
            }
        }
        .padding(.vertical, 2)
    }
}
