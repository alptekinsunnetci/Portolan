// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import Foundation

/// File extensions opened in the editor on double-click. Other remote files
/// are downloaded; "Düzenle" in the context menu works for any file and the
/// core refuses binary ones.
private let textExtensions: Set<String> = [
    "txt", "text", "log", "md", "markdown", "rst", "csv", "tsv",
    "php", "phtml", "inc", "asp", "aspx", "ascx", "asax", "ashx", "cshtml", "vbhtml", "master",
    "py", "rb", "pl", "pm", "go", "rs", "java", "kt", "kts", "scala", "swift", "c", "h", "cc", "cpp", "hpp", "cs", "vb",
    "js", "mjs", "cjs", "jsx", "ts", "tsx", "vue", "svelte", "css", "scss", "sass", "less",
    "html", "htm", "xhtml", "shtml", "tpl", "twig", "blade", "erb", "ejs", "hbs", "mustache",
    "json", "xml", "xsl", "xslt", "svg", "sql", "sh", "bash", "zsh", "ksh", "fish", "bat", "cmd", "ps1",
    "conf", "cfg", "cnf", "ini", "env", "properties", "toml", "yml", "yaml", "htaccess", "htpasswd",
    "lua", "r", "tex", "srt", "vtt", "gitignore", "dockerfile", "makefile", "service", "rules",
]

private func looksLikeText(_ name: String) -> Bool {
    let lower = name.lowercased()
    if lower.hasPrefix(".") && !lower.dropFirst().contains(".") {
        return true // .htaccess, .env, .bashrc …
    }
    let ext = (lower as NSString).pathExtension
    if ext.isEmpty {
        return ["makefile", "dockerfile", "readme", "license", "authors", "changelog"].contains(lower)
    }
    return textExtensions.contains(ext)
}

extension SessionModel {
    // MARK: - Opening

    /// Double-click or Return on rows.
    func primaryAction(_ side: PaneSide, ids: Set<String>) {
        let p = pane(side)
        let chosen = p.entriesWithIDs(ids)
        guard !chosen.isEmpty else {
            return
        }
        if chosen.count == 1, let entry = chosen.first, entry.isDir {
            p.load(entry.path)
            return
        }
        switch side {
        case .local:
            upload(chosen)
        case .remote:
            if chosen.count == 1, let entry = chosen.first, looksLikeText(entry.name) {
                edit(entry)
            } else {
                download(chosen)
            }
        }
    }

    func edit(_ entry: Entry) {
        guard !entry.isDir else {
            return
        }
        guard requireConnection() else {
            return
        }
        app.editors.open(session: self, path: entry.path, name: entry.name)
    }

    // MARK: - Transfers

    func upload(_ entries: [Entry]) {
        guard requireConnection() else {
            return
        }
        guard !remote.path.isEmpty else {
            return
        }
        let sources = entries.map { entry in entry.path }
        Task { await self.transfer(direction: Direction.upload, sources: sources, targetDir: self.remote.path) }
    }

    func uploadFiles(_ paths: [String], to targetDir: String? = nil) {
        guard requireConnection() else {
            return
        }
        let target = targetDir ?? remote.path
        guard !paths.isEmpty, !target.isEmpty else {
            return
        }
        Task { await self.transfer(direction: Direction.upload, sources: paths, targetDir: target) }
    }

    func download(_ entries: [Entry]) {
        downloadPaths(entries.map { entry in entry.path })
    }

    func downloadPaths(_ paths: [String], to targetDir: String? = nil) {
        guard requireConnection() else {
            return
        }
        let target = targetDir ?? local.path
        guard !paths.isEmpty else {
            return
        }
        guard !target.isEmpty else {
            Dialogs.show(L("İndir"), L("İndirmek için sol tarafta bir klasör açın."), style: .informational)
            return
        }
        Task { await self.transfer(direction: Direction.download, sources: paths, targetDir: target) }
    }

    /// transfer.check, then asks about existing names, then transfer.enqueue.
    func transfer(direction: String, sources: [String], targetDir: String) async {
        var params = TransferParams(sessionID: coreID, direction: direction, sources: sources,
                                    targetDir: targetDir, skip: nil, skipSameSize: nil)
        do {
            let check: CheckResult = try await Core.shared.call("transfer.check", params)
            if !check.conflicts.isEmpty {
                let choice = await Dialogs.conflict(names: check.conflicts, upload: direction == Direction.upload)
                switch choice {
                case .overwrite:
                    break
                case .skip:
                    params.skip = check.conflicts
                case .differentSizeOnly:
                    params.skipSameSize = true
                case .cancel:
                    return
                }
            }
            let _: EnqueueResult = try await Core.shared.call("transfer.enqueue", params)
            bottomTab = .transfers
        } catch {
            Dialogs.error(direction == Direction.upload ? L("Yüklenemedi") : L("İndirilemedi"), error)
        }
    }

