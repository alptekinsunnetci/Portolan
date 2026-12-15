// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// Shown instead of the main content while the saved connections are
/// encrypted with the master password and not unlocked yet.
@MainActor
struct UnlockView: View {
    @EnvironmentObject var model: AppModel
    @State var password = ""
    @State var errorText: String? = nil
    @State var busy = false
    @FocusState var fieldFocused: Bool

    var body: some View {
        VStack(spacing: 14) {
            Image(systemName: "lock.fill")
                .font(.system(size: 50))
                .foregroundColor(.secondary)
            Text(L("Kilitli"))
                .font(.title)
            Text(L("Kayıtlı bağlantılar ana parolayla şifrelenmiş."))
                .foregroundColor(.secondary)
            Text(L("Devam etmek için ana parolayı girin:"))
            SecureField(L("Ana parola"), text: $password)
                .textFieldStyle(.roundedBorder)
                .frame(width: 300)
                .focused($fieldFocused)
                .onSubmit {
                    unlock()
                }
            if let errorText = errorText {
                Text(verbatim: errorText)
                    .foregroundColor(.red)
            }
            HStack(spacing: 12) {
                Button(L("Parolamı unuttum…")) {
                    Task { await model.resetLockedStore() }
                }
                .disabled(busy)
                Button(L("Kilidi aç")) {
                    unlock()
                }
                .keyboardShortcut(.defaultAction)
                .disabled(busy || password.isEmpty)
            }
            if busy {
                ProgressView()
                    .controlSize(.small)
            }
        }
        .padding(40)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .onAppear {
            fieldFocused = true
        }
    }

    private func unlock() {
        guard !busy, !password.isEmpty else {
            return
        }
        busy = true
        errorText = nil
        let typed = password
        Task {
            let problem = await model.unlock(password: typed)
            busy = false
            if let problem = problem {
                errorText = problem
                password = ""
                fieldFocused = true
            }
        }
    }
}
