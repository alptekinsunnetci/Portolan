// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// Sheet for adding or editing an automatic sync rule.
@MainActor
struct SyncRuleEditorView: View {
    @EnvironmentObject var model: AppModel
    let request: SyncRuleRequest
    @State var rule: SyncRule
    @State var errorText: String? = nil
    @State var saving = false

    init(request: SyncRuleRequest) {
        self.request = request
        _rule = State(initialValue: request.rule)
    }

    private var sheetID: String { AppSheet.syncRule(request).id }

    var body: some View {
        VStack(spacing: 0) {
            Form {
                Section {
                    Text(L("Bilgisayardaki klasörde oluşturulan, değiştirilen ve taşınan dosyalar birkaç saniye içinde sunucuya gönderilir.\nEşitleme tek yönlüdür: sunucuda yapılan değişiklikler bilgisayara getirilmez."))
                        .font(.callout)
                        .foregroundColor(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                Section {
                    HStack {
                        TextField(L("Bilgisayardaki klasör"), text: $rule.localDir)
                        Button(L("Seç…")) {
                            chooseLocalFolder()
                        }
                    }
                    TextField(L("Sunucudaki klasör"), text: $rule.remoteDir,
                              prompt: Text(L("ör. /var/www/site (yoksa oluşturulur)")))
                } header: {
                    Text(L("Klasörler"))
                }
                Section {
                    Toggle(L("Bilgisayarda silinen ve yeniden adlandırılan öğeleri sunucuda da sil / yeniden adlandır (tam yansı)"),
                           isOn: $rule.deleteRemote)
                    if rule.deleteRemote {
                        Label(L("Sunucudaki klasörde olup bilgisayardaki klasörde olmayan dosyalar da silinir."),
                              systemImage: "exclamationmark.triangle.fill")
                            .foregroundColor(.orange)
                    }
                    TextField(L("Hariç tutulanlar"), text: $rule.excludes,
                              prompt: Text(L("ör. *.tmp; .git; node_modules")))
                    Text(L("Ad kalıpları noktalı virgülle ayrılır. Eşleşen klasörlerin içi de atlanır."))
                        .font(.caption)
                        .foregroundColor(.secondary)
                    Toggle(L("Bu bağlantı açıldığında kendiliğinden başlat"), isOn: $rule.autoStart)
                } header: {
                    Text(L("Davranış"))
                }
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
                Text(request.isNew ? L("Yeni otomatik eşitleme") : L("Otomatik eşitlemeyi düzenle"))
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
                    save(start: false)
                }
                .disabled(saving)
                Button(L("Kaydet ve başlat")) {
                    save(start: true)
                }
                .keyboardShortcut(.defaultAction)
                .disabled(saving || !request.session.isConnected)
            }
            .padding(16)
        }
        .frame(width: 600, height: 560)
    }

    private func chooseLocalFolder() {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.allowsMultipleSelection = false
        panel.canCreateDirectories = true
        panel.prompt = L("Seç")
        panel.message = L("Eşitlenecek klasör")
        if !rule.localDir.isEmpty {
            panel.directoryURL = URL(fileURLWithPath: rule.localDir)
        }
        if panel.runModal() == .OK, let url = panel.url {
            rule.localDir = url.path
        }
    }

    private func validate() -> String? {
        var isDir: ObjCBool = false
        let local = rule.localDir.trimmingCharacters(in: .whitespacesAndNewlines)
        if local.isEmpty || !FileManager.default.fileExists(atPath: local, isDirectory: &isDir) || !isDir.boolValue {
            return L("Bilgisayarda var olan bir klasör seçin.")
        }
        let remote = rule.remoteDir.trimmingCharacters(in: .whitespacesAndNewlines)
        if remote.isEmpty {
            return L("Sunucudaki klasörü yazın (ör. /var/www/site). Klasör yoksa oluşturulur.")
        }
        if rule.deleteRemote {
            let home = request.session.info?.home ?? ""
            let trimmed = remote.count > 1 && remote.hasSuffix("/") ? String(remote.dropLast()) : remote
            if trimmed == "/" || trimmed == "~" || trimmed == "." || (!home.isEmpty && trimmed == home) {
                return L("Silmeleri de yansıtan bir eşitleme, sunucunun kök ya da giriş klasörüne yapılamaz: oradaki başka her şey silinirdi.\n\nBir alt klasör yazın.")
            }
        }
        return nil
    }

    private func save(start: Bool) {
        if let problem = validate() {
            errorText = problem
            return
        }
        var toSave = rule
        toSave.localDir = rule.localDir.trimmingCharacters(in: .whitespacesAndNewlines)
        toSave.remoteDir = rule.remoteDir.trimmingCharacters(in: .whitespacesAndNewlines)
        saving = true
        errorText = nil
        let session = request.session
        let id = sheetID
        Task {
            do {
                try await session.saveSyncRule(toSave, start: start)
                model.finishSheet(id)
            } catch {
                errorText = error.localizedDescription
                saving = false
            }
        }
    }
}
