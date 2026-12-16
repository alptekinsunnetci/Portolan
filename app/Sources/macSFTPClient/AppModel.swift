// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// What the sidebar has selected.
enum SidebarItem: Hashable {
    case session(UUID)
    case profile(String)
}

/// Asks for a password or a key passphrase.
final class CredentialRequest {
    enum Kind {
        case password
        case passphrase
    }

    let id = UUID()
    let kind: Kind
    let title: String
    let message: String
    let errorText: String
    let defaultSave: Bool
    /// Called once with (secret, save) or nil when canceled.
    let completion: ((String, Bool)?) -> Void

    init(kind: Kind, title: String, message: String, errorText: String,
         defaultSave: Bool, completion: @escaping ((String, Bool)?) -> Void) {
        self.kind = kind
        self.title = title
        self.message = message
        self.errorText = errorText
        self.defaultSave = defaultSave
        self.completion = completion
    }
}

/// Opens the profile editor.
struct ProfileEditorRequest {
    let id = UUID()
    var profile: Profile
    var isNew: Bool
}

/// Opens the sync rule editor of a session.
struct SyncRuleRequest {
    let id = UUID()
    let session: SessionModel
    var rule: SyncRule
    var isNew: Bool
}

/// Sheets of the main window. They are queued and shown one at a time.
enum AppSheet: Identifiable {
    case prompt(Prompt)
    case credential(CredentialRequest)
    case profileEditor(ProfileEditorRequest)
    case syncRule(SyncRuleRequest)

    var id: String {
        switch self {
        case .prompt(let p): return "prompt-" + p.id
        case .credential(let c): return "credential-" + c.id.uuidString
        case .profileEditor(let r): return "profile-" + r.id.uuidString
        case .syncRule(let r): return "sync-" + r.id.uuidString
        }
    }
}

@MainActor
final class AppModel: ObservableObject {
    static let shared = AppModel()

    @Published var initError: String? = nil
    @Published var coreVersion: String = ""
    @Published var store = StoreStatus(locked: false, hasMasterPassword: false)
    @Published var profiles: [Profile] = []
    @Published var sessions: [SessionModel] = []
    @Published var sidebarSelection: SidebarItem? = nil
    @Published var sheets: [AppSheet] = []
    @Published var encodings: [EncodingInfo] = []
    /// True while an editor window is key: file commands of the main window
    /// are disabled then, so their shortcuts reach the text view.
    @Published var editorIsKey = false
    @Published var showHiddenLocal: Bool {
        didSet {
            UserDefaults.standard.set(showHiddenLocal, forKey: "showHiddenLocal")
            for s in sessions {
                s.local.showHidden = showHiddenLocal
            }
        }
    }

    let editors = EditorManager()
    let terminalWindows = TerminalWindowManager()
    private var eventTask: Task<Void, Never>?

    private init() {
        showHiddenLocal = UserDefaults.standard.bool(forKey: "showHiddenLocal")
        do {
            let result = try Core.shared.initialize(language: AppLanguage.coreLanguage)
            coreVersion = result.version
            store = result.store
        } catch {
            initError = error.localizedDescription
            return
        }
        let stream = Core.shared.eventStream()
        eventTask = Task { @MainActor [weak self] in
            for await batch in stream {
                self?.handle(batch)
            }
        }
        if !store.locked {
            Task { await self.reloadProfiles() }
        }
    }

    // MARK: - Derived state

    var selectedSession: SessionModel? {
        guard case .session(let id)? = sidebarSelection else {
            return nil
        }
        return sessions.first(where: { $0.id == id })
    }

    var selectedProfile: Profile? {
        guard case .profile(let id)? = sidebarSelection else {
            return nil
        }
        return profiles.first(where: { $0.id == id })
    }

    func session(coreID: String) -> SessionModel? {
        return sessions.first(where: { $0.coreID == coreID })
    }

    func profile(id: String) -> Profile? {
        return profiles.first(where: { $0.id == id })
    }

    // MARK: - Events

    private func handle(_ events: [CoreEvent]) {
        for event in events {
            switch event.type {
            case EventType.prompt:
                if let prompt = event.prompt {
                    enqueue(.prompt(prompt))
                }
            case EventType.promptClosed:
                let id = event.promptID
                sheets.removeAll(where: { sheet in
                    if case .prompt(let p) = sheet {
                        return p.id == id
                    }
                    return false
                })
            case EventType.session, EventType.transfers, EventType.sync, EventType.log,
                 EventType.remoteChanged, EventType.localChanged,
                 EventType.terminalOutput, EventType.terminalClosed:
                if let s = session(coreID: event.sessionID) {
                    s.handle(event)
                }
            default:
                break // unknown event types are ignored
            }
        }
    }

