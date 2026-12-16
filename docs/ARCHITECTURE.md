# Portolan architecture

Portolan (called macSFTPClient up to version 1.1) is the macOS edition of
netio.winSftpClient: an SFTP, FTP and FTPS client with several sessions at
once, a transfer queue, a remote text editor that keeps encodings, one-way
automatic folder sync, an SSH terminal and a Remote Desktop (RDP) client.
Saved connections can be sorted into folders.

It has two halves:

| Part | Language | Where | Does |
| --- | --- | --- | --- |
| Core | Go | `core/` | Protocols, transfers, sync, encodings, saved connections, translations of its own texts |
| App | Swift (SwiftUI, AppKit for the file tables and the editor, SwiftTerm for the terminal) | `app/` | Windows, menus, dialogs, Keychain, Trash, Finder drag and drop |

The core is compiled into a static library (`libmsccore.a`) with five C
functions (`app/Sources/CCore/msccore.h`). Swift sends JSON requests and
polls JSON events. `core/bridge/api.go` is the single source of truth for
method names, parameters, results, events and error codes.

## Layout

```text
core/bridge/      the API the app uses (api.go = contract), fully tested in Go
core/cbridge/     cgo wrapper exporting MSC_Init / MSC_Call / MSC_NextEvents / MSC_Free / MSC_RDPFrame
core/remote/      SFTP, FTP, FTPS file systems, SSH shells, RDP sessions, host key and certificate checks
core/rdp/         RDP client protocol (TLS, NLA, bitmaps, graphics pipeline in core/rdp/egfx, clipboard)
core/transfer/    transfer jobs and queue
core/syncer/      automatic folder sync (polling watcher)
core/textenc/     encoding and line ending detection for the editor
core/config/      saved connections and their folders, optional master password (Argon2id + AES-256-GCM)
core/i18n/        translations of the core's texts (catalog_*.go)
core/update/      finds, downloads, checks and installs new versions of the app
app/Package.swift Swift package; links build/core/libmsccore.a
app/Sources/Portolan/  the SwiftUI app
resources/        Info.plist template, AppIcon.icns, translations of the app's texts (i18n/*.json)
tools/genstrings/ turns resources/i18n into <lang>.lproj/Localizable.strings
tools/mkicns/     draws the app icon
tools/demoserver/ local SFTP/SSH server with a sample site and a simulated shell, for trying the app and for screenshots
tools/notices/    writes Acknowledgements.txt and .json (licenses of the Go modules and Swift packages in the app)
scripts/build.sh  builds everything into build/Portolan.app and a .dmg
.github/workflows/build.yml        Go tests (Linux, macOS), universal app and .dmg; draft release for v* tags
.github/workflows/screenshots.yml  README screenshots (manual run)
.github/workflows/clicks.yml       UI tests: file tables, terminal, About window (pushes to main that touch the app, or manual run)
```

## Screenshots

`screenshots.yml` builds a debug app and starts `tools/demoserver`. It then
runs the app once per language with `MSC_SCREENSHOTS=<folder>`, which starts
the scripted tour in `app/Sources/Portolan/Debug/ScreenshotTour.swift`:
connect, transfer a few files, start the sync rule, open the editor and
the connection sheet, then set a master password for the unlock picture.
The tour is compiled only into debug builds (`#if DEBUG`). The pictures in
`docs/images` come from the workflow's `screenshots` artifact.

## File tables

The two file lists are AppKit tables (`NSTableView`, in
`Views/FileTable.swift`) inside the SwiftUI window, so clicks, double-clicks,
⌘- and ⇧-clicks, right-clicks, Return, type-select and dragging rows use the
table's own handling wherever a row is clicked. `FilePaneModel` stays the
source of truth: the table copies its rows when `rowsVersion` changes and
writes the selection back as the user changes it. Local rows are dragged as
file URLs (to the remote pane or Finder); remote rows as an internal
pasteboard type that only the local pane accepts. A drop on a folder row goes
into that folder.

`clicks.yml` checks this on a macOS runner: a debug build connects to
`tools/demoserver` (`MSC_SCREENSHOT_SET=clicks`) and
`Debug/ClickTest.swift` clicks, double-clicks, right-clicks and drags rows of
both panes with real mouse events, then fails on any `FAIL` line in
`clicks.txt`.

## Terminal

The core opens the shells (`core/remote/shell.go`). On an SFTP connection a
shell is a second SSH session channel next to the SFTP one, so the login is
reused; the `ssh` protocol logs in the same way but starts no SFTP subsystem
(`shellFS`, which has no file operations). Every shell asks for an
`xterm-256color` pty with UTF-8 input.

