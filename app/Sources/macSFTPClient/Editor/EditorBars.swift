// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import SwiftUI

/// Observable state of one editor window, shown by the SwiftUI bars.
@MainActor
final class EditorState: ObservableObject {
    @Published var name = ""
    @Published var path = ""
    /// Encoding ID used for saving.
    @Published var encoding = "utf-8"
    @Published var encodingLabel = ""
    @Published var eol = EOL.lf
    @Published var mixedEOL = false
    @Published var lossless = true
    @Published var line = 1
    @Published var column = 1
    @Published var dirty = false
    @Published var busy = false
    @Published var status = ""
    @Published var wrapLines: Bool = UserDefaults.standard.object(forKey: "editorWrapLines") as? Bool ?? true
    @Published var encodings: [EncodingInfo] = []

    /// Encodings for the picker; always contains the current one.
    var encodingChoices: [EncodingInfo] {
        if encodings.contains(where: { info in info.id == encoding }) {
            return encodings
        }
        let label = encodingLabel.isEmpty ? encoding : encodingLabel
        return [EncodingInfo(id: encoding, label: label)] + encodings
    }

    static func eolName(_ eol: String) -> String {
        switch eol {
        case EOL.crlf: return L("CRLF (Windows)")
        case EOL.cr: return L("Eski Mac (CR)")
        default: return L("LF (Unix, macOS)")
        }
    }
}

/// Actions of the editor window used by the bars.
struct EditorActions {
    var save: () -> Void
    var reload: () -> Void
    var chooseEncoding: (String) -> Void
    var chooseEOL: (String) -> Void
    var setWrap: (Bool) -> Void
}

/// The bar above the text.
@MainActor
struct EditorTopBar: View {
    @ObservedObject var state: EditorState
    let actions: EditorActions

    var body: some View {
        HStack(spacing: 10) {
            Button(action: actions.save) {
                Label(L("Kaydet"), systemImage: "square.and.arrow.down")
            }
            .disabled(state.busy)
            .help(L("Değişiklikleri sunucuya kaydet (⌘S)"))

            Button(action: actions.reload) {
                Label(L("Yeniden yükle"), systemImage: "arrow.clockwise")
            }
            .disabled(state.busy)
            .help(L("Dosyayı sunucudan yeniden yükle"))

            if state.busy {
                ProgressView()
                    .controlSize(.small)
            }

            Spacer(minLength: 8)

            EncodingPicker(state: state, choose: actions.chooseEncoding)
            EOLPicker(state: state, choose: actions.chooseEOL)

            Toggle(L("Satırları kaydır"), isOn: Binding(get: { state.wrapLines },
                                                        set: { value in actions.setWrap(value) }))
                .toggleStyle(.checkbox)
                .help(L("Uzun satırları pencere genişliğinde kaydır"))
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 6)
        .frame(height: 38)
    }
}

@MainActor
struct EncodingPicker: View {
    @ObservedObject var state: EditorState
    let choose: (String) -> Void

    var body: some View {
        Picker(L("Kodlama"), selection: Binding(get: { state.encoding },
                                                 set: { value in choose(value) })) {
            ForEach(state.encodingChoices) { info in
                Text(verbatim: info.label).tag(info.id)
            }
        }
        .frame(maxWidth: 260)
        .disabled(state.busy)
        .help(L("Dosyanın kodlaması"))
    }
}

@MainActor
struct EOLPicker: View {
    @ObservedObject var state: EditorState
    let choose: (String) -> Void

    var body: some View {
        Picker(L("Satır sonu"), selection: Binding(get: { state.eol },
                                                   set: { value in choose(value) })) {
            Text(verbatim: "LF").tag(EOL.lf)
            Text(verbatim: "CRLF").tag(EOL.crlf)
            Text(verbatim: "CR").tag(EOL.cr)
        }
        .frame(maxWidth: 170)
        .disabled(state.busy)
        .help(L("Kaydederken kullanılacak satır sonu"))
    }
}

/// The status bar below the text.
@MainActor
struct EditorStatusBar: View {
    @ObservedObject var state: EditorState

    var body: some View {
        HStack(spacing: 12) {
            Text(verbatim: L("Satır %ld, Sütun %ld", state.line, state.column))
                .monospacedDigit()
            Divider().frame(height: 14)
            Text(verbatim: state.encodingLabel.isEmpty ? state.encoding : state.encodingLabel)
            Divider().frame(height: 14)
            Text(verbatim: EditorState.eolName(state.eol))
            if state.mixedEOL {
                Label(L("Karışık satır sonları"), systemImage: "exclamationmark.triangle")
                    .foregroundColor(.orange)
                    .help(L("Dosyada karışık satır sonları var; kaydederken tümü %@ olacak.", EditorState.eolName(state.eol)))
            }
            if !state.lossless {
                Label(L("Birebir okunamadı"), systemImage: "exclamationmark.triangle.fill")
                    .foregroundColor(.red)
                    .help(L("Dikkat: dosya bu kodlamayla birebir okunamadı. Kaydetmeden önce doğru kodlamayla yeniden açın."))
            }
            Spacer(minLength: 8)
            Text(verbatim: state.status)
                .lineLimit(1)
                .truncationMode(.middle)
                .foregroundColor(.secondary)
        }
        .font(.system(size: 11))
        .padding(.horizontal, 10)
        .frame(height: 24)
    }
}