    // MARK: - Sheets

    var currentSheet: AppSheet? { sheets.first }

    func enqueue(_ sheet: AppSheet) {
        sheets.append(sheet)
    }

    func finishSheet(_ id: String) {
        sheets.removeAll(where: { $0.id == id })
    }

    func answerPrompt(_ prompt: Prompt, accept: Bool, answers: [String]? = nil) {
        finishSheet(AppSheet.prompt(prompt).id)
        let params = AnswerParams(promptID: prompt.id, accept: accept, answers: answers)
        Task {
            do {
                try await Core.shared.send("prompt.answer", params)
            } catch {
                // The prompt may already be gone (session closed); nothing to do.
            }
        }
    }

    /// Asks for a password or passphrase with a sheet.
    func askCredential(kind: CredentialRequest.Kind, profile: Profile, errorText: String) async -> (String, Bool)? {
        let title: String
        let message: String
        switch kind {
        case .password:
            title = L("Parola gerekli")
            message = L("%@ için parola:", profile.subtitle.isEmpty ? profile.name : profile.subtitle)
        case .passphrase:
            title = L("Anahtar parolası")
            message = L("Özel anahtarın parolası:\n%@", profile.keyPath)
        }
        return await withCheckedContinuation { (cont: CheckedContinuation<(String, Bool)?, Never>) in
            let request = CredentialRequest(kind: kind, title: title, message: message,
                                            errorText: errorText, defaultSave: profile.savePassword) { answer in
                cont.resume(returning: answer)
            }
            enqueue(.credential(request))
        }
    }

    // MARK: - Store

    /// Unlocks the store. Returns an error text or nil.
    func unlock(password: String) async -> String? {
        do {
            let status: StoreStatus = try await Core.shared.call("store.unlock", UnlockParams(password: password))
            store = status
            await reloadProfiles()
            return nil
        } catch let error as CoreError where error.code == .wrongPassword {
            return L("Parola yanlış. Tekrar deneyin.")
        } catch {
            return error.localizedDescription
        }
    }

    func resetLockedStore() async {
        let ok = await Dialogs.confirm(
            title: L("Parolamı unuttum"),
            message: L("Ana parola olmadan kayıtlı bağlantılar açılamaz; parolayı sıfırlamanın bir yolu yoktur.\n\nKayıtlı bağlantılar bir yedek dosyasına taşınsın ve boş bir listeyle başlansın mı? Parolayı hatırlarsanız yedek dosya yeniden kullanılabilir."),
            confirm: L("Sıfırla"),
            destructive: true)
        guard ok else {
            return
        }
        do {
            let result: ResetResult = try await Core.shared.call("store.resetLocked")
            await refreshStoreStatus()
            await reloadProfiles()
            if !result.backupPath.isEmpty {
                Dialogs.show(L("Parolamı unuttum"), L("Eski kayıtlar şu dosyada saklandı:\n%@", result.backupPath), style: .informational)
            }
        } catch {
            Dialogs.error(L("Hata"), error)
        }
    }

    func refreshStoreStatus() async {
        do {
            let status: StoreStatus = try await Core.shared.call("store.status")
            store = status
        } catch {
            // keep the last known status
        }
    }

    // MARK: - Profiles

    func reloadProfiles() async {
        do {
            let list: [Profile] = try await Core.shared.call("profiles.list")
            profiles = list
            if case .profile(let id)? = sidebarSelection, profile(id: id) == nil {
                sidebarSelection = nil
            }
        } catch let error as CoreError where error.code == .locked {
            await refreshStoreStatus()
        } catch {
            Dialogs.error(L("Kayıtlı bağlantılar okunamadı"), error)
        }
    }

    func newProfile() {
        var p = Profile()
        p.protocolID = Proto.sftp
        enqueue(.profileEditor(ProfileEditorRequest(profile: p, isNew: true)))
    }

    func editProfile(_ profile: Profile) {
        enqueue(.profileEditor(ProfileEditorRequest(profile: profile, isNew: false)))
    }

    func duplicateProfile(_ profile: Profile) {
        var p = profile
        p.id = ""
        p.name = L("%@ (kopya)", profile.name)
        p.syncRules = [] // two profiles syncing the same folders would fight
        enqueue(.profileEditor(ProfileEditorRequest(profile: p, isNew: true)))
    }

