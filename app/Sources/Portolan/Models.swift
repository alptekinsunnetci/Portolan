// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import Foundation

// Codable mirrors of core/bridge/api.go. CodingKeys must match the JSON tags
// exactly; fields tagged omitempty in Go are optional or defaulted here.

// MARK: - Constants

enum Proto {
    static let sftp = "sftp"
    static let ftp = "ftp"
    static let ftps = "ftps"
    static let ftpsImplicit = "ftps-implicit"
    /// An SSH terminal: no file panes, no sync rules.
    static let ssh = "ssh"
    /// Remote Desktop: a Windows desktop, no file panes, no sync rules.
    static let rdp = "rdp"

    static func defaultPort(_ proto: String) -> Int {
        switch proto {
        case sftp, ssh: return 22
        case ftpsImplicit: return 990
        case rdp: return 3389
        default: return 21
        }
    }

    /// SFTP and SSH run over SSH: keys work and terminals can be opened.
    static func isSSH(_ proto: String) -> Bool {
        return proto == sftp || proto == ssh
    }

    /// Whether the protocol has file panes (and sync rules).
    static func hasFiles(_ proto: String) -> Bool {
        return proto != ssh && proto != rdp
    }
}

/// Kinds of rdp.input events (RDPInput.Kind in api.go).
enum RDPInputKind {
    static let key = "key"
    static let move = "move"
    static let down = "down"
    static let up = "up"
    static let wheel = "wheel"
    static let hwheel = "hwheel"
    static let sync = "sync"
    static let ctrlAltDel = "ctrlAltDel"
    static let windowsKey = "windowsKey"
}

enum RDPButton {
    static let left = "left"
    static let right = "right"
    static let middle = "middle"
}

/// Lock key states for an rdp.input "sync" event, or-ed together.
enum RDPToggle {
    static let scroll: UInt32 = 1
    static let num: UInt32 = 2
    static let caps: UInt32 = 4
}

enum AuthKind {
    static let password = "password"
    static let key = "key"
}

enum Direction {
    static let upload = "upload"
    static let download = "download"
}

enum JobState {
    static let queued = "queued"
    static let running = "running"
    static let done = "done"
    static let failed = "failed"
    static let canceled = "canceled"
}

enum SyncState {
    static let stopped = "stopped"
    static let waiting = "waiting"
    static let scanning = "scanning"
    static let busy = "busy"
    static let idle = "idle"
    static let error = "error"
}

enum SessionStateKind {
    static let connecting = "connecting"
    static let connected = "connected"
    static let reconnecting = "reconnecting"
    static let disconnected = "disconnected"
}

enum EOL {
    static let crlf = "crlf"
    static let lf = "lf"
    static let cr = "cr"
}

enum PromptKind {
    static let hostKey = "hostKey"
    static let cert = "cert"
    static let keyboardInteractive = "keyboardInteractive"
}

enum EventType {
    static let session = "session"
    static let prompt = "prompt"
    static let promptClosed = "promptClosed"
    static let transfers = "transfers"
    static let sync = "sync"
    static let log = "log"
    static let remoteChanged = "remoteChanged"
    static let localChanged = "localChanged"
    static let terminalOutput = "terminalOutput"
    static let terminalClosed = "terminalClosed"
    static let rdpFrame = "rdpFrame"
    static let rdpClipboard = "rdpClipboard"
    static let update = "update"
}

/// Shortest master password accepted (MinMasterPassword in api.go).
let minMasterPasswordLength = 8

// MARK: - Init

struct InitParams: Encodable {
    var dataDir: String
    var language: String

    enum CodingKeys: String, CodingKey {
        case dataDir = "dataDir"
        case language = "language"
    }
}

struct InitResult: Decodable {
    var name: String
    var version: String
    var store: StoreStatus

    enum CodingKeys: String, CodingKey {
        case name = "name"
        case version = "version"
        case store = "store"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        version = try c.decodeIfPresent(String.self, forKey: .version) ?? ""
        store = try c.decodeIfPresent(StoreStatus.self, forKey: .store) ?? StoreStatus(locked: false, hasMasterPassword: false)
    }
}

// MARK: - Params

struct SetLanguageParams: Encodable {
    var language: String
    enum CodingKeys: String, CodingKey { case language = "language" }
}

struct UnlockParams: Encodable {
    var password: String
    enum CodingKeys: String, CodingKey { case password = "password" }
}

struct MasterPasswordParams: Encodable {
    var current: String?
    var new: String?

    enum CodingKeys: String, CodingKey {
        case current = "current"
        case new = "new"
    }
}

struct IDParams: Encodable {
    var id: String
    enum CodingKeys: String, CodingKey { case id = "id" }
}

