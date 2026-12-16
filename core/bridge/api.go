// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

// Package bridge is the only API the Swift user interface talks to.
//
// The Swift app links the Go core as a static C library (core/cbridge) with
// five C functions:
//
//	char *MSC_Init(const char *paramsJSON);  // InitParams -> Response{InitResult}
//	char *MSC_Call(const char *requestJSON); // Request    -> Response
//	char *MSC_NextEvents(int timeoutMs);     // -> JSON array of Event, "[]" on timeout
//	void  MSC_Free(char *p);                 // frees any string returned above
//	int   MSC_RDPFrame(const char *sessionID, unsigned char *dst, int dstLen,
//	                   int *width, int *height); // the remote desktop picture, see RDPFrame
//
// Everything is JSON. Calls may block (connecting, listing a slow server,
// downloading a file for the editor), so Swift must never call them on the
// main thread. Calls are safe from many threads at once. One Swift thread
// loops on MSC_NextEvents and hands the events to the main actor.
//
// Conventions:
//   - JSON field names are lowerCamelCase, exactly as in the tags below.
//   - Times are Unix seconds (int64); 0 means unknown.
//   - Every text meant for the user (state texts, sizes, errors, prompt
//     messages) is already translated into the language given to MSC_Init or
//     app.setLanguage. Swift shows these strings as they are.
//   - Remote paths use "/"; local paths are absolute macOS paths.
//   - Passwords are never stored by Go. Swift keeps saved passwords in the
//     macOS Keychain and passes them to session.open.
package bridge

import "encoding/json"

// ---------------------------------------------------------------- envelope

// Request is the argument of MSC_Call.
type Request struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Response is what MSC_Init and MSC_Call return. On success "result" is
// always present (Empty{} for methods without a result) and "error" is
// absent; on failure only "error" is present.
type Response struct {
	Result any    `json:"result,omitempty"`
	Error  *Error `json:"error,omitempty"`
}

// Empty is the result of methods that return nothing.
type Empty struct{}

// Error codes. Swift switches on Code; Message is translated and can be
// shown to the user as is.
const (
	ErrCodeGeneric            = "error"
	ErrCodeInvalid            = "invalid"            // bad method or parameters (a bug)
	ErrCodeLocked             = "locked"             // the store needs store.unlock first
	ErrCodeWrongPassword      = "wrongPassword"      // master password is wrong
	ErrCodeAuth               = "auth"               // server refused user/password/key: ask again
	ErrCodePassphraseRequired = "passphraseRequired" // the key file needs a passphrase
	ErrCodeHostKeyRejected    = "hostKeyRejected"    // user said no to the server key
	ErrCodeCertRejected       = "certRejected"       // user said no to the FTPS certificate
	ErrCodeCanceled           = "canceled"           // session closed while connecting, etc.
	ErrCodeNotConnected       = "notConnected"       // session is not connected right now
	ErrCodeNotFound           = "notFound"           // unknown session, profile, rule, doc or file
	ErrCodeExists             = "exists"             // target name already exists
	ErrCodeBinary             = "binary"             // editor: file is not text
	ErrCodeTooLarge           = "tooLarge"           // editor: file over 10 MB
	ErrCodeConflict           = "conflict"           // editor: file changed on the server since it was opened
	ErrCodeUnencodable        = "unencodable"        // editor: a character does not exist in the chosen encoding
)

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// For ErrCodeUnencodable: 1-based position of the first bad character.
	Line   int    `json:"line,omitempty"`
	Column int    `json:"column,omitempty"`
	Char   string `json:"char,omitempty"`
}

func (e *Error) Error() string { return e.Message }

// ---------------------------------------------------------------- init

// InitParams is the argument of MSC_Init. Call it once, before anything else.
type InitParams struct {
	// DataDir holds sessions.json, known_hosts and known_certs, normally
	// ~/Library/Application Support/Portolan. Created with mode 0700.
	DataDir string `json:"dataDir"`
	// Language is one of tr, en, de, ru, az (others fall back to en).
	Language string `json:"language"`
}

type InitResult struct {
	Name    string      `json:"name"`    // "Portolan"
	Version string      `json:"version"` // "1.0.0"
	Store   StoreStatus `json:"store"`
}

// ---------------------------------------------------------------- methods

