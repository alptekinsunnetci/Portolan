// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// A row of the saved connections tree: a folder or a connection, with its
/// depth for the indentation.
enum SidebarTreeRow: Identifiable {
    case folder(String, Int)
    case profile(Profile, Int)

    var id: String {
        switch self {
        case .folder(let path, _): return "folder:" + path
        case .profile(let p, _): return "profile:" + p.id
        }
    }
}

/// What a sidebar row carries when dragged.
enum SidebarDrag {
    static func profile(_ id: String) -> String { "profile:" + id }
    static func folder(_ path: String) -> String { "folder:" + path }
}

@MainActor
struct SidebarView: View {
    @EnvironmentObject var model: AppModel
    @State var filter = ""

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
                ForEach(rows) { row in
                    switch row {
                    case .folder(let path, let depth):
                        FolderRow(model: model, path: path, depth: depth)
                            .draggable(SidebarDrag.folder(path))
                            .tag(SidebarItem.folder(path))
                    case .profile(let profile, let depth):
                        ProfileRow(profile: profile, showFolder: !filterText.isEmpty)
                            .padding(.leading, CGFloat(depth) * FolderRow.indent)
                            .draggable(SidebarDrag.profile(profile.id))
                            .tag(SidebarItem.profile(profile.id))
                    }
                }
            } header: {
                SavedHeader(model: model)
            }
        }
        .listStyle(.sidebar)
        .searchable(text: $filter, placement: .sidebar, prompt: Text(L("Bağlantılarda ara")))
        .contextMenu(forSelectionType: SidebarItem.self, menu: { items in
            SidebarMenu(model: model, items: items)
        }, primaryAction: { items in
            primaryAction(items)
        })
        .overlay(alignment: .bottom) {
            if model.profiles.isEmpty && model.sessions.isEmpty && model.folders.isEmpty {
                Text(L("Kayıtlı bağlantı yok. Yeni bağlantı eklemek için + düğmesini kullanın."))
                    .font(.callout)
                    .foregroundColor(.secondary)
                    .multilineTextAlignment(.center)
                    .padding()
            }
        }
    }

    private var filterText: String {
        return filter.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    /// The tree, with closed folders' contents left out; while searching,
    /// the matching connections without folders.
    private var rows: [SidebarTreeRow] {
        let query = filterText
        if !query.isEmpty {
            return model.profiles
                .filter { p in
                    [p.name, p.host, p.user, p.folder, p.protocolLabel].contains { field in
                        field.localizedCaseInsensitiveContains(query)
                    }
                }
                .map { p in SidebarTreeRow.profile(p, 0) }
        }
        var out: [SidebarTreeRow] = []
        func walk(_ folder: String, _ depth: Int) {
            for sub in model.subfolders(of: folder) {
                out.append(.folder(sub, depth))
                if !model.collapsedFolders.contains(sub) {
                    walk(sub, depth + 1)
                }
            }
            for p in model.profilesInFolder(folder) {
                out.append(.profile(p, depth))
            }
        }
        walk("", 0)
        return out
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
        case .folder(let path):
            model.toggleFolder(path)
        }
    }
}

/// The header of the saved connections: a drop target for the top level.
@MainActor
struct SavedHeader: View {
    @ObservedObject var model: AppModel
    @State var targeted = false

    var body: some View {
        HStack {
            Text(L("Kayıtlı bağlantılar"))
            Spacer()
            Button {
                Task { await model.newFolder(in: "") }
            } label: {
                Image(systemName: "folder.badge.plus")
            }
            .buttonStyle(.borderless)
            .help(L("Yeni klasör…"))
        }
        .padding(.vertical, 2)
        .background(RoundedRectangle(cornerRadius: 4).fill(targeted ? Color.accentColor.opacity(0.2) : Color.clear))
        .dropDestination(for: String.self) { items, _ in
            return model.drop(items, into: "")
        } isTargeted: { inside in
            targeted = inside
        }
    }
}

@MainActor
struct SidebarMenu: View {
    @ObservedObject var model: AppModel
    let items: Set<SidebarItem>

    var body: some View {
        if items.isEmpty {
            Button(L("Yeni bağlantı…")) {
                model.newProfile(in: "")
            }
            Button(L("Yeni klasör…")) {
                Task { await model.newFolder(in: "") }
            }
        } else if items.count == 1, let item = items.first {
            switch item {
            case .profile(let id):
                if let profile = model.profile(id: id) {
                    ProfileMenu(model: model, profile: profile)
                }
            case .session(let id):
                if let session = model.sessions.first(where: { s in s.id == id }) {
                    SessionMenu(model: model, session: session)
                }
            case .folder(let path):
                FolderMenu(model: model, path: path)
            }
        } else {
            let ids = items.compactMap { item -> String? in
                if case .profile(let id) = item {
                    return id
                }
                return nil
            }
            if !ids.isEmpty {
                MoveToFolderMenu(model: model, ids: ids)
            }
        }
    }
}

