<p align="center">
  <img src="docs/images/icon.png" width="128" height="128" alt="Portolan icon">
</p>

<h1 align="center">Portolan</h1>

<p align="center"><strong>SFTP · FTP · FTPS · SSH · RDP</strong></p>

<p align="center">
  <a href="https://github.com/alptekinsunnetci/Portolan/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/alptekinsunnetci/Portolan?label=release&color=1f5c9e"></a>
  <a href="https://github.com/alptekinsunnetci/Portolan/actions/workflows/build.yml"><img alt="Build" src="https://github.com/alptekinsunnetci/Portolan/actions/workflows/build.yml/badge.svg?branch=main"></a>
  <img alt="macOS 13 or later" src="https://img.shields.io/badge/macOS-13%2B-0a1836?logo=apple&logoColor=white">
  <img alt="Apple silicon and Intel" src="https://img.shields.io/badge/Apple%20silicon%20%2B%20Intel-universal-2c77c4">
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-Apache%202.0%20%2B%20Commons%20Clause-555555"></a>
</p>

<p align="center">
  <strong>English</strong> · <a href="README.tr.md">Türkçe</a> · <a href="README.de.md">Deutsch</a> · <a href="README.ru.md">Русский</a> · <a href="README.az.md">Azərbaycanca</a>
</p>

A native macOS client for **SFTP, FTP and FTPS**, with an **SSH terminal** and **Remote Desktop (RDP)**. It keeps several servers open at once, each with its own transfer queue. It also has a built-in editor for remote text files, automatic folder sync and folders to keep saved connections in order.