// Method names for Request.Method, with their params and result types.
const (
	// app.setLanguage  SetLanguageParams -> Empty
	// Only Go's texts change; Swift restarts itself to switch its own.
	MethodSetLanguage = "app.setLanguage"

	// store.status                -> StoreStatus
	// store.unlock                UnlockParams -> StoreStatus (ErrCodeWrongPassword)
	// store.resetLocked           -> ResetResult: moves the encrypted file aside, starts empty
	// store.setMasterPassword     MasterPasswordParams{New} -> StoreStatus
	// store.changeMasterPassword  MasterPasswordParams{Current, New} -> StoreStatus
	// store.removeMasterPassword  MasterPasswordParams{Current} -> StoreStatus
	// The master password must be at least MinMasterPassword characters.
	MethodStoreStatus       = "store.status"
	MethodStoreUnlock       = "store.unlock"
	MethodStoreResetLocked  = "store.resetLocked"
	MethodStoreSetMaster    = "store.setMasterPassword"
	MethodStoreChangeMaster = "store.changeMasterPassword"
	MethodStoreRemoveMaster = "store.removeMasterPassword"

	// profiles.list    -> []Profile, sorted by name
	// profiles.save    ProfileParams -> Profile (an empty ID creates a new profile)
	// profiles.delete  IDParams -> Empty
	MethodProfilesList   = "profiles.list"
	MethodProfilesSave   = "profiles.save"
	MethodProfilesDelete = "profiles.delete"

	// profiles.move    MoveProfilesParams -> Empty: files connections in a folder.
	// folders.list     -> []string: every folder ("Customers/ACME"), sorted
	//                  name by name with parents first; the ones created
	//                  (even empty) and the ones connections are filed in.
	// folders.create   FolderParams -> Empty (its parents are created too)
	// folders.rename   FolderRenameParams -> Empty: renames or moves a folder
	//                  with its subfolders and connections; onto an existing
	//                  folder the two merge.
	// folders.delete   FolderParams -> Empty: what the folder held (connections
	//                  and subfolders) moves up into the folder that held it;
	//                  no connection is deleted.
	// After any of these, profiles.list and folders.list give the new state.
	MethodProfilesMove = "profiles.move"
	MethodFoldersList  = "folders.list"
	MethodFolderCreate = "folders.create"
	MethodFolderRename = "folders.rename"
	MethodFolderDelete = "folders.delete"

	// session.open        OpenParams -> SessionInfo. Blocks until connected.
	//                     May emit "prompt" events meanwhile; answer them with
	//                     prompt.answer from another thread. On ErrCodeAuth the
	//                     session is closed: ask for the password and open again.
	// session.close       SessionParams -> Empty: disconnects, cancels jobs, stops sync rules.
	// session.disconnect  SessionParams -> Empty: disconnects, keeps the session (no auto reconnect).
	// session.reconnect   SessionParams -> SessionInfo: connects again (blocks like open).
	MethodSessionOpen       = "session.open"
	MethodSessionClose      = "session.close"
	MethodSessionDisconnect = "session.disconnect"
	MethodSessionReconnect  = "session.reconnect"

	// remote.list    PathParams -> Listing (Path "" = home folder)
	// remote.mkdir   PathParams -> Empty
	// remote.rename  RenameParams -> Empty (ErrCodeExists if To exists)
	// remote.delete  PathsParams -> Empty (folders are deleted recursively)
	// remote.chmod   ChmodParams -> Empty (only when SessionInfo.Caps.Chmod)
	MethodRemoteList   = "remote.list"
	MethodRemoteMkdir  = "remote.mkdir"
	MethodRemoteRename = "remote.rename"
	MethodRemoteDelete = "remote.delete"
	MethodRemoteChmod  = "remote.chmod"

	// local.list    PathParams{Path} -> Listing (SessionID unused)
	// local.mkdir   PathParams -> Empty
	// local.rename  RenameParams -> Empty
	// local.home    -> PathResult (the user's home folder)
	// Deleting local files is done by Swift (FileManager.trashItem), so
	// they go to the Trash.
	MethodLocalList   = "local.list"
	MethodLocalMkdir  = "local.mkdir"
	MethodLocalRename = "local.rename"
	MethodLocalHome   = "local.home"

	// transfer.check    TransferParams -> CheckResult: names that already exist at the target
	// transfer.enqueue  TransferParams -> EnqueueResult
	// transfer.cancel   JobsParams -> Empty (no IDs = all active jobs)
	// transfer.retry    JobsParams -> Empty (failed or canceled jobs)
	// transfer.clear    ClearParams -> Empty (finished jobs; failed ones only with IncludeFailed)
	// transfer.list     SessionParams -> []Job
	MethodTransferCheck   = "transfer.check"
	MethodTransferEnqueue = "transfer.enqueue"
	MethodTransferCancel  = "transfer.cancel"
	MethodTransferRetry   = "transfer.retry"
	MethodTransferClear   = "transfer.clear"
	MethodTransferList    = "transfer.list"

	// sync.list    SessionParams -> []RuleStatus (rules of the session's profile)
	// sync.save    SyncSaveParams -> RuleStatus (empty Rule.ID creates a rule; saved in the profile)
	// sync.remove  SyncRuleParams -> Empty (stops it first)
	// sync.start   SyncRuleParams -> Empty
	// sync.stop    SyncRuleParams -> Empty
	// sync.now     SyncRuleParams -> Empty (full comparison now; starts the rule if stopped)
	MethodSyncList   = "sync.list"
	MethodSyncSave   = "sync.save"
	MethodSyncRemove = "sync.remove"
	MethodSyncStart  = "sync.start"
	MethodSyncStop   = "sync.stop"
	MethodSyncNow    = "sync.now"

	// editor.encodings  -> []EncodingInfo (for the Encoding menus)
	// editor.open       EditorOpenParams -> EditorDoc (ErrCodeBinary, ErrCodeTooLarge)
	// editor.reload     EditorReloadParams -> EditorDoc (same DocID, downloads again)
	// editor.save       EditorSaveParams -> EditorSaved (ErrCodeConflict, ErrCodeUnencodable)
	// editor.close      DocParams -> Empty
	MethodEditorEncodings = "editor.encodings"
	MethodEditorOpen      = "editor.open"
	MethodEditorReload    = "editor.reload"
	MethodEditorSave      = "editor.save"
	MethodEditorClose     = "editor.close"

	// prompt.answer  AnswerParams -> Empty
	MethodPromptAnswer = "prompt.answer"

	// terminal.open    TerminalOpenParams -> TerminalInfo: a login shell on the
	//                  session's SSH connection (SFTP and SSH sessions, not FTP).
	//                  Its output comes as "terminalOutput" events, in order,
	//                  and its end as one "terminalClosed" event.
	// terminal.write   TerminalWriteParams -> Empty: keystrokes. Send the writes
	//                  of a terminal one after another, never in parallel.
	// terminal.resize  TerminalResizeParams -> Empty
	// terminal.close   TerminalParams -> Empty: ends the shell; no
	//                  "terminalClosed" event follows.
	MethodTerminalOpen   = "terminal.open"
	MethodTerminalWrite  = "terminal.write"
	MethodTerminalResize = "terminal.resize"
	MethodTerminalClose  = "terminal.close"

	// rdp.input      RDPInputParams -> Empty: keyboard and mouse for a Remote
	//                Desktop session. Send the batches of a session one after
	//                another, never in parallel.
	// rdp.clipboard  RDPClipboardParams -> Empty: offers text copied on the
	//                Mac to the remote desktop (it is sent when pasted there).
	// The desktop picture is read with MSC_RDPFrame (see RDPFrame) after an
	// "rdpFrame" event.
	MethodRDPInput     = "rdp.input"
	MethodRDPClipboard = "rdp.clipboard"

	// update.check     -> UpdateInfo: asks GitHub for the newest release.
	// update.download  UpdateAppParams -> UpdateReady: downloads the release
	//                  found by the last update.check, checks its SHA-256,
	//                  copies the app out of the disk image next to AppPath
	//                  and checks the copy (bundle identifier, version, code
	//                  signature). Blocks; "update" events report progress.
	//                  update.cancel stops it (ErrCodeCanceled).
	// update.cancel    -> Empty
	// update.install   UpdateAppParams -> UpdateInstalled: replaces the app at
	//                  AppPath with the downloaded one (asking for an
	//                  administrator's password if its folder is not
	//                  writable; canceling that gives ErrCodeCanceled). Swift
	//                  then quits, deletes UpdateInstalled.Cleanup and opens
	//                  the app again.
	// update.cleanup   UpdateAppParams -> Empty: deletes what earlier updates
	//                  left behind (call it at start-up).
	MethodUpdateCheck    = "update.check"
	MethodUpdateDownload = "update.download"
	MethodUpdateCancel   = "update.cancel"
	MethodUpdateInstall  = "update.install"
	MethodUpdateCleanup  = "update.cleanup"
)