The API has `terminal.open`, `terminal.write`, `terminal.resize` and
`terminal.close`. Output arrives in `terminalOutput` events (bytes, base64 in
the JSON), merged per terminal while they wait in the queue, and
`terminalClosed` says why a shell ended. Terminal output is never dropped:
while 256 KiB of a terminal's output is queued, its reader waits, which holds
back the SSH channel.

In the app, `Terminal/TerminalModel.swift` owns a SwiftTerm `TerminalView`,
sends writes and resizes one at a time, and restarts the shell in the same
view. SSH sessions show their terminals as tabs in the main window; SFTP
sessions open terminal windows (`TerminalWindowController`). `clicks.yml` also
runs `Debug/TerminalTest.swift` (`MSC_SCREENSHOT_SET=terminal`), which types
into real terminals with `NSApp.postEvent` against the simulated shell of the
demo server (`core/testutil/shell.go`), then fails on any `FAIL` line in
`terminal.txt`.

## Remote Desktop

`core/rdp` speaks RDP as a client: X.224 negotiation, TLS, NLA (CredSSP
with NTLMv2), MCS/GCC, capabilities, fast-path input and output. The
picture arrives as bitmap updates (interleaved RLE or planar) or, when the
server offers it and the profile allows *fast graphics*, through the
graphics pipeline (`core/rdp/egfx`: RemoteFX, planar, uncompressed).
Servers that only offer the old RDP security without TLS are refused. The
clipboard channel carries text both ways.

`core/remote/rdp.go` wraps a connection as `RDPConn`, which keeps the
desktop in a frame buffer (BGRA, rows top-down). The bridge announces new
pictures with `rdpFrame` events, at most 60 a second and merged per
session. Swift then copies the pixels with the fifth C function,
`MSC_RDPFrame`, on a background queue and shows them as a `CGImage` in a
layer scaled to the view (`RDP/RDPDisplayView.swift`).

Input goes in batches through `rdp.input`: keys as macOS virtual key codes,
which the core turns into scan codes (the Windows keyboard layout follows
the Mac's input source unless the profile names one); mouse positions in
desktop pixels; wheel steps; the lock keys. ⌘ acts as Ctrl on the remote
desktop (⌘C, ⌘V, ⌘A…), a short press of ⌘ alone sends the Windows key, and
⌘Q, ⌘H and ⌘, stay with the Mac. When the view gets the keyboard, changed
Mac clipboard text is offered with `rdp.clipboard`; text copied on the
remote side arrives in `rdpClipboard` events. Keys and buttons still held
are released when the window loses focus.

The desktop has the profile's resolution or, without one, the size of the
view when connecting; *Fit to window* connects again with the current view
size, and Windows keeps the user's session. A connection that drops is
reconnected like the other protocols, except when the server ended the
session on purpose (logoff, another user took over, timeout): then the
reason is shown.

## Folders

A profile's `folder` is a path such as `Customers/ACME` (names joined with
`/`, at most 100 characters a name and 16 levels). The store also lists the
folders the user created, so empty ones are kept, inside the encrypted file
too. `folders.create`, `folders.rename` (moves everything inside; renaming
onto an existing folder merges them), `folders.delete` (whatever was inside
moves one level up; no connection is deleted) and `profiles.move` change
them. The sidebar shows the tree; connections and folders are dragged onto a
folder, or onto the *Saved* header for the top level, and folded folders
are remembered in the app's preferences.

## Threading

- `MSC_Call` may block (connecting, listing a slow server, downloading a file
  for the editor). Swift calls it from a background queue and awaits the
  result; it is never called on the main thread. Calls may run concurrently.
- One background thread loops on `MSC_NextEvents(500)` and dispatches each
  event batch to the main actor.
- `session.open` blocks until connected. While it waits, the core may send
  `prompt` events (unknown or changed host key, untrusted FTPS certificate,
  one-time codes). Swift shows a dialog and answers with `prompt.answer`
  from another background call.

## Secrets

- The core never stores passwords. Profiles only carry `savePassword`.
- Swift keeps saved passwords and key passphrases in the login Keychain
  (generic password, service `net.sunnetci.Portolan`, account
  `<profileID>` for the password and `<profileID>.passphrase`) and passes
  them to `session.open`. Without a saved password Swift asks for it.
- The optional master password encrypts the whole connection list
  (`sessions.json`) in the core. When the store is locked at start, Swift
  shows the unlock screen first.
- The data folder `~/Library/Application Support/Portolan` is created
  with mode 0700. Host names in `known_hosts` / `known_certs` are hashed.

## Updates

`core/update` and the `update.*` methods of the bridge update the app;
`Update/Updater.swift` drives the steps and `Update/UpdateWindow.swift` shows
them.

