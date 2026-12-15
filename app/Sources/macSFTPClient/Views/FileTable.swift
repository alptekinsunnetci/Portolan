// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI
import UniformTypeIdentifiers

/// The file list of a pane, with sorting, multiple selection, a context
/// menu and double-click.
@MainActor
struct FileTable: View {
    @ObservedObject var pane: FilePaneModel
    @ObservedObject var session: SessionModel
    var focus: FocusState<PaneSide?>.Binding

    var body: some View {
        tableVariant
            .focused(focus, equals: pane.side)
            .contextMenu(forSelectionType: String.self, menu: { ids in
                FileContextMenu(pane: pane, session: session, ids: ids)
            }, primaryAction: { ids in
                session.primaryAction(pane.side, ids: ids)
            })
    }

    @ViewBuilder
    private var tableVariant: some View {
        if pane.isRemote && session.showsPermissions {
            RemoteFileTable(pane: pane, session: session)
        } else {
            BasicFileTable(pane: pane, session: session)
        }
    }
}

/// Name, size and modification time.
@MainActor
struct BasicFileTable: View {
    @ObservedObject var pane: FilePaneModel
    @ObservedObject var session: SessionModel

    var body: some View {
        Table(pane.rows, selection: $pane.selection, sortOrder: $pane.sortOrder) {
            TableColumn(L("Ad"), value: \Entry.sortName) { (entry: Entry) in
                NameCell(entry: entry, pane: pane, session: session)
            }
            .width(min: 140, ideal: 260)
            TableColumn(L("Boyut"), value: \Entry.size) { (entry: Entry) in
                SizeCell(entry: entry)
            }
            .width(min: 60, ideal: 90, max: 140)
            TableColumn(L("Değiştirilme"), value: \Entry.modTime) { (entry: Entry) in
                Text(verbatim: entry.timeText)
                    .foregroundColor(.secondary)
            }
            .width(min: 100, ideal: 140, max: 200)
        }
    }
}

/// Name, size, modification time and permissions.
@MainActor
struct RemoteFileTable: View {
    @ObservedObject var pane: FilePaneModel
    @ObservedObject var session: SessionModel

    var body: some View {
        Table(pane.rows, selection: $pane.selection, sortOrder: $pane.sortOrder) {
            TableColumn(L("Ad"), value: \Entry.sortName) { (entry: Entry) in
                NameCell(entry: entry, pane: pane, session: session)
            }
            .width(min: 140, ideal: 240)
            TableColumn(L("Boyut"), value: \Entry.size) { (entry: Entry) in
                SizeCell(entry: entry)
            }
            .width(min: 60, ideal: 90, max: 140)
            TableColumn(L("Değiştirilme"), value: \Entry.modTime) { (entry: Entry) in
                Text(verbatim: entry.timeText)
                    .foregroundColor(.secondary)
            }
            .width(min: 100, ideal: 140, max: 200)
            TableColumn(L("İzinler"), value: \Entry.perms) { (entry: Entry) in
                Text(verbatim: entry.perms)
                    .font(.system(size: 11, design: .monospaced))
                    .foregroundColor(.secondary)
            }
            .width(min: 70, ideal: 90, max: 120)
        }
    }
}

@MainActor
struct SizeCell: View {
    let entry: Entry

    var body: some View {
        Text(verbatim: entry.sizeText)
            .monospacedDigit()
            .foregroundColor(.secondary)
            .frame(maxWidth: .infinity, alignment: .trailing)
    }
}

/// The name with an icon. Rows can be dragged: local rows as file URLs
/// (to the remote pane or to Finder), remote rows as an internal payload
/// (to the local pane).
@MainActor
struct NameCell: View {
    let entry: Entry
    let pane: FilePaneModel
    let session: SessionModel

    var body: some View {
        HStack(spacing: 6) {
            Image(systemName: iconName)
                .foregroundColor(entry.isDir ? .accentColor : .secondary)
                .frame(width: 16)
            Text(verbatim: entry.name)
                .lineLimit(1)
                .truncationMode(.middle)
                .foregroundColor(entry.hidden ? .secondary : .primary)
        }
        .onDrag {
            dragProvider()
        }
    }

    private var iconName: String {
        if entry.isDir {
            return entry.isLink ? "folder.badge.questionmark" : "folder.fill"
        }
        if entry.isLink {
            return "arrowshape.turn.up.right"
        }
        return "doc"
    }

    private func dragProvider() -> NSItemProvider {
        // Drag every selected row when the dragged row is selected.
        let rows: [Entry]
        if pane.selection.contains(entry.id) {
            rows = pane.selectedEntries
        } else {
            rows = [entry]
        }
        if pane.isRemote {
            let payload = DropSupport.remotePayload(sessionID: session.coreID, paths: rows.map { e in e.path })
            return NSItemProvider(object: payload as NSString)
        }
        return NSItemProvider(contentsOf: URL(fileURLWithPath: entry.path)) ?? NSItemProvider()
    }
}

/// Context menu of the file tables.
@MainActor
struct FileContextMenu: View {
    @ObservedObject var pane: FilePaneModel
    @ObservedObject var session: SessionModel
    let ids: Set<String>

    private var chosen: [Entry] { pane.entriesWithIDs(ids) }
    private var single: Entry? {
        let list = chosen
        return list.count == 1 ? list.first : nil
    }

    var body: some View {
        if pane.isRemote {
            remoteItems
        } else {
            localItems
        }
    }

