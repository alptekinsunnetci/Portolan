// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// The Settings window (⌘,).
@MainActor
struct SettingsView: View {
    var body: some View {
        TabView {
            GeneralSettingsView()
                .tabItem {
                    Label(L("Genel"), systemImage: "gearshape")
                }
            SecuritySettingsView()
                .tabItem {
                    Label(L("Güvenlik"), systemImage: "lock.shield")
                }
        }
        .frame(width: 560)
    }
}

// MARK: - General

@MainActor
struct GeneralSettingsView: View {
    @State var languageID: String = AppLanguage.currentOverride ?? "system"

    var body: some View {
        Form {
            Section {
                Picker(L("Dil"), selection: $languageID) {
                    Text(L("Sistem dili")).tag("system")
                    ForEach(AppLanguage.fixed) { language in
                        Text(verbatim: language.name).tag(language.id)
                    }
                }
                Text(L("Program metinlerinin dili değişince program yeniden başlatılır."))
                    .font(.caption)
                    .foregroundColor(.secondary)
            } header: {
                Text(L("Dil"))
            }
            UpdateSettingsSection()
            Section {
                Text(L("Aktarımlar her oturumun kendi kuyruğunda yapılır; bağlantı koparsa kaldığı yerden sürdürülür. Program kapanırken bekleyen aktarımlar iptal edilir."))
                    .font(.callout)
                    .foregroundColor(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            } header: {
                Text(L("Aktarımlar"))
            }
            Section {
                Text(verbatim: Core.dataDirectory().path)
                    .font(.system(size: 11, design: .monospaced))
                    .textSelection(.enabled)
                Button(L("Finder'da göster")) {
                    NSWorkspace.shared.activateFileViewerSelecting([Core.dataDirectory()])
                }
            } header: {
                Text(L("Ayar klasörü"))
            }
        }
        .formStyle(.grouped)
        .frame(height: 560)
        .onChange(of: languageID) { newValue in
            applyLanguage(newValue)
        }
    }

    private func applyLanguage(_ id: String) {
        if id == "system" {
            UserDefaults.standard.removeObject(forKey: "AppleLanguages")
        } else {
            UserDefaults.standard.set([id], forKey: "AppleLanguages")
        }
        UserDefaults.standard.synchronize()
        Task {
            let restart = await Dialogs.confirm(
                title: L("Dil"),
                message: L("Yeni dil, program yeniden başlatılınca kullanılacak. Şimdi yeniden başlatılsın mı?"),
                confirm: L("Yeniden başlat"),
                style: .informational)
            if restart {
                AppDelegate.restart()
            }
        }
    }
}

// MARK: - Updates

@MainActor
struct UpdateSettingsSection: View {
    @ObservedObject private var updater: Updater

    init() {
        _updater = ObservedObject(wrappedValue: Updater.shared)
    }

    var body: some View {
        Section {
            HStack {
                Text(L("Kullandığınız sürüm: %@", AppDelegate.appVersion))
                Spacer()
                Button(L("Güncellemeleri denetle…")) {
                    updater.checkNow()
                }
            }
            Toggle(L("Güncellemeleri kendiliğinden denetle"), isOn: $updater.automaticChecks)
            Text(L("Portolan açıkken günde bir kez GitHub'da yeni sürüm olup olmadığına bakar; bu sırada GitHub'a IP adresiniz ve Portolan'ın sürümü dışında bir şey gitmez. Yeni sürüm, siz onaylarsanız indirilir; SHA-256 özeti ve imzası denetlendikten sonra kurulur."))
                .font(.caption)
                .foregroundColor(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            if let last = updater.lastCheck {
                Text(L("Son denetim: %@", DateFormatter.localizedString(from: last, dateStyle: .medium, timeStyle: .short)))
                    .font(.caption)
                    .foregroundColor(.secondary)
            }
        } header: {
            Text(L("Güncellemeler"))
        }
    }
}

// MARK: - Security

enum MasterPasswordMode: Int, Identifiable {
    case set
    case change
    case remove

    var id: Int { rawValue }
}

@MainActor
struct SecuritySettingsView: View {
    @EnvironmentObject var model: AppModel
    @State var mode: MasterPasswordMode? = nil
    @State var savedCount = Keychain.count()

