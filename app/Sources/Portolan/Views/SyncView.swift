// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// Automatic sync rules of the session's profile.
@MainActor
struct SyncView: View {
    @ObservedObject var session: SessionModel

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Image(systemName: "arrow.triangle.2.circlepath")
                    .foregroundColor(.secondary)
                Text(L("Bilgisayardaki klasörde yapılan değişiklikler sunucudaki klasöre kendiliğinden gönderilir."))
                    .font(.caption)
                    .foregroundColor(.secondary)
                    .lineLimit(2)
                Spacer()
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 5)
            Divider()
            SyncTable(session: session)
            Divider()
            SyncButtons(session: session)
        }
    }
}

@MainActor
struct SyncTable: View {
    @ObservedObject var session: SessionModel

    var body: some View {
        Table(session.syncRules, selection: $session.selectedRule) {
            TableColumn(L("Bilgisayardaki klasör")) { (status: RuleStatus) in
                Text(verbatim: status.rule.localDir)
                    .lineLimit(1)
                    .truncationMode(.head)
                    .help(status.rule.localDir)
            }
            .width(min: 120, ideal: 200)
            TableColumn(L("Sunucudaki klasör")) { (status: RuleStatus) in
                Text(verbatim: status.rule.remoteDir)
                    .lineLimit(1)
                    .truncationMode(.head)
                    .help(status.rule.remoteDir)
            }
            .width(min: 120, ideal: 180)
            TableColumn(L("Durum")) { (status: RuleStatus) in
                RuleStateCell(status: status)
            }
            .width(min: 110, ideal: 170)
            TableColumn(L("Ayrıntı")) { (status: RuleStatus) in
                Text(verbatim: status.detail)
                    .lineLimit(1)
                    .truncationMode(.middle)
                    .help(status.detail)
            }
            .width(min: 100, ideal: 200)
            TableColumn(L("Son eşitleme")) { (status: RuleStatus) in
                Text(verbatim: status.lastSyncText)
                    .monospacedDigit()
            }
            .width(min: 70, ideal: 90)
            TableColumn(L("Gönderilen")) { (status: RuleStatus) in
                Text(verbatim: status.sentText)
            }
            .width(min: 80, ideal: 140)
            TableColumn(L("Silmeler")) { (status: RuleStatus) in
                Text(verbatim: status.deletionsText)
                    .foregroundColor(status.rule.deleteRemote ? .orange : .secondary)
            }
            .width(min: 80, ideal: 140)
        }
        .contextMenu(forSelectionType: String.self, menu: { ids in
            SyncMenu(session: session, ids: ids)
        }, primaryAction: { ids in
            if let id = ids.first, let status = session.syncRules.first(where: { s in s.id == id }) {
                session.editSyncRule(status.rule)
            }
        })
    }
}

@MainActor
struct RuleStateCell: View {
    let status: RuleStatus

    var body: some View {
        HStack(spacing: 6) {
            Circle()
                .fill(color)
                .frame(width: 8, height: 8)
            Text(verbatim: status.stateText)
                .lineLimit(1)
        }
        .help(status.stateText)
    }

    private var color: Color {
        switch status.state {
        case SyncState.idle:
            return .green
        case SyncState.scanning, SyncState.busy:
            return .blue
        case SyncState.waiting:
            return .orange
        case SyncState.error:
            return .red
        default:
            return .gray
        }
    }
}

@MainActor
struct SyncMenu: View {
    @ObservedObject var session: SessionModel
    let ids: Set<String>

    var body: some View {
        if let id = ids.first, let status = session.syncRules.first(where: { s in s.id == id }) {
            if status.running {
                Button(L("Durdur")) {
                    session.syncCommand("sync.stop", status)
                }
            } else {
                Button(L("Başlat")) {
                    session.syncCommand("sync.start", status)
                }
                .disabled(!session.isConnected)
            }
            Button(L("Şimdi eşitle")) {
                session.syncCommand("sync.now", status)
            }
            .disabled(!session.isConnected)
            Divider()
            Button(L("Düzenle…")) {
                session.editSyncRule(status.rule)
            }
            Button(L("Bilgisayardaki klasörü aç")) {
                NSWorkspace.shared.open(URL(fileURLWithPath: status.rule.localDir))
            }
            Divider()
            Button(L("Kaldır…")) {
                Task { await session.removeSyncRule(status) }
            }
        } else {
            Button(L("Kural ekle…")) {
                session.addSyncRule()
            }
        }
    }
}

@MainActor
struct SyncButtons: View {
    @ObservedObject var session: SessionModel

    private var selected: RuleStatus? {
        guard let id = session.selectedRule else {
            return nil
        }
        return session.syncRules.first(where: { s in s.id == id })
    }

    var body: some View {
        let current = selected
        HStack(spacing: 8) {
            Button {
                session.addSyncRule()
            } label: {
                Label(L("Kural ekle…"), systemImage: "plus")
            }
            .help(L("Yeni otomatik eşitleme kuralı"))
            .disabled(!session.existsInCore)

            Button {
                if let s = current {
                    session.editSyncRule(s.rule)
                }
            } label: {
                Label(L("Düzenle…"), systemImage: "pencil")
            }
            .help(L("Seçili kuralı düzenle"))
            .disabled(current == nil)

            Button {
                if let s = current {
                    Task { await session.removeSyncRule(s) }
                }
            } label: {
                Label(L("Kaldır…"), systemImage: "minus")
            }
            .help(L("Seçili kuralı kaldır"))
            .disabled(current == nil)

            Spacer()

            Button {
                if let s = current {
                    session.syncCommand("sync.start", s)
                }
            } label: {
                Label(L("Başlat"), systemImage: "play.fill")
            }
            .help(L("Seçili kuralı başlat"))
            .disabled(current == nil || (current?.running ?? false) || !session.isConnected)

            Button {
                if let s = current {
                    session.syncCommand("sync.stop", s)
                }
            } label: {
                Label(L("Durdur"), systemImage: "stop.fill")
            }
            .help(L("Seçili kuralı durdur"))
            .disabled(current == nil || !(current?.running ?? false))

            Button {
                if let s = current {
                    session.syncCommand("sync.now", s)
                }
            } label: {
                Label(L("Şimdi eşitle"), systemImage: "arrow.triangle.2.circlepath")
            }
            .help(L("İki klasörü baştan karşılaştır ve eksikleri gönder"))
            .disabled(current == nil || !session.isConnected)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 6)
    }
}
