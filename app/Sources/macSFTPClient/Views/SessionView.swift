// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// The detail of an open session: both file panes above, transfers, sync
/// and log below.
@MainActor
struct SessionView: View {
    @ObservedObject var session: SessionModel
    @FocusState var focus: PaneSide?

    var body: some View {
        VStack(spacing: 0) {
            SessionStatusBanner(session: session)
            VSplitView {
                HSplitView {
                    FilePaneView(pane: session.local, session: session, focus: $focus)
                        .frame(minWidth: 340, maxWidth: .infinity, maxHeight: .infinity)
                    FilePaneView(pane: session.remote, session: session, focus: $focus)
                        .frame(minWidth: 340, maxWidth: .infinity, maxHeight: .infinity)
                }
                .frame(minHeight: 260, maxHeight: .infinity)
                BottomPanel(session: session)
                    .frame(minHeight: 150, idealHeight: 230, maxHeight: .infinity)
            }
        }
        .navigationTitle(Text(verbatim: session.title))
        .navigationSubtitle(Text(verbatim: session.subtitle))
        .onChange(of: focus) { newValue in
            session.focusedPane = newValue
        }
    }
}

/// A line above the panes while the session is not connected.
@MainActor
struct SessionStatusBanner: View {
    @ObservedObject var session: SessionModel

    var body: some View {
        if !session.isConnected {
            VStack(spacing: 0) {
                HStack(spacing: 10) {
                    if session.connecting || session.state.state == SessionStateKind.reconnecting {
                        ProgressView()
                            .controlSize(.small)
                    } else {
                        Image(systemName: session.failedMessage != nil ? "exclamationmark.triangle.fill" : "bolt.slash")
                            .foregroundColor(session.failedMessage != nil ? .red : .secondary)
                    }
                    VStack(alignment: .leading, spacing: 2) {
                        Text(verbatim: session.statusText)
                            .lineLimit(2)
                        if !session.state.message.isEmpty && session.failedMessage == nil {
                            Text(verbatim: session.state.message)
                                .font(.caption)
                                .foregroundColor(.secondary)
                                .lineLimit(2)
                        }
                    }
                    Spacer()
                    if !session.connecting {
                        Button(L("Yeniden bağlan")) {
                            Task { await session.reconnect() }
                        }
                    }
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 8)
                .background(Color.orange.opacity(session.failedMessage != nil ? 0.16 : 0.08))
                Divider()
            }
        }
    }
}

/// Transfers, sync and log, chosen with a segmented control.
@MainActor
struct BottomPanel: View {
    @ObservedObject var session: SessionModel

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Picker(L("Alt bölüm"), selection: $session.bottomTab) {
                    Text(transfersTitle).tag(BottomTab.transfers)
                    Text(syncTitle).tag(BottomTab.sync)
                    Text(L("Günlük")).tag(BottomTab.log)
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .fixedSize()
                Spacer()
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            Divider()
            bottomContent
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }

    private var transfersTitle: String {
        let active = session.activeTransferCount
        return active > 0 ? L("Aktarımlar (%ld)", active) : L("Aktarımlar")
    }

    private var syncTitle: String {
        let running = session.runningRuleCount
        return running > 0 ? L("Eşitleme (%ld etkin)", running) : L("Eşitleme")
    }

    @ViewBuilder
    private var bottomContent: some View {
        switch session.bottomTab {
        case .transfers:
            TransfersView(session: session)
        case .sync:
            SyncView(session: session)
        case .log:
            LogView(session: session)
        }
    }
}
