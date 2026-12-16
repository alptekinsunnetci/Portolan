// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// Shows the desktop view of a model. The view belongs to the model, so it
/// is moved into this container rather than created here.
struct RDPHostView: NSViewRepresentable {
    let model: RDPModel

    func makeNSView(context: Context) -> RDPContainerView {
        let container = RDPContainerView()
        container.host(model.view)
        return container
    }

    func updateNSView(_ container: RDPContainerView, context: Context) {
        container.host(model.view)
    }
}

@MainActor
final class RDPContainerView: NSView {
    override init(frame: NSRect) {
        super.init(frame: frame)
        wantsLayer = true
        layer?.backgroundColor = NSColor.black.cgColor
    }

    required init?(coder: NSCoder) {
        super.init(coder: coder)
        wantsLayer = true
        layer?.backgroundColor = NSColor.black.cgColor
    }

    func host(_ view: RDPDisplayView) {
        guard view.superview !== self else {
            return
        }
        for old in subviews {
            old.removeFromSuperview()
        }
        view.removeFromSuperview()
        view.frame = bounds
        view.autoresizingMask = [.width, .height]
        addSubview(view)
        view.takeKeyboard()
    }

    override func layout() {
        super.layout()
        subviews.first?.frame = bounds
    }
}

/// The detail of a Remote Desktop session: the desktop, with a slim bar
/// above it for the keys a Mac keyboard cannot send.
@MainActor
struct RDPSessionView: View {
    @ObservedObject var session: SessionModel
    @ObservedObject var rdp: RDPModel

    var body: some View {
        VStack(spacing: 0) {
            RDPBar(session: session, rdp: rdp)
            Divider()
            ZStack(alignment: .top) {
                RDPHostView(model: rdp)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                // Over the desktop rather than above it, so the desktop view
                // keeps its size (the size the server is asked for).
                if !session.isConnected {
                    SessionStatusBanner(session: session)
                        .background(.bar)
                }
            }
        }
        .navigationTitle(Text(verbatim: session.title))
        .navigationSubtitle(Text(verbatim: session.subtitle))
    }
}

@MainActor
struct RDPBar: View {
    @ObservedObject var session: SessionModel
    @ObservedObject var rdp: RDPModel

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: "display")
                .foregroundColor(.secondary)
            Text(verbatim: sizeText)
                .font(.caption)
                .foregroundColor(.secondary)
                .help(L("Uzak masaüstünün boyutu"))
            Spacer()
            if rdp.canRefit {
                Button {
                    Task { await rdp.refit() }
                } label: {
                    Label(L("Pencereye sığdır"), systemImage: "arrow.up.left.and.arrow.down.right")
                }
                .help(L("Masaüstünü bu pencerenin boyutunda yeniden açar (yeniden bağlanır)"))
            }
            Button {
                rdp.windowsKey()
            } label: {
                Label(L("Başlat menüsü"), systemImage: "square.grid.2x2")
            }
            .help(L("Windows tuşu (Command tuşuna tek başına basmak da aynısını yapar)"))
            Button {
                rdp.ctrlAltDel()
            } label: {
                Text(verbatim: "Ctrl+Alt+Del")
            }
            .help(L("Ctrl+Alt+Del gönderir (kilit ekranı, Görev Yöneticisi, parola değiştirme)"))
        }
        .buttonStyle(.borderless)
        .controlSize(.small)
        .disabled(!session.isConnected)
        .padding(.horizontal, 12)
        .padding(.vertical, 5)
    }

    private var sizeText: String {
        let size = rdp.desktopSize
        if size.width > 0 {
            return "\(Int(size.width))×\(Int(size.height))"
        }
        return session.isConnected ? "" : L("Bağlı değil")
    }
}