// MinMasterPassword is the shortest master password accepted (in characters).
const MinMasterPassword = 8

// ---------------------------------------------------------------- params

type SetLanguageParams struct {
	Language string `json:"language"`
}

type UnlockParams struct {
	Password string `json:"password"`
}

type MasterPasswordParams struct {
	Current string `json:"current,omitempty"`
	New     string `json:"new,omitempty"`
}

type IDParams struct {
	ID string `json:"id"`
}

type ProfileParams struct {
	Profile Profile `json:"profile"`
}

type MoveProfilesParams struct {
	IDs    []string `json:"ids"`
	Folder string   `json:"folder"` // "" = top level
}

type FolderParams struct {
	Path string `json:"path"` // names joined with "/"
}

type FolderRenameParams struct {
	From string `json:"from"`
	To   string `json:"to"` // the whole new path; "A/B" -> "A/C" renames, "A/B" -> "C/B" moves
}

type OpenParams struct {
	// SessionID is chosen by Swift (a UUID string) so that the session can be
	// closed (canceled) while session.open is still connecting.
	SessionID  string `json:"sessionId"`
	ProfileID  string `json:"profileId"`
	Password   string `json:"password,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`

	// Remote Desktop only.
	//
	// DesktopWidth and DesktopHeight are the size of the area the desktop is
	// shown in (points), used when the profile has no fixed resolution.
	DesktopWidth  int `json:"desktopWidth,omitempty"`
	DesktopHeight int `json:"desktopHeight,omitempty"`
	// KeyboardSource is the Mac's current input source ID
	// ("com.apple.keylayout.Turkish-QWERTY-PC"); it picks the Windows
	// keyboard layout when the profile does not name one.
	KeyboardSource string `json:"keyboardSource,omitempty"`
	// KeyboardISO: the Mac keyboard has the ISO layout (an extra key next
	// to the left Shift).
	KeyboardISO bool `json:"keyboardIso,omitempty"`
}

