// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// A prompt from the core: host key, certificate or keyboard-interactive.
@MainActor
struct PromptSheet: View {
    @EnvironmentObject var model: AppModel
    let prompt: Prompt

    var body: some View {
        if prompt.kind == PromptKind.keyboardInteractive {
            KeyboardInteractiveSheet(prompt: prompt)
        } else {
            TrustPromptSheet(prompt: prompt)
        }
    }
}

/// Unknown or changed host key, untrusted or changed certificate.
@MainActor
struct TrustPromptSheet: View {
    @EnvironmentObject var model: AppModel
    let prompt: Prompt

    private var sessionTitle: String {
        return model.session(coreID: prompt.sessionID)?.title ?? ""
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .top, spacing: 14) {
                Image(systemName: prompt.dangerous ? "exclamationmark.triangle.fill" : "checkmark.shield")
                    .font(.system(size: 36))
                    .foregroundColor(prompt.dangerous ? .red : .accentColor)
                VStack(alignment: .leading, spacing: 4) {
                    Text(verbatim: prompt.title)
                        .font(.headline)
                    if !sessionTitle.isEmpty {
                        Text(verbatim: sessionTitle)
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                    }
                }
            }
            ScrollView {
                Text(verbatim: prompt.message)
                    .font(.system(size: 12, design: .monospaced))
                    .textSelection(.enabled)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(10)
            }
            .frame(minHeight: 180, maxHeight: 340)
            .background(Color(nsColor: .textBackgroundColor))
            .overlay {
                RoundedRectangle(cornerRadius: 4)
                    .stroke(prompt.dangerous ? Color.red.opacity(0.6) : Color.secondary.opacity(0.3), lineWidth: 1)
            }
            buttons
        }
        .padding(20)
        .frame(width: 600)
    }

    @ViewBuilder
    private var buttons: some View {
        HStack {
            Spacer()
            if prompt.dangerous {
                Button(L("Yine de güven ve kaydet")) {
                    model.answerPrompt(prompt, accept: true)
                }
                Button(L("Reddet")) {
                    model.answerPrompt(prompt, accept: false)
                }
                .keyboardShortcut(.defaultAction)
            } else {
                Button(L("Reddet")) {
                    model.answerPrompt(prompt, accept: false)
                }
                .keyboardShortcut(.cancelAction)
                Button(L("Güven ve kaydet")) {
                    model.answerPrompt(prompt, accept: true)
                }
                .keyboardShortcut(.defaultAction)
            }
        }
    }
}

/// One-time codes and other questions asked by the server.
@MainActor
struct KeyboardInteractiveSheet: View {
    @EnvironmentObject var model: AppModel
    let prompt: Prompt
    @State var answers: [String]
    @FocusState var focusedIndex: Int?

    init(prompt: Prompt) {
        self.prompt = prompt
        _answers = State(initialValue: Array(repeating: "", count: prompt.questions.count))
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .top, spacing: 14) {
                Image(systemName: "key.fill")
                    .font(.system(size: 30))
                    .foregroundColor(.accentColor)
                VStack(alignment: .leading, spacing: 4) {
                    Text(verbatim: prompt.title)
                        .font(.headline)
                    if !prompt.message.isEmpty {
                        Text(verbatim: prompt.message)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    if !prompt.instruction.isEmpty {
                        Text(verbatim: prompt.instruction)
                            .foregroundColor(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
            ForEach(Array(prompt.questions.enumerated()), id: \.offset) { item in
                QuestionField(question: item.element, text: answerBinding(item.offset))
                    .focused($focusedIndex, equals: item.offset)
            }
            HStack {
                Spacer()
                Button(L("İptal")) {
                    model.answerPrompt(prompt, accept: false)
                }
                .keyboardShortcut(.cancelAction)
                Button(L("Gönder")) {
                    model.answerPrompt(prompt, accept: true, answers: answers)
                }
                .keyboardShortcut(.defaultAction)
            }
        }
        .padding(20)
        .frame(width: 460)
        .onAppear {
            if !prompt.questions.isEmpty {
                focusedIndex = 0
            }
        }
    }

    private func answerBinding(_ index: Int) -> Binding<String> {
        return Binding<String>(
            get: { index < answers.count ? answers[index] : "" },
            set: { value in
                if index < answers.count {
                    answers[index] = value
                }
            }
        )
    }
}

@MainActor
struct QuestionField: View {
    let question: Question
    @Binding var text: String

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(verbatim: question.text)
            if question.echo {
                TextField(question.text, text: $text)
                    .textFieldStyle(.roundedBorder)
                    .labelsHidden()
            } else {
                SecureField(question.text, text: $text)
                    .textFieldStyle(.roundedBorder)
                    .labelsHidden()
            }
        }
    }
}

/// Asks for a password or a key passphrase while connecting.
@MainActor
struct CredentialSheet: View {
    @EnvironmentObject var model: AppModel
    let request: CredentialRequest
    @State var secret = ""
    @State var save: Bool
    @FocusState var fieldFocused: Bool

    init(request: CredentialRequest) {
        self.request = request
        _save = State(initialValue: request.defaultSave)
    }

    private var sheetID: String { AppSheet.credential(request).id }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .top, spacing: 14) {
                Image(systemName: request.kind == .password ? "lock.fill" : "key.fill")
                    .font(.system(size: 30))
                    .foregroundColor(.accentColor)
                VStack(alignment: .leading, spacing: 4) {
                    Text(verbatim: request.title)
                        .font(.headline)
                    Text(verbatim: request.message)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            if !request.errorText.isEmpty {
                Text(verbatim: request.errorText)
                    .foregroundColor(.red)
                    .fixedSize(horizontal: false, vertical: true)
            }
            SecureField(request.kind == .password ? L("Parola") : L("Anahtar parolası"), text: $secret)
                .textFieldStyle(.roundedBorder)
                .focused($fieldFocused)
            Toggle(request.kind == .password ? L("Parolayı Anahtar Zinciri'ne kaydet") : L("Anahtar parolasını Anahtar Zinciri'ne kaydet"),
                   isOn: $save)
            HStack {
                Spacer()
                Button(L("İptal")) {
                    model.finishSheet(sheetID)
                    request.completion(nil)
                }
                .keyboardShortcut(.cancelAction)
                Button(L("Bağlan")) {
                    model.finishSheet(sheetID)
                    request.completion((secret, save))
                }
                .keyboardShortcut(.defaultAction)
                .disabled(request.kind == .password && secret.isEmpty)
            }
        }
        .padding(20)
        .frame(width: 440)
        .onAppear {
            fieldFocused = true
        }
    }
}