    func cancelJobs(_ ids: [Int64]?) {
        let params = JobsParams(sessionID: coreID, jobIDs: ids)
        Task {
            do {
                try await Core.shared.send("transfer.cancel", params)
            } catch {
                Dialogs.error(L("Hata"), error)
            }
        }
    }

    func retryJobs(_ ids: [Int64]?) {
        let params = JobsParams(sessionID: coreID, jobIDs: ids)
        Task {
            do {
                try await Core.shared.send("transfer.retry", params)
            } catch {
                Dialogs.error(L("Hata"), error)
            }
        }
    }

    func clearFinished(includeFailed: Bool) {
        let params = ClearParams(sessionID: coreID, includeFailed: includeFailed ? true : nil)
        Task {
            do {
                try await Core.shared.send("transfer.clear", params)
            } catch {
                Dialogs.error(L("Hata"), error)
            }
        }
    }

    // MARK: - File operations

    @discardableResult
    func requireConnection() -> Bool {
        if isConnected {
            return true
        }
        Dialogs.show(L("Bağlı değil"), L("Bu işlem için önce sunucuya bağlanın."), style: .informational)
        return false
    }

    func newFolder(_ side: PaneSide) async {
        let p = pane(side)
        if side == .remote && !requireConnection() {
            return
        }
        guard !p.path.isEmpty else {
            return
        }
        guard let name = await Dialogs.input(title: side == .remote ? L("Yeni uzak klasör") : L("Yeni klasör"),
                                             message: L("Klasör adı:"), initial: "",
                                             confirm: L("Oluştur")) else {
            return
        }
        let trimmed = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else {
            return
        }
        let target = p.child(trimmed)
        do {
            if side == .remote {
                try await Core.shared.send("remote.mkdir", PathParams(sessionID: coreID, path: target))
            } else {
                try await Core.shared.send("local.mkdir", PathParams(sessionID: nil, path: target))
            }
            p.refresh()
        } catch {
            Dialogs.error(L("Klasör oluşturulamadı"), error)
        }
    }

    func rename(_ side: PaneSide, entry: Entry) async {
        let p = pane(side)
        if side == .remote && !requireConnection() {
            return
        }
        guard let name = await Dialogs.input(title: L("Yeniden adlandır"), message: L("Yeni ad:"),
                                             initial: entry.name, confirm: L("Yeniden adlandır")) else {
            return
        }
        let trimmed = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, trimmed != entry.name else {
            return
        }
        let dir = p.folder(of: entry.path)
        let target: String
        if side == .remote {
            target = dir.hasSuffix("/") ? dir + trimmed : dir + "/" + trimmed
        } else {
            target = URL(fileURLWithPath: dir).appendingPathComponent(trimmed).path
        }
        do {
            if side == .remote {
                try await Core.shared.send("remote.rename", RenameParams(sessionID: coreID, from: entry.path, to: target))
            } else {
                try await Core.shared.send("local.rename", RenameParams(sessionID: nil, from: entry.path, to: target))
            }
            p.refresh()
        } catch {
            Dialogs.error(L("Yeniden adlandırılamadı"), error)
        }
    }

    func delete(_ side: PaneSide, entries: [Entry]) async {
        guard !entries.isEmpty else {
            return
        }
        let p = pane(side)
        if side == .remote && !requireConnection() {
            return
        }
        let message: String
        if side == .remote {
            if entries.count == 1, let e = entries.first {
                message = e.isDir
                    ? L("“%@” klasörü (içindekilerle birlikte) sunucudan kalıcı olarak silinsin mi?", e.name)
                    : L("“%@” dosyası sunucudan kalıcı olarak silinsin mi?", e.name)
            } else {
                message = L("Seçilen %ld öğe sunucudan kalıcı olarak silinsin mi? Klasörler içindekilerle birlikte silinir.", entries.count)
            }
        } else {
            if entries.count == 1, let e = entries.first {
                message = L("“%@” Çöp Sepeti'ne taşınsın mı?", e.name)
            } else {
                message = L("Seçilen %ld öğe Çöp Sepeti'ne taşınsın mı?", entries.count)
            }
        }
        let ok = await Dialogs.confirm(title: L("Sil"), message: message,
                                       confirm: side == .remote ? L("Sil") : L("Çöp Sepeti'ne taşı"),
                                       destructive: side == .remote)
        guard ok else {
            return
        }
        if side == .remote {
            do {
                try await Core.shared.send("remote.delete", PathsParams(sessionID: coreID, paths: entries.map { e in e.path }))
            } catch {
                Dialogs.error(L("Silme başarısız"), error)
            }
            p.refresh()
        } else {
            var failures: [String] = []
            for e in entries {
                do {
                    try FileManager.default.trashItem(at: URL(fileURLWithPath: e.path), resultingItemURL: nil)
                } catch {
                    failures.append(e.name + ": " + error.localizedDescription)
                }
            }
            p.refresh()
            if !failures.isEmpty {
                Dialogs.show(L("Silme başarısız"), failures.joined(separator: "\n"))
            }
        }
    }