type SessionParams struct {
	SessionID string `json:"sessionId"`
}

type TerminalOpenParams struct {
	SessionID string `json:"sessionId"`
	// TerminalID is chosen by Swift (a UUID string), so that output that
	// arrives before the result can be matched.
	TerminalID string `json:"terminalId"`
	Cols       int    `json:"cols"`
	Rows       int    `json:"rows"`
}

// RDP input kinds (RDPInput.Kind).
const (
	RDPKey        = "key"        // KeyCode, Down
	RDPMove       = "move"       // X, Y
	RDPDown       = "down"       // Button, X, Y
	RDPUp         = "up"         // Button, X, Y
	RDPWheel      = "wheel"      // Delta, X, Y
	RDPHWheel     = "hwheel"     // Delta, X, Y
	RDPSync       = "sync"       // Toggles
	RDPCtrlAltDel = "ctrlAltDel" // sends Ctrl+Alt+Del
	RDPWindowsKey = "windowsKey" // presses and releases the Windows key
)

// Mouse buttons (RDPInput.Button).
const (
	RDPButtonLeft   = "left"
	RDPButtonRight  = "right"
	RDPButtonMiddle = "middle"
)

// Lock key states (RDPInput.Toggles), or-ed together.
const (
	RDPToggleScroll = 1
	RDPToggleNum    = 2
	RDPToggleCaps   = 4
)

// RDPInput is one keyboard or mouse event. X and Y are pixels of the remote
// desktop (DesktopWidth×DesktopHeight of SessionInfo), not of the view.
type RDPInput struct {
	Kind string `json:"kind"`
	// KeyCode is the macOS virtual key code (NSEvent.keyCode). Go maps it to
	// the PC key at the same place, so the Windows layout decides the
	// character. Command is the Windows key, right Option is AltGr.
	KeyCode int    `json:"keyCode,omitempty"`
	Down    bool   `json:"down,omitempty"`
	Button  string `json:"button,omitempty"`
	X       int    `json:"x,omitempty"`
	Y       int    `json:"y,omitempty"`
	// Delta is in wheel units: 120 is one notch. Positive scrolls up (wheel)
	// or right (hwheel).
	Delta   int    `json:"delta,omitempty"`
	Toggles uint32 `json:"toggles,omitempty"`
}

type RDPInputParams struct {
	SessionID string     `json:"sessionId"`
	Events    []RDPInput `json:"events"`
}

type RDPClipboardParams struct {
	SessionID string `json:"sessionId"`
	Text      string `json:"text"`
}

type TerminalParams struct {
	TerminalID string `json:"terminalId"`
}

type TerminalWriteParams struct {
	TerminalID string `json:"terminalId"`
	Data       []byte `json:"data"` // base64 in JSON
}

