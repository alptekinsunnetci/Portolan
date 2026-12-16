// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// One license shown in the Licenses window.
struct LicenseEntry: Identifiable, Hashable, Decodable {
    let name: String
    let version: String
    /// SPDX identifier, e.g. "BSD-3-Clause"; "" if tools/notices did not
    /// recognize the text.
    let kind: String
    let text: String

    var id: String { name }
}

/// The licenses in the app bundle: Portolan's own (LICENSE.txt) and those
/// of the third-party code it contains (Acknowledgements.json, written by
/// tools/notices when scripts/build.sh builds the app).
@MainActor
enum LicenseCatalog {
    static func load(bundle: Bundle = .main) -> [LicenseEntry] {
        var list: [LicenseEntry] = []
        if let url = bundle.url(forResource: "LICENSE", withExtension: "txt"),
           let text = try? String(contentsOf: url, encoding: .utf8) {
            list.append(LicenseEntry(name: "Portolan", version: AppDelegate.appVersion,
                                     kind: "Apache-2.0 + Commons Clause",
                                     text: text.trimmingCharacters(in: .whitespacesAndNewlines)))
        }
        if let url = bundle.url(forResource: "Acknowledgements", withExtension: "json"),
           let data = try? Data(contentsOf: url),
           let others = try? JSONDecoder().decode([LicenseEntry].self, from: data) {
            list += others.filter { !$0.name.isEmpty && !$0.text.isEmpty }
        }
        return list
    }
}

/// The Licenses window, opened from the About window.
@MainActor
enum LicensesWindow {
    private static var window: NSWindow?

    static func show() {
        if window == nil {
            let hosting = NSHostingController(rootView: LicensesView(entries: LicenseCatalog.load()))
            // The window keeps the size the user gives it.
            hosting.sizingOptions = [.minSize]
            let newWindow = NSWindow(contentViewController: hosting)
            newWindow.styleMask = [.titled, .closable, .miniaturizable, .resizable]
            newWindow.title = L("Lisanslar")
            newWindow.isReleasedWhenClosed = false
            newWindow.setContentSize(NSSize(width: 840, height: 560))
            newWindow.center()
            window = newWindow
        }
        window?.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    /// The window, if it was opened (for the UI tests of debug builds).
    static var current: NSWindow? { window }
}

@MainActor
struct LicensesView: View {
    let entries: [LicenseEntry]
    @State private var selection: String?

    var body: some View {
        Group {
            if entries.isEmpty {
                Text(L("Bu kopyada lisans metinleri bulunamadı."))
                    .foregroundColor(.secondary)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                HStack(spacing: 0) {
                    sidebar
                        .frame(width: 270)
                    Divider()
                    detail
                }
            }
        }
        .frame(minWidth: 640, maxWidth: .infinity, minHeight: 400, maxHeight: .infinity)
        .onAppear {
            if selection == nil {
                selection = entries.first?.id
            }
        }
    }

    private var sidebar: some View {
        VStack(spacing: 0) {
            List(entries, selection: $selection) { entry in
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: entry.name)
                        .font(.system(size: 12.5, weight: .medium))
                        .lineLimit(1)
                        .truncationMode(.middle)
                    Text(verbatim: LicensesView.subtitle(entry))
                        .font(.system(size: 11))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                }
                .padding(.vertical, 3)
                .tag(entry.id)
            }
            .listStyle(.sidebar)
            Divider()
            Text(L("Portolan bu açık kaynak yazılımları içerir; lisansları, metinlerinin her kopyayla birlikte verilmesini ister."))
                .font(.system(size: 11))
                .foregroundColor(.secondary)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(12)
        }
    }

    @ViewBuilder
    private var detail: some View {
        if let entry = entries.first(where: { $0.id == selection }) {
            VStack(alignment: .leading, spacing: 0) {
                VStack(alignment: .leading, spacing: 6) {
                    Text(verbatim: entry.name)
                        .font(.system(size: 17, weight: .semibold))
                        .textSelection(.enabled)
                    HStack(spacing: 8) {
                        if !entry.version.isEmpty {
                            Text(L("Sürüm %@", entry.version))
                                .foregroundColor(.secondary)
                        }
                        if !entry.kind.isEmpty {
                            Text(verbatim: entry.kind)
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundColor(AboutPalette.tint)
                                .padding(.horizontal, 8)
                                .padding(.vertical, 2)
                                .background(Capsule().fill(AboutPalette.tint.opacity(0.13)))
                        }
                    }
                    .font(.system(size: 12))
                }
                .padding(.horizontal, 20)
                .padding(.vertical, 14)
                Divider()
                ScrollView {
                    Text(verbatim: entry.text)
                        .font(.system(size: 11.5, design: .monospaced))
                        .textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(20)
                }
                .id(entry.id) // back to the top for another license
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            .background(Color(nsColor: .textBackgroundColor))
        } else {
            Color(nsColor: .textBackgroundColor)
        }
    }

    /// "v0.61.0 · BSD-3-Clause".
    static func subtitle(_ entry: LicenseEntry) -> String {
        return [entry.version, entry.kind].filter { !$0.isEmpty }.joined(separator: " · ")
    }
}