The name comes from the portolan charts that medieval sailors used to find their way from harbour to harbour, and so does the compass rose in the icon. The app used to be called macSFTPClient; see [Upgrading from macSFTPClient](#upgrading-from-macsftpclient).

![Main window](docs/images/main-en.png)

Version **1.3** · macOS 13 Ventura or later · Apple silicon and Intel (universal app) · SwiftUI app with a Go networking core, no other runtime to install

The Windows edition is [netio.winSftpClient](https://github.com/alptekinsunnetci/winSftpClient).

## Features

- **Protocols**

  | Protocol | Default port | Notes |
  | --- | --- | --- |
  | SFTP | 22 | Over SSH. Password or OpenSSH private key (with or without a passphrase). |
  | FTP | 21 | Not encrypted: the password and files cross the network in clear text. |
  | FTPS, explicit (AUTH TLS) | 21 | Starts in plain text, then switches to TLS. |
  | FTPS, implicit | 990 | TLS from the start. |
  | SSH (terminal) | 22 | A terminal only, no file transfer. Password or OpenSSH private key. |
  | Remote Desktop (RDP) | 3389 | A Windows desktop in the session window. TLS and network level authentication (NLA); clipboard text both ways. |

- **Several sessions at once.** Each connection is a session in the sidebar, with its own transfer queue, sync rules and log. The same server can be open more than once.
- **Two-pane file manager.** This Mac is on the left and the server on the right. You can rename, delete, create folders, copy paths and show local items in Finder. On SFTP you can also `chmod`. Local items you delete go to the Trash.
- **Drag and drop.** Drop files from Finder or from the left pane onto the server pane to upload them. Drag server files onto the left pane to download them.
- **Transfer queue.** Upload and download files and folders, with progress, speed and time left. Jobs can be cancelled or retried. Before anything is overwritten you can overwrite, skip, or send only the files whose size differs, which is handy for resuming a folder transfer. Modification times are kept.
- **Remote file editor.** Edit any text file on the server and save it back: `.php`, `.asp`, `.aspx`, `.py`, `.go`, `.txt`, `.json`, `.xml`, `.conf` and others. Encodings and line endings are kept. See [Remote editor](#remote-editor).
- **Automatic folder sync.** Changes in a folder on this Mac are sent to a folder on the server. See [Automatic folder sync](#automatic-folder-sync).
- **SSH terminal.** A built-in terminal: open an SSH connection that is only a terminal, or open terminals on an SFTP connection with the **Terminal** button, which reuses its login. See [SSH terminal](#ssh-terminal).
- **Remote Desktop.** Connect to Windows computers and servers over RDP. The desktop fits the window, ⌘ works as Ctrl, and text copied on one side can be pasted on the other. See [Remote Desktop](#remote-desktop).
- **Folders for saved connections.** Sort saved connections into folders and subfolders, by customer or project, and drag them around. See [Folders](#folders).
- **Updates from the app.** *Check for Updates…* in the Portolan menu shows what is new and installs the new version once it has been checked; Portolan also looks for one by itself once a day. See [Updating](#updating).
- **Automatic reconnect.** If a connection drops, the app retries after 2 s, doubling the wait up to 1 min. It does not retry after a wrong password or a rejected key.
- **Server verification.** SSH host keys and untrusted FTPS certificates are confirmed on first use. If they change later, you get a warning and rejecting is the default.
- **Passwords in the Keychain.** Saved passwords and key passphrases live in the macOS Keychain, never in the app's files. An optional master password encrypts the whole connection list. See [Security](#security).
- **Five languages.** Türkçe, English, Deutsch, Русский and Azərbaycanca. The app follows your macOS language; *Settings > General > Language* changes it for this app only.

## Screenshots

| Remote editor (UTF-8 file with Turkish text) | Automatic folder sync |
| --- | --- |
| ![Editor](docs/images/editor.png) | ![Sync](docs/images/sync.png) |
| **Connection settings** | **Master password prompt** |
| ![Connection](docs/images/connection.png) | ![Unlock](docs/images/unlock.png) |
| **Software update** | **About Portolan** |
| ![Software update](docs/images/update.png) | ![About Portolan](docs/images/about.png) |

**SSH terminal**: an SSH connection with its terminal

![SSH terminal](docs/images/terminal.png)

Main window in other languages: [Türkçe](docs/images/main-tr.png) · [Deutsch](docs/images/main-de.png) · [Русский](docs/images/main-ru.png) · [Azərbaycanca](docs/images/main-az.png)

## Installing

### With Homebrew

```bash
brew install --cask alptekinsunnetci/tap/portolan
```

Homebrew checks the download against its SHA-256 checksum, and the cask removes the quarantine flag, so the app starts without the Gatekeeper warning described below. Later:

```bash
brew upgrade --cask portolan                 # update
brew uninstall --cask portolan               # remove, keep the settings
brew uninstall --zap --cask portolan         # also delete connections and settings
```

Saved passwords stay in the Keychain after the app is removed; delete them first with *Settings > Security > Delete Saved Passwords from the Keychain…*.

### From the disk image

1. Download `Portolan-<version>.dmg` from [Releases](https://github.com/alptekinsunnetci/Portolan/releases/latest), open it and drag **Portolan** to **Applications**.
2. The app is not signed with an Apple Developer ID or notarized, so macOS refuses the first start of a downloaded copy with a warning that it cannot verify the app. Close the warning without moving the app to the Trash, then:
   - open **System Settings > Privacy & Security**, scroll down to the message about Portolan and click **Open Anyway**, then confirm with your password; or
   - on macOS 13 and 14 only: Control-click the app in Finder, choose **Open**, then **Open** again; or
   - in Terminal: `xattr -dr com.apple.quarantine /Applications/Portolan.app`

   This is needed once. A copy you [build](#building) yourself starts without it.

### Updating

From version 1.3 on, Portolan updates itself. **Portolan > Check for Updates…** (or the button in *Settings > General*) asks GitHub for the newest release and shows its release notes. **Update** then:

1. downloads the disk image and checks it against the SHA-256 checksum published with the release (`SHA256SUMS.txt`) and the one GitHub computed when the file was uploaded;
2. copies the app out of the image and checks its bundle identifier, its version and its code signature;
3. asks the usual questions before quitting (transfers in progress, unsaved files), puts the new app in place of the old one and opens it again.

If your account cannot write to the folder Portolan is in, macOS asks for an administrator's password. While it is open, Portolan also checks once a day by itself and shows the window when there is a new version; *Settings > General > Check for updates automatically* turns that off. The check sends GitHub nothing but your IP address and Portolan's version. Installed with Homebrew, `brew upgrade --cask portolan` works as before.

### Upgrading from macSFTPClient

Portolan is the new name of macSFTPClient. On its first start it takes over what the old app left: the connections and settings (the folder `~/Library/Application Support/macSFTPClient` is moved to `…/Portolan`), the preferences, and the passwords saved in the Keychain. Each password is moved the first time it is needed; macOS may ask once whether Portolan may use it. An encrypted connection list opens with the same master password. Delete the old macSFTPClient.app afterwards: after the move it would start with an empty list.

With Homebrew, remove the old cask without `--zap`, so the settings stay, then install the new one:

```bash
brew uninstall --cask macsftpclient
brew install --cask alptekinsunnetci/tap/portolan
```

## Getting started

1. Click **New Connection…** (⌘N). Choose the protocol, then enter the server, user and password (or key).
2. Double-click a saved connection in the sidebar (or press ⌘O) to open a session.
3. Select files on either side and click **Upload** or **Download**, drag them across, or double-click them. Double-clicking a text file on the server opens it in the editor.

| Key | Action |
| --- | --- |
| Double-click / ⌘↓ | Open a folder, or transfer the selection to the other side |
| ⌘⌫ | Delete (local items go to the Trash) |
| ⌘R | Refresh |
| ⇧⌘. | Show hidden files on this Mac |
| ⌘N | New connection |
| ⇧⌘N | New folder for saved connections |
| ⌘O | Open the selected saved connection |
| ⇧⌘W | Close the session |
| ⌘T | New terminal on the selected session |
| ⌘, | Settings |

## Remote editor

Double-click a text file in the server pane, or right-click it and choose **Edit**. The file opens in its own window, so you can edit several files at once.

- **Encoding is detected and kept.** Supported: UTF-8 (with or without BOM), UTF-16 LE/BE, Windows-1254 and ISO-8859-9 (Turkish), Windows-1252, ISO-8859-1, ISO-8859-15 and Mac OS Roman (Western), Windows-1251, KOI8-R and CP866 (Cyrillic), Windows-1250 and Windows-1257. Files that are not valid UTF-8 are read with the legacy code page of the app language (Windows-1254 for Turkish and Azerbaijani, Windows-1251 for Russian, Windows-1252 otherwise). The file is saved in the same encoding, so `ç ğ ı İ ö ş ü` and every other character stay as they were.
- **Line endings are kept.** LF, CRLF and old Mac CR are all handled. Mixed line endings are reported.
- **Encoding and line ending menus.** Choosing another encoding either reopens the file with it (if it was guessed wrong) or converts the file when you save, for example from Windows-1254 to UTF-8. The line ending menu converts between LF, CRLF and CR.
- **Safeguards.**
  - If a character does not exist in the chosen encoding (`ə` in Windows-1254, say), saving stops and shows the line and column, and offers to save as UTF-8.
  - If the file changed on the server after you opened it, you are asked before it is overwritten.
  - If a file cannot be decoded and re-encoded byte for byte, the editor warns you.
  - Binary files and files over 10 MB are not opened.
  - Closing a window or quitting the app with unsaved changes asks first.
- **Saving in place.** The file is written in place, so its permissions and owner on the server stay the same. If saving fails, your text stays in the window and you can try again.
- **Plain text.** Smart quotes, smart dashes, text replacement and spelling correction are off, so code is saved exactly as typed.
- **Shortcuts.** ⌘S save · ⌘F find · ⌥⌘F find and replace · ⌘G find next · ⌘Z undo.

## Automatic folder sync

In a session, open the **Sync** tab at the bottom and click **Add Rule…**.

- **Local folder**: the folder to watch.
- **Remote folder**: where changes go. It is created if missing.
- **Full mirror** (optional): items deleted or renamed locally are deleted or renamed on the server too.
- **Excludes**: name patterns separated by `;`, for example `*.tmp; .git; node_modules`. When a folder matches, everything inside it is skipped. `.DS_Store` and common temporary files are skipped by default.
- **Start automatically**: the rule starts when the connection opens.

When a rule starts, it first compares the two folders and sends what is missing or different on the server. Then it watches the local folder by scanning it about once a second; very large folders are scanned less often, at least every 30 seconds. A change is sent about a second after it is noticed. A file that keeps changing is sent at least every 10 seconds.

- Sync is **one way**, from this Mac to the server.
- Without full mirror, nothing is ever deleted on the server.
- If the connection drops, changes are collected. After reconnecting, the folders are compared again, so nothing is missed. **Sync Now** compares them on demand.
- If the local folder looks empty while the remote one is not, nothing is deleted. This protects the server when, say, an external disk is ejected. Full mirror cannot target `/` or the home folder.

## SSH terminal

- **Two ways to open one.** A connection of the type *SSH — terminal (command line)* shows a terminal instead of file panes as soon as it connects. On an SFTP connection, the **Terminal** button in the toolbar (or *File > New Terminal*, ⌘T) opens a terminal window over the same SSH connection, with no second login. An SSH connection can have several terminals, shown as tabs.
- **The terminal** is [SwiftTerm](https://github.com/migueldeicaza/SwiftTerm), an xterm-compatible terminal: colors, UTF-8 text, selection with the mouse, 10,000 lines of scrollback and full-screen programs such as `nano`, `vim` and `htop`. The server learns the new size whenever the window is resized. Option types characters such as `@`, `[`, `|`, `{` and `}` on Turkish and German keyboards; it is not used as Meta.
- **When the shell ends**, the terminal says why: `exit`, its exit code or a dropped connection. Press Return (or **Restart Shell**) for a new shell. After a dropped connection, the terminal of an SSH connection starts a new shell when the session reconnects; a terminal window of an SFTP connection offers **Reconnect**.
- **Closing.** Closing a terminal window or tab ends its shell. Closing the session closes its terminals, after asking.

## Remote Desktop

1. Click **New Connection…**, choose **RDP — Windows Remote Desktop**, and enter the computer's name or address, the user and the password. For a domain account, write the user as `DOMAIN\user`.
2. Optional settings:
   - **Screen resolution**: *Window size* (the size of the window when connecting; the default) or a fixed size such as 1920 × 1080.
   - **Keyboard layout (Windows)**: by default the same as the Mac's current input source. Keys are sent by position and Windows turns them into characters, so the layout in Windows should match the one you type with.
   - **Fast graphics**: 16-bit colour and classic bitmaps for slow connections. Without it the picture comes in full colour over the RDP 8 graphics pipeline (RemoteFX).
3. The first time, the computer's certificate is shown for confirmation, as with FTPS; Windows computers usually have a self-signed one.

![Remote Desktop connection settings](docs/images/connection-rdp.png)

In the session:

- The desktop is scaled to fit the window. After you resize the window, **Fit to Window** connects again with the new size; Windows keeps your session and its programs.
- ⌘ works as Ctrl: ⌘C, ⌘V, ⌘X, ⌘A, ⌘Z, ⌘S and the rest do what Ctrl does in Windows. Pressing ⌘ alone opens the Start menu. ⌘Q, ⌘H and ⌘, stay with the Mac. The bar above the desktop has **Start menu** and **Ctrl+Alt+Del** buttons.
- Text copied on the Mac can be pasted in Windows, and the other way round.
- If the connection drops, the app reconnects as with the other protocols. If Windows ended the session (signed out, another user signed in, idle time limit), the reason is shown and it does not reconnect.

## Folders

Saved connections can be sorted into folders, and folders into subfolders: by customer, by project, by environment.

- New folder: ⇧⌘N, the folder button next to *Saved Connections* in the sidebar, or *New Folder…* in the connection settings.
- Drag connections and folders onto a folder to move them there, or onto *Saved Connections* to move them to the top level. You can also right-click and choose **Move to Folder**, which works with several selected connections too.
- Right-click a folder to rename it, delete it, or create a subfolder or a connection in it. Deleting a folder deletes no connection: what was inside moves one level up.
- The search field finds connections in every folder. Collapsed folders stay collapsed the next time.
- With a master password, the folder names are encrypted along with the rest of the list.

## Security

Settings live in `~/Library/Application Support/Portolan` (*Settings > General*).

| What | How it is protected |
| --- | --- |
| The folder | Only your macOS account can open it (mode `0700`; files `0600`). |
| Saved passwords and key passphrases | Kept in the **macOS Keychain** (service `net.sunnetci.Portolan`), never in the app's files. They are only saved if you tick the box; otherwise you are asked each time and nothing is stored. |
| Connection list (`sessions.json`) with servers, users and folders | Readable JSON by default. With a **master password** (*Settings > Security*), the whole file is encrypted with **AES-256-GCM** under a key derived from the password with **Argon2id**. The app asks for the password at every start. |
| Trusted SSH keys and FTPS certificates (`known_hosts`, `known_certs`) | Host names are stored **hashed**, as OpenSSH does with `HashKnownHosts`. |

*Settings > Security > Delete Saved Passwords from the Keychain…* removes every stored password in one step.

Remaining risks: malware running under your own account may be able to read what you can, or record your keystrokes. Plain FTP sends the password unencrypted, so prefer SFTP or FTPS. A forgotten master password cannot be recovered. The app can set the encrypted file aside and start with an empty list.

## Building

Requires macOS 13 or later, Xcode 16 or later (or its Command Line Tools: `xcode-select --install`) and Go 1.26 or newer. The first build downloads the SwiftTerm package with Swift Package Manager.

```sh
bash scripts/build.sh              # build/Portolan.app and build/Portolan-<version>.dmg
bash scripts/build.sh --universal  # Apple silicon + Intel
bash scripts/run-dev.sh            # debug build, started from Terminal so its log is visible
```

The script builds the Go core as a static library (`libmsccore.a`), generates the translations, builds the Swift package in `app/`, assembles and ad-hoc signs the app bundle and creates the disk image. `bash scripts/build.sh --help` lists the options. GitHub Actions builds the universal disk image on every push (`.github/workflows/build.yml`).

The Go tests start real SSH/SFTP and FTP/FTPS servers in-process. They run on any platform:

```sh
go test ./...
```

The Remote Desktop tests can also connect to a real Windows computer: set `RDP_LIVE_ADDR` (for example `192.168.1.10:3389`), `RDP_LIVE_USER` and `RDP_LIVE_PASSWORD`. Without them those tests are skipped.

To try the app without a server, start the demo server. Then connect to `127.0.0.1`, port `2222`, user `demo`, password `demo`:

```sh
go run ./tools/demoserver -root /tmp/demo -local ~/Sites -populate
```

The demo server also answers terminals, with a small simulated shell (`help` lists its commands).

### Project layout

```text
app/                       SwiftUI app (Swift package)
  Sources/Portolan/        windows and views, terminal, Remote Desktop view, editor, Keychain, client of the core
  Sources/CCore/           C header of the Go core
core/bridge/               JSON API between the app and the core (api.go is the contract)
core/cbridge/              C entry points, built as libmsccore.a
core/remote/               SFTP / FTP / FTPS file systems, SSH shell, RDP session, host key and certificate checks
core/rdp/                  RDP client protocol (TLS, NLA, bitmaps, RemoteFX graphics pipeline, clipboard)
core/transfer/             transfer jobs and queue
core/syncer/               automatic folder sync
core/textenc/              encodings and line endings for the editor
core/config/               saved connections, their folders and master password
core/i18n/                 translations of the core's messages
core/update/               finds, downloads, checks and installs new versions of the app
resources/                 Info.plist, app icon, translations of the app (i18n/*.json)
scripts/                   build.sh, run-dev.sh
tools/                     genstrings (translations), mkicns (icon), notices (third-party licenses), demoserver
docs/                      architecture notes, screenshots
```

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for how the parts fit together.

### Translations

The Turkish text is the message key, gettext style.

- **App texts** (Swift, `L("…")`) are translated in `resources/i18n/<lang>.json`. `go run ./tools/genstrings missing -lang de` lists the missing German texts as JSON; `go run ./tools/genstrings check` checks every language for missing or unused entries and mismatched `%@`/`%ld` placeholders. The build runs the same check.
- **Core messages** (Go) are translated in `core/i18n/catalog_<lang>.go`; `go test ./core/i18n` checks them.

## Limitations

- PuTTY `.ppk` keys are not read directly. Convert them in PuTTYgen with *Conversions > Export OpenSSH key*.
- On FTP and FTPS, permissions cannot be changed and are not listed.
- FTP uses passive mode only. Data connections go to the address you connected to, not the one the server announces, which avoids NAT problems.
- Sync notices changes by scanning the folder, so on very large folders a change can take up to 30 seconds to be noticed.
- Remote Desktop has no sound, no shared drives or printers, no multiple monitors and no RD Gateway, and the mouse pointer does not take the shape of the Windows one. NLA uses NTLM only, so domains that turn NTLM off refuse the login. Servers that offer only the old RDP security without TLS are not supported.
- The app is not notarized and is not on the Mac App Store; see [Installing](#installing).

## License

Portolan is licensed under the [Apache License 2.0 with the Commons Clause](LICENSE).

- You may use, copy and change it free of charge, including inside a company.
- The right to sell it is not included. Selling the software itself, or a paid product or service whose value comes entirely or substantially from it (paid hosting or support included), needs separate permission from the author. Contact: <https://alptekin.sunnetci.net>

The license text is binding; this summary is only for convenience. Third-party libraries used by the program keep their own licenses.

Their license texts ship with the app: in **Portolan > About Portolan > Licenses**, next to Portolan's own license, and in `Portolan.app/Contents/Resources/Acknowledgements.txt`.

---

© 2026 Alptekin Sünnetci · <https://alptekin.sunnetci.net>