    /// Saves a profile and its secrets. Throws with Go's message.
    func saveProfile(_ profile: Profile, password: String, passphrase: String) async throws -> Profile {
        var p = profile
        // Keep sync rules changed elsewhere since the editor was opened.
        if !p.id.isEmpty, let current = self.profile(id: p.id) {
            p.syncRules = current.syncRules
        }
        let saved: Profile = try await Core.shared.call("profiles.save", ProfileParams(profile: p))
        if saved.savePassword {
            // An empty field means "ask when connecting".
            if saved.usesKey {
                Keychain.deletePassword(for: saved.id)
                if passphrase.isEmpty {
                    Keychain.deletePassphrase(for: saved.id)
                } else {
                    Keychain.setPassphrase(passphrase, for: saved.id)
                }
            } else {
                Keychain.deletePassphrase(for: saved.id)
                if password.isEmpty {
                    Keychain.deletePassword(for: saved.id)
                } else {
                    Keychain.setPassword(password, for: saved.id)
                }
            }
        } else {
            Keychain.deleteAll(for: saved.id)
        }
        await reloadProfiles()
        for s in sessions where s.profile.id == saved.id {
            s.profile = saved
        }
        return saved
    }

    func deleteProfile(_ profile: Profile) async {
        var message = L("“%@” kayıtlı bağlantısı silinsin mi?", profile.name)
        if !profile.syncRules.isEmpty {
            message += "\n\n" + L("Bağlantıya ait %ld otomatik eşitleme kuralı da silinecek (dosyalar silinmez).", profile.syncRules.count)
        }
        let ok = await Dialogs.confirm(title: L("Bağlantıyı sil"), message: message,
                                       confirm: L("Sil"), destructive: true)
        guard ok else {
            return
        }
        do {
            try await Core.shared.send("profiles.delete", IDParams(id: profile.id))
            Keychain.deleteAll(for: profile.id)
            await reloadProfiles()
        } catch {
            Dialogs.error(L("Silinemedi"), error)
        }
    }

    // MARK: - Sessions

    /// Opens a new session to a saved connection.
    func connect(_ profile: Profile) {
        let session = SessionModel(app: self, profile: profile)
        sessions.append(session)
        sidebarSelection = .session(session.id)
        Task { await self.open(session) }
    }

    /// Runs session.open, asking for passwords as needed.
    func open(_ session: SessionModel) async {
        let profile = self.profile(id: session.profile.id) ?? session.profile
        session.profile = profile
        var password: String? = nil
        var passphrase: String? = nil
        var savePassword = false
        var savePassphrase = false
        var errorText = ""

        if profile.usesKey {
            if profile.savePassword {
                passphrase = Keychain.passphrase(for: profile.id)
            }
        } else if profile.savePassword {
            password = Keychain.password(for: profile.id)
        }

        var attempts = 0
        while attempts < 10 {
            attempts += 1
            if !profile.usesKey && password == nil {
                guard let answer = await askCredential(kind: .password, profile: profile, errorText: errorText) else {
                    session.connectFailed(L("Bağlantı iptal edildi."))
                    return
                }
                password = answer.0
                savePassword = answer.1
            }
            if session.isClosed {
                return
            }
            session.beginConnecting()
            let params = OpenParams(sessionID: session.coreID, profileID: profile.id,
                                    password: password, passphrase: passphrase)
            do {
                let info: SessionInfo = try await Core.shared.call("session.open", params)
                if session.isClosed {
                    return
                }
                await storeSecrets(profile: profile,
                                   password: savePassword ? password : nil,
                                   passphrase: savePassphrase ? passphrase : nil)
                session.didConnect(info)
                return
            } catch let error as CoreError {
                if session.isClosed {
                    return
                }
                switch error.code {
                case .auth:
                    session.renewCoreID()
                    if profile.usesKey {
                        session.connectFailed(error.message)
                        Dialogs.show(L("Bağlantı hatası"), error.message)
                        return
                    }
                    Keychain.deletePassword(for: profile.id)
                    password = nil
                    errorText = error.message
                case .passphraseRequired:
                    session.renewCoreID()
                    if passphrase != nil {
                        Keychain.deletePassphrase(for: profile.id)
                    }
                    let msg = passphrase == nil ? "" : error.message
                    guard let answer = await askCredential(kind: .passphrase, profile: profile, errorText: msg) else {
                        session.connectFailed(L("Bağlantı iptal edildi."))
                        return
                    }
                    passphrase = answer.0
                    savePassphrase = answer.1
                case .canceled:
                    session.renewCoreID()
                    session.connectFailed(error.message)
                    return
                default:
                    session.renewCoreID()
                    session.connectFailed(error.message)
                    return
                }
            } catch {
                session.renewCoreID()
                session.connectFailed(error.localizedDescription)
                return
            }
        }
    }

