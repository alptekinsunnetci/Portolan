// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// Portolan > About Portolan: the app's icon, version and features, the
/// state of the updates, links and the license.
@MainActor
enum AboutWindow {
    private static var window: NSWindow?

    static func show() {
        if window == nil {
            let hosting = NSHostingController(rootView: AboutView().environmentObject(Updater.shared))
            hosting.sizingOptions = [.preferredContentSize]
            let newWindow = NSWindow(contentViewController: hosting)
            // The header runs under the title bar, as in the system's own
            // About boxes.
            newWindow.styleMask = [.titled, .closable, .fullSizeContentView]
            newWindow.titlebarAppearsTransparent = true
            newWindow.titleVisibility = .hidden
            newWindow.title = L("Portolan hakkında")
            newWindow.isMovableByWindowBackground = true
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

    /// The window, if it was opened (for the UI tests of debug builds).
    static var current: NSWindow? { window }
}

// MARK: - Facts

/// What the About window says about this copy of the app.
@MainActor
enum AboutInfo {
    static let website = URL(string: "https://alptekin.sunnetci.net")!
    static let repository = URL(string: "https://github.com/alptekinsunnetci/Portolan")!
    static let newIssue = URL(string: "https://github.com/alptekinsunnetci/Portolan/issues/new")!

    /// The release page of the running version.
    static var releaseNotes: URL {
        return URL(string: "https://github.com/alptekinsunnetci/Portolan/releases/tag/v" + version) ?? repository
    }

    static var version: String { AppDelegate.appVersion }

    /// CFBundleVersion: the number of commits the app was built from.
    static var build: String {
        let value = Bundle.main.infoDictionary?["CFBundleVersion"] as? String ?? ""
        return value.isEmpty || value.hasPrefix("__") || value == version ? "" : value
    }

    /// "1.3.1 (412)".
    static var versionText: String {
        return build.isEmpty ? version : "\(version) (\(build))"
    }

    static var copyright: String {
        return Bundle.main.infoDictionary?["NSHumanReadableCopyright"] as? String ?? "© 2026 Alptekin Sünnetci"
    }

    /// The processor the app runs on; "Rosetta 2" when the Intel half of
    /// the universal app runs on Apple silicon.
    static var architecture: String {
        #if arch(arm64)
        return "Apple silicon"
        #else
        return translated ? "Apple silicon · Rosetta 2" : "Intel"
        #endif
    }

    /// "macOS 14.5 (23F79)".
    static var system: String {
        let v = ProcessInfo.processInfo.operatingSystemVersion
        var text = "macOS \(v.majorVersion).\(v.minorVersion)"
        if v.patchVersion > 0 {
            text += ".\(v.patchVersion)"
        }
        let build = sysctlString("kern.osversion")
        return build.isEmpty ? text : "\(text) (\(build))"
    }

    /// The lines "Copy version information" puts on the clipboard, for a
    /// bug report.
    static var summary: String {
        return "Portolan \(versionText)\n\(system) · \(architecture)\n"
    }

    private static var translated: Bool {
        var value: Int32 = 0
        var size = MemoryLayout<Int32>.size
        return sysctlbyname("sysctl.proc_translated", &value, &size, nil, 0) == 0 && value == 1
    }

    private static func sysctlString(_ name: String) -> String {
        var size = 0
        guard sysctlbyname(name, nil, &size, nil, 0) == 0, size > 0 else {
            return ""
        }
        var buffer = [CChar](repeating: 0, count: size)
        guard sysctlbyname(name, &buffer, &size, nil, 0) == 0 else {
            return ""
        }
        return String(cString: buffer)
    }
}

/// The colors of the app icon: a night-blue sea, cream and gold.
enum AboutPalette {
    static let seaTop = color(0x1F5C9E)
    static let seaBottom = color(0x0A1836)
    static let glow = color(0x2C77C4)
    static let cream = color(0xF3E4C6)
    static let gold = color(0xF7C75A)
    static let sky = color(0xA5E1FF)

    /// Symbols and links in the body: the sea's blue, lighter in dark mode.
    static let tint = Color(nsColor: NSColor(name: nil) { appearance in
        let dark = appearance.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
        return nsColor(dark ? 0x6FB1F0 : 0x1F5C9E)
    })

    private static func nsColor(_ hex: Int) -> NSColor {
        let r = CGFloat((hex >> 16) & 0xFF) / 255
        let g = CGFloat((hex >> 8) & 0xFF) / 255
        let b = CGFloat(hex & 0xFF) / 255
        return NSColor(srgbRed: r, green: g, blue: b, alpha: 1)
    }

    private static func color(_ hex: Int) -> Color {
        return Color(nsColor: nsColor(hex))
    }
}

// MARK: - Window content

@MainActor
struct AboutView: View {
    @EnvironmentObject var updater: Updater

    var body: some View {
        VStack(spacing: 0) {
            AboutHeader()
            VStack(spacing: 14) {
                AboutFeatures()
                Divider()
                AboutUpdateRow()
                Divider()
                AboutLinks()
                AboutFooter()
            }
            .padding(.horizontal, 28)
            .padding(.top, 18)
            .padding(.bottom, 16)
        }
        .frame(width: 640)
        .ignoresSafeArea(.container, edges: .top)
        .background(closeOnEscape)
    }

    /// Esc closes the window, as it does the system's About boxes.
    private var closeOnEscape: some View {
        Button("") {
            AboutWindow.close()
        }
        .keyboardShortcut(.cancelAction)
        .opacity(0)
        .frame(width: 0, height: 0)
        .accessibilityHidden(true)
    }
}

/// The night-blue header with the icon, the name and the version.
@MainActor
private struct AboutHeader: View {
    static let iconTop: CGFloat = 30
    static let iconSize: CGFloat = 96

    @State private var copied = false

    var body: some View {
        VStack(spacing: 0) {
            Image(nsImage: NSApp.applicationIconImage)
                .resizable()
                .interpolation(.high)
                .frame(width: AboutHeader.iconSize, height: AboutHeader.iconSize)
                .shadow(color: .black.opacity(0.35), radius: 14, x: 0, y: 8)
                .accessibilityHidden(true)
            Text(verbatim: "Portolan")
                .font(.system(size: 28, weight: .bold, design: .rounded))
                .foregroundColor(.white)
                .padding(.top, 6)
            Text(verbatim: "SFTP · FTP · FTPS · SSH · RDP")
                .font(.system(size: 12, weight: .medium))
                .tracking(1.2)
                .foregroundColor(AboutPalette.cream.opacity(0.85))
                .padding(.top, 3)
            versionBadge
                .padding(.top, 12)
        }
        .padding(.top, AboutHeader.iconTop)
        .padding(.bottom, 20)
        .frame(maxWidth: .infinity)
        .background(AboutBackdrop(center: AboutHeader.iconTop + AboutHeader.iconSize / 2))
    }

    private var versionBadge: some View {
        HStack(spacing: 8) {
            Text(L("Sürüm %@", AboutInfo.versionText))
            Text(verbatim: "·")
                .foregroundColor(.white.opacity(0.5))
            Text(verbatim: AboutInfo.architecture)
            Button {
                copyVersion()
            } label: {
                Image(systemName: copied ? "checkmark" : "doc.on.doc")
                    .font(.system(size: 11, weight: .semibold))
                    .frame(width: 14, height: 14)
            }
            .buttonStyle(.plain)
            .help(L("Sürüm bilgilerini kopyala"))
            .accessibilityLabel(L("Sürüm bilgilerini kopyala"))
        }
        .font(.system(size: 12, weight: .medium))
        .foregroundColor(.white.opacity(0.92))
        .padding(.horizontal, 14)
        .padding(.vertical, 6)
        .background(Capsule().fill(Color.white.opacity(0.12)))
        .overlay(Capsule().stroke(Color.white.opacity(0.2), lineWidth: 0.5))
    }

    private func copyVersion() {
        let board = NSPasteboard.general
        board.clearContents()
        board.setString(AboutInfo.summary, forType: .string)
        copied = true
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 1_500_000_000)
            copied = false
        }
    }
}