struct ProfileParams: Encodable {
    var profile: Profile
    enum CodingKeys: String, CodingKey { case profile = "profile" }
}

struct MoveProfilesParams: Encodable {
    var ids: [String]
    var folder: String

    enum CodingKeys: String, CodingKey {
        case ids = "ids"
        case folder = "folder"
    }
}

struct FolderParams: Encodable {
    var path: String
    enum CodingKeys: String, CodingKey { case path = "path" }
}

struct FolderRenameParams: Encodable {
    var from: String
    var to: String

    enum CodingKeys: String, CodingKey {
        case from = "from"
        case to = "to"
    }
}

/// One keyboard or mouse event for a Remote Desktop session. X and Y are
/// pixels of the remote desktop.
struct RDPInput: Encodable {
    var kind: String
    var keyCode: Int? = nil
    var down: Bool? = nil
    var button: String? = nil
    var x: Int? = nil
    var y: Int? = nil
    var delta: Int? = nil
    var toggles: UInt32? = nil

    enum CodingKeys: String, CodingKey {
        case kind = "kind"
        case keyCode = "keyCode"
        case down = "down"
        case button = "button"
        case x = "x"
        case y = "y"
        case delta = "delta"
        case toggles = "toggles"
    }
}

struct RDPInputParams: Encodable {
    var sessionID: String
    var events: [RDPInput]

    enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case events = "events"
    }
}

struct RDPClipboardParams: Encodable {
    var sessionID: String
    var text: String

    enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case text = "text"
    }
}

struct OpenParams: Encodable {
    var sessionID: String
    var profileID: String
    var password: String?
    var passphrase: String?
    // Remote Desktop only: the size of the view the desktop is shown in
    // (points) and the Mac keyboard.
    var desktopWidth: Int? = nil
    var desktopHeight: Int? = nil
    var keyboardSource: String? = nil
    var keyboardISO: Bool? = nil

    enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case profileID = "profileId"
        case password = "password"
        case passphrase = "passphrase"
        case desktopWidth = "desktopWidth"
        case desktopHeight = "desktopHeight"
        case keyboardSource = "keyboardSource"
        case keyboardISO = "keyboardIso"
    }
}

struct SessionParams: Encodable {
    var sessionID: String
    enum CodingKeys: String, CodingKey { case sessionID = "sessionId" }
}

struct TerminalOpenParams: Encodable {
    var sessionID: String
    var terminalID: String
    var cols: Int
    var rows: Int

    enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case terminalID = "terminalId"
        case cols = "cols"
        case rows = "rows"
    }
}

struct TerminalParams: Encodable {
    var terminalID: String
    enum CodingKeys: String, CodingKey { case terminalID = "terminalId" }
}

/// Keystrokes. Data is sent as base64, as Go expects for []byte.
struct TerminalWriteParams: Encodable {
    var terminalID: String
    var data: Data

    enum CodingKeys: String, CodingKey {
        case terminalID = "terminalId"
        case data = "data"
    }
}

struct TerminalResizeParams: Encodable {
    var terminalID: String
    var cols: Int
    var rows: Int

    enum CodingKeys: String, CodingKey {
        case terminalID = "terminalId"
        case cols = "cols"
        case rows = "rows"
    }
}

struct PathParams: Encodable {
    var sessionID: String?
    var path: String

    enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case path = "path"
    }
}

struct PathsParams: Encodable {
    var sessionID: String
    var paths: [String]

    enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case paths = "paths"
    }
}

struct RenameParams: Encodable {
    var sessionID: String?
    var from: String
    var to: String

    enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case from = "from"
        case to = "to"
    }
}

struct ChmodParams: Encodable {
    var sessionID: String
    var path: String
    var mode: UInt32

    enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case path = "path"
        case mode = "mode"
    }
}

struct TransferParams: Encodable {
    var sessionID: String
    var direction: String
    var sources: [String]
    var targetDir: String
    var skip: [String]?
    var skipSameSize: Bool?

    enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case direction = "direction"
        case sources = "sources"
        case targetDir = "targetDir"
        case skip = "skip"
        case skipSameSize = "skipSameSize"
    }
}

struct JobsParams: Encodable {
    var sessionID: String
    var jobIDs: [Int64]?

    enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case jobIDs = "jobIds"
    }
}

struct ClearParams: Encodable {
    var sessionID: String
    var includeFailed: Bool?

    enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case includeFailed = "includeFailed"
    }
}

struct SyncSaveParams: Encodable {
    var profileID: String
    var sessionID: String?
    var rule: SyncRule
    var start: Bool?

    enum CodingKeys: String, CodingKey {
        case profileID = "profileId"
        case sessionID = "sessionId"
        case rule = "rule"
        case start = "start"
    }
}