    /// Saves secrets the user asked to keep, turning on the profile's
    /// savePassword flag when needed.
    private func storeSecrets(profile: Profile, password: String?, passphrase: String?) async {
        guard password != nil || passphrase != nil else {
            return
        }
        if let pw = password {
            Keychain.setPassword(pw, for: profile.id)
        }
        if let pp = passphrase {
            Keychain.setPassphrase(pp, for: profile.id)
        }
        if !profile.savePassword {
            var p = self.profile(id: profile.id) ?? profile
            p.savePassword = true
            do {
                let _: Profile = try await Core.shared.call("profiles.save", ProfileParams(profile: p))
                await reloadProfiles()
            } catch {
                // The secret stays in the Keychain; the flag can be set later.
            }
        }
    }

    /// Closes a session after confirming lost work.
    func close(_ session: SessionModel) async {
        var notes: [String] = []
        let active = session.transfers.filter { $0.active }.count
        if active > 0 {
            notes.append(L("%ld aktarım bekliyor veya sürüyor; iptal edilecek.", active))
        }
        let running = session.syncRules.filter { $0.running }.count
        if running > 0 {
            notes.append(L("%ld otomatik eşitleme duracak.", running))
        }
        let shells = session.runningTerminalCount
        if shells > 0 {
            notes.append(L("%ld terminal kapanacak.", shells))
        }
        if !notes.isEmpty {
            let ok = await Dialogs.confirm(title: L("Oturumu kapat"),
                                           message: L("“%@” oturumunda:\n\n%@\n\nKapatılsın mı?", session.title, notes.joined(separator: "\n")),
                                           confirm: L("Kapat"))
            guard ok else {
                return
            }
        }
        let editorsClosed = await editors.closeEditors(of: session)
        guard editorsClosed else {
            return
        }
        terminalWindows.closeWindows(of: session)
        session.closeTerminals()
        session.markClosed()
        let coreID = session.coreID
        sessions.removeAll(where: { $0.id == session.id })
        if case .session(let id)? = sidebarSelection, id == session.id {
            if let last = sessions.last {
                sidebarSelection = .session(last.id)
            } else {
                sidebarSelection = nil
            }
        }
        // Remove prompts of this session that are still queued.
        sheets.removeAll(where: { sheet in
            if case .prompt(let p) = sheet {
                return p.sessionID == coreID
            }
            return false
        })
        do {
            try await Core.shared.send("session.close", SessionParams(sessionID: coreID))
        } catch {
            // Already gone in the core.
        }
    }

    func closeSelectedSession() {
        guard let s = selectedSession else {
            return
        }
        Task { await self.close(s) }
    }

    /// Opens a terminal on the selected session (a tab or a window).
    func openTerminalForSelectedSession() {
        selectedSession?.openTerminal()
    }

    func connectSelectedProfile() {
        guard let p = selectedProfile else {
            return
        }
        connect(p)
    }

    // MARK: - Editor

    func loadEncodingsIfNeeded() async {
        guard encodings.isEmpty else {
            return
        }
        do {
            let list: [EncodingInfo] = try await Core.shared.call("editor.encodings")
            encodings = list
        } catch {
            // The editor still works with the document's own encoding.
        }
    }

    // MARK: - Quit

    /// Asks before quitting: unsaved editors, running transfers and syncs.
    func confirmQuit() async -> Bool {
        let editorsOK = await editors.closeAllEditorsForQuit()
        guard editorsOK else {
            return false
        }
        var active = 0
        var running = 0
        var shells = 0
        for s in sessions {
            active += s.transfers.filter { job in job.active }.count
            running += s.syncRules.filter { rule in rule.running }.count
            shells += s.runningTerminalCount
        }
        var notes: [String] = []
        if shells > 0 {
            notes.append(L("%ld terminal kapanacak.", shells))
        }
        if active > 0 {
            notes.append(L("%ld aktarım bekliyor veya sürüyor; iptal edilecek.", active))
        }
        if running > 0 {
            notes.append(L("%ld otomatik eşitleme duracak; program kapalıyken yapılan değişiklikler bir sonraki açılışta gönderilir.", running))
        }
        if notes.isEmpty {
            return true
        }
        return await Dialogs.confirm(title: L("Çıkış"),
                                     message: L("%@\n\nÇıkılsın mı?", notes.joined(separator: "\n")),
                                     confirm: L("Çık"))
    }
}
