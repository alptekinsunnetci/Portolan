// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// The transfer queue of a session. The list is the latest "transfers"
/// snapshot from the core.
@MainActor
struct TransfersView: View {
    @ObservedObject var session: SessionModel

    var body: some View {
        VStack(spacing: 0) {
            TransfersTable(session: session)
            Divider()
            TransfersButtons(session: session)
        }
    }
}

@MainActor
struct TransfersTable: View {
    @ObservedObject var session: SessionModel

    var body: some View {
        Table(session.transfers, selection: $session.selectedJobs) {
            TableColumn(L("Ad")) { (job: Job) in
                JobNameCell(job: job)
            }
            .width(min: 140, ideal: 240)
            TableColumn(L("Yön")) { (job: Job) in
                Text(job.isUpload ? L("Yükleme") : L("İndirme"))
            }
            .width(min: 60, ideal: 80, max: 110)
            TableColumn(L("İlerleme")) { (job: Job) in
                ProgressView(value: min(max(job.progress, 0), 1))
                    .progressViewStyle(.linear)
            }
            .width(min: 80, ideal: 130, max: 220)
            TableColumn(L("Durum")) { (job: Job) in
                JobStateCell(job: job)
            }
            .width(min: 100, ideal: 180)
            TableColumn(L("Boyut")) { (job: Job) in
                Text(verbatim: job.sizeText)
                    .monospacedDigit()
            }
            .width(min: 80, ideal: 140)
            TableColumn(L("Hız (kalan)")) { (job: Job) in
                Text(verbatim: job.speedText)
                    .monospacedDigit()
            }
            .width(min: 80, ideal: 130)
        }
        .contextMenu(forSelectionType: Int64.self, menu: { ids in
            TransferMenu(session: session, ids: ids)
        })
    }
}

@MainActor
struct JobNameCell: View {
    let job: Job

    var body: some View {
        HStack(spacing: 6) {
            Image(systemName: job.isUpload ? "arrow.up.circle" : "arrow.down.circle")
                .foregroundColor(job.isUpload ? .blue : .green)
            Text(verbatim: job.name)
                .lineLimit(1)
                .truncationMode(.middle)
        }
        .help(job.target)
    }
}

@MainActor
struct JobStateCell: View {
    let job: Job

    var body: some View {
        Text(verbatim: job.stateText)
            .lineLimit(1)
            .foregroundColor(color)
            .help(job.error.isEmpty ? job.stateText : job.error)
    }

    private var color: Color {
        switch job.state {
        case JobState.failed:
            return .red
        case JobState.canceled:
            return .secondary
        case JobState.done:
            return .green
        default:
            return .primary
        }
    }
}

@MainActor
struct TransferMenu: View {
    @ObservedObject var session: SessionModel
    let ids: Set<Int64>

    private var jobs: [Job] {
        return session.transfers.filter { job in ids.contains(job.id) }
    }

    var body: some View {
        let list = jobs
        let active = list.filter { job in job.active }.map { job in job.id }
        let retryable = list.filter { job in job.canRetry }.map { job in job.id }
        Button(L("İptal et")) {
            session.cancelJobs(active)
        }
        .disabled(active.isEmpty)
        Button(L("Tekrar dene")) {
            session.retryJobs(retryable)
        }
        .disabled(retryable.isEmpty)
        if list.count == 1, let job = list.first {
            Divider()
            if !job.isUpload && job.state == JobState.done {
                Button(L("Finder'da göster")) {
                    NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: job.target.isEmpty ? job.local : job.target)])
                }
            }
            Button(L("Hedef yolunu kopyala")) {
                let pb = NSPasteboard.general
                pb.clearContents()
                pb.setString(job.target, forType: .string)
            }
            if !job.error.isEmpty {
                Button(L("Hatayı kopyala")) {
                    let pb = NSPasteboard.general
                    pb.clearContents()
                    pb.setString(job.error, forType: .string)
                }
            }
        }
    }
}

@MainActor
struct TransfersButtons: View {
    @ObservedObject var session: SessionModel

    private var selectedJobs: [Job] {
        return session.transfers.filter { job in session.selectedJobs.contains(job.id) }
    }

    var body: some View {
        let selected = selectedJobs
        let activeSelected = selected.filter { job in job.active }.map { job in job.id }
        let retrySelected = selected.filter { job in job.canRetry }.map { job in job.id }
        let anyActive = session.transfers.contains(where: { job in job.active })
        let anyFinished = session.transfers.contains(where: { job in !job.active })
        HStack(spacing: 8) {
            Button {
                session.cancelJobs(activeSelected)
            } label: {
                Label(L("İptal et"), systemImage: "xmark.circle")
            }
            .help(L("Seçili aktarımları iptal et"))
            .disabled(activeSelected.isEmpty)

            Button {
                session.cancelJobs(nil)
            } label: {
                Label(L("Tümünü iptal et"), systemImage: "stop.circle")
            }
            .disabled(!anyActive)

            Button {
                session.retryJobs(retrySelected)
            } label: {
                Label(L("Tekrar dene"), systemImage: "arrow.clockwise")
            }
            .help(L("Başarısız ya da iptal edilen seçili aktarımları yeniden kuyruğa al"))
            .disabled(retrySelected.isEmpty)

            Spacer()

            Menu {
                Button(L("Bitenleri temizle")) {
                    session.clearFinished(includeFailed: false)
                }
                Button(L("Bitenlerin tümünü temizle (hatalılar dahil)")) {
                    session.clearFinished(includeFailed: true)
                }
            } label: {
                Label(L("Bitenleri temizle"), systemImage: "trash")
            } primaryAction: {
                session.clearFinished(includeFailed: false)
            }
            .help(L("Tamamlanan ve iptal edilen aktarımları listeden kaldır"))
            .fixedSize()
            .disabled(!anyFinished)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 6)
    }
}
