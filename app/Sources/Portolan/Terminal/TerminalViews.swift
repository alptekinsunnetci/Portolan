// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// Shows the TerminalView of a model. The view belongs to the model, so it
/// is moved into this container rather than created here.
struct TerminalHostView: NSViewRepresentable {
    let model: TerminalModel

    func makeNSView(context: Context) -> TerminalContainerView {
        let container = TerminalContainerView()
        container.host(model.view)
        return container
    }

    func updateNSView(_ container: TerminalContainerView, context: Context) {
        container.host(model.view)
    }
}

/// A dark frame around the terminal, so the text does not touch the edges.
final class TerminalContainerView: NSView {
    private static let inset = NSSize(width: 8, height: 6)
    /// The terminal was just put here and takes the keyboard focus as soon
    /// as the container is in a window.
    private var wantsFocus = false

    override init(frame: NSRect) {
        super.init(frame: frame)
        wantsLayer = true
        layer?.backgroundColor = TerminalModel.background.cgColor
    }

    required init?(coder: NSCoder) {
        super.init(coder: coder)
        wantsLayer = true
        layer?.backgroundColor = TerminalModel.background.cgColor
    }

    func host(_ terminal: NSView) {
        guard terminal.superview !== self else {
            return
        }
        for view in subviews {
            view.removeFromSuperview()
        }
        terminal.removeFromSuperview()
        terminal.frame = bounds.insetBy(dx: TerminalContainerView.inset.width, dy: TerminalContainerView.inset.height)
        terminal.autoresizingMask = [.width, .height]
        addSubview(terminal)
        wantsFocus = true
        focusWhenShown()
    }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        focusWhenShown()
    }

    /// SwiftUI creates the container before it adds it to the window, so
    /// the focus is moved once there is a window, after the current update.
    private func focusWhenShown() {
        guard wantsFocus, window != nil else {
            return
        }
        DispatchQueue.main.async { [weak self] in
            guard let self = self, self.wantsFocus,
                  let window = self.window, let terminal = self.subviews.first else {
                return
            }
            self.wantsFocus = false
            window.makeFirstResponder(terminal)
        }
    }

    override func layout() {
        super.layout()
        subviews.first?.frame = bounds.insetBy(dx: TerminalContainerView.inset.width, dy: TerminalContainerView.inset.height)
    }

    override func mouseDown(with event: NSEvent) {
        // A click on the frame focuses the terminal.
        if let terminal = subviews.first {
            window?.makeFirstResponder(terminal)
        }
    }
}

/// A terminal with a bar below it while it starts or after its shell ended.
@MainActor
struct TerminalPane: View {
    @ObservedObject var model: TerminalModel
    @ObservedObject var session: SessionModel
    /// Shown in terminal windows: closes the window.
    var onClose: (() -> Void)? = nil

    var body: some View {
        VStack(spacing: 0) {
            TerminalHostView(model: model)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            if let text = model.endedText {
                Divider()
                HStack(spacing: 10) {
                    Image(systemName: "info.circle")
                        .foregroundColor(.secondary)
                    Text(verbatim: text)
                        .lineLimit(2)
                    Spacer()
                    if session.isConnected {
                        Button(L("Kabuğu yeniden başlat")) {
                            model.restart()
                        }
                        .help(L("Yeni bir kabuk açar (terminalde Return da aynısını yapar)"))
                    } else if !session.connecting {
                        Button(L("Yeniden bağlan")) {
                            Task { await session.reconnect() }
                        }
                    }
                    if let onClose = onClose {
                        Button(L("Kapat")) {
                            onClose()
                        }
                    }
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 8)
                .background(.bar)
            } else if model.phase == .starting {
                Divider()
                HStack(spacing: 8) {
                    ProgressView()
                        .controlSize(.small)
                    Text(L("Terminal açılıyor…"))
                        .foregroundColor(.secondary)
                    Spacer()
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 6)
                .background(.bar)
            }
        }
    }
}

/// The detail of an SSH (terminal) session: its terminals, as tabs when
/// there is more than one.
@MainActor
struct TerminalSessionView: View {
    @ObservedObject var session: SessionModel

    var body: some View {
        VStack(spacing: 0) {
            SessionStatusBanner(session: session)
            if session.terminals.count > 1 {
                TerminalTabBar(session: session)
                Divider()
            }
            if let terminal = session.selectedTerminalModel {
                TerminalPane(model: terminal, session: session)
                    .id(terminal.id)
            } else {
                VStack(spacing: 14) {
                    Image(systemName: "terminal")
                        .font(.system(size: 44, weight: .light))
                        .foregroundColor(.secondary)
                    if session.isConnected {
                        Button(L("Yeni terminal")) {
                            session.newTerminal()
                        }
                        .controlSize(.large)
                    }
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .navigationTitle(Text(verbatim: session.title))
        .navigationSubtitle(Text(verbatim: session.subtitle))
    }
}

@MainActor
struct TerminalTabBar: View {
    @ObservedObject var session: SessionModel

    var body: some View {
        HStack(spacing: 4) {
            ForEach(Array(session.terminals.enumerated()), id: \.element.id) { index, terminal in
                TerminalTab(session: session, terminal: terminal, number: index + 1)
            }
            Button {
                session.newTerminal()
            } label: {
                Image(systemName: "plus")
            }
            .buttonStyle(.borderless)
            .help(L("Yeni terminal"))
            .disabled(!session.isConnected)
            Spacer()
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 4)
    }
}

@MainActor
struct TerminalTab: View {
    @ObservedObject var session: SessionModel
    @ObservedObject var terminal: TerminalModel
    let number: Int

    private var selected: Bool { session.selectedTerminal == terminal.id }

    var body: some View {
        HStack(spacing: 6) {
            Circle()
                .fill(terminal.isRunning ? Color.green : Color.gray)
                .frame(width: 7, height: 7)
            Text(verbatim: "\(number)  \(terminal.title)")
                .lineLimit(1)
            Button {
                session.closeTerminal(terminal)
            } label: {
                Image(systemName: "xmark")
                    .font(.system(size: 9, weight: .bold))
            }
            .buttonStyle(.borderless)
            .help(L("Terminali kapat"))
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 4)
        .background(RoundedRectangle(cornerRadius: 6)
            .fill(selected ? Color.accentColor.opacity(0.22) : Color.secondary.opacity(0.08)))
        .contentShape(Rectangle())
        .onTapGesture {
            session.selectedTerminal = terminal.id
        }
    }
}
