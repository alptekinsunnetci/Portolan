// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

enum PaneSide: Hashable {
    case local
    case remote
}

enum BottomTab: Hashable {
    case transfers
    case sync
    case log
}

struct LogEntry: Identifiable, Hashable {
    let id: Int
    let time: String
    let text: String
}

/// One open session: its connection state, both file panes, transfers,
/// sync rules and log.
@MainActor
final class SessionModel: ObservableObject, Identifiable {
    let id = UUID()
    unowned let app: AppModel

    @Published var profile: Profile
    /// The session ID given to the core. A failed session.open gets a new one
    /// for the next attempt.
    @Published private(set) var coreID: String = UUID().uuidString
    @Published var info: SessionInfo? = nil
    @Published var state: SessionState
    /// True while session.open or session.reconnect is running.
    @Published var connecting = false
    /// Set when session.open failed: the core has no such session.
    @Published var failedMessage: String? = nil
    @Published var transfers: [Job] = []
    @Published var syncRules: [RuleStatus] = []
    @Published var logLines: [LogEntry] = []
    @Published var bottomTab: BottomTab = .transfers
    /// The pane whose table has the keyboard focus; menu commands act on it.
    @Published var focusedPane: PaneSide? = nil {
        didSet {
            if oldValue != focusedPane {
                app.objectWillChange.send()
            }
        }
    }
    @Published var selectedJobs = Set<Int64>()
    @Published var selectedRule: String? = nil

    let local: FilePaneModel
    let remote: FilePaneModel

    private(set) var isClosed = false
    private var hasConnectedOnce = false
    private var logCounter = 0
    private static let maxLogLines = 2000

    private static let timeFormatter: DateFormatter = {
        let f = DateFormatter()
        f.dateFormat = "HH:mm:ss"
        return f
    }()

    init(app: AppModel, profile: Profile) {
        self.app = app
        self.profile = profile
        self.state = SessionState(state: SessionStateKind.connecting, stateText: L("Bağlanıyor…"), message: "")
        self.local = FilePaneModel(side: .local)
        self.remote = FilePaneModel(side: .remote)
        self.local.session = self
        self.remote.session = self
        self.local.showHidden = app.showHiddenLocal
        self.remote.showHidden = true
    }

    // MARK: - Derived

    var title: String {
        if let t = info?.title, !t.isEmpty {
            return t
        }
        return profile.name
    }

    var subtitle: String {
        if let s = info?.subtitle, !s.isEmpty {
            return s
        }
        return profile.subtitle
    }

    var isConnected: Bool {
        return failedMessage == nil && state.state == SessionStateKind.connected
    }

    /// The core knows this session (session.open succeeded once).
    var existsInCore: Bool {
        return hasConnectedOnce && failedMessage == nil
    }

    var statusText: String {
        if let failed = failedMessage {
            return failed.isEmpty ? L("Bağlı değil") : failed
        }
        if !state.stateText.isEmpty {
            return state.stateText
        }
        return isConnected ? L("Bağlı") : L("Bağlı değil")
    }

    var statusColor: Color {
        if failedMessage != nil {
            return .red
        }
        switch state.state {
        case SessionStateKind.connected:
            return .green
        case SessionStateKind.connecting, SessionStateKind.reconnecting:
            return .orange
        default:
            return .gray
        }
    }

    var activeTransferCount: Int {
        return transfers.filter { job in job.active }.count
    }

    var runningRuleCount: Int {
        return syncRules.filter { rule in rule.running }.count
    }

    var canChmod: Bool {
        return info?.caps.chmod ?? false
    }

    var showsPermissions: Bool {
        return info?.caps.perms ?? true
    }

    func pane(_ side: PaneSide) -> FilePaneModel {
        return side == .local ? local : remote
    }

    func refreshFocusedPane() {
        if let side = focusedPane {
            pane(side).refresh()
        } else {
            local.refresh()
            remote.refresh()
        }
    }

    /// Same as double-clicking the selected rows of the focused pane.
    func openFocusedSelection() {
        guard let side = focusedPane else {
            return
        }
        let ids = pane(side).selection
        guard !ids.isEmpty else {
            return
        }
        primaryAction(side, ids: ids)
    }

    func deleteFocusedSelection() {
        guard let side = focusedPane else {
            return
        }
        let chosen = pane(side).selectedEntries
        guard !chosen.isEmpty else {
            return
        }
        Task { await self.delete(side, entries: chosen) }
    }

    // MARK: - Lifecycle

    func beginConnecting() {
        connecting = true
        failedMessage = nil
        state = SessionState(state: SessionStateKind.connecting, stateText: L("Bağlanıyor…"), message: "")
    }

    func renewCoreID() {
        coreID = UUID().uuidString
    }

    func connectFailed(_ message: String) {
        connecting = false
        failedMessage = message
        state = SessionState(state: SessionStateKind.disconnected, stateText: L("Bağlı değil"), message: message)
        if !message.isEmpty {
            appendLocalLog(L("Bağlantı kurulamadı: %@", message))
        }
    }