struct SyncRuleParams: Encodable {
    var profileID: String?
    var sessionID: String?
    var ruleID: String

    enum CodingKeys: String, CodingKey {
        case profileID = "profileId"
        case sessionID = "sessionId"
        case ruleID = "ruleId"
    }
}

struct EditorOpenParams: Encodable {
    var sessionID: String
    var path: String
    var encoding: String?

    enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case path = "path"
        case encoding = "encoding"
    }
}

struct EditorReloadParams: Encodable {
    var docID: String
    var encoding: String?

    enum CodingKeys: String, CodingKey {
        case docID = "docId"
        case encoding = "encoding"
    }
}

struct EditorSaveParams: Encodable {
    var docID: String
    var text: String
    var encoding: String
    var eol: String
    var force: Bool?

    enum CodingKeys: String, CodingKey {
        case docID = "docId"
        case text = "text"
        case encoding = "encoding"
        case eol = "eol"
        case force = "force"
    }
}

struct DocParams: Encodable {
    var docID: String
    enum CodingKeys: String, CodingKey { case docID = "docId" }
}

struct AnswerParams: Encodable {
    var promptID: String
    var accept: Bool
    var answers: [String]?

    enum CodingKeys: String, CodingKey {
        case promptID = "promptId"
        case accept = "accept"
        case answers = "answers"
    }
}

// MARK: - Results

struct StoreStatus: Codable, Equatable {
    var locked: Bool
    var hasMasterPassword: Bool

    enum CodingKeys: String, CodingKey {
        case locked = "locked"
        case hasMasterPassword = "hasMasterPassword"
    }

    init(locked: Bool, hasMasterPassword: Bool) {
        self.locked = locked
        self.hasMasterPassword = hasMasterPassword
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        locked = try c.decodeIfPresent(Bool.self, forKey: .locked) ?? false
        hasMasterPassword = try c.decodeIfPresent(Bool.self, forKey: .hasMasterPassword) ?? false
    }
}

struct ResetResult: Decodable {
    var backupPath: String

    enum CodingKeys: String, CodingKey { case backupPath = "backupPath" }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        backupPath = try c.decodeIfPresent(String.self, forKey: .backupPath) ?? ""
    }
}

struct PathResult: Decodable {
    var path: String

    enum CodingKeys: String, CodingKey { case path = "path" }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
    }
}

struct TerminalInfo: Decodable {
    var terminalID: String
    var title: String

    enum CodingKeys: String, CodingKey {
        case terminalID = "terminalId"
        case title = "title"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        terminalID = try c.decodeIfPresent(String.self, forKey: .terminalID) ?? ""
        title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
    }
}

struct Profile: Codable, Identifiable, Hashable {
    var id: String
    var name: String
    var protocolID: String
    var host: String
    var port: Int
    var user: String
    var authType: String
    var keyPath: String
    var savePassword: Bool
    var localDir: String
    var remoteDir: String
    var syncRules: [SyncRule]
    /// Folder in the list: names joined with "/"; "" is the top level.
    var folder: String
    // Remote Desktop options.
    /// "1920x1080"; "" = the window size when connecting.
    var rdpResolution: String
    var rdpFastGraphics: Bool
    /// Windows keyboard layout ID in hex ("0000041F"); "" = like the Mac.
    var rdpKeyboard: String
    // Filled in by Go, ignored when saving.
    var protocolLabel: String
    var subtitle: String

    enum CodingKeys: String, CodingKey {
        case id = "id"
        case name = "name"
        case protocolID = "protocol"
        case host = "host"
        case port = "port"
        case user = "user"
        case authType = "authType"
        case keyPath = "keyPath"
        case savePassword = "savePassword"
        case localDir = "localDir"
        case remoteDir = "remoteDir"
        case syncRules = "syncRules"
        case folder = "folder"
        case rdpResolution = "rdpResolution"
        case rdpFastGraphics = "rdpFastGraphics"
        case rdpKeyboard = "rdpKeyboard"
        case protocolLabel = "protocolLabel"
        case subtitle = "subtitle"
    }

