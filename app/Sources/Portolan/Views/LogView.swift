// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// The session log: monospaced, selectable, follows new lines.
@MainActor
struct LogView: View {
    @ObservedObject var session: SessionModel
    @State var autoScroll = true

    var body: some View {
        VStack(spacing: 0) {
            ScrollViewReader { proxy in
                ScrollView([.vertical, .horizontal]) {
                    LazyVStack(alignment: .leading, spacing: 1) {
                        ForEach(session.logLines) { entry in
                            LogLineView(entry: entry)
                                .id(entry.id)
                        }
                    }
                    .padding(8)
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .background(Color(nsColor: .textBackgroundColor))
                .onChange(of: session.logLines.last?.id) { lastID in
                    guard autoScroll, let lastID = lastID else {
                        return
                    }
                    proxy.scrollTo(lastID, anchor: .bottomLeading)
                }
                .onAppear {
                    if let lastID = session.logLines.last?.id {
                        proxy.scrollTo(lastID, anchor: .bottomLeading)
                    }
                }
            }
            Divider()
            HStack(spacing: 8) {
                Toggle(L("Otomatik kaydır"), isOn: $autoScroll)
                    .toggleStyle(.checkbox)
                Spacer()
                Text(L("%ld satır", session.logLines.count))
                    .font(.caption)
                    .foregroundColor(.secondary)
                Button {
                    let pb = NSPasteboard.general
                    pb.clearContents()
                    pb.setString(session.logText(), forType: .string)
                } label: {
                    Label(L("Kopyala"), systemImage: "doc.on.doc")
                }
                .help(L("Günlüğü panoya kopyala"))
                .disabled(session.logLines.isEmpty)
                Button {
                    session.clearLog()
                } label: {
                    Label(L("Temizle"), systemImage: "trash")
                }
                .help(L("Günlüğü temizle"))
                .disabled(session.logLines.isEmpty)
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
        }
    }
}

@MainActor
struct LogLineView: View {
    let entry: LogEntry

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Text(verbatim: entry.time)
                .foregroundColor(.secondary)
            Text(verbatim: entry.text)
                .fixedSize(horizontal: true, vertical: false)
        }
        .font(.system(size: 11, design: .monospaced))
        .textSelection(.enabled)
    }
}
