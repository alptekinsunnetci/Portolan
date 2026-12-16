// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// Sheet for creating or editing a saved connection.
@MainActor
struct ProfileEditorView: View {
    @EnvironmentObject var model: AppModel
    let request: ProfileEditorRequest
    @State var profile: Profile
    @State var portText: String
    @State var password = ""
    @State var passphrase = ""
    @State var secretsLoaded = false
    @State var errorText: String? = nil
    @State var saving = false

    init(request: ProfileEditorRequest) {
        self.request = request
        _profile = State(initialValue: request.profile)
        _portText = State(initialValue: request.profile.port > 0 ? String(request.profile.port) : "")
    }

    private var sheetID: String { AppSheet.profileEditor(request).id }
    /// SFTP and SSH: keys can be used.
    private var isSSH: Bool { Proto.isSSH(profile.protocolID) }
    /// An SSH (terminal) connection has no file panes.
    private var isTerminal: Bool { profile.protocolID == Proto.ssh }
    /// A Remote Desktop connection: a desktop instead of file panes.
    private var isRDP: Bool { profile.protocolID == Proto.rdp }
    private var usesKey: Bool { isSSH && profile.authType == AuthKind.key }

    var body: some View {
        VStack(spacing: 0) {
            Form {
                serverSection
                authSection
                if isRDP {
                    rdpSection
                } else if !isTerminal {
                    foldersSection
                }
                listSection
            }
            .formStyle(.grouped)

            if let errorText = errorText {
                Text(verbatim: errorText)
                    .foregroundColor(.red)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, 20)
                    .padding(.bottom, 6)
            }

            HStack {
                Text(request.isNew ? L("Yeni bağlantı") : L("Bağlantıyı düzenle"))
                    .foregroundColor(.secondary)
                Spacer()
                if saving {
                    ProgressView()
                        .controlSize(.small)
                }
                Button(L("İptal")) {
                    model.finishSheet(sheetID)
                }
                .keyboardShortcut(.cancelAction)
                Button(L("Kaydet")) {
                    save(connect: false)
                }
                .disabled(saving)
                Button(L("Kaydet ve bağlan")) {
                    save(connect: true)
                }
                .keyboardShortcut(.defaultAction)
                .disabled(saving)
            }
            .padding(16)
        }
        .frame(width: 560, height: 640)
        .onAppear {
            loadSecrets()
        }
        .onChange(of: profile.protocolID) { newValue in
            if !Proto.isSSH(newValue) {
                profile.authType = AuthKind.password
            }
        }
    }

    // MARK: - Sections

    private var serverSection: some View {
        Section {
            TextField(L("Bağlantı adı"), text: $profile.name, prompt: Text(L("ör. Web sitesi")))
            Picker(L("Protokol"), selection: $profile.protocolID) {
                Text(L("SFTP — SSH üzerinden güvenli aktarım")).tag(Proto.sftp)
                Text(L("FTP — şifrelenmemiş")).tag(Proto.ftp)
                Text(L("FTPS — açık TLS (AUTH TLS)")).tag(Proto.ftps)
                Text(L("FTPS — örtük TLS")).tag(Proto.ftpsImplicit)
                Text(L("SSH — terminal (komut satırı)")).tag(Proto.ssh)
                Text(L("RDP — Windows Uzak Masaüstü")).tag(Proto.rdp)
            }
            if isRDP {
                Label(L("Windows masaüstü bu pencerede açılır. Command+tuş Windows'a Ctrl+tuş olarak gider (kopyala, yapıştır…); Command'a tek başına basmak Başlat menüsünü açar. Kopyalanan metin iki yönde paylaşılır."),
                      systemImage: "display")
                    .foregroundColor(.secondary)
                    .font(.callout)
            }
            if isTerminal {
                Label(L("Bağlanınca bir terminal açılır; dosya panoları olmaz. Dosya aktarımı için SFTP seçin: SFTP oturumlarında da Terminal düğmesi vardır."),
                      systemImage: "terminal")
                    .foregroundColor(.secondary)
                    .font(.callout)
            }
            if profile.protocolID == Proto.ftp {
                Label(L("FTP şifrelenmez: parola ve dosyalar ağda açık metin olarak gider. Sunucu destekliyorsa FTPS ya da SFTP seçin."),
                      systemImage: "exclamationmark.triangle.fill")
                    .foregroundColor(.orange)
                    .font(.callout)
            }
            TextField(L("Sunucu"), text: $profile.host, prompt: Text(L("alanadi.com veya 10.0.0.5")))
            TextField(L("Port"), text: $portText,
                      prompt: Text(verbatim: String(Proto.defaultPort(profile.protocolID))))
            if isRDP {
                TextField(L("Kullanıcı adı"), text: $profile.user, prompt: Text(L("kullanıcı veya ETKİALANI\\kullanıcı")))
            } else {
                TextField(L("Kullanıcı adı"), text: $profile.user)
            }
        } header: {
            Text(L("Sunucu"))
        }
    }

    private var authSection: some View {
        Section {
            if isSSH {
                Picker(L("Yöntem"), selection: $profile.authType) {
                    Text(L("Parola")).tag(AuthKind.password)
                    Text(L("Özel anahtar (OpenSSH biçimi)")).tag(AuthKind.key)
                }
            }
            if usesKey {
                HStack {
                    TextField(L("Anahtar dosyası"), text: $profile.keyPath, prompt: Text(verbatim: "~/.ssh/id_ed25519"))
                    Button(L("Seç…")) {
                        chooseKeyFile()
                    }
                }
                Toggle(L("Anahtar parolasını Anahtar Zinciri'ne kaydet"), isOn: $profile.savePassword)
                if profile.savePassword {
                    SecureField(L("Anahtar parolası"), text: $passphrase,
                                prompt: Text(L("anahtar şifreli değilse boş bırakın")))
                }
            } else {
                Toggle(L("Parolayı Anahtar Zinciri'ne kaydet"), isOn: $profile.savePassword)
                if profile.savePassword {
                    SecureField(L("Parola"), text: $password,
                                prompt: Text(L("boş bırakılırsa bağlanırken sorulur")))
                }
            }
        } header: {
            Text(L("Kimlik doğrulama"))
        }
    }

    /// Desktop size choices; "" is the window size.
    private static let resolutions = ["", "1280x720", "1280x800", "1366x768", "1440x900", "1600x900",
                                      "1680x1050", "1920x1080", "1920x1200", "2560x1440", "2560x1600", "3840x2160"]

    struct KeyboardChoice: Hashable {
        var id: String
        var name: String
    }

    /// Windows keyboard layouts offered; "" follows the Mac.
    private static var keyboards: [KeyboardChoice] {
        return [
            KeyboardChoice(id: "", name: L("Mac'teki klavye düzeniyle aynı")),
            KeyboardChoice(id: "0000041F", name: L("Türkçe Q")),
            KeyboardChoice(id: "0001041F", name: L("Türkçe F")),
            KeyboardChoice(id: "00000409", name: L("İngilizce (ABD)")),
            KeyboardChoice(id: "00000809", name: L("İngilizce (Birleşik Krallık)")),
            KeyboardChoice(id: "00000407", name: L("Almanca")),
            KeyboardChoice(id: "00000419", name: L("Rusça")),
            KeyboardChoice(id: "0000042C", name: L("Azerbaycanca (Latin)")),
            KeyboardChoice(id: "0000040C", name: L("Fransızca")),
        ]
    }

    private var rdpSection: some View {
        Section {
            Picker(L("Ekran çözünürlüğü"), selection: $profile.rdpResolution) {
                Text(L("Pencere boyutu")).tag("")
                ForEach(resolutionChoices.filter { !$0.isEmpty }, id: \.self) { size in
                    Text(verbatim: size.replacingOccurrences(of: "x", with: " × ")).tag(size)
                }
            }
            Picker(L("Klavye düzeni (Windows)"), selection: $profile.rdpKeyboard) {
                ForEach(keyboardChoices, id: \.self) { choice in
                    Text(verbatim: choice.name).tag(choice.id)
                }
            }
            Toggle(L("Hızlı grafik (16 bit renk; yavaş bağlantılar için)"), isOn: $profile.rdpFastGraphics)
        } header: {
            Text(L("Uzak Masaüstü"))
        } footer: {
            Text(L("Klavye tuşları konumlarıyla gönderilir; karakterleri Windows'taki klavye düzeni belirler. Mac'te kullandığınız düzenle aynısını seçin."))
                .font(.caption)
                .foregroundColor(.secondary)
        }
    }

    private var resolutionChoices: [String] {
        var list = ProfileEditorView.resolutions
        if !list.contains(profile.rdpResolution) {
            list.append(profile.rdpResolution)
        }
        return list
    }

    private var keyboardChoices: [KeyboardChoice] {
        var list = ProfileEditorView.keyboards
        if !list.contains(where: { $0.id == profile.rdpKeyboard }) {
            list.append(KeyboardChoice(id: profile.rdpKeyboard, name: profile.rdpKeyboard))
        }
        return list
    }

    /// Where the connection is filed in the sidebar.
    private var listSection: some View {
        Section {
            HStack {
                Picker(L("Klasör"), selection: $profile.folder) {
                    Text(L("En üst düzey")).tag("")
                    ForEach(folderChoices, id: \.self) { folder in
                        Text(verbatim: FolderMenu.indented(folder)).tag(folder)
                    }
                }
                Button(L("Yeni klasör…")) {
                    Task {
                        if let folder = await model.newFolder(in: profile.folder) {
                            profile.folder = folder
                        }
                    }
                }
            }
        } header: {
            Text(L("Listede"))
        }
    }

    private var folderChoices: [String] {
        var list = model.folders
        if !profile.folder.isEmpty && !list.contains(profile.folder) {
            list.append(profile.folder)
        }
        return list
    }

    private var foldersSection: some View {
        Section {
            HStack {
                TextField(L("Bu Mac"), text: $profile.localDir, prompt: Text(L("boş bırakılırsa kullanıcı klasörü")))
                Button(L("Seç…")) {
                    chooseLocalFolder()
                }
            }
            TextField(L("Sunucudaki klasör"), text: $profile.remoteDir, prompt: Text(L("boş bırakılırsa giriş klasörü")))
        } header: {
            Text(L("Başlangıç klasörleri"))
        }
    }

    // MARK: - Actions

    private func loadSecrets() {
        guard !secretsLoaded else {
            return
        }
        secretsLoaded = true
        guard !profile.id.isEmpty, profile.savePassword else {
            return
        }
        password = Keychain.password(for: profile.id) ?? ""
        passphrase = Keychain.passphrase(for: profile.id) ?? ""
    }

    private func chooseKeyFile() {
        let panel = NSOpenPanel()
        panel.canChooseFiles = true
        panel.canChooseDirectories = false
        panel.allowsMultipleSelection = false
        panel.showsHiddenFiles = true
        panel.prompt = L("Seç")
        panel.message = L("Özel anahtar dosyası")
        let sshDir = URL(fileURLWithPath: NSHomeDirectory()).appendingPathComponent(".ssh", isDirectory: true)
        if !profile.keyPath.isEmpty {
            panel.directoryURL = URL(fileURLWithPath: (profile.keyPath as NSString).expandingTildeInPath).deletingLastPathComponent()
        } else if FileManager.default.fileExists(atPath: sshDir.path) {
            panel.directoryURL = sshDir
        }
        if panel.runModal() == .OK, let url = panel.url {
            profile.keyPath = url.path
        }
    }

    private func chooseLocalFolder() {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.allowsMultipleSelection = false
        panel.canCreateDirectories = true
        panel.prompt = L("Seç")
        panel.message = L("Yerel başlangıç klasörü")
        if !profile.localDir.isEmpty {
            panel.directoryURL = URL(fileURLWithPath: profile.localDir)
        }
        if panel.runModal() == .OK, let url = panel.url {
            profile.localDir = url.path
        }
    }

    private func validated() -> Profile? {
        var p = profile
        p.name = p.name.trimmingCharacters(in: .whitespacesAndNewlines)
        p.host = p.host.trimmingCharacters(in: .whitespacesAndNewlines)
        p.user = p.user.trimmingCharacters(in: .whitespacesAndNewlines)
        p.keyPath = (p.keyPath.trimmingCharacters(in: .whitespacesAndNewlines) as NSString).expandingTildeInPath
        p.localDir = p.localDir.trimmingCharacters(in: .whitespacesAndNewlines)
        p.remoteDir = p.remoteDir.trimmingCharacters(in: .whitespacesAndNewlines)
        if p.host.isEmpty {
            errorText = L("Sunucu adresi girin.")
            return nil
        }
        if p.user.isEmpty {
            errorText = p.protocolID == Proto.rdp
                ? L("Kullanıcı adı girin (bir etki alanı hesabı için: ETKİALANI\\kullanıcı).")
                : L("Kullanıcı adı girin (anonim FTP için: anonymous).")
            return nil
        }
        let portString = portText.trimmingCharacters(in: .whitespacesAndNewlines)
        if portString.isEmpty {
            p.port = 0
        } else if let port = Int(portString), port >= 0, port <= 65535 {
            p.port = port
        } else {
            errorText = L("Port 1 ile 65535 arasında bir sayı olmalı.")
            return nil
        }
        if !Proto.isSSH(p.protocolID) {
            p.authType = AuthKind.password
            p.keyPath = ""
        }
        if !Proto.hasFiles(p.protocolID) {
            // No file panes and no sync rules (the core drops them too).
            p.localDir = ""
            p.remoteDir = ""
            p.syncRules = []
        }
        if p.protocolID != Proto.rdp {
            p.rdpResolution = ""
            p.rdpKeyboard = ""
            p.rdpFastGraphics = false
        }
        if p.authType == AuthKind.key && p.keyPath.isEmpty {
            errorText = L("Özel anahtar dosyasını seçin.")
            return nil
        }
        if p.authType == AuthKind.password {
            p.keyPath = ""
        }
        if !p.localDir.isEmpty {
            p.localDir = (p.localDir as NSString).expandingTildeInPath
        }
        if p.name.isEmpty {
            p.name = p.user + "@" + p.host
        }
        return p
    }

    private func save(connect: Bool) {
        guard let p = validated() else {
            return
        }
        errorText = nil
        saving = true
        let pw = password
        let pp = passphrase
        let id = sheetID
        Task {
            do {
                let saved = try await model.saveProfile(p, password: pw, passphrase: pp)
                model.finishSheet(id)
                model.sidebarSelection = .profile(saved.id)
                if connect {
                    model.connect(saved)
                }
            } catch {
                errorText = error.localizedDescription
                saving = false
            }
        }
    }
}