type TerminalResizeParams struct {
	TerminalID string `json:"terminalId"`
	Cols       int    `json:"cols"`
	Rows       int    `json:"rows"`
}

type PathParams struct {
	SessionID string `json:"sessionId,omitempty"`
	Path      string `json:"path"`
}

type PathsParams struct {
	SessionID string   `json:"sessionId"`
	Paths     []string `json:"paths"`
}

type RenameParams struct {
	SessionID string `json:"sessionId,omitempty"`
	From      string `json:"from"`
	To        string `json:"to"`
}

type ChmodParams struct {
	SessionID string `json:"sessionId"`
	Path      string `json:"path"`
	Mode      uint32 `json:"mode"` // permission bits, e.g. 0o644 = 420
}

// Directions of a transfer.
const (
	DirUpload   = "upload"
	DirDownload = "download"
)

type TransferParams struct {
	SessionID string `json:"sessionId"`
	Direction string `json:"direction"` // DirUpload or DirDownload
	// Sources are local paths (upload) or remote paths (download), files or
	// folders. Each goes into TargetDir under its own name.
	Sources   []string `json:"sources"`
	TargetDir string   `json:"targetDir"`
	// Skip lists source base names not to transfer (the user chose "No" for
	// names reported by transfer.check). Enqueue only.
	Skip []string `json:"skip,omitempty"`
	// SkipSameSize skips files whose target already has the same size.
	SkipSameSize bool `json:"skipSameSize,omitempty"`
}

type JobsParams struct {
	SessionID string  `json:"sessionId"`
	JobIDs    []int64 `json:"jobIds,omitempty"`
}

type ClearParams struct {
	SessionID     string `json:"sessionId"`
	IncludeFailed bool   `json:"includeFailed,omitempty"`
}

type SyncSaveParams struct {
	ProfileID string   `json:"profileId"`
	SessionID string   `json:"sessionId,omitempty"` // when set, a running rule is restarted with the new settings
	Rule      SyncRule `json:"rule"`
	Start     bool     `json:"start,omitempty"` // start it now (needs SessionID)
}