/// The sea of the icon: a gradient with a glow, and the rhumb lines and
/// compass rings of a portolan chart running out from the icon.
private struct AboutBackdrop: View {
    /// Height of the icon's middle, where the lines start.
    let center: CGFloat

    var body: some View {
        ZStack {
            LinearGradient(colors: [AboutPalette.seaTop, AboutPalette.seaBottom],
                           startPoint: .top, endPoint: .bottom)
            Canvas { context, size in
                AboutBackdrop.draw(in: &context, size: size, centerY: center, iconRadius: AboutHeader.iconSize / 2)
            }
            // A thin light line where the sea meets the window.
            VStack {
                Spacer()
                Rectangle()
                    .fill(Color.white.opacity(0.12))
                    .frame(height: 1)
            }
        }
        .accessibilityHidden(true)
    }

    /// The point at `radius` from `middle` in the direction of wind `index`
    /// of `count`, clockwise from north.
    nonisolated private static func point(_ middle: CGPoint, _ radius: CGFloat, _ index: Int, of count: Int) -> CGPoint {
        let turn: CGFloat = CGFloat(index) / CGFloat(count)
        let angle: CGFloat = 2 * CGFloat.pi * turn - CGFloat.pi / 2
        let x: CGFloat = middle.x + radius * cos(angle)
        let y: CGFloat = middle.y + radius * sin(angle)
        return CGPoint(x: x, y: y)
    }

