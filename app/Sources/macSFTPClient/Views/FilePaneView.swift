// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI
import UniformTypeIdentifiers

/// One file pane: header with the path bar, the file table and the footer.
@MainActor
struct FilePaneView: View {
    @ObservedObject var pane: FilePaneModel
    @ObservedObject var session: SessionModel
    var focus: FocusState<PaneSide?>.Binding
    @State var dropTargeted = false

    var body: some View {
        VStack(spacing: 0) {
            PaneHeader(pane: pane, session: session)
            Divider()
            FileTable(pane: pane, session: session, focus: focus)
                .overlay {
                    dropHighlight
                }
                .onDrop(of: acceptedTypes, isTargeted: $dropTargeted) { providers in
                    handleDrop(providers)
                }
            Divider()
            PaneFooter(pane: pane)
        }
    }

    private var acceptedTypes: [UTType] {
        return pane.isRemote ? [UTType.fileURL] : [UTType.plainText]
    }

    private var dropHighlight: some View {
        RoundedRectangle(cornerRadius: 4)
            .stroke(Color.accentColor, lineWidth: dropTargeted ? 2 : 0)
            .allowsHitTesting(false)
    }

    private func handleDrop(_ providers: [NSItemProvider]) -> Bool {
        if pane.isRemote {
            // Files from Finder or from the local pane: upload.
            let target = pane.path
            let s = session
            DropSupport.loadFileURLs(providers) { urls in
                let paths = urls.filter { url in url.isFileURL }.map { url in url.path }
                if !paths.isEmpty {
                    s.uploadFiles(paths, to: target)
                }
            }
            return true
        }
        // Rows dragged from the remote pane: download.
        let target = pane.path
        let s = session
        DropSupport.loadRemotePayload(providers) { payload in
            guard let payload = payload, payload.sessionID == s.coreID else {
                return
            }
            s.downloadPaths(payload.paths, to: target)
        }
        return true
    }
}

/// Title, navigation buttons and the editable path.
@MainActor
struct PaneHeader: View {
    @ObservedObject var pane: FilePaneModel
    @ObservedObject var session: SessionModel
    @EnvironmentObject var model: AppModel

    var body: some View {
        VStack(spacing: 6) {
            HStack(spacing: 6) {
                Image(systemName: pane.isRemote ? "server.rack" : "desktopcomputer")
                    .foregroundColor(.secondary)
                Text(verbatim: pane.isRemote ? session.title : L("Bu Mac"))
                    .font(.headline)
                    .lineLimit(1)
                if pane.isRemote, let info = session.info, !info.protocolLabel.isEmpty {
                    Text(verbatim: info.protocolLabel)
                        .font(.caption)
                        .foregroundColor(.secondary)
                }
                Spacer()
                if pane.loading {
                    ProgressView()
                        .controlSize(.small)
                }
                actionButtons
            }
            HStack(spacing: 4) {
                Button {
                    pane.goBack()
                } label: {
                    Image(systemName: "chevron.left")
                }
                .help(L("Geri"))
                .disabled(!pane.canGoBack)

                Button {
                    pane.goUp()
                } label: {
                    Image(systemName: "arrow.up")
                }
                .help(L("Üst klasör"))
                .disabled(pane.parent.isEmpty)

                Button {
                    pane.goHome()
                } label: {
                    Image(systemName: "house")
                }
                .help(pane.isRemote ? L("Giriş klasörü") : L("Kullanıcı klasörü"))

                TextField(L("Yol"), text: $pane.pathField)
                    .textFieldStyle(.roundedBorder)
                    .labelsHidden()
                    .font(.system(size: 12, design: .monospaced))
                    .onSubmit {
                        pane.submitPathField()
                    }

                Button {
                    pane.refresh()
                } label: {
                    Image(systemName: "arrow.clockwise")
                }
                .help(L("Yenile (⌘R)"))
            }
            .buttonStyle(.borderless)
            .disabled(pane.isRemote && !session.isConnected)
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 6)
    }

    @ViewBuilder
    private var actionButtons: some View {
        if pane.isRemote {
            Button {
                session.download(session.remote.selectedEntries)
            } label: {
                Label(L("İndir"), systemImage: "arrow.down.circle")
            }
            .help(L("Seçilenleri bilgisayardaki açık klasöre indir"))
            .disabled(!session.isConnected || pane.selection.isEmpty)
        } else {
            Toggle(isOn: $model.showHiddenLocal) {
                Image(systemName: model.showHiddenLocal ? "eye" : "eye.slash")
            }
            .toggleStyle(.button)
            .help(L("Gizli dosyaları göster"))

            Button {
                session.upload(session.local.selectedEntries)
            } label: {
                Label(L("Yükle"), systemImage: "arrow.up.circle")
            }
            .help(L("Seçilenleri sunucudaki açık klasöre yükle"))
            .disabled(!session.isConnected || pane.selection.isEmpty)
        }
        Button {
            let side = pane.side
            Task { await session.newFolder(side) }
        } label: {
            Image(systemName: "folder.badge.plus")
        }
        .help(L("Yeni klasör"))
        .disabled(pane.isRemote && !session.isConnected)
    }
}

/// The summary line from the core.
@MainActor
struct PaneFooter: View {
    @ObservedObject var pane: FilePaneModel

    var body: some View {
        HStack {
            Text(verbatim: pane.summary)
                .lineLimit(1)
            Spacer()
            if pane.selection.count > 0 {
                Text(L("%ld öğe seçili", pane.selection.count))
            }
        }
        .font(.caption)
        .foregroundColor(.secondary)
        .padding(.horizontal, 8)
        .padding(.vertical, 4)
    }
}