    init() {
        id = ""
        name = ""
        protocolID = Proto.sftp
        host = ""
        port = 0
        user = ""
        authType = AuthKind.password
        keyPath = ""
        savePassword = false
        localDir = ""
        remoteDir = ""
        syncRules = []
        folder = ""
        rdpResolution = ""
        rdpFastGraphics = false
        rdpKeyboard = ""
        protocolLabel = ""
        subtitle = ""
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        protocolID = try c.decodeIfPresent(String.self, forKey: .protocolID) ?? Proto.sftp
        host = try c.decodeIfPresent(String.self, forKey: .host) ?? ""
        port = try c.decodeIfPresent(Int.self, forKey: .port) ?? 0
        user = try c.decodeIfPresent(String.self, forKey: .user) ?? ""
        authType = try c.decodeIfPresent(String.self, forKey: .authType) ?? AuthKind.password
        keyPath = try c.decodeIfPresent(String.self, forKey: .keyPath) ?? ""
        savePassword = try c.decodeIfPresent(Bool.self, forKey: .savePassword) ?? false
        localDir = try c.decodeIfPresent(String.self, forKey: .localDir) ?? ""
        remoteDir = try c.decodeIfPresent(String.self, forKey: .remoteDir) ?? ""
        syncRules = try c.decodeIfPresent([SyncRule].self, forKey: .syncRules) ?? []
        folder = try c.decodeIfPresent(String.self, forKey: .folder) ?? ""
        rdpResolution = try c.decodeIfPresent(String.self, forKey: .rdpResolution) ?? ""
        rdpFastGraphics = try c.decodeIfPresent(Bool.self, forKey: .rdpFastGraphics) ?? false
        rdpKeyboard = try c.decodeIfPresent(String.self, forKey: .rdpKeyboard) ?? ""
        protocolLabel = try c.decodeIfPresent(String.self, forKey: .protocolLabel) ?? ""
        subtitle = try c.decodeIfPresent(String.self, forKey: .subtitle) ?? ""
    }

    func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(id, forKey: .id)
        try c.encode(name, forKey: .name)
        try c.encode(protocolID, forKey: .protocolID)
        try c.encode(host, forKey: .host)
        try c.encode(port, forKey: .port)
        try c.encode(user, forKey: .user)
        try c.encode(authType, forKey: .authType)
        if !keyPath.isEmpty {
            try c.encode(keyPath, forKey: .keyPath)
        }
        try c.encode(savePassword, forKey: .savePassword)
        if !localDir.isEmpty {
            try c.encode(localDir, forKey: .localDir)
        }
        if !remoteDir.isEmpty {
            try c.encode(remoteDir, forKey: .remoteDir)
        }
        try c.encode(syncRules, forKey: .syncRules)
        try c.encode(folder, forKey: .folder)
        if protocolID == Proto.rdp {
            try c.encode(rdpResolution, forKey: .rdpResolution)
            try c.encode(rdpFastGraphics, forKey: .rdpFastGraphics)
            try c.encode(rdpKeyboard, forKey: .rdpKeyboard)
        }
        try c.encode(protocolLabel, forKey: .protocolLabel)
        try c.encode(subtitle, forKey: .subtitle)
    }

    var usesKey: Bool {
        return Proto.isSSH(protocolID) && authType == AuthKind.key
    }

    /// The last name of the folder path, for display ("" at the top level).
    var folderName: String {
        return folder.split(separator: "/").last.map(String.init) ?? ""
    }
}

struct SyncRule: Codable, Identifiable, Hashable {
    var id: String
    var localDir: String
    var remoteDir: String
    var deleteRemote: Bool
    var excludes: String
    var autoStart: Bool

    enum CodingKeys: String, CodingKey {
        case id = "id"
        case localDir = "localDir"
        case remoteDir = "remoteDir"
        case deleteRemote = "deleteRemote"
        case excludes = "excludes"
        case autoStart = "autoStart"
    }

    init() {
        id = ""
        localDir = ""
        remoteDir = ""
        deleteRemote = false
        excludes = ""
        autoStart = true
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        localDir = try c.decodeIfPresent(String.self, forKey: .localDir) ?? ""
        remoteDir = try c.decodeIfPresent(String.self, forKey: .remoteDir) ?? ""
        deleteRemote = try c.decodeIfPresent(Bool.self, forKey: .deleteRemote) ?? false
        excludes = try c.decodeIfPresent(String.self, forKey: .excludes) ?? ""
        autoStart = try c.decodeIfPresent(Bool.self, forKey: .autoStart) ?? false
    }
}

struct Caps: Codable, Hashable {
    var chmod: Bool
    var perms: Bool
    var preciseTimes: Bool

    enum CodingKeys: String, CodingKey {
        case chmod = "chmod"
        case perms = "perms"
        case preciseTimes = "preciseTimes"
    }

    init() {
        chmod = false
        perms = false
        preciseTimes = false
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        chmod = try c.decodeIfPresent(Bool.self, forKey: .chmod) ?? false
        perms = try c.decodeIfPresent(Bool.self, forKey: .perms) ?? false
        preciseTimes = try c.decodeIfPresent(Bool.self, forKey: .preciseTimes) ?? false
    }
}