    func chmod(_ entry: Entry) async {
        guard canChmod, requireConnection() else {
            return
        }
        let current = String(entry.mode & 0o7777, radix: 8)
        let padded = String(repeating: "0", count: max(0, 4 - current.count)) + current
        guard let text = await Dialogs.input(title: L("İzinler"),
                                             message: L("Sekizlik izin değeri (ör. 0644, 0755):"),
                                             initial: padded, confirm: L("Uygula")) else {
            return
        }
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let mode = UInt32(trimmed, radix: 8), mode <= 0o7777 else {
            Dialogs.show(L("Geçersiz değer"), L("İzin değeri 0000 ile 7777 arasında sekizlik bir sayı olmalı."))
            return
        }
        do {
            try await Core.shared.send("remote.chmod", ChmodParams(sessionID: coreID, path: entry.path, mode: mode))
            remote.refresh()
        } catch {
            Dialogs.error(L("İzin değiştirme başarısız"), error)
        }
    }

    func copyPaths(_ entries: [Entry]) {
        let text = entries.map { e in e.path }.joined(separator: "\n")
        let pb = NSPasteboard.general
        pb.clearContents()
        pb.setString(text, forType: .string)
    }

    func revealInFinder(_ entries: [Entry]) {
        let urls = entries.map { e in URL(fileURLWithPath: e.path) }
        if urls.isEmpty {
            NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: local.path)])
        } else {
            NSWorkspace.shared.activateFileViewerSelecting(urls)
        }
    }

    // MARK: - Sync rules

    func addSyncRule(localDir: String? = nil, remoteDir: String? = nil) {
        var rule = SyncRule()
        rule.localDir = localDir ?? local.path
        rule.remoteDir = remoteDir ?? remote.path
        app.enqueue(.syncRule(SyncRuleRequest(session: self, rule: rule, isNew: true)))
    }

    func editSyncRule(_ rule: SyncRule) {
        app.enqueue(.syncRule(SyncRuleRequest(session: self, rule: rule, isNew: false)))
    }

    /// Saves a rule; throws with Go's message so the sheet can show it.
    func saveSyncRule(_ rule: SyncRule, start: Bool) async throws {
        let params = SyncSaveParams(profileID: profile.id, sessionID: coreID, rule: rule, start: start ? true : nil)
        let _: RuleStatus = try await Core.shared.call("sync.save", params)
        await reloadSyncRules()
        await app.reloadProfiles()
        bottomTab = .sync
    }

    func removeSyncRule(_ status: RuleStatus) async {
        let ok = await Dialogs.confirm(title: L("Eşitleme kuralını kaldır"),
                                       message: L("%@ → %@\n\nBu otomatik eşitleme kuralı kaldırılsın mı? (Dosyalar silinmez.)", status.rule.localDir, status.rule.remoteDir),
                                       confirm: L("Kaldır"), destructive: true)
        guard ok else {
            return
        }
        do {
            try await Core.shared.send("sync.remove", SyncRuleParams(profileID: profile.id, sessionID: coreID, ruleID: status.rule.id))
            await reloadSyncRules()
            await app.reloadProfiles()
        } catch {
            Dialogs.error(L("Kaldırılamadı"), error)
        }
    }

    func syncCommand(_ method: String, _ status: RuleStatus) {
        let params = SyncRuleParams(profileID: profile.id, sessionID: coreID, ruleID: status.rule.id)
        Task {
            do {
                try await Core.shared.send(method, params)
            } catch {
                Dialogs.error(L("Hata"), error)
            }
        }
    }
}