    nonisolated private static func draw(in context: inout GraphicsContext, size: CGSize, centerY: CGFloat,
                                         iconRadius: CGFloat) {
        let middle = CGPoint(x: size.width / 2, y: centerY)

        // The glow around the icon.
        let glowRect = CGRect(x: middle.x - 220, y: middle.y - 170, width: 440, height: 340)
        let glow = Gradient(colors: [AboutPalette.glow.opacity(0.55), Color.clear])
        let glowShading = GraphicsContext.Shading.radialGradient(glow, center: middle, startRadius: 0, endRadius: 210)
        context.fill(Path(ellipseIn: glowRect), with: glowShading)

        // 32 rhumb lines: main winds in cream, half winds in gold, the
        // rest faint.
        let farX: CGFloat = max(middle.x, size.width - middle.x)
        let farY: CGFloat = max(middle.y, size.height - middle.y)
        let reach: CGFloat = (farX * farX + farY * farY).squareRoot()
        for i in 0..<32 {
            var ray = Path()
            ray.move(to: middle)
            ray.addLine(to: point(middle, reach, i, of: 32))
            var color: Color = AboutPalette.sky.opacity(0.07)
            var width: CGFloat = 0.6
            if i % 4 == 0 {
                color = AboutPalette.cream.opacity(0.16)
                width = 1
            } else if i % 2 == 0 {
                color = AboutPalette.gold.opacity(0.10)
                width = 0.7
            }
            context.stroke(ray, with: .color(color), lineWidth: width)
        }

        // Compass rings.
        let radii: [CGFloat] = [84, 140, 230]
        for radius in radii {
            let ring = CGRect(x: middle.x - radius, y: middle.y - radius, width: radius * 2, height: radius * 2)
            context.stroke(Path(ellipseIn: ring), with: .color(AboutPalette.cream.opacity(0.08)), lineWidth: 0.8)
        }

        // Harbours on the middle ring, those beside the icon only: lower
        // down they would stand next to the text like bullets.
        for i in 0..<16 {
            let p = point(middle, 140, i, of: 16)
            if p.y > middle.y + iconRadius + 4 {
                continue
            }
            let dot = CGRect(x: p.x - 2, y: p.y - 2, width: 4, height: 4)
            context.fill(Path(ellipseIn: dot), with: .color(AboutPalette.gold.opacity(0.45)))
        }
    }
}

/// What the app does, in six cells.
private struct AboutFeatures: View {
    private struct Feature {
        let symbol: String
        let title: String
        let detail: String
    }