struct SessionInfo: Codable, Hashable {
    var sessionID: String
    var profileID: String
    var title: String
    var subtitle: String
    var protocolID: String
    var protocolLabel: String
    var serverInfo: String
    var home: String
    var localDir: String
    var remoteDir: String
    var caps: Caps
    /// Remote Desktop: the desktop size in pixels (0 otherwise).
    var desktopWidth: Int
    var desktopHeight: Int

    enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case profileID = "profileId"
        case title = "title"
        case subtitle = "subtitle"
        case protocolID = "protocol"
        case protocolLabel = "protocolLabel"
        case serverInfo = "serverInfo"
        case home = "home"
        case localDir = "localDir"
        case remoteDir = "remoteDir"
        case caps = "caps"
        case desktopWidth = "desktopWidth"
        case desktopHeight = "desktopHeight"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        sessionID = try c.decodeIfPresent(String.self, forKey: .sessionID) ?? ""
        profileID = try c.decodeIfPresent(String.self, forKey: .profileID) ?? ""
        title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
        subtitle = try c.decodeIfPresent(String.self, forKey: .subtitle) ?? ""
        protocolID = try c.decodeIfPresent(String.self, forKey: .protocolID) ?? ""
        protocolLabel = try c.decodeIfPresent(String.self, forKey: .protocolLabel) ?? ""
        serverInfo = try c.decodeIfPresent(String.self, forKey: .serverInfo) ?? ""
        home = try c.decodeIfPresent(String.self, forKey: .home) ?? ""
        localDir = try c.decodeIfPresent(String.self, forKey: .localDir) ?? ""
        remoteDir = try c.decodeIfPresent(String.self, forKey: .remoteDir) ?? ""
        caps = try c.decodeIfPresent(Caps.self, forKey: .caps) ?? Caps()
        desktopWidth = try c.decodeIfPresent(Int.self, forKey: .desktopWidth) ?? 0
        desktopHeight = try c.decodeIfPresent(Int.self, forKey: .desktopHeight) ?? 0
    }
}

struct Entry: Codable, Identifiable, Hashable {
    var name: String
    var path: String
    var isDir: Bool
    var isLink: Bool
    var hidden: Bool
    var size: Int64
    var modTime: Int64
    var mode: UInt32
    var perms: String
    var sizeText: String
    var timeText: String

    var id: String { path }

    enum CodingKeys: String, CodingKey {
        case name = "name"
        case path = "path"
        case isDir = "isDir"
        case isLink = "isLink"
        case hidden = "hidden"
        case size = "size"
        case modTime = "modTime"
        case mode = "mode"
        case perms = "perms"
        case sizeText = "sizeText"
        case timeText = "timeText"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        isDir = try c.decodeIfPresent(Bool.self, forKey: .isDir) ?? false
        isLink = try c.decodeIfPresent(Bool.self, forKey: .isLink) ?? false
        hidden = try c.decodeIfPresent(Bool.self, forKey: .hidden) ?? false
        size = try c.decodeIfPresent(Int64.self, forKey: .size) ?? 0
        modTime = try c.decodeIfPresent(Int64.self, forKey: .modTime) ?? 0
        mode = try c.decodeIfPresent(UInt32.self, forKey: .mode) ?? 0
        perms = try c.decodeIfPresent(String.self, forKey: .perms) ?? ""
        sizeText = try c.decodeIfPresent(String.self, forKey: .sizeText) ?? ""
        timeText = try c.decodeIfPresent(String.self, forKey: .timeText) ?? ""
    }

    // Sort helpers for Table columns (folders first is applied separately).
    var sortName: String { name.lowercased() }
}

struct Listing: Decodable {
    var path: String
    var parent: String
    var entries: [Entry]
    var summary: String

    enum CodingKeys: String, CodingKey {
        case path = "path"
        case parent = "parent"
        case entries = "entries"
        case summary = "summary"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        parent = try c.decodeIfPresent(String.self, forKey: .parent) ?? ""
        entries = try c.decodeIfPresent([Entry].self, forKey: .entries) ?? []
        summary = try c.decodeIfPresent(String.self, forKey: .summary) ?? ""
    }
}

struct CheckResult: Decodable {
    var conflicts: [String]

    enum CodingKeys: String, CodingKey { case conflicts = "conflicts" }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        conflicts = try c.decodeIfPresent([String].self, forKey: .conflicts) ?? []
    }
}

struct EnqueueResult: Decodable {
    var jobIDs: [Int64]

    enum CodingKeys: String, CodingKey { case jobIDs = "jobIds" }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        jobIDs = try c.decodeIfPresent([Int64].self, forKey: .jobIDs) ?? []
    }
}