    var body: some View {
        Form {
            Section {
                HStack(alignment: .top, spacing: 10) {
                    Image(systemName: model.store.hasMasterPassword ? "lock.fill" : "lock.open")
                        .foregroundColor(model.store.hasMasterPassword ? .green : .secondary)
                    Text(model.store.hasMasterPassword
                         ? L("Ana parola: açık. Kayıtlı bağlantıların tamamı AES-256-GCM ile şifreli; anahtar parolanızdan Argon2id ile türetiliyor.")
                         : L("Ana parola: kapalı. Kayıtlı bağlantılar şifrelenmeden saklanır; parolalar yine Anahtar Zinciri'nde tutulur."))
                        .fixedSize(horizontal: false, vertical: true)
                }
                HStack {
                    if model.store.hasMasterPassword {
                        Button(L("Ana parolayı değiştir…")) {
                            mode = .change
                        }
                        Button(L("Ana parolayı kaldır…")) {
                            mode = .remove
                        }
                    } else {
                        Button(L("Ana parola belirle…")) {
                            mode = .set
                        }
                    }
                }
                .disabled(model.store.locked)
            } header: {
                Text(L("Ana parola"))
            }
            Section {
                Text(L("Kayıtlı parola sayısı: %ld", savedCount))
                Button(L("Kayıtlı parolaları Anahtar Zinciri'nden sil…")) {
                    Task { await deleteSavedPasswords() }
                }
                .disabled(savedCount == 0)
            } header: {
                Text(L("Anahtar Zinciri"))
            }
            Section {
                Text(L("• Kayıtlı parolalar ve anahtar parolaları macOS Anahtar Zinciri'nde tutulur.\n• known_hosts ve known_certs dosyalarındaki sunucu adları özetlenerek (hash) saklanır.\n• Parolayı kaydetmezseniz her bağlanışta sorulur ve hiçbir yere yazılmaz.\n• Düz FTP parolayı ağda şifresiz gönderir; mümkünse SFTP veya FTPS kullanın."))
                    .font(.callout)
                    .foregroundColor(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            } header: {
                Text(L("Güvenlik ve gizlilik"))
            }
        }
        .formStyle(.grouped)
        .frame(height: 460)
        .sheet(item: $mode) { chosen in
            MasterPasswordSheet(mode: chosen) {
                mode = nil
            }
            .environmentObject(model)
        }
        .onAppear {
            savedCount = Keychain.count()
        }
    }

    private func deleteSavedPasswords() async {
        let count = Keychain.count()
        guard count > 0 else {
            Dialogs.show(L("Kayıtlı parolaları sil"), L("Kayıtlı parola yok."), style: .informational)
            return
        }
        let ok = await Dialogs.confirm(title: L("Kayıtlı parolaları sil"),
                                       message: L("Anahtar Zinciri'ndeki %ld kayıtlı parola silinsin mi? Bağlantılar kalır; bağlanırken parola sorulur.", count),
                                       confirm: L("Sil"), destructive: true)
        guard ok else {
            return
        }
        Keychain.deleteEverything()
        savedCount = Keychain.count()
    }
}

@MainActor
struct MasterPasswordSheet: View {
    @EnvironmentObject var model: AppModel
    let mode: MasterPasswordMode
    let onClose: () -> Void
    @State var current = ""
    @State var newPassword = ""
    @State var confirmation = ""
    @State var errorText: String? = nil
    @State var busy = false

    private var title: String {
        switch mode {
        case .set: return L("Ana parola belirle")
        case .change: return L("Ana parolayı değiştir")
        case .remove: return L("Ana parolayı kaldır")
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(title)
                .font(.headline)
            if mode != .set {
                SecureField(L("Geçerli ana parola"), text: $current)
                    .textFieldStyle(.roundedBorder)
            }
            if mode != .remove {
                SecureField(L("Yeni ana parola"), text: $newPassword)
                    .textFieldStyle(.roundedBorder)
                SecureField(L("Yeni ana parola (tekrar)"), text: $confirmation)
                    .textFieldStyle(.roundedBorder)
                Text(L("En az %ld karakter. Unutulursa kayıtlı bağlantılar açılamaz; bir yere güvenle not edin.", minMasterPasswordLength))
                    .font(.caption)
                    .foregroundColor(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            if let errorText = errorText {
                Text(verbatim: errorText)
                    .foregroundColor(.red)
                    .fixedSize(horizontal: false, vertical: true)
            }
            HStack {
                if busy {
                    ProgressView()
                        .controlSize(.small)
                }
                Spacer()
                Button(L("İptal")) {
                    onClose()
                }
                .keyboardShortcut(.cancelAction)
                Button(mode == .remove ? L("Kaldır") : L("Kaydet")) {
                    submit()
                }
                .keyboardShortcut(.defaultAction)
                .disabled(busy)
            }
        }
        .padding(20)
        .frame(width: 420)
    }

    private func submit() {
        if mode != .set && current.isEmpty {
            errorText = L("Geçerli ana parolayı girin.")
            return
        }
        if mode != .remove {
            if newPassword.count < minMasterPasswordLength {
                errorText = L("Ana parola en az %ld karakter olmalı.", minMasterPasswordLength)
                return
            }
            if newPassword != confirmation {
                errorText = L("Yeni parolalar birbirini tutmuyor.")
                return
            }
        }
        errorText = nil
        busy = true
        let method: String
        let params: MasterPasswordParams
        let done: String
        switch mode {
        case .set:
            method = "store.setMasterPassword"
            params = MasterPasswordParams(current: nil, new: newPassword)
            done = L("Kayıtlı bağlantılar artık ana parolayla şifreleniyor. Program her açılışta parolayı soracak.")
        case .change:
            method = "store.changeMasterPassword"
            params = MasterPasswordParams(current: current, new: newPassword)
            done = L("Ana parola değiştirildi.")
        case .remove:
            method = "store.removeMasterPassword"
            params = MasterPasswordParams(current: current, new: nil)
            done = L("Ana parola kaldırıldı.")
        }
        let doneTitle = title
        Task {
            do {
                let status: StoreStatus = try await Core.shared.call(method, params)
                model.store = status
                busy = false
                onClose()
                Dialogs.show(doneTitle, done, style: .informational)
            } catch let error as CoreError where error.code == .wrongPassword {
                busy = false
                errorText = L("Geçerli ana parola yanlış.")
            } catch {
                busy = false
                errorText = error.localizedDescription
            }
        }
    }
}
