// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// The update window: opened by "Check for Updates…" and when the daily
/// check finds a new version. It follows Updater.shared.
@MainActor
enum UpdateWindow {
    private static var window: NSWindow?

    static func show() {
        if window == nil {
            let hosting = NSHostingController(rootView: UpdateView().environmentObject(Updater.shared))
            // The window takes the size of the view, which changes with the step.
            hosting.sizingOptions = [.preferredContentSize]
            let newWindow = NSWindow(contentViewController: hosting)
            newWindow.styleMask = [.titled, .closable]
            newWindow.title = L("Yazılım güncellemesi")
            newWindow.isReleasedWhenClosed = false
            newWindow.center()
            window = newWindow
        }
        window?.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    static func close() {
        window?.close()
    }

    /// The window, if it was opened (for screenshots in debug builds).
    static var current: NSWindow? { window }
}

@MainActor
struct UpdateView: View {
    @EnvironmentObject var updater: Updater

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack(alignment: .top, spacing: 16) {
                Image(nsImage: NSApp.applicationIconImage)
                    .resizable()
                    .frame(width: 64, height: 64)
                VStack(alignment: .leading, spacing: 6) {
                    Text(verbatim: title)
                        .font(.system(size: 15, weight: .semibold))
                    Text(verbatim: message)
                        .foregroundColor(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                    if let detail = detail {
                        Text(verbatim: detail)
                            .font(.caption)
                            .foregroundColor(.secondary)
                    }
                }
                Spacer(minLength: 0)
            }
            if showsNotes, let info = updater.info {
                VStack(alignment: .leading, spacing: 6) {
                    Text(L("Sürüm notları"))
                        .font(.headline)
                    ScrollView {
                        Text(UpdateView.notes(info.notes))
                            .textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(10)
                    }
                    .frame(height: 230)
                    .background(RoundedRectangle(cornerRadius: 6).fill(Color(nsColor: .textBackgroundColor)))
                    .overlay(RoundedRectangle(cornerRadius: 6).stroke(Color(nsColor: .separatorColor)))
                }
            }
            status
            buttons
        }
        .padding(20)
        .frame(width: showsNotes ? 580 : 460)
    }

    // MARK: - Texts

    private var showsNotes: Bool {
        guard let info = updater.info, info.available, !info.notes.isEmpty else {
            return false
        }
        switch updater.phase {
        case .available, .downloading, .ready, .installing:
            return true
        default:
            return false
        }
    }

    private var title: String {
        switch updater.phase {
        case .idle, .checking:
            return L("Güncellemeler denetleniyor…")
        case .upToDate:
            return L("Portolan güncel")
        case .available, .downloading:
            return L("Portolan'ın yeni bir sürümü var")
        case .ready:
            return L("Güncelleme hazır")
        case .installing:
            return L("Güncelleme kuruluyor…")
        case .failed:
            return L("Güncelleme yapılamadı")
        }
    }

    private var message: String {
        let current = AppDelegate.appVersion
        let latest = updater.info?.latestVersion ?? ""
        switch updater.phase {
        case .idle, .checking:
            return L("Kullandığınız sürüm: %@", current)
        case .upToDate:
            return L("Kullandığınız %@ sürümü en yeni sürüm.", current)
        case .available, .downloading:
            return L("Portolan %@ yayımlandı; kullandığınız sürüm %@. Şimdi güncellensin mi?", latest, current)
        case .ready:
            return L("Portolan %@ indirildi ve doğrulandı. Kurulması için Portolan kapanıp yeniden açılacak.", latest)
        case .installing:
            return L("Portolan %@ kuruluyor; birazdan yeniden açılacak.", latest)
        case .failed(let text):
            return text
        }
    }

    private var detail: String? {
        guard let info = updater.info, info.available else {
            return nil
        }
        switch updater.phase {
        case .available, .downloading, .ready:
            var parts: [String] = []
            if info.publishedAt > 0 {
                let date = Date(timeIntervalSince1970: TimeInterval(info.publishedAt))
                parts.append(L("Yayımlanma: %@", DateFormatter.localizedString(from: date, dateStyle: .medium, timeStyle: .none)))
            }
            if !info.sizeText.isEmpty {
                parts.append(L("İndirilecek: %@", info.sizeText))
            }
            return parts.isEmpty ? nil : parts.joined(separator: " · ")
        default:
            return nil
        }
    }

    /// The release notes: plain text with inline Markdown (core/update
    /// flattens headings and lists).
    static func notes(_ text: String) -> AttributedString {
        let options = AttributedString.MarkdownParsingOptions(interpretedSyntax: .inlineOnlyPreservingWhitespace)
        if let parsed = try? AttributedString(markdown: text, options: options) {
            return parsed
        }
        return AttributedString(text)
    }

    // MARK: - Progress and buttons

    @ViewBuilder
    private var status: some View {
        switch updater.phase {
        case .checking, .installing:
            ProgressView()
                .progressViewStyle(.linear)
        case .downloading:
            VStack(alignment: .leading, spacing: 4) {
                if let p = updater.progress, p.phase == UpdatePhase.downloading, p.total > 0 {
                    ProgressView(value: Double(p.done), total: Double(p.total))
                } else {
                    ProgressView()
                        .progressViewStyle(.linear)
                }
                Text(verbatim: updater.progress?.text ?? L("İndirme başlıyor…"))
                    .font(.caption)
                    .foregroundColor(.secondary)
            }
        case .ready:
            if updater.needsAdmin {
                Text(L("Portolan'ın bulunduğu klasöre yazılamıyor; kurarken bir yöneticinin parolası sorulacak."))
                    .font(.caption)
                    .foregroundColor(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        default:
            EmptyView()
        }
    }

    private var buttons: some View {
        HStack {
            switch updater.phase {
            case .available:
                Button(L("Bu sürümü atla")) {
                    updater.skipThisVersion()
                }
                Spacer()
                Button(L("Daha sonra")) {
                    UpdateWindow.close()
                }
                .keyboardShortcut(.cancelAction)
                Button(L("Güncelle")) {
                    updater.download()
                }
                .keyboardShortcut(.defaultAction)
            case .downloading:
                Spacer()
                Button(L("İptal")) {
                    updater.cancelDownload()
                }
                .keyboardShortcut(.cancelAction)
            case .ready:
                Spacer()
                Button(L("Daha sonra")) {
                    UpdateWindow.close()
                }
                .keyboardShortcut(.cancelAction)
                Button(L("Yeniden başlat ve güncelle")) {
                    updater.installAndRelaunch()
                }
                .keyboardShortcut(.defaultAction)
            case .upToDate:
                Spacer()
                Button(L("Tamam")) {
                    UpdateWindow.close()
                }
                .keyboardShortcut(.defaultAction)
            case .failed:
                if let url = Updater.releasesURL {
                    Button(L("İndirme sayfasını aç")) {
                        NSWorkspace.shared.open(url)
                    }
                }
                Spacer()
                Button(L("Kapat")) {
                    UpdateWindow.close()
                }
                .keyboardShortcut(.cancelAction)
                Button(L("Yeniden dene")) {
                    updater.retry()
                }
                .keyboardShortcut(.defaultAction)
            case .idle, .checking, .installing:
                Spacer()
            }
        }
    }
}