struct Job: Codable, Identifiable, Hashable {
    var id: Int64
    var direction: String
    var name: String
    var local: String
    var remote: String
    var target: String
    var state: String
    var active: Bool
    var progress: Double
    var stateText: String
    var sizeText: String
    var speedText: String
    var error: String

    enum CodingKeys: String, CodingKey {
        case id = "id"
        case direction = "direction"
        case name = "name"
        case local = "local"
        case remote = "remote"
        case target = "target"
        case state = "state"
        case active = "active"
        case progress = "progress"
        case stateText = "stateText"
        case sizeText = "sizeText"
        case speedText = "speedText"
        case error = "error"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(Int64.self, forKey: .id) ?? 0
        direction = try c.decodeIfPresent(String.self, forKey: .direction) ?? ""
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        local = try c.decodeIfPresent(String.self, forKey: .local) ?? ""
        remote = try c.decodeIfPresent(String.self, forKey: .remote) ?? ""
        target = try c.decodeIfPresent(String.self, forKey: .target) ?? ""
        state = try c.decodeIfPresent(String.self, forKey: .state) ?? ""
        active = try c.decodeIfPresent(Bool.self, forKey: .active) ?? false
        progress = try c.decodeIfPresent(Double.self, forKey: .progress) ?? 0
        stateText = try c.decodeIfPresent(String.self, forKey: .stateText) ?? ""
        sizeText = try c.decodeIfPresent(String.self, forKey: .sizeText) ?? ""
        speedText = try c.decodeIfPresent(String.self, forKey: .speedText) ?? ""
        error = try c.decodeIfPresent(String.self, forKey: .error) ?? ""
    }

    var isUpload: Bool { direction == Direction.upload }
    var canRetry: Bool { state == JobState.failed || state == JobState.canceled }
}

struct RuleStatus: Codable, Identifiable, Hashable {
    var rule: SyncRule
    var state: String
    var running: Bool
    var stateText: String
    var detail: String
    var lastSyncText: String
    var sentText: String
    var deletionsText: String

    var id: String { rule.id }

    enum CodingKeys: String, CodingKey {
        case rule = "rule"
        case state = "state"
        case running = "running"
        case stateText = "stateText"
        case detail = "detail"
        case lastSyncText = "lastSyncText"
        case sentText = "sentText"
        case deletionsText = "deletionsText"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        rule = try c.decodeIfPresent(SyncRule.self, forKey: .rule) ?? SyncRule()
        state = try c.decodeIfPresent(String.self, forKey: .state) ?? SyncState.stopped
        running = try c.decodeIfPresent(Bool.self, forKey: .running) ?? false
        stateText = try c.decodeIfPresent(String.self, forKey: .stateText) ?? ""
        detail = try c.decodeIfPresent(String.self, forKey: .detail) ?? ""
        lastSyncText = try c.decodeIfPresent(String.self, forKey: .lastSyncText) ?? ""
        sentText = try c.decodeIfPresent(String.self, forKey: .sentText) ?? ""
        deletionsText = try c.decodeIfPresent(String.self, forKey: .deletionsText) ?? ""
    }
}

struct EncodingInfo: Codable, Identifiable, Hashable {
    var id: String
    var label: String

    enum CodingKeys: String, CodingKey {
        case id = "id"
        case label = "label"
    }

    init(id: String, label: String) {
        self.id = id
        self.label = label
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        label = try c.decodeIfPresent(String.self, forKey: .label) ?? ""
    }
}

struct EditorDoc: Decodable {
    var docID: String
    var sessionID: String
    var path: String
    var name: String
    var text: String
    var encoding: String
    var encodingLabel: String
    var eol: String
    var mixedEOL: Bool
    var lossless: Bool
    var size: Int64
    var modTime: Int64

    enum CodingKeys: String, CodingKey {
        case docID = "docId"
        case sessionID = "sessionId"
        case path = "path"
        case name = "name"
        case text = "text"
        case encoding = "encoding"
        case encodingLabel = "encodingLabel"
        case eol = "eol"
        case mixedEOL = "mixedEol"
        case lossless = "lossless"
        case size = "size"
        case modTime = "modTime"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        docID = try c.decodeIfPresent(String.self, forKey: .docID) ?? ""
        sessionID = try c.decodeIfPresent(String.self, forKey: .sessionID) ?? ""
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        text = try c.decodeIfPresent(String.self, forKey: .text) ?? ""
        encoding = try c.decodeIfPresent(String.self, forKey: .encoding) ?? "utf-8"
        encodingLabel = try c.decodeIfPresent(String.self, forKey: .encodingLabel) ?? ""
        eol = try c.decodeIfPresent(String.self, forKey: .eol) ?? EOL.lf
        mixedEOL = try c.decodeIfPresent(Bool.self, forKey: .mixedEOL) ?? false
        lossless = try c.decodeIfPresent(Bool.self, forKey: .lossless) ?? true
        size = try c.decodeIfPresent(Int64.self, forKey: .size) ?? 0
        modTime = try c.decodeIfPresent(Int64.self, forKey: .modTime) ?? 0
    }
}

