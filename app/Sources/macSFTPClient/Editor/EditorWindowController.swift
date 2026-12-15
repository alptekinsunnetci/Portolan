// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// A window editing one remote text file. Text goes to and from the core
/// with "\n" line breaks; the core keeps the encoding and line endings.
@MainActor
final class EditorWindowController: NSWindowController, NSWindowDelegate, NSTextViewDelegate {
    let docID: String
    let path: String
    weak var session: SessionModel?
    weak var manager: EditorManager?
    let state = EditorState()

    private let textView: NSTextView
    private let scrollView: NSScrollView
    /// Encoding the document was read with (for plain reloads).
    private var loadedEncoding: String
    /// Increases with every edit; used to know whether a save covered all edits.
    private var changeCount = 0
    private var savedChangeCount = 0
    private var forceClose = false
    private var closing = false

    init(doc: EditorDoc, session: SessionModel, manager: EditorManager, encodings: [EncodingInfo]) {
        self.docID = doc.docID
        self.path = doc.path
        self.session = session
        self.manager = manager
        self.loadedEncoding = doc.encoding

        let window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 920, height: 660),
                              styleMask: [.titled, .closable, .miniaturizable, .resizable],
                              backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.minSize = NSSize(width: 520, height: 300)
        window.tabbingMode = .disallowed

        let scroll = NSScrollView(frame: NSRect(x: 0, y: 0, width: 920, height: 600))
        scroll.hasVerticalScroller = true
        scroll.hasHorizontalScroller = true
        scroll.autohidesScrollers = true
        scroll.borderType = .noBorder
        scroll.drawsBackground = true
        self.scrollView = scroll

        let tv = NSTextView(frame: NSRect(origin: .zero, size: scroll.contentSize))
        self.textView = tv

        super.init(window: window)