type SyncRuleParams struct {
	ProfileID string `json:"profileId,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
	RuleID    string `json:"ruleId"`
}

type EditorOpenParams struct {
	SessionID string `json:"sessionId"`
	Path      string `json:"path"`
	// Encoding forces an encoding ID from editor.encodings instead of detection.
	Encoding string `json:"encoding,omitempty"`
}

type EditorReloadParams struct {
	DocID    string `json:"docId"`
	Encoding string `json:"encoding,omitempty"`
}

type EditorSaveParams struct {
	DocID string `json:"docId"`
	// Text uses "\n" line breaks; Go writes them as EOL.
	Text     string `json:"text"`
	Encoding string `json:"encoding"` // encoding ID
	EOL      string `json:"eol"`      // EOLCRLF, EOLLF or EOLCR
	// Force overwrites even if the file changed on the server.
	Force bool `json:"force,omitempty"`
}

type DocParams struct {
	DocID string `json:"docId"`
}

type AnswerParams struct {
	PromptID string `json:"promptId"`
	// Accept answers hostKey and cert prompts; false also cancels a
	// keyboardInteractive prompt.
	Accept  bool     `json:"accept"`
	Answers []string `json:"answers,omitempty"` // keyboardInteractive, one per question
}

// ---------------------------------------------------------------- results

type StoreStatus struct {
	Locked            bool `json:"locked"`
	HasMasterPassword bool `json:"hasMasterPassword"`
}

type ResetResult struct {
	BackupPath string `json:"backupPath"`
}

type PathResult struct {
	Path string `json:"path"`
}

type TerminalInfo struct {
	TerminalID string `json:"terminalId"`
	Title      string `json:"title"` // "user@host", for the window or tab
}

// Protocols for Profile.Protocol.
const (
	ProtoSFTP         = "sftp"
	ProtoFTP          = "ftp"
	ProtoFTPS         = "ftps"          // explicit TLS (AUTH TLS), port 21
	ProtoFTPSImplicit = "ftps-implicit" // implicit TLS, port 990
	ProtoSSH          = "ssh"           // SSH terminal: no file panes and no sync rules
	ProtoRDP          = "rdp"           // Remote Desktop: no file panes and no sync rules
)

// Authentication types for Profile.AuthType (keys only with SFTP and SSH;
// Remote Desktop always uses a password).
const (
	AuthPassword = "password"
	AuthKey      = "key"
)

// Profile is a saved connection.
type Profile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Host     string `json:"host"`
	Port     int    `json:"port"` // 0 = the protocol's default port
	User     string `json:"user"`
	AuthType string `json:"authType"`
	KeyPath  string `json:"keyPath,omitempty"`
	// SavePassword: Swift keeps the password (or key passphrase) in the
	// Keychain under the profile ID. Go only stores this flag.
	SavePassword bool       `json:"savePassword"`
	LocalDir     string     `json:"localDir,omitempty"`  // start folder on this Mac
	RemoteDir    string     `json:"remoteDir,omitempty"` // start folder on the server
	SyncRules    []SyncRule `json:"syncRules"`
	// Folder is where the connection is filed in the list: folder names
	// joined with "/" ("Customers/ACME"); "" is the top level.
	Folder string `json:"folder"`

	// Remote Desktop (ProtoRDP) only. The user name may be DOMAIN\user.
	//
	// RDPResolution is the desktop size, "1920x1080"; "" = the window size
	// when connecting.
	RDPResolution string `json:"rdpResolution,omitempty"`
	// RDPFastGraphics: 16-bit colour and no RDP 8 graphics pipeline, for
	// slow links.
	RDPFastGraphics bool `json:"rdpFastGraphics,omitempty"`
	// RDPKeyboard is the Windows keyboard layout ID in hex ("0000041F" =
	// Turkish Q); "" = the one matching the Mac's input source.
	RDPKeyboard string `json:"rdpKeyboard,omitempty"`

	// Filled in by Go, ignored when saving.
	ProtocolLabel string `json:"protocolLabel"` // "SFTP", "FTP", "FTPS", "FTPS (implicit)", "SSH", "RDP"
	Subtitle      string `json:"subtitle"`      // "user@host:port"
}

// SyncRule mirrors a local folder to a remote folder, one way.
type SyncRule struct {
	ID        string `json:"id"`
	LocalDir  string `json:"localDir"`
	RemoteDir string `json:"remoteDir"`
	// DeleteRemote ("full mirror") also deletes and renames on the server.
	DeleteRemote bool   `json:"deleteRemote"`
	Excludes     string `json:"excludes"` // "; " separated name patterns
	AutoStart    bool   `json:"autoStart"`
}

type Caps struct {
	Chmod        bool `json:"chmod"`        // permissions can be changed
	Perms        bool `json:"perms"`        // listings show permissions
	PreciseTimes bool `json:"preciseTimes"` // modification times are exact
}

type SessionInfo struct {
	SessionID     string `json:"sessionId"`
	ProfileID     string `json:"profileId"`
	Title         string `json:"title"`    // profile name
	Subtitle      string `json:"subtitle"` // "user@host:port · SFTP"
	Protocol      string `json:"protocol"`
	ProtocolLabel string `json:"protocolLabel"`
	ServerInfo    string `json:"serverInfo"`
	Home          string `json:"home"`      // login folder on the server
	LocalDir      string `json:"localDir"`  // where the local pane starts
	RemoteDir     string `json:"remoteDir"` // where the remote pane starts
	Caps          Caps   `json:"caps"`
	// Remote Desktop: the desktop size in pixels (0 otherwise, and while
	// not connected).
	DesktopWidth  int `json:"desktopWidth,omitempty"`
	DesktopHeight int `json:"desktopHeight,omitempty"`
}

// Entry is one row of a file listing.
type Entry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	IsDir    bool   `json:"isDir"`
	IsLink   bool   `json:"isLink"`
	Hidden   bool   `json:"hidden"` // name starts with "."
	Size     int64  `json:"size"`
	ModTime  int64  `json:"modTime"`
	Mode     uint32 `json:"mode"`     // permission bits
	Perms    string `json:"perms"`    // "drwxr-xr-x"; empty when the server does not report them
	SizeText string `json:"sizeText"` // "" for folders
	TimeText string `json:"timeText"` // localized date and time
}

type Listing struct {
	Path    string  `json:"path"`   // the folder actually listed (absolute, clean)
	Parent  string  `json:"parent"` // "" at the root
	Entries []Entry `json:"entries"`
	// Summary is the localized footer, e.g. "3 folders, 7 files (910 B)".
	Summary string `json:"summary"`
}

type CheckResult struct {
	Conflicts []string `json:"conflicts"` // base names that exist at the target
}

type EnqueueResult struct {
	JobIDs []int64 `json:"jobIds"`
}

// Job states.
const (
	JobQueued   = "queued"
	JobRunning  = "running"
	JobDone     = "done"
	JobFailed   = "failed"
	JobCanceled = "canceled"
)

// Job is a row in the transfer list.
type Job struct {
	ID        int64   `json:"id"`
	Direction string  `json:"direction"` // DirUpload or DirDownload
	Name      string  `json:"name"`
	Local     string  `json:"local"`
	Remote    string  `json:"remote"`
	Target    string  `json:"target"` // destination path, for display
	State     string  `json:"state"`
	Active    bool    `json:"active"`   // queued or running
	Progress  float64 `json:"progress"` // 0...1
	StateText string  `json:"stateText"`
	SizeText  string  `json:"sizeText"`  // "51.4 MB / 143.1 MB"
	SpeedText string  `json:"speedText"` // "5.5 MB/s (0:17)"
	Error     string  `json:"error,omitempty"`
}

// Sync rule states.
const (
	SyncStopped  = "stopped"
	SyncWaiting  = "waiting"  // waiting for the connection
	SyncScanning = "scanning" // comparing the whole tree
	SyncBusy     = "busy"     // sending changes
	SyncIdle     = "idle"     // up to date, watching
	SyncError    = "error"
)

type RuleStatus struct {
	Rule          SyncRule `json:"rule"`
	State         string   `json:"state"`
	Running       bool     `json:"running"`
	StateText     string   `json:"stateText"`     // "Up to date · watching"
	Detail        string   `json:"detail"`        // current file or error
	LastSyncText  string   `json:"lastSyncText"`  // "17:58:52" or "—"
	SentText      string   `json:"sentText"`      // "13 files · 39.2 MB"
	DeletionsText string   `json:"deletionsText"` // "Kept on server" / "Deleted on server too"
}

type EncodingInfo struct {
	ID    string `json:"id"`    // stable ID, e.g. "utf-8", "windows-1254"
	Label string `json:"label"` // "Windows-1254 (Turkish)"
}

// Line endings.
const (
	EOLCRLF = "crlf"
	EOLLF   = "lf"
	EOLCR   = "cr"
)

type EditorDoc struct {
	DocID         string `json:"docId"`
	SessionID     string `json:"sessionId"`
	Path          string `json:"path"`
	Name          string `json:"name"`
	Text          string `json:"text"` // "\n" line breaks
	Encoding      string `json:"encoding"`
	EncodingLabel string `json:"encodingLabel"`
	EOL           string `json:"eol"`
	MixedEOL      bool   `json:"mixedEol"` // the file mixes line endings; saving unifies them
	// Lossless is false when decoding and encoding again would not give the
	// same bytes (e.g. invalid sequences); Swift shows a warning.
	Lossless bool  `json:"lossless"`
	Size     int64 `json:"size"`
	ModTime  int64 `json:"modTime"`
}

type EditorSaved struct {
	Size          int64  `json:"size"`
	ModTime       int64  `json:"modTime"`
	EncodingLabel string `json:"encodingLabel"`
}

// ---------------------------------------------------------------- events

// Event types.
const (
	// "session": Session is set. Sent whenever the connection state changes.
	EventSession = "session"
	// "prompt": Prompt is set. Go waits for prompt.answer (or for the session
	// to close). Prompts of a session come one at a time.
	EventPrompt = "prompt"
	// "promptClosed": PromptID is set. The prompt is no longer needed (the
	// session closed or the attempt timed out); Swift closes its dialog.
	EventPromptClosed = "promptClosed"
	// "transfers": Jobs holds the whole transfer list of the session (nil =
	// empty). Sent at most ~4 times a second while anything changes.
	EventTransfers = "transfers"
	// "sync": Rules holds the status of every sync rule of the session.
	EventSync = "sync"
	// "log": Log is set.
	EventLog = "log"
	// "remoteChanged": Path (a remote folder) changed, e.g. a transfer into it
	// (for sync rules: the rule's remote folder; files below it may have changed)
	// finished. Swift refreshes the remote pane if it shows that folder.
	EventRemoteChanged = "remoteChanged"
	// "localChanged": Path (a local folder) changed, e.g. a download finished.
	EventLocalChanged = "localChanged"
	// "terminalOutput": Terminal.Data holds output of a terminal. Output that
	// waits in the queue is merged into one event per terminal; a terminal
	// stops reading from the server while too much of its output waits.
	EventTerminalOutput = "terminalOutput"
	// "terminalClosed": the shell of Terminal.TerminalID ended; Terminal.Text
	// says why ("Session ended (exit code 1).", "Connection closed.").
	EventTerminalClosed = "terminalClosed"
	// "rdpFrame": the remote desktop of SessionID changed (or its size did);
	// Swift reads the picture with MSC_RDPFrame. Events not yet fetched merge
	// into one per session, and Go sends at most ~60 a second.
	EventRDPFrame = "rdpFrame"
	// "rdpClipboard": Text was copied on the remote desktop of SessionID;
	// Swift puts it on the Mac clipboard.
	EventRDPClipboard = "rdpClipboard"
	// "update": Update is set: the progress of update.download. Events not
	// yet fetched merge into the newest.
	EventUpdate = "update"
)

type Event struct {
	Type      string          `json:"type"`
	SessionID string          `json:"sessionId,omitempty"`
	Session   *SessionState   `json:"session,omitempty"`
	Prompt    *Prompt         `json:"prompt,omitempty"`
	PromptID  string          `json:"promptId,omitempty"`
	Jobs      []Job           `json:"jobs,omitempty"`
	Rules     []RuleStatus    `json:"rules,omitempty"`
	Log       *LogLine        `json:"log,omitempty"`
	Path      string          `json:"path,omitempty"`
	Terminal  *TerminalEvent  `json:"terminal,omitempty"`
	Text      string          `json:"text,omitempty"` // rdpClipboard
	Update    *UpdateProgress `json:"update,omitempty"`
}

// ---------------------------------------------------------------- update

type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"` // "1.2.0"
	LatestVersion  string `json:"latestVersion"`  // "1.3.0"
	Available      bool   `json:"available"`      // LatestVersion is newer
	// Notes are the release notes as plain text that may hold inline
	// Markdown (bold, code, links); headings and lists are already flattened.
	Notes       string `json:"notes"`
	PageURL     string `json:"pageUrl"` // the release on GitHub
	PublishedAt int64  `json:"publishedAt"`
	Size        int64  `json:"size"` // of the disk image
	SizeText    string `json:"sizeText"`
}

