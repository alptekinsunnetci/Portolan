# macSFTPClient architecture

macSFTPClient is the macOS edition of netio.winSftpClient: an SFTP, FTP and
FTPS client with several sessions at once, a transfer queue, a remote text
editor that keeps encodings, one-way automatic folder sync and an SSH
terminal.

It has two halves:

| Part | Language | Where | Does |
| --- | --- | --- | --- |
| Core | Go | `core/` | Protocols, transfers, sync, encodings, saved connections, translations of its own texts |
| App | Swift (SwiftUI, AppKit for the file tables and the editor, SwiftTerm for the terminal) | `app/` | Windows, menus, dialogs, Keychain, Trash, Finder drag and drop |

The core is compiled into a static library (`libmsccore.a`) with four C
functions (`app/Sources/CCore/msccore.h`). Swift sends JSON requests and
polls JSON events. `core/bridge/api.go` is the single source of truth for
method names, parameters, results, events and error codes.

## Layout

```text
core/bridge/      the API the app uses (api.go = contract), fully tested in Go
core/cbridge/     cgo wrapper exporting MSC_Init / MSC_Call / MSC_NextEvents / MSC_Free
core/remote/      SFTP, FTP, FTPS file systems, SSH shells, host key and certificate checks
core/transfer/    transfer jobs and queue
core/syncer/      automatic folder sync (polling watcher)
core/textenc/     encoding and line ending detection for the editor
core/config/      saved connections, optional master password (Argon2id + AES-256-GCM)
core/i18n/        translations of the core's texts (catalog_*.go)
app/Package.swift Swift package; links build/core/libmsccore.a
app/Sources/macSFTPClient/  the SwiftUI app
resources/        Info.plist template, AppIcon.icns, translations of the app's texts (i18n/*.json)
tools/genstrings/ turns resources/i18n into <lang>.lproj/Localizable.strings
tools/mkicns/     draws the app icon
tools/demoserver/ local SFTP/SSH server with a sample site and a simulated shell, for trying the app and for screenshots
tools/notices/    writes Acknowledgements.txt (licenses of the Go modules and Swift packages in the app)
scripts/build.sh  builds everything into build/macSFTPClient.app and a .dmg
.github/workflows/build.yml        Go tests (Linux, macOS), universal app and .dmg; draft release for v* tags
.github/workflows/screenshots.yml  README screenshots (manual run)
.github/workflows/clicks.yml       UI tests: file tables and terminal (pushes to main that touch the app, or manual run)
```

## Screenshots

`screenshots.yml` builds a debug app and starts `tools/demoserver`. It then
runs the app once per language with `MSC_SCREENSHOTS=<folder>`, which starts
the scripted tour in `app/Sources/macSFTPClient/Debug/ScreenshotTour.swift`:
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
  (generic password, service `net.sunnetci.macSFTPClient`, account
  `<profileID>` for the password and `<profileID>.passphrase`) and passes
  them to `session.open`. Without a saved password Swift asks for it.
- The optional master password encrypts the whole connection list
  (`sessions.json`) in the core. When the store is locked at start, Swift
  shows the unlock screen first.
- The data folder `~/Library/Application Support/macSFTPClient` is created
  with mode 0700. Host names in `known_hosts` / `known_certs` are hashed.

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
bash scripts/build.sh              # build/macSFTPClient.app and build/macSFTPClient-<version>.dmg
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
one is missing.