    @ViewBuilder
    private var localItems: some View {
        if !chosen.isEmpty {
            Button(L("Sunucuya yükle")) {
                session.upload(chosen)
            }
            .disabled(!session.isConnected)
            if let entry = single, entry.isDir {
                Button(L("Aç")) {
                    pane.load(entry.path)
                }
            }
            Divider()
            Button(L("Finder'da göster")) {
                session.revealInFinder(chosen)
            }
            Button(L("Yolu kopyala")) {
                session.copyPaths(chosen)
            }
            Divider()
        }
        Button(L("Yeni klasör…")) {
            Task { await session.newFolder(.local) }
        }
        if let entry = single {
            Button(L("Yeniden adlandır…")) {
                Task { await session.rename(.local, entry: entry) }
            }
        }
        if !chosen.isEmpty {
            let list = chosen
            Button(L("Çöp Sepeti'ne taşı…")) {
                Task { await session.delete(.local, entries: list) }
            }
        }
        if let entry = single, entry.isDir {
            Divider()
            Button(L("Bu klasörü sunucuyla otomatik eşitle…")) {
                session.addSyncRule(localDir: entry.path, remoteDir: session.remote.path)
            }
            .disabled(!session.existsInCore)
        }
        Divider()
        Button(L("Yenile")) {
            pane.refresh()
        }
    }

    @ViewBuilder
    private var remoteItems: some View {
        if !chosen.isEmpty {
            Button(L("Bilgisayara indir")) {
                session.download(chosen)
            }
            .disabled(!session.isConnected)
            if let entry = single, entry.isDir {
                Button(L("Aç")) {
                    pane.load(entry.path)
                }
            }
            if let entry = single, !entry.isDir {
                Button(L("Düzenle")) {
                    session.edit(entry)
                }
                .disabled(!session.isConnected)
            }
            Divider()
            Button(L("Yolu kopyala")) {
                session.copyPaths(chosen)
            }
            Divider()
        }
        Button(L("Yeni klasör…")) {
            Task { await session.newFolder(.remote) }
        }
        .disabled(!session.isConnected)
        if let entry = single {
            Button(L("Yeniden adlandır…")) {
                Task { await session.rename(.remote, entry: entry) }
            }
            .disabled(!session.isConnected)
            if session.canChmod {
                Button(L("İzinler (chmod)…")) {
                    Task { await session.chmod(entry) }
                }
                .disabled(!session.isConnected)
            }
        }
        if !chosen.isEmpty {
            let list = chosen
            Button(L("Sil…")) {
                Task { await session.delete(.remote, entries: list) }
            }
            .disabled(!session.isConnected)
        }
        if let entry = single, entry.isDir {
            Divider()
            Button(L("Bilgisayardaki açık klasörü buraya otomatik eşitle…")) {
                session.addSyncRule(localDir: session.local.path, remoteDir: entry.path)
            }
            .disabled(!session.existsInCore)
        }
        Divider()
        Button(L("Yenile")) {
            pane.refresh()
        }
        .disabled(!session.isConnected)
    }
}

/// Helpers for drag and drop between the panes and Finder.
enum DropSupport {
    static let remoteMarker = "macsftpclient-remote-paths"

    struct RemotePayload {
        var sessionID: String
        var paths: [String]
    }

    static func remotePayload(sessionID: String, paths: [String]) -> String {
        return ([remoteMarker, sessionID] + paths).joined(separator: "\n")
    }

    static func parseRemotePayload(_ text: String) -> RemotePayload? {
        let lines = text.components(separatedBy: "\n")
        guard lines.count >= 3, lines[0] == remoteMarker else {
            return nil
        }
        let paths = lines.dropFirst(2).filter { line in !line.isEmpty }
        return RemotePayload(sessionID: lines[1], paths: Array(paths))
    }

    /// Collects results from item provider callbacks (any thread).
    private final class Collector {
        private let lock = NSLock()
        private var urls: [URL] = []
        private var texts: [String] = []

        func add(_ url: URL) {
            lock.lock()
            urls.append(url)
            lock.unlock()
        }

        func add(_ text: String) {
            lock.lock()
            texts.append(text)
            lock.unlock()
        }

        func allURLs() -> [URL] {
            lock.lock()
            defer { lock.unlock() }
            return urls
        }

        func allTexts() -> [String] {
            lock.lock()
            defer { lock.unlock() }
            return texts
        }
    }

    /// Loads the file URLs of dropped items and calls back on the main actor.
    static func loadFileURLs(_ providers: [NSItemProvider], completion: @escaping @MainActor ([URL]) -> Void) {
        let group = DispatchGroup()
        let collector = Collector()
        let typeID = UTType.fileURL.identifier
        for provider in providers where provider.hasItemConformingToTypeIdentifier(typeID) {
            group.enter()
            provider.loadItem(forTypeIdentifier: typeID, options: nil) { item, _ in
                if let data = item as? Data, let url = URL(dataRepresentation: data, relativeTo: nil) {
                    collector.add(url)
                } else if let url = item as? URL {
                    collector.add(url)
                } else if let text = item as? String, let url = URL(string: text) {
                    collector.add(url)
                }
                group.leave()
            }
        }
        group.notify(queue: .main) {
            let urls = collector.allURLs()
            Task { @MainActor in
                completion(urls)
            }
        }
    }

    /// Loads an internal remote payload and calls back on the main actor.
    static func loadRemotePayload(_ providers: [NSItemProvider], completion: @escaping @MainActor (RemotePayload?) -> Void) {
        let group = DispatchGroup()
        let collector = Collector()
        for provider in providers where provider.canLoadObject(ofClass: NSString.self) {
            group.enter()
            _ = provider.loadObject(ofClass: NSString.self) { reading, _ in
                if let text = reading as? NSString {
                    collector.add(text as String)
                }
                group.leave()
            }
        }
        group.notify(queue: .main) {
            let texts = collector.allTexts()
            let payload = texts.lazy.compactMap { text in DropSupport.parseRemotePayload(text) }.first
            Task { @MainActor in
                completion(payload)
            }
        }
    }
}