type UpdateAppParams struct {
	// AppPath is the running app bundle (Bundle.main.bundlePath).
	AppPath string `json:"appPath"`
}

type UpdateReady struct {
	Version string `json:"version"`
	// NeedsAdmin: installing will ask for an administrator's password.
	NeedsAdmin bool `json:"needsAdmin"`
}

type UpdateInstalled struct {
	Version string `json:"version"`
	// Cleanup are folders to delete once this process has exited; they hold
	// the old app.
	Cleanup []string `json:"cleanup"`
}

// Update phases.
const (
	UpdatePhaseDownloading = "downloading"
	UpdatePhasePreparing   = "preparing"
)

type UpdateProgress struct {
	Phase string `json:"phase"`
	Done  int64  `json:"done"`  // bytes received
	Total int64  `json:"total"` // size of the disk image
	Text  string `json:"text"`  // "Downloading: 3.2 MB / 11.0 MB"
}

type TerminalEvent struct {
	TerminalID string `json:"terminalId"`
	Data       []byte `json:"data,omitempty"` // terminalOutput; base64 in JSON
	Text       string `json:"text,omitempty"` // terminalClosed
}

// Session states.
const (
	StateConnecting   = "connecting"
	StateConnected    = "connected"
	StateReconnecting = "reconnecting" // lost; retrying automatically
	StateDisconnected = "disconnected" // by the user, or after a failure that retrying cannot fix
)

type SessionState struct {
	State     string `json:"state"`
	StateText string `json:"stateText"`         // "Connected", "Reconnecting in 4 s (attempt 2)…"
	Message   string `json:"message,omitempty"` // last error, if any
}

// Prompt kinds.
const (
	PromptHostKey             = "hostKey"
	PromptCert                = "cert"
	PromptKeyboardInteractive = "keyboardInteractive"
)

type Prompt struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`   // translated dialog title
	Message   string `json:"message"` // translated full text, with fingerprint etc.
	// Dangerous is true for a changed host key or certificate: the default
	// button must be "No" and the dialog should look like a warning.
	Dangerous bool `json:"dangerous"`
	// keyboardInteractive only:
	Instruction string     `json:"instruction,omitempty"`
	Questions   []Question `json:"questions,omitempty"`
}

type Question struct {
	Text string `json:"text"`
	Echo bool   `json:"echo"` // false: secure text field
}

type LogLine struct {
	Time int64  `json:"time"`
	Text string `json:"text"`
}
