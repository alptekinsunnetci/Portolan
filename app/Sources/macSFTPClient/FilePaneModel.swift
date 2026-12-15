// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import Foundation
import SwiftUI

/// The state of one file pane (this Mac or the server).
@MainActor
final class FilePaneModel: ObservableObject {
    let side: PaneSide
    weak var session: SessionModel?

    /// The folder shown (as reported by the core).
    @Published private(set) var path = ""
    /// The editable path field.
    @Published var pathField = ""
    @Published private(set) var parent = ""
    @Published private(set) var rows: [Entry] = []
    /// Grows whenever rows is rebuilt, so the table knows when to reload.
    private(set) var rowsVersion = 0
    @Published private(set) var summary = ""
    @Published var selection = Set<String>()
    @Published var sortOrder: [KeyPathComparator<Entry>] = [KeyPathComparator(\Entry.sortName)] {
        didSet {
            rebuildRows()
        }
    }
    @Published private(set) var loading = false
    @Published private(set) var canGoBack = false
    @Published var showHidden = false {
        didSet {
            if oldValue != showHidden {
                rebuildRows()
            }
        }
    }

    private var entries: [Entry] = []
    private var backStack: [String] = []
    private var loadToken = 0

    init(side: PaneSide) {
        self.side = side
    }

    var isRemote: Bool { side == .remote }

    var selectedEntries: [Entry] {
        return rows.filter { entry in selection.contains(entry.id) }
    }

    func entriesWithIDs(_ ids: Set<String>) -> [Entry] {
        return rows.filter { entry in ids.contains(entry.id) }
    }

    // MARK: - Loading

    /// Lists a folder. An empty remote path means the login folder.
    func load(_ target: String, recordHistory: Bool = true, keepSelection: Bool = false) {
        guard let s = session else {
            return
        }
        loadToken += 1
        let token = loadToken
        let previous = path
        loading = true
        let sessionID = s.coreID
        let remoteSide = isRemote
        Task {
            do {
                let listing: Listing
                if remoteSide {
                    listing = try await Core.shared.call("remote.list", PathParams(sessionID: sessionID, path: target))
                } else {
                    listing = try await Core.shared.call("local.list", PathParams(sessionID: nil, path: target))
                }
                guard token == self.loadToken else {
                    return
                }
                if recordHistory && !previous.isEmpty && previous != listing.path {
                    self.backStack.append(previous)
                    if self.backStack.count > 100 {
                        self.backStack.removeFirst()
                    }
                }
                self.apply(listing, keepSelection: keepSelection && previous == listing.path)
            } catch {
                guard token == self.loadToken else {
                    return
                }
                self.loading = false
                self.pathField = self.path
                if !keepSelection {
                    let title = remoteSide ? L("Uzak klasör açılamadı") : L("Klasör açılamadı")
                    Dialogs.error(title, error)
                }
            }
        }
    }

    private func apply(_ listing: Listing, keepSelection: Bool) {
        path = listing.path
        pathField = listing.path
        parent = listing.parent
        entries = listing.entries
        summary = listing.summary
        loading = false
        canGoBack = !backStack.isEmpty
        rebuildRows()
        if keepSelection {
            let ids = Set(rows.map { entry in entry.id })
            selection = selection.intersection(ids)
        } else {
            selection = []
        }
    }

    private func rebuildRows() {
        var visible = entries
        if !showHidden {
            visible = visible.filter { entry in !entry.hidden }
        }
        let sorted = visible.sorted(using: sortOrder)
        let folders = sorted.filter { entry in entry.isDir }
        let files = sorted.filter { entry in !entry.isDir }
        rowsVersion += 1
        rows = folders + files
    }

    // MARK: - Navigation

    func refresh() {
        guard !path.isEmpty else {
            return
        }
        load(path, recordHistory: false, keepSelection: true)
    }

    func goUp() {
        guard !parent.isEmpty else {
            return
        }
        load(parent)
    }

    func goBack() {
        guard let last = backStack.popLast() else {
            return
        }
        canGoBack = !backStack.isEmpty
        load(last, recordHistory: false)
    }

    func goHome() {
        guard let s = session else {
            return
        }
        if isRemote {
            load(s.info?.home ?? "")
        } else {
            load(NSHomeDirectory())
        }
    }

    /// Opens the folder typed into the path field.
    func submitPathField() {
        let typed = pathField.trimmingCharacters(in: .whitespacesAndNewlines)
        if typed.isEmpty {
            pathField = path
            return
        }
        var target = typed
        if !isRemote && target.hasPrefix("~") {
            target = (target as NSString).expandingTildeInPath
        }
        load(target)
    }

    /// The full path of a name inside the current folder.
    func child(_ name: String) -> String {
        if isRemote {
            if path.hasSuffix("/") {
                return path + name
            }
            return path + "/" + name
        }
        return URL(fileURLWithPath: path).appendingPathComponent(name).path
    }

    /// The folder that contains an entry.
    func folder(of entryPath: String) -> String {
        if isRemote {
            guard let slash = entryPath.lastIndex(of: "/") else {
                return path
            }
            let dir = String(entryPath[entryPath.startIndex..<slash])
            return dir.isEmpty ? "/" : dir
        }
        return URL(fileURLWithPath: entryPath).deletingLastPathComponent().path
    }
}