struct EditorSaved: Decodable {
    var size: Int64
    var modTime: Int64
    var encodingLabel: String

    enum CodingKeys: String, CodingKey {
        case size = "size"
        case modTime = "modTime"
        case encodingLabel = "encodingLabel"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        size = try c.decodeIfPresent(Int64.self, forKey: .size) ?? 0
        modTime = try c.decodeIfPresent(Int64.self, forKey: .modTime) ?? 0
        encodingLabel = try c.decodeIfPresent(String.self, forKey: .encodingLabel) ?? ""
    }
}

// MARK: - Events

struct SessionState: Decodable, Hashable {
    var state: String
    var stateText: String
    var message: String

    enum CodingKeys: String, CodingKey {
        case state = "state"
        case stateText = "stateText"
        case message = "message"
    }

    init(state: String, stateText: String, message: String) {
        self.state = state
        self.stateText = stateText
        self.message = message
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        state = try c.decodeIfPresent(String.self, forKey: .state) ?? ""
        stateText = try c.decodeIfPresent(String.self, forKey: .stateText) ?? ""
        message = try c.decodeIfPresent(String.self, forKey: .message) ?? ""
    }
}

struct Question: Decodable, Hashable {
    var text: String
    var echo: Bool

    enum CodingKeys: String, CodingKey {
        case text = "text"
        case echo = "echo"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        text = try c.decodeIfPresent(String.self, forKey: .text) ?? ""
        echo = try c.decodeIfPresent(Bool.self, forKey: .echo) ?? false
    }
}

struct Prompt: Decodable, Identifiable, Hashable {
    var id: String
    var sessionID: String
    var kind: String
    var title: String
    var message: String
    var dangerous: Bool
    var instruction: String
    var questions: [Question]

    enum CodingKeys: String, CodingKey {
        case id = "id"
        case sessionID = "sessionId"
        case kind = "kind"
        case title = "title"
        case message = "message"
        case dangerous = "dangerous"
        case instruction = "instruction"
        case questions = "questions"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        sessionID = try c.decodeIfPresent(String.self, forKey: .sessionID) ?? ""
        kind = try c.decodeIfPresent(String.self, forKey: .kind) ?? ""
        title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
        message = try c.decodeIfPresent(String.self, forKey: .message) ?? ""
        dangerous = try c.decodeIfPresent(Bool.self, forKey: .dangerous) ?? false
        instruction = try c.decodeIfPresent(String.self, forKey: .instruction) ?? ""
        questions = try c.decodeIfPresent([Question].self, forKey: .questions) ?? []
    }
}

struct LogLine: Decodable, Hashable {
    var time: Int64
    var text: String

    enum CodingKeys: String, CodingKey {
        case time = "time"
        case text = "text"
    }

    init(time: Int64, text: String) {
        self.time = time
        self.text = text
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        time = try c.decodeIfPresent(Int64.self, forKey: .time) ?? 0
        text = try c.decodeIfPresent(String.self, forKey: .text) ?? ""
    }
}

/// One event from MSC_NextEvents. Decoding never fails on unknown or
/// malformed members; unknown types are ignored by AppModel.
/// Output or end of a terminal ("terminalOutput", "terminalClosed").
struct TerminalEvent: Decodable {
    var terminalID: String
    var data: Data
    var text: String

    enum CodingKeys: String, CodingKey {
        case terminalID = "terminalId"
        case data = "data"
        case text = "text"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        terminalID = try c.decodeIfPresent(String.self, forKey: .terminalID) ?? ""
        data = try c.decodeIfPresent(Data.self, forKey: .data) ?? Data()
        text = try c.decodeIfPresent(String.self, forKey: .text) ?? ""
    }
}

// MARK: - Update

/// The newest release (update.check).
struct UpdateInfo: Decodable {
    var currentVersion: String
    var latestVersion: String
    var available: Bool
    /// Plain text with inline Markdown (bold, code, links).
    var notes: String
    var pageURL: String
    var publishedAt: Int64
    var size: Int64
    var sizeText: String