    private var features: [Feature] {
        return [
            Feature(symbol: "arrow.up.arrow.down", title: L("Dosya aktarımı"),
                    detail: L("SFTP, FTP ve FTPS; aktarım kuyruğu ve sürükle bırak")),
            Feature(symbol: "terminal", title: L("SSH terminali"),
                    detail: L("Ayrı bir bağlantıda ya da açık oturumun içinde")),
            Feature(symbol: "display", title: L("Uzak Masaüstü"),
                    detail: L("RDP ile Windows'a bağlanın; NLA ve ortak pano")),
            Feature(symbol: "arrow.triangle.2.circlepath", title: L("Klasör eşitleme"),
                    detail: L("Yerel değişiklikler sunucuya kendiliğinden gider")),
            Feature(symbol: "square.and.pencil", title: L("Uzak dosya düzenleme"),
                    detail: L("Kodlama ve satır sonları korunur")),
            Feature(symbol: "lock.shield", title: L("Anahtar Zinciri"),
                    detail: L("Parolalar Anahtar Zinciri'nde; isteğe bağlı ana parola")),
        ]
    }

    var body: some View {
        let list = features
        Grid(alignment: .topLeading, horizontalSpacing: 22, verticalSpacing: 14) {
            ForEach(0..<(list.count / 2), id: \.self) { row in
                GridRow {
                    cell(list[row * 2])
                    cell(list[row * 2 + 1])
                }
            }
        }
    }