    func didConnect(_ info: SessionInfo) {
        let first = !hasConnectedOnce
        self.info = info
        connecting = false
        failedMessage = nil
        hasConnectedOnce = true
        if state.state != SessionStateKind.connected {
            state = SessionState(state: SessionStateKind.connected, stateText: L("Bağlı"), message: "")
        }
        if first {
            startPanes(info)
            Task { await self.loadSideLists() }
        } else {
            remote.refresh()
        }
    }

    func markClosed() {
        isClosed = true
    }

    private func startPanes(_ info: SessionInfo) {
        let remoteStart = info.remoteDir.isEmpty ? info.home : info.remoteDir
        remote.load(remoteStart, recordHistory: false)
        if !info.localDir.isEmpty {
            local.load(info.localDir, recordHistory: false)
        } else {
            Task {
                var home = NSHomeDirectory()
                do {
                    let result: PathResult = try await Core.shared.call("local.home")
                    if !result.path.isEmpty {
                        home = result.path
                    }
                } catch {
                    // fall back to NSHomeDirectory
                }
                self.local.load(home, recordHistory: false)
            }
        }
    }

    /// Seeds the transfer and sync lists; events keep them current.
    private func loadSideLists() async {
        do {
            let jobs: [Job] = try await Core.shared.call("transfer.list", SessionParams(sessionID: coreID))
            transfers = jobs
        } catch {
            // the next "transfers" event fills the list
        }
        await reloadSyncRules()
    }

    func reloadSyncRules() async {
        do {
            let rules: [RuleStatus] = try await Core.shared.call("sync.list", SessionParams(sessionID: coreID))
            syncRules = rules
        } catch {
            // the next "sync" event fills the list
        }
    }

    // MARK: - Events

    func handle(_ event: CoreEvent) {
        switch event.type {
        case EventType.session:
            guard let newState = event.session else {
                return
            }
            let wasConnected = state.state == SessionStateKind.connected
            state = newState
            if newState.state == SessionStateKind.connected && !wasConnected && hasConnectedOnce && !connecting {
                remote.refresh()
            }
        case EventType.transfers:
            transfers = event.jobs
            let ids = Set(event.jobs.map { job in job.id })
            selectedJobs = selectedJobs.intersection(ids)
        case EventType.sync:
            syncRules = event.rules
        case EventType.log:
            if let line = event.log {
                appendLog(line)
            }
        case EventType.remoteChanged:
            // Sync rules report their remote folder; files below it may have changed.
            if !event.path.isEmpty && SessionModel.isSameOrInside(remote.path, event.path) {
                remote.refresh()
            }
        case EventType.localChanged:
            if !event.path.isEmpty && event.path == local.path {
                local.refresh()
            }
        default:
            break
        }
    }

    // MARK: - Log

    /// True if path is folder or a folder below it (slash-separated paths).
    static func isSameOrInside(_ path: String, _ folder: String) -> Bool {
        if path == folder {
            return true
        }
        let base = folder.hasSuffix("/") ? folder : folder + "/"
        return path.hasPrefix(base)
    }

    func appendLog(_ line: LogLine) {
        let date = line.time > 0 ? Date(timeIntervalSince1970: TimeInterval(line.time)) : Date()
        addLogEntry(time: SessionModel.timeFormatter.string(from: date), text: line.text)
    }

    /// Adds a line produced by the app itself.
    func appendLocalLog(_ text: String) {
        addLogEntry(time: SessionModel.timeFormatter.string(from: Date()), text: text)
    }

    private func addLogEntry(time: String, text: String) {
        logCounter += 1
        logLines.append(LogEntry(id: logCounter, time: time, text: text))
        if logLines.count > SessionModel.maxLogLines {
            logLines.removeFirst(logLines.count - SessionModel.maxLogLines)
        }
    }

    func clearLog() {
        logLines.removeAll()
    }

    func logText() -> String {
        return logLines.map { entry in entry.time + "  " + entry.text }.joined(separator: "\n")
    }

    // MARK: - Connection commands

    func disconnect() async {
        let active = activeTransferCount
        if active > 0 || runningRuleCount > 0 {
            var notes: [String] = []
            if active > 0 {
                notes.append(L("%ld aktarım yarıda kalacak.", active))
            }
            if runningRuleCount > 0 {
                notes.append(L("%ld otomatik eşitleme, yeniden bağlanana kadar bekleyecek.", runningRuleCount))
            }
            let ok = await Dialogs.confirm(title: L("Bağlantı kesilsin mi?"),
                                           message: notes.joined(separator: "\n"),
                                           confirm: L("Bağlantıyı kes"))
            guard ok else {
                return
            }
        }
        do {
            try await Core.shared.send("session.disconnect", SessionParams(sessionID: coreID))
        } catch {
            Dialogs.error(L("Bağlantı hatası"), error)
        }
    }

    func reconnect() async {
        guard !connecting else {
            return
        }
        if !existsInCore {
            await app.open(self)
            return
        }
        connecting = true
        do {
            let newInfo: SessionInfo = try await Core.shared.call("session.reconnect", SessionParams(sessionID: coreID))
            didConnect(newInfo)
        } catch let error as CoreError where error.code == .notFound {
            connecting = false
            hasConnectedOnce = false
            renewCoreID()
            await app.open(self)
        } catch {
            connecting = false
            if !isClosed {
                Dialogs.error(L("Bağlantı hatası"), error)
            }
        }
    }
}