1. `update.check` reads `releases/latest` of the GitHub API (unauthenticated,
   with a `Portolan/<version>` User-Agent) and compares the tag with
   `appinfo.Version`. The release notes are flattened to text with inline
   Markdown for the window.
2. `update.download` downloads the disk image (only from the repository's
   release downloads, over HTTPS, at most 512 MB, stopping after 60 s
   without data) and checks its SHA-256 against `SHA256SUMS.txt` of the
   release and against GitHub's own `digest` of the asset; one of them must
   be there and both must agree. It mounts the image with `hdiutil`
   (read-only, hidden), copies `Portolan.app` with `ditto` into a staging
   folder `.Portolan-update-*` next to the running app (or into a temporary
   folder when that folder is not writable), and checks the copy: bundle
   identifier, version, `codesign --verify --deep --strict` and, should the
   running app ever carry a Developer ID, the same team identifier. Progress
   comes as `update` events.
3. `update.install` renames the running app into the staging folder and the
   new one into its place, putting the old one back if the second rename
   fails. When the folder or the app is not writable, the two moves run as
   root through `osascript … with administrator privileges`.
4. Swift quits after the usual questions, and a small shell waits for the
   process to end, opens the app again with `open -n` and deletes the
   staging folder. `update.cleanup` at start-up removes what an update that
   was downloaded but never installed left behind.

The app is ad-hoc signed and not notarized, so trust rests on HTTPS to
GitHub and the published checksums: the same as for the Homebrew cask, whose
checksum also lives on GitHub. Files the core downloads get no quarantine
flag, so the new version opens without a Gatekeeper prompt, as after
`brew install`. `.github/workflows/update-test.yml` builds a debug app
numbered 1.1.9 that updates itself from the real newest release without a
click (`PORTOLAN_UPDATE_TEST`), and checks the result.

## Former name

Up to version 1.1 the app was called macSFTPClient. `Migration.swift` takes
over what that version left: it moves the data folder
`~/Library/Application Support/macSFTPClient` to the new one if that does
not exist yet, and on the first start copies the preferences of the bundle
identifier `net.sunnetci.macSFTPClient`. Keychain items of the service
`net.sunnetci.macSFTPClient` are moved to the new service one at a time, the
first time each is read. The encrypted `sessions.json` keeps
`macSFTPClient/sessions/v2` in its additional data (`core/config/seal.go`):
that string is part of the file format and does not change with the name.
The internal names `libmsccore`, `MSC_*` and the `CCore` module also stay.

## Localization

Languages: Türkçe (tr), English (en), Deutsch (de), Русский (ru),
Azərbaycanca (az).

- Texts produced by the core arrive already translated (the language is
  passed to `MSC_Init`).
- In Swift every user-visible text goes through `L`:
  `L("Bağlantılar")` or `L("%ld dosya seçili", count)`. The key is the
  Turkish text, as in netio.winSftpClient. The first argument must be a
  string literal, so `tools/genstrings` can find every key. Format
  specifiers are `%@` for strings and `%ld` for integers; translations keep
  the same specifiers in the same order.
- Translations live in `resources/i18n/<lang>.json` (key → text) for en,
  de, ru, az; Turkish uses the keys themselves. `scripts/build.sh` turns
  them into `<lang>.lproj/Localizable.strings` inside the app bundle.
  `go run ./tools/genstrings check` (also run by the build) fails on
  missing, empty or unused translations and on mismatched specifiers.
- The app follows the macOS language order. *Settings > Language* writes
  `AppleLanguages` for the app and restarts it.

## Building

On a Mac with Xcode 16 or later (or its Command Line Tools) and Go 1.26:

```sh
bash scripts/build.sh              # build/Portolan.app and build/Portolan-<version>.dmg
bash scripts/build.sh --universal  # Apple silicon + Intel
bash scripts/run-dev.sh            # debug build, started from the terminal
```

The core's Go tests also run on any other platform: `go test ./...`.

Swift Package Manager fetches SwiftTerm (MIT), pinned in `app/Package.swift`.
`swift build` with two `--arch` options would switch to the Xcode build
system, which cannot run SwiftTerm's build plugin, so a universal build makes
one binary per architecture and joins them with `lipo`. `tools/notices` then
writes `Contents/Resources/Acknowledgements.txt` with the license of every
Go module linked into the core and of every Swift package; the build fails if
one is missing. It also writes them as `Acknowledgements.json`, with the
SPDX identifier of each license it recognizes, and the build copies the
app's own `LICENSE` next to it as `LICENSE.txt`: the Licenses window of the
About box (`app/Sources/Portolan/About`) shows both.