    private func cell(_ f: Feature) -> some View {
        HStack(alignment: .top, spacing: 10) {
            Image(systemName: f.symbol)
                .font(.system(size: 14, weight: .semibold))
                .foregroundColor(AboutPalette.tint)
                .frame(width: 30, height: 30)
                .background(RoundedRectangle(cornerRadius: 7).fill(AboutPalette.tint.opacity(0.13)))
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(f.title)
                    .font(.system(size: 12.5, weight: .semibold))
                Text(f.detail)
                    .font(.system(size: 11))
                    .foregroundColor(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Spacer(minLength: 0)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// The state of the updates, with the button that fits it.
@MainActor
private struct AboutUpdateRow: View {
    @EnvironmentObject var updater: Updater

    var body: some View {
        HStack(spacing: 12) {
            icon
                .frame(width: 30, height: 30)
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: title)
                    .font(.system(size: 12.5, weight: .semibold))
                if let detail = detail {
                    Text(verbatim: detail)
                        .font(.system(size: 11))
                        .foregroundColor(.secondary)
                        .lineLimit(2)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            Spacer(minLength: 8)
            button
        }
    }

    @ViewBuilder
    private var icon: some View {
        switch updater.phase {
        case .checking:
            ProgressView()
                .controlSize(.small)
        case .upToDate:
            symbol("checkmark.seal.fill", .green)
        case .available, .downloading, .ready, .installing:
            symbol("arrow.down.circle.fill", AboutPalette.tint)
        case .failed:
            symbol("exclamationmark.triangle.fill", .orange)
        case .idle:
            symbol("arrow.triangle.2.circlepath", .secondary)
        }
    }

    private func symbol(_ name: String, _ color: Color) -> some View {
        Image(systemName: name)
            .font(.system(size: 20))
            .foregroundColor(color)
            .accessibilityHidden(true)
    }

    private var latest: String { updater.info?.latestVersion ?? "" }

    private var title: String {
        switch updater.phase {
        case .idle:
            return L("Güncellemeler")
        case .checking:
            return L("Güncellemeler denetleniyor…")
        case .upToDate:
            return L("Portolan güncel")
        case .available, .downloading:
            return L("Portolan %@ yayımlandı", latest)
        case .ready:
            return L("Güncelleme hazır")
        case .installing:
            return L("Güncelleme kuruluyor…")
        case .failed:
            return L("Güncelleme yapılamadı")
        }
    }

    private var detail: String? {
        switch updater.phase {
        case .available, .downloading, .ready, .installing:
            return L("Kullandığınız sürüm: %@", AboutInfo.version)
        case .failed(let text):
            return text
        case .idle, .upToDate, .checking:
            var parts: [String] = []
            if let last = updater.lastCheck {
                let formatter = RelativeDateTimeFormatter()
                formatter.unitsStyle = .full
                parts.append(L("Son denetim: %@", formatter.localizedString(for: last, relativeTo: Date())))
            } else if updater.phase == .idle {
                parts.append(L("Henüz denetlenmedi"))
            }
            if !updater.automaticChecks {
                parts.append(L("Otomatik denetim kapalı"))
            }
            return parts.isEmpty ? nil : parts.joined(separator: " · ")
        }
    }

    @ViewBuilder
    private var button: some View {
        switch updater.phase {
        case .available:
            Button(L("Güncelle")) {
                UpdateWindow.show()
                updater.download()
            }
            .keyboardShortcut(.defaultAction)
        case .downloading, .ready, .installing:
            Button(L("Göster")) {
                UpdateWindow.show()
            }
        case .checking:
            Button(L("Güncellemeleri denetle…")) {}
                .disabled(true)
        case .idle, .upToDate, .failed:
            Button(L("Güncellemeleri denetle…")) {
                updater.checkNow()
            }
        }
    }
}

/// Website, source code, release notes, issues and licenses.
@MainActor
private struct AboutLinks: View {
    var body: some View {
        HStack(spacing: 4) {
            AboutLink(symbol: "globe", title: L("Web sitesi"), help: AboutInfo.website.absoluteString) {
                NSWorkspace.shared.open(AboutInfo.website)
            }
            AboutLink(symbol: "chevron.left.forwardslash.chevron.right", title: L("Kaynak kodu"),
                      help: AboutInfo.repository.absoluteString) {
                NSWorkspace.shared.open(AboutInfo.repository)
            }
            AboutLink(symbol: "sparkles", title: L("Yenilikler"), help: L("Bu sürümün notları")) {
                NSWorkspace.shared.open(AboutInfo.releaseNotes)
            }
            AboutLink(symbol: "exclamationmark.bubble", title: L("Sorun bildir"),
                      help: L("GitHub'da bir sorun kaydı açar")) {
                NSWorkspace.shared.open(AboutInfo.newIssue)
            }
            AboutLink(symbol: "doc.text", title: L("Lisanslar"),
                      help: L("Portolan'ın ve içerdiği açık kaynak yazılımların lisansları")) {
                LicensesWindow.show()
            }
        }
    }
}

private struct AboutLink: View {
    let symbol: String
    let title: String
    let help: String
    let action: () -> Void

    @State private var hovering = false

    var body: some View {
        Button(action: action) {
            VStack(spacing: 6) {
                Image(systemName: symbol)
                    .font(.system(size: 17, weight: .medium))
                    .foregroundColor(AboutPalette.tint)
                    .frame(height: 20)
                Text(title)
                    .font(.system(size: 11))
                    .foregroundColor(.primary)
                    .multilineTextAlignment(.center)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 6)
            .contentShape(Rectangle())
        }
        .buttonStyle(AboutLinkStyle(hovering: hovering))
        .onHover { hovering = $0 }
        .help(help)
    }
}

private struct AboutLinkStyle: ButtonStyle {
    let hovering: Bool

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .background(
                RoundedRectangle(cornerRadius: 8)
                    .fill(Color.primary.opacity(configuration.isPressed ? 0.12 : (hovering ? 0.06 : 0)))
            )
    }
}

/// Copyright, license and where the name comes from.
@MainActor
private struct AboutFooter: View {
    private var license: String { L("Apache 2.0 lisansı ve Commons Clause koşuluyla dağıtılır.") }

    var body: some View {
        VStack(spacing: 3) {
            // On one line where it fits.
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 5) {
                    Text(verbatim: AboutInfo.copyright)
                    Text(verbatim: "·")
                    Text(license)
                }
                .fixedSize()
                VStack(spacing: 3) {
                    Text(verbatim: AboutInfo.copyright)
                    Text(license)
                }
            }
            Text(L("Adını, Orta Çağ denizcilerinin limandan limana yol bulmak için kullandığı portolan haritalarından alır."))
                .italic()
                .padding(.top, 2)
        }
        .font(.system(size: 11))
        .foregroundColor(.secondary)
        .multilineTextAlignment(.center)
        .fixedSize(horizontal: false, vertical: true)
        .frame(maxWidth: .infinity)
    }
}