        state.encodings = encodings
        configureTextView()
        buildContent(in: window)
        window.delegate = self
        apply(doc)
        updateTitle()
    }

    required init?(coder: NSCoder) {
        fatalError("EditorWindowController is created in code only")
    }

    // MARK: - Setup

    private func configureTextView() {
        let tv = textView
        tv.isRichText = false
        tv.importsGraphics = false
        tv.allowsUndo = true
        tv.usesFindBar = true
        tv.isIncrementalSearchingEnabled = true
        tv.isAutomaticQuoteSubstitutionEnabled = false
        tv.isAutomaticDashSubstitutionEnabled = false
        tv.isAutomaticTextReplacementEnabled = false
        tv.isAutomaticSpellingCorrectionEnabled = false
        tv.isContinuousSpellCheckingEnabled = false
        tv.isGrammarCheckingEnabled = false
        tv.isAutomaticLinkDetectionEnabled = false
        tv.isAutomaticDataDetectionEnabled = false
        tv.isAutomaticTextCompletionEnabled = false
        tv.smartInsertDeleteEnabled = false
        tv.usesFontPanel = false
        tv.font = NSFont.monospacedSystemFont(ofSize: 12, weight: .regular)
        tv.textColor = NSColor.textColor
        tv.backgroundColor = NSColor.textBackgroundColor
        tv.insertionPointColor = NSColor.textColor
        tv.textContainerInset = NSSize(width: 4, height: 4)
        tv.minSize = NSSize(width: 0, height: scrollView.contentSize.height)
        tv.maxSize = NSSize(width: CGFloat.greatestFiniteMagnitude, height: CGFloat.greatestFiniteMagnitude)
        tv.isVerticallyResizable = true
        tv.layoutManager?.allowsNonContiguousLayout = true
        tv.delegate = self
        scrollView.documentView = tv
        applyWrap(state.wrapLines)
    }

    private func buildContent(in window: NSWindow) {
        let actions = EditorActions(
            save: { [weak self] in self?.saveCommand() },
            reload: { [weak self] in self?.reloadCommand() },
            chooseEncoding: { [weak self] id in self?.encodingChosen(id) },
            chooseEOL: { [weak self] eol in self?.eolChosen(eol) },
            setWrap: { [weak self] wrap in self?.wrapChosen(wrap) }
        )
        let top = NSHostingView(rootView: EditorTopBar(state: state, actions: actions))
        let bottom = NSHostingView(rootView: EditorStatusBar(state: state))
        let topLine = NSBox()
        topLine.boxType = .separator
        let bottomLine = NSBox()
        bottomLine.boxType = .separator

        let container = NSView(frame: NSRect(x: 0, y: 0, width: 920, height: 660))
        for view in [top, topLine, scrollView, bottomLine, bottom] as [NSView] {
            view.translatesAutoresizingMaskIntoConstraints = false
            container.addSubview(view)
        }
        NSLayoutConstraint.activate([
            top.topAnchor.constraint(equalTo: container.topAnchor),
            top.leadingAnchor.constraint(equalTo: container.leadingAnchor),
            top.trailingAnchor.constraint(equalTo: container.trailingAnchor),
            top.heightAnchor.constraint(equalToConstant: 38),

            topLine.topAnchor.constraint(equalTo: top.bottomAnchor),
            topLine.leadingAnchor.constraint(equalTo: container.leadingAnchor),
            topLine.trailingAnchor.constraint(equalTo: container.trailingAnchor),
            topLine.heightAnchor.constraint(equalToConstant: 1),

            scrollView.topAnchor.constraint(equalTo: topLine.bottomAnchor),
            scrollView.leadingAnchor.constraint(equalTo: container.leadingAnchor),
            scrollView.trailingAnchor.constraint(equalTo: container.trailingAnchor),

            bottomLine.topAnchor.constraint(equalTo: scrollView.bottomAnchor),
            bottomLine.leadingAnchor.constraint(equalTo: container.leadingAnchor),
            bottomLine.trailingAnchor.constraint(equalTo: container.trailingAnchor),
            bottomLine.heightAnchor.constraint(equalToConstant: 1),

            bottom.topAnchor.constraint(equalTo: bottomLine.bottomAnchor),
            bottom.leadingAnchor.constraint(equalTo: container.leadingAnchor),
            bottom.trailingAnchor.constraint(equalTo: container.trailingAnchor),
            bottom.bottomAnchor.constraint(equalTo: container.bottomAnchor),
            bottom.heightAnchor.constraint(equalToConstant: 24),
        ])
        window.contentView = container
        window.initialFirstResponder = textView
    }

    private func applyWrap(_ wrap: Bool) {
        let tv = textView
        guard let container = tv.textContainer else {
            return
        }
        if wrap {
            scrollView.hasHorizontalScroller = false
            tv.isHorizontallyResizable = false
            tv.autoresizingMask = [.width]
            let width = scrollView.contentSize.width
            container.containerSize = NSSize(width: width, height: CGFloat.greatestFiniteMagnitude)
            container.widthTracksTextView = true
            tv.setFrameSize(NSSize(width: width, height: tv.frame.height))
        } else {
            scrollView.hasHorizontalScroller = true
            tv.isHorizontallyResizable = true
            tv.autoresizingMask = [.width, .height]
            container.widthTracksTextView = false
            container.containerSize = NSSize(width: CGFloat.greatestFiniteMagnitude, height: CGFloat.greatestFiniteMagnitude)
        }
        tv.needsLayout = true
        tv.needsDisplay = true
    }

    // MARK: - Document

    private func apply(_ doc: EditorDoc) {
        loadedEncoding = doc.encoding
        state.name = doc.name
        state.path = doc.path
        state.encoding = doc.encoding
        state.encodingLabel = doc.encodingLabel
        state.eol = doc.eol
        state.mixedEOL = doc.mixedEOL
        state.lossless = doc.lossless
        textView.string = doc.text
        textView.font = NSFont.monospacedSystemFont(ofSize: 12, weight: .regular)
        textView.undoManager?.removeAllActions()
        textView.setSelectedRange(NSRange(location: 0, length: 0))
        textView.scrollRangeToVisible(NSRange(location: 0, length: 0))
        changeCount = 0
        savedChangeCount = 0
        setDirty(false)
        updatePosition()
        if doc.mixedEOL {
            state.status = L("Dosyada karışık satır sonları var; kaydederken tümü %@ olacak.", EditorState.eolName(doc.eol))
        } else if !doc.lossless {
            state.status = L("Dikkat: dosya bu kodlamayla birebir okunamadı. Kaydetmeden önce doğru kodlamayla yeniden açın.")
        } else {
            state.status = ""
        }
    }

    private func setDirty(_ dirty: Bool) {
        state.dirty = dirty
        window?.isDocumentEdited = dirty
    }

    var isDirty: Bool { state.dirty }

    func updateTitle() {
        let sessionTitle = session?.title ?? ""
        let name = state.name.isEmpty ? path : state.name
        window?.title = sessionTitle.isEmpty ? name : name + " — " + sessionTitle
        window?.subtitle = path
    }

    /// The text with "\n" line breaks only.
    private func currentText() -> String {
        let s = textView.string
        if !s.contains("\r") {
            return s
        }
        return s.replacingOccurrences(of: "\r\n", with: "\n").replacingOccurrences(of: "\r", with: "\n")
    }

    // MARK: - NSTextViewDelegate

    func textDidChange(_ notification: Notification) {
        changeCount += 1
        if !state.dirty {
            setDirty(true)
        }
    }

    func textViewDidChangeSelection(_ notification: Notification) {
        updatePosition()
    }

    private func updatePosition() {
        guard let storage = textView.textStorage else {
            return
        }
        let ns = storage.mutableString
        let location = textView.selectedRange().location
        let pos = EditorWindowController.lineColumn(in: ns, location: location)
        if state.line != pos.0 {
            state.line = pos.0
        }
        if state.column != pos.1 {
            state.column = pos.1
        }
    }

    /// 1-based line and column of a UTF-16 location.
    static func lineColumn(in ns: NSString, location: Int) -> (Int, Int) {
        let end = min(max(location, 0), ns.length)
        var line = 1
        var lastNewline = -1
        let chunk = 65536
        var buffer = [unichar](repeating: 0, count: chunk)
        var pos = 0
        while pos < end {
            let len = min(chunk, end - pos)
            buffer.withUnsafeMutableBufferPointer { bp in
                if let base = bp.baseAddress {
                    ns.getCharacters(base, range: NSRange(location: pos, length: len))
                }
            }
            var i = 0
            while i < len {
                if buffer[i] == 10 {
                    line += 1
                    lastNewline = pos + i
                }
                i += 1
            }
            pos += len
        }
        return (line, end - lastNewline)
    }

    // MARK: - Commands

    @objc func saveDocument(_ sender: Any?) {
        saveCommand()
    }

    func saveCommand() {
        Task { _ = await self.save(force: false) }
    }

    func reloadCommand() {
        Task { await self.reload(encoding: self.loadedEncoding, askIfDirty: true) }
    }

    func wrapChosen(_ wrap: Bool) {
        state.wrapLines = wrap
        UserDefaults.standard.set(wrap, forKey: "editorWrapLines")
        applyWrap(wrap)
    }

    func eolChosen(_ eol: String) {
        guard eol != state.eol else {
            return
        }
        state.eol = eol
        state.status = L("Kaydedince satır sonları %@ olacak.", EditorState.eolName(eol))
        setDirty(true)
    }

    func encodingChosen(_ id: String) {
        guard id != state.encoding else {
            return
        }
        let label = state.encodingChoices.first(where: { info in info.id == id })?.label ?? id
        Task { await self.askEncodingChange(id: id, label: label) }
    }

    private func askEncodingChange(id: String, label: String) async {
        let alert = NSAlert()
        alert.alertStyle = .informational
        alert.messageText = L("Kodlama: %@", label)
        alert.informativeText = L("Dosya sunucudan bu kodlamayla yeniden yüklensin mi, yoksa kaydederken bu kodlama mı kullanılsın?")
        alert.addButton(withTitle: L("Bu kodlamayla yeniden yükle"))
        alert.addButton(withTitle: L("Kaydederken kullan"))
        let cancel = alert.addButton(withTitle: L("İptal"))
        Dialogs.makeCancel(cancel)
        let response = await Dialogs.run(alert, window: window)
        switch response {
        case .alertFirstButtonReturn:
            await reload(encoding: id, askIfDirty: true)
        case .alertSecondButtonReturn:
            state.encoding = id
            state.encodingLabel = label
            state.status = L("Kaydedince dosya %@ olarak yazılacak.", label)
            setDirty(true)
        default:
            break
        }
    }

    // MARK: - Reload and save

    func reload(encoding: String?, askIfDirty: Bool) async {
        guard !state.busy else {
            return
        }
        if askIfDirty && state.dirty {
            let ok = await Dialogs.confirm(title: L("Yeniden yükle"),
                                           message: L("Kaydedilmemiş değişiklikler kaybolacak. Dosya sunucudan yeniden yüklensin mi?"),
                                           confirm: L("Yeniden yükle"), destructive: true, window: window)
            guard ok else {
                return
            }
        }
        state.busy = true
        state.status = L("Yükleniyor…")
        do {
            let doc: EditorDoc = try await Core.shared.call("editor.reload", EditorReloadParams(docID: docID, encoding: encoding))
            state.busy = false
            apply(doc)
        } catch let error as CoreError where error.code == .notConnected {
            state.busy = false
            state.status = L("Sunucu bağlantısı yok.")
            Dialogs.show(L("Yeniden yükle"), error.message, window: window)
        } catch {
            state.busy = false
            state.status = ""
            Dialogs.show(L("Yeniden yükle"), L("%@ açılamadı:\n%@", state.name, error.localizedDescription), window: window)
        }
    }

    /// Saves the document. Returns true when saved.
    func save(force: Bool) async -> Bool {
        guard !state.busy else {
            return false
        }
        state.busy = true
        state.status = L("Kaydediliyor…")
        let snapshot = changeCount
        let params = EditorSaveParams(docID: docID, text: currentText(), encoding: state.encoding,
                                      eol: state.eol, force: force ? true : nil)
        do {
            let saved: EditorSaved = try await Core.shared.call("editor.save", params)
            state.busy = false
            if !saved.encodingLabel.isEmpty {
                state.encodingLabel = saved.encodingLabel
            }
            loadedEncoding = state.encoding
            state.mixedEOL = false
            state.lossless = true
            savedChangeCount = snapshot
            setDirty(changeCount != snapshot)
            state.status = L("Kaydedildi: %@", state.name)
            session?.appendLocalLog(L("Kaydedildi: %@", path))
            return true
        } catch let error as CoreError {
            state.busy = false
            state.status = L("Kaydedilemedi.")
            return await handleSaveError(error)
        } catch {
            state.busy = false
            state.status = L("Kaydedilemedi.")
            Dialogs.show(L("Kaydedilemedi"), error.localizedDescription, window: window)
            return false
        }
    }

    private func handleSaveError(_ error: CoreError) async -> Bool {
        switch error.code {
        case .conflict:
            let ok = await Dialogs.confirm(title: L("Dosya sunucuda değişmiş"),
                                           message: L("%@ siz açtıktan sonra sunucuda değiştirilmiş.\n\nÜzerine yazılırsa o değişiklikler kaybolur. Yine de kaydedilsin mi?", state.name),
                                           confirm: L("Üzerine yaz"), destructive: true, window: window)
            if ok {
                return await save(force: true)
            }
            state.status = L("Kaydetme iptal edildi.")
            return false
        case .unencodable:
            var detail = error.message
            if error.line > 0 {
                detail += "\n\n" + L("Satır %ld, Sütun %ld: %@", error.line, error.column, error.char)
                selectPosition(line: error.line, column: error.column)
            }
            let alert = NSAlert()
            alert.alertStyle = .warning
            alert.messageText = L("Bu karakter seçilen kodlamada yok")
            alert.informativeText = detail + "\n\n" + L("Dosyayı UTF-8 olarak kaydedebilir ya da karakteri değiştirebilirsiniz.")
            alert.addButton(withTitle: L("UTF-8 olarak kaydet"))
            let cancel = alert.addButton(withTitle: L("İptal"))
            Dialogs.makeCancel(cancel)
            let response = await Dialogs.run(alert, window: window)
            if response == .alertFirstButtonReturn {
                let utf8 = state.encodings.first(where: { info in info.id.lowercased() == "utf-8" || info.id.lowercased() == "utf8" })
                state.encoding = utf8?.id ?? "utf-8"
                state.encodingLabel = utf8?.label ?? "UTF-8"
                return await save(force: false)
            }
            return false
        case .notConnected:
            Dialogs.show(L("Kaydedilemedi"),
                         L("Sunucu bağlantısı yok. Oturum yeniden bağlandığında tekrar kaydedin; değişiklikleriniz bu pencerede duruyor."),
                         window: window)
            return false
        default:
            Dialogs.show(L("Kaydedilemedi"),
                         L("%@ kaydedilemedi:\n%@\n\nDeğişiklikleriniz bu pencerede duruyor; yeniden deneyebilirsiniz.", state.name, error.message),
                         window: window)
            return false
        }
    }

    /// Moves the cursor to a 1-based line and column.
    private func selectPosition(line: Int, column: Int) {
        guard let storage = textView.textStorage else {
            return
        }
        let ns = storage.mutableString
        var currentLine = 1
        var index = 0
        let length = ns.length
        while currentLine < line && index < length {
            let range = ns.lineRange(for: NSRange(location: index, length: 0))
            index = NSMaxRange(range)
            currentLine += 1
        }
        let target = min(index + max(column - 1, 0), length)
        textView.setSelectedRange(NSRange(location: target, length: 0))
        textView.scrollRangeToVisible(NSRange(location: target, length: 0))
    }

    // MARK: - Closing

    /// Asks Save / Don't save / Cancel when there are unsaved changes.
    /// Returns true when the window may close.
    func askToSave() async -> Bool {
        guard state.dirty else {
            return true
        }
        window?.makeKeyAndOrderFront(nil)
        let alert = NSAlert()
        alert.alertStyle = .warning
        alert.messageText = L("%@ dosyasındaki değişiklikler sunucuya kaydedilsin mi?", state.name)
        alert.informativeText = L("Kaydetmezseniz değişiklikleriniz kaybolur.")
        alert.addButton(withTitle: L("Kaydet"))
        let cancel = alert.addButton(withTitle: L("İptal"))
        Dialogs.makeCancel(cancel)
        let dontSave = alert.addButton(withTitle: L("Kaydetme"))
        dontSave.hasDestructiveAction = true
        let response = await Dialogs.run(alert, window: window)
        switch response {
        case .alertFirstButtonReturn:
            return await save(force: false)
        case .alertThirdButtonReturn:
            return true
        default:
            return false
        }
    }

    /// Closes without asking (the caller already asked).
    func forceCloseWindow() {
        forceClose = true
        window?.close()
    }

    func windowShouldClose(_ sender: NSWindow) -> Bool {
        if forceClose || !state.dirty {
            return true
        }
        if state.busy {
            Dialogs.show(L("Kaydediliyor…"), L("Lütfen kaydetmenin bitmesini bekleyin."), window: window)
            return false
        }
        guard !closing else {
            return false
        }
        closing = true
        Task {
            let ok = await self.askToSave()
            self.closing = false
            if ok {
                self.forceCloseWindow()
            }
        }
        return false
    }

    func windowWillClose(_ notification: Notification) {
        let id = docID
        Task {
            do {
                try await Core.shared.send("editor.close", DocParams(docID: id))
            } catch {
                // The session may already be closed.
            }
        }
        manager?.editorDidClose(self)
    }

    func windowDidBecomeKey(_ notification: Notification) {
        manager?.editorKeyChanged(true)
    }

    func windowDidResignKey(_ notification: Notification) {
        manager?.editorKeyChanged(false)
    }
}