/// "Move to folder" for one or more saved connections.
@MainActor
struct MoveToFolderMenu: View {
    @ObservedObject var model: AppModel
    let ids: [String]

    var body: some View {
        Menu(L("Klasöre taşı")) {
            Button(L("En üst düzey")) {
                Task { await model.moveProfiles(ids, to: "") }
            }
            if !model.folders.isEmpty {
                Divider()
                ForEach(model.folders, id: \.self) { folder in
                    Button(FolderMenu.indented(folder)) {
                        Task { await model.moveProfiles(ids, to: folder) }
                    }
                }
            }
            Divider()
            Button(L("Yeni klasör…")) {
                Task {
                    if let folder = await model.newFolder(in: "") {
                        await model.moveProfiles(ids, to: folder)
                    }
                }
            }
        }
    }
}

@MainActor
struct FolderMenu: View {
    @ObservedObject var model: AppModel
    let path: String

    /// "Customers/ACME/Web" as "      Web", for a flat menu of the tree.
    static func indented(_ folder: String) -> String {
        let depth = folder.filter { $0 == "/" }.count
        return String(repeating: "    ", count: depth) + AppModel.folderName(folder)
    }

    var body: some View {
        Button(L("Bu klasörde yeni bağlantı…")) {
            model.newProfile(in: path)
        }
        Button(L("Yeni alt klasör…")) {
            Task { await model.newFolder(in: path) }
        }
        Divider()
        Button(L("Yeniden adlandır…")) {
            Task { await model.renameFolder(path) }
        }
        Menu(L("Taşı")) {
            Button(L("En üst düzey")) {
                Task { await model.moveFolder(path, into: "") }
            }
            .disabled(AppModel.folderParent(path).isEmpty)
            Divider()
            ForEach(model.folders.filter { f in f != path && !f.hasPrefix(path + "/") }, id: \.self) { folder in
                Button(FolderMenu.indented(folder)) {
                    Task { await model.moveFolder(path, into: folder) }
                }
                .disabled(folder == AppModel.folderParent(path))
            }
        }
        Divider()
        Button(L("Klasörü sil…")) {
            Task { await model.deleteFolder(path) }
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
        MoveToFolderMenu(model: model, ids: [profile.id])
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
    /// While searching: show the folder under the name.
    var showFolder = false

    static func icon(_ proto: String) -> String {
        switch proto {
        case Proto.sftp: return "lock.fill"
        case Proto.ssh: return "terminal"
        case Proto.rdp: return "display"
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
                Text(verbatim: subtitle)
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

    private var subtitle: String {
        if showFolder && !profile.folder.isEmpty {
            return profile.folder.replacingOccurrences(of: "/", with: " / ") + "  ·  " + profile.subtitle
        }
        return profile.subtitle
    }
}

/// A folder of saved connections: a chevron to open or close it, its name
/// and how many connections it holds. Connections and folders can be
/// dropped on it.
@MainActor
struct FolderRow: View {
    static let indent: CGFloat = 14

    @ObservedObject var model: AppModel
    let path: String
    let depth: Int
    @State var targeted = false

    private var collapsed: Bool { model.collapsedFolders.contains(path) }

    private var count: Int {
        return model.profiles.filter { p in p.folder == path || p.folder.hasPrefix(path + "/") }.count
    }

    var body: some View {
        HStack(spacing: 6) {
            Button {
                model.toggleFolder(path)
            } label: {
                Image(systemName: collapsed ? "chevron.right" : "chevron.down")
                    .font(.system(size: 9, weight: .semibold))
                    .foregroundColor(.secondary)
                    .frame(width: 12, height: 12)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .help(collapsed ? L("Klasörü aç") : L("Klasörü kapat"))
            Image(systemName: targeted ? "folder.fill" : "folder")
                .foregroundColor(.accentColor)
                .frame(width: 16)
            Text(verbatim: AppModel.folderName(path))
                .lineLimit(1)
            Spacer(minLength: 0)
            if count > 0 {
                Text(verbatim: String(count))
                    .font(.caption2)
                    .foregroundColor(.secondary)
            }
        }
        .padding(.leading, CGFloat(depth) * FolderRow.indent)
        .padding(.vertical, 2)
        .contentShape(Rectangle())
        .dropDestination(for: String.self) { items, _ in
            return model.drop(items, into: path)
        } isTargeted: { inside in
            targeted = inside
        }
    }
}