    enum CodingKeys: String, CodingKey {
        case currentVersion = "currentVersion"
        case latestVersion = "latestVersion"
        case available = "available"
        case notes = "notes"
        case pageURL = "pageUrl"
        case publishedAt = "publishedAt"
        case size = "size"
        case sizeText = "sizeText"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        currentVersion = try c.decodeIfPresent(String.self, forKey: .currentVersion) ?? ""
        latestVersion = try c.decodeIfPresent(String.self, forKey: .latestVersion) ?? ""
        available = try c.decodeIfPresent(Bool.self, forKey: .available) ?? false
        notes = try c.decodeIfPresent(String.self, forKey: .notes) ?? ""
        pageURL = try c.decodeIfPresent(String.self, forKey: .pageURL) ?? ""
        publishedAt = try c.decodeIfPresent(Int64.self, forKey: .publishedAt) ?? 0
        size = try c.decodeIfPresent(Int64.self, forKey: .size) ?? 0
        sizeText = try c.decodeIfPresent(String.self, forKey: .sizeText) ?? ""
    }
}

struct UpdateAppParams: Encodable {
    /// The running app bundle.
    var appPath: String
    enum CodingKeys: String, CodingKey { case appPath = "appPath" }
}

/// A downloaded and checked update (update.download).
struct UpdateReady: Decodable {
    var version: String
    var needsAdmin: Bool

    enum CodingKeys: String, CodingKey {
        case version = "version"
        case needsAdmin = "needsAdmin"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        version = try c.decodeIfPresent(String.self, forKey: .version) ?? ""
        needsAdmin = try c.decodeIfPresent(Bool.self, forKey: .needsAdmin) ?? false
    }
}

/// The new version is in place (update.install).
struct UpdateInstalled: Decodable {
    var version: String
    /// Folders to delete once this process has exited.
    var cleanup: [String]

    enum CodingKeys: String, CodingKey {
        case version = "version"
        case cleanup = "cleanup"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        version = try c.decodeIfPresent(String.self, forKey: .version) ?? ""
        cleanup = try c.decodeIfPresent([String].self, forKey: .cleanup) ?? []
    }
}

/// Phases of UpdateProgress.
enum UpdatePhase {
    static let downloading = "downloading"
    static let preparing = "preparing"
}

/// Progress of update.download ("update" events).
struct UpdateProgress: Decodable, Equatable {
    var phase: String
    var done: Int64
    var total: Int64
    var text: String

    enum CodingKeys: String, CodingKey {
        case phase = "phase"
        case done = "done"
        case total = "total"
        case text = "text"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        phase = try c.decodeIfPresent(String.self, forKey: .phase) ?? ""
        done = try c.decodeIfPresent(Int64.self, forKey: .done) ?? 0
        total = try c.decodeIfPresent(Int64.self, forKey: .total) ?? 0
        text = try c.decodeIfPresent(String.self, forKey: .text) ?? ""
    }
}

struct CoreEvent: Decodable {
    var type: String
    var sessionID: String
    var session: SessionState?
    var prompt: Prompt?
    var promptID: String
    var jobs: [Job]
    var rules: [RuleStatus]
    var log: LogLine?
    var path: String
    var terminal: TerminalEvent?
    /// rdpClipboard: text copied on the remote desktop.
    var text: String
    var update: UpdateProgress?

    enum CodingKeys: String, CodingKey {
        case type = "type"
        case sessionID = "sessionId"
        case session = "session"
        case prompt = "prompt"
        case promptID = "promptId"
        case jobs = "jobs"
        case rules = "rules"
        case log = "log"
        case path = "path"
        case terminal = "terminal"
        case text = "text"
        case update = "update"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        type = ((try? c.decodeIfPresent(String.self, forKey: .type)) ?? nil) ?? ""
        sessionID = ((try? c.decodeIfPresent(String.self, forKey: .sessionID)) ?? nil) ?? ""
        session = (try? c.decodeIfPresent(SessionState.self, forKey: .session)) ?? nil
        prompt = (try? c.decodeIfPresent(Prompt.self, forKey: .prompt)) ?? nil
        promptID = ((try? c.decodeIfPresent(String.self, forKey: .promptID)) ?? nil) ?? ""
        jobs = ((try? c.decodeIfPresent([Job].self, forKey: .jobs)) ?? nil) ?? []
        rules = ((try? c.decodeIfPresent([RuleStatus].self, forKey: .rules)) ?? nil) ?? []
        log = (try? c.decodeIfPresent(LogLine.self, forKey: .log)) ?? nil
        path = ((try? c.decodeIfPresent(String.self, forKey: .path)) ?? nil) ?? ""
        terminal = (try? c.decodeIfPresent(TerminalEvent.self, forKey: .terminal)) ?? nil
        text = ((try? c.decodeIfPresent(String.self, forKey: .text)) ?? nil) ?? ""
        update = (try? c.decodeIfPresent(UpdateProgress.self, forKey: .update)) ?? nil
    }
}
