// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import SwiftUI

/// The file list of a pane: an AppKit table (NSTableView) inside SwiftUI.
///
/// Clicks, double-clicks, ⌘- and ⇧-clicks, right-clicks, Return,
/// type-select and dragging rows all use the table's own handling, so they
/// work wherever the row is clicked. (A SwiftUI Table with a drag gesture
/// on the name did not select or open a row clicked on its name.)
@MainActor
struct FileTable: NSViewRepresentable {
    @ObservedObject var pane: FilePaneModel
    let session: SessionModel
    let showsPermissions: Bool

    func makeCoordinator() -> FileTableController {
        return FileTableController(pane: pane, session: session)
    }

    func makeNSView(context: Context) -> NSScrollView {
        return context.coordinator.makeView()
    }

    func updateNSView(_ view: NSScrollView, context: Context) {
        context.coordinator.update(showsPermissions: showsPermissions)
    }
}

/// Data source, delegate and context menu of one file table.
@MainActor
final class FileTableController: NSObject, NSTableViewDataSource, NSTableViewDelegate, NSMenuDelegate {
    private let pane: FilePaneModel
    private weak var session: SessionModel?
    private var table: PaneTableView?

    /// The rows the table shows, a copy of pane.rows.
    private var rows: [Entry] = []
    private var rowsVersion = -1
    private var shownPath = ""
    /// The selection the table and the pane last agreed on. The pane's
    /// selection is copied to the table only when it differs from this, so
    /// a click in progress is never overwritten with an older selection.
    private var syncedSelection = Set<String>()
    private var applyingSelection = false
    private var fittingColumns = false

    private enum Column: String {
        case name
        case size
        case modified
        case perms
    }

    init(pane: FilePaneModel, session: SessionModel) {
        self.pane = pane
        self.session = session
        super.init()
    }

    // MARK: - View

    func makeView() -> NSScrollView {
        let table = PaneTableView()
        table.style = .inset
        table.usesAlternatingRowBackgroundColors = true
        table.allowsMultipleSelection = true
        table.allowsEmptySelection = true
        table.allowsColumnReordering = false
        table.allowsTypeSelect = true
        table.rowSizeStyle = .custom
        table.rowHeight = 24
        table.intercellSpacing = NSSize(width: 10, height: table.intercellSpacing.height)
        // The name column takes the width the others leave (fitColumns).
        table.columnAutoresizingStyle = .noColumnAutoresizing

        addColumn(table, .name, L("Ad"), width: 260, min: 140, max: 4000, sortKey: "name")
        addColumn(table, .size, L("Boyut"), width: 80, min: 50, max: 140, sortKey: "size")
        addColumn(table, .modified, L("Değiştirilme"), width: 130, min: 90, max: 200, sortKey: "modTime")
        addColumn(table, .perms, L("İzinler"), width: 80, min: 60, max: 120, sortKey: "perms")
        table.sortDescriptors = descriptors(for: pane.sortOrder)

        table.dataSource = self
        table.delegate = self
        table.target = self
        table.doubleAction = #selector(openClickedRow(_:))
        let menu = NSMenu()
        menu.autoenablesItems = false
        menu.delegate = self
        table.menu = menu

        table.setDraggingSourceOperationMask(.copy, forLocal: true)
        table.setDraggingSourceOperationMask(.copy, forLocal: false)
        table.registerForDraggedTypes(pane.isRemote ? [.fileURL] : [DropSupport.remotePathsType])
        table.draggingDestinationFeedbackStyle = .regular

        table.onReturn = { [weak self] in
            self?.openSelection()
        }
        table.onFocusChange = { [weak self] focused in
            self?.focusChanged(focused)
        }

        let scroll = NSScrollView()
        scroll.documentView = table
        scroll.hasVerticalScroller = true
        scroll.hasHorizontalScroller = true
        scroll.autohidesScrollers = true
        scroll.borderType = .noBorder
        scroll.contentView.postsFrameChangedNotifications = true
        NotificationCenter.default.addObserver(self, selector: #selector(clipViewResized(_:)),
                                               name: NSView.frameDidChangeNotification, object: scroll.contentView)
        self.table = table
        return scroll
    }

    @objc private func clipViewResized(_ notification: Notification) {
        fitColumns()
    }

    /// Gives the name column the width the visible columns leave in the
    /// pane, but not less than its minimum (then the table scrolls sideways).
    private func fitColumns() {
        guard let table = table, let clip = table.enclosingScrollView?.contentView,
              let name = table.tableColumn(withIdentifier: NSUserInterfaceItemIdentifier(Column.name.rawValue)),
              let last = table.tableColumns.last(where: { column in !column.isHidden }) else {
            return
        }
        let padding = table.rect(ofColumn: 0).minX
        let used = table.rect(ofColumn: table.column(withIdentifier: last.identifier)).maxX + padding
        let width = min(name.maxWidth, max(name.minWidth, floor(name.width + clip.bounds.width - used)))
        guard abs(width - name.width) >= 1 else {
            return
        }
        fittingColumns = true
        name.width = width
        fittingColumns = false
    }

    /// A column the user made wider or narrower changes the name column.
    func tableViewColumnDidResize(_ notification: Notification) {
        guard !fittingColumns,
              let column = notification.userInfo?["NSTableColumn"] as? NSTableColumn,
              column.identifier.rawValue != Column.name.rawValue else {
            return
        }
        Task { @MainActor [weak self] in
            self?.fitColumns()
        }
    }

    private func addColumn(_ table: NSTableView, _ column: Column, _ title: String,
                           width: CGFloat, min: CGFloat, max: CGFloat, sortKey: String) {
        let c = NSTableColumn(identifier: NSUserInterfaceItemIdentifier(column.rawValue))
        c.title = title
        c.width = width
        c.minWidth = min
        c.maxWidth = max
        c.sortDescriptorPrototype = NSSortDescriptor(key: sortKey, ascending: true)
        if column == .name {
            c.resizingMask = [.autoresizingMask, .userResizingMask]
        } else {
            c.resizingMask = .userResizingMask
        }
        if column == .size {
            c.headerCell.alignment = .right
        }
        table.addTableColumn(c)
    }

    /// Brings the table up to date with the pane (called by SwiftUI).
    func update(showsPermissions: Bool) {
        guard let table = table else {
            return
        }
        let hidePerms = !(pane.isRemote && showsPermissions)
        if let perms = table.tableColumn(withIdentifier: NSUserInterfaceItemIdentifier(Column.perms.rawValue)),
           perms.isHidden != hidePerms {
            perms.isHidden = hidePerms
            fitColumns()
        }
        if pane.rowsVersion != rowsVersion {
            rowsVersion = pane.rowsVersion
            rows = pane.rows
            applyingSelection = true
            table.reloadData()
            applyingSelection = false
            if pane.path != shownPath {
                shownPath = pane.path
                if !rows.isEmpty {
                    table.scrollRowToVisible(0)
                }
            }
            applySelection(pane.selection)
        } else if pane.selection != syncedSelection {
            applySelection(pane.selection)
        }
    }

    private func applySelection(_ ids: Set<String>) {
        guard let table = table else {
            return
        }
        var indexes = IndexSet()
        for (index, entry) in rows.enumerated() where ids.contains(entry.id) {
            indexes.insert(index)
        }
        syncedSelection = ids
        if indexes != table.selectedRowIndexes {
            applyingSelection = true
            table.selectRowIndexes(indexes, byExtendingSelection: false)
            applyingSelection = false
        }
    }

    private var selectedEntries: [Entry] {
        guard let table = table else {
            return []
        }
        return table.selectedRowIndexes.compactMap { index in index < rows.count ? rows[index] : nil }
    }

    /// The rows a click on row acts on: the selection if the row is part of
    /// it, otherwise the row alone. No rows when the click missed the rows.
    private func entries(forClickedRow row: Int) -> [Entry] {
        guard let table = table, row >= 0, row < rows.count else {
            return []
        }
        if table.selectedRowIndexes.contains(row) {
            return selectedEntries
        }
        return [rows[row]]
    }

    // MARK: - Data source and delegate

    func numberOfRows(in tableView: NSTableView) -> Int {
        return rows.count
    }

    func tableView(_ tableView: NSTableView, viewFor tableColumn: NSTableColumn?, row: Int) -> NSView? {
        guard let id = tableColumn?.identifier, let column = Column(rawValue: id.rawValue), row < rows.count else {
            return nil
        }
        let entry = rows[row]
        switch column {
        case .name:
            let cell = tableView.makeView(withIdentifier: id, owner: nil) as? FileNameCellView ?? FileNameCellView(identifier: id)
            cell.show(entry)
            return cell
        case .size:
            let cell = textCell(tableView, id, font: .monospacedDigitSystemFont(ofSize: NSFont.systemFontSize, weight: .regular),
                                alignment: .right)
            cell.textField?.stringValue = entry.sizeText
            return cell
        case .modified:
            let cell = textCell(tableView, id, font: .systemFont(ofSize: NSFont.systemFontSize), alignment: .left)
            cell.textField?.stringValue = entry.timeText
            return cell
        case .perms:
            let cell = textCell(tableView, id, font: .monospacedSystemFont(ofSize: 11, weight: .regular), alignment: .left)
            cell.textField?.stringValue = entry.perms
            return cell
        }
    }

    private func textCell(_ tableView: NSTableView, _ id: NSUserInterfaceItemIdentifier,
                          font: NSFont, alignment: NSTextAlignment) -> NSTableCellView {
        if let cell = tableView.makeView(withIdentifier: id, owner: nil) as? NSTableCellView {
            return cell
        }
        return FileTextCellView(identifier: id, font: font, alignment: alignment)
    }

    func tableViewSelectionIsChanging(_ notification: Notification) {
        selectionChanged()
    }

    func tableViewSelectionDidChange(_ notification: Notification) {
        selectionChanged()
    }

    private func selectionChanged() {
        guard !applyingSelection else {
            return
        }
        let ids = Set(selectedEntries.map { entry in entry.id })
        syncedSelection = ids
        if pane.selection != ids {
            pane.selection = ids
        }
    }

    func tableView(_ tableView: NSTableView, sortDescriptorsDidChange oldDescriptors: [NSSortDescriptor]) {
        guard let first = tableView.sortDescriptors.first, let key = first.key else {
            return
        }
        let order: SortOrder = first.ascending ? .forward : .reverse
        let comparator: KeyPathComparator<Entry>
        switch key {
        case "size":
            comparator = KeyPathComparator(\Entry.size, order: order)
        case "modTime":
            comparator = KeyPathComparator(\Entry.modTime, order: order)
        case "perms":
            comparator = KeyPathComparator(\Entry.perms, order: order)
        default:
            comparator = KeyPathComparator(\Entry.sortName, order: order)
        }
        pane.sortOrder = [comparator]
    }

    private func descriptors(for order: [KeyPathComparator<Entry>]) -> [NSSortDescriptor] {
        guard let first = order.first else {
            return []
        }
        let key: String
        if first.keyPath == (\Entry.size as PartialKeyPath<Entry>) {
            key = "size"
        } else if first.keyPath == (\Entry.modTime as PartialKeyPath<Entry>) {
            key = "modTime"
        } else if first.keyPath == (\Entry.perms as PartialKeyPath<Entry>) {
            key = "perms"
        } else {
            key = "name"
        }
        return [NSSortDescriptor(key: key, ascending: first.order == .forward)]
    }

    func tableView(_ tableView: NSTableView, typeSelectStringFor tableColumn: NSTableColumn?, row: Int) -> String? {
        guard tableColumn?.identifier.rawValue == Column.name.rawValue, row < rows.count else {
            return nil
        }
        return rows[row].name
    }

    // MARK: - Opening

    /// Double-click: opens the clicked row (and the rest of the selection
    /// when it is part of it). Double-clicks on the header or below the
    /// rows do nothing.
    @objc func openClickedRow(_ sender: Any?) {
        guard let table = table else {
            return
        }
        open(entries(forClickedRow: table.clickedRow))
    }

    private func openSelection() {
        open(selectedEntries)
    }

    private func open(_ chosen: [Entry]) {
        guard let session = session, !chosen.isEmpty else {
            return
        }
        session.primaryAction(pane.side, ids: Set(chosen.map { entry in entry.id }))
    }

    /// Menu commands act on the pane whose table has the keyboard focus.
    /// The change is made after the click that moved the focus is handled.
    private func focusChanged(_ focused: Bool) {
        let side = pane.side
        Task { @MainActor [weak self] in
            guard let session = self?.session else {
                return
            }
            if focused {
                session.focusedPane = side
            } else if session.focusedPane == side {
                session.focusedPane = nil
            }
        }
    }

    // MARK: - Context menu

    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()
        guard let table = table, let session = session else {
            return
        }
        let chosen = entries(forClickedRow: table.clickedRow)
        let items = pane.isRemote ? remoteMenuItems(chosen, session) : localMenuItems(chosen, session)
        for item in items {
            menu.addItem(item)
        }
    }

    private func localMenuItems(_ chosen: [Entry], _ session: SessionModel) -> [NSMenuItem] {
        let pane = self.pane
        let single = chosen.count == 1 ? chosen.first : nil
        var items: [NSMenuItem] = []
        if !chosen.isEmpty {
            items.append(ActionMenuItem(L("Sunucuya yükle"), enabled: session.isConnected) {
                session.upload(chosen)
            })
            if let entry = single, entry.isDir {
                items.append(ActionMenuItem(L("Aç")) {
                    pane.load(entry.path)
                })
            }
            items.append(.separator())
            items.append(ActionMenuItem(L("Finder'da göster")) {
                session.revealInFinder(chosen)
            })
            items.append(ActionMenuItem(L("Yolu kopyala")) {
                session.copyPaths(chosen)
            })
            items.append(.separator())
        }
        items.append(ActionMenuItem(L("Yeni klasör…")) {
            Task { await session.newFolder(.local) }
        })
        if let entry = single {
            items.append(ActionMenuItem(L("Yeniden adlandır…")) {
                Task { await session.rename(.local, entry: entry) }
            })
        }
        if !chosen.isEmpty {
            items.append(ActionMenuItem(L("Çöp Sepeti'ne taşı…")) {
                Task { await session.delete(.local, entries: chosen) }
            })
        }
        if let entry = single, entry.isDir {
            items.append(.separator())
            items.append(ActionMenuItem(L("Bu klasörü sunucuyla otomatik eşitle…"), enabled: session.existsInCore) {
                session.addSyncRule(localDir: entry.path, remoteDir: session.remote.path)
            })
        }
        items.append(.separator())
        items.append(ActionMenuItem(L("Yenile")) {
            pane.refresh()
        })
        return items
    }

    private func remoteMenuItems(_ chosen: [Entry], _ session: SessionModel) -> [NSMenuItem] {
        let pane = self.pane
        let connected = session.isConnected
        let single = chosen.count == 1 ? chosen.first : nil
        var items: [NSMenuItem] = []
        if !chosen.isEmpty {
            items.append(ActionMenuItem(L("Bilgisayara indir"), enabled: connected) {
                session.download(chosen)
            })
            if let entry = single, entry.isDir {
                items.append(ActionMenuItem(L("Aç"), enabled: connected) {
                    pane.load(entry.path)
                })
            }
            if let entry = single, !entry.isDir {
                items.append(ActionMenuItem(L("Düzenle"), enabled: connected) {
                    session.edit(entry)
                })
            }
            items.append(.separator())
            items.append(ActionMenuItem(L("Yolu kopyala")) {
                session.copyPaths(chosen)
            })
            items.append(.separator())
        }
        items.append(ActionMenuItem(L("Yeni klasör…"), enabled: connected) {
            Task { await session.newFolder(.remote) }
        })
        if let entry = single {
            items.append(ActionMenuItem(L("Yeniden adlandır…"), enabled: connected) {
                Task { await session.rename(.remote, entry: entry) }
            })
            if session.canChmod {
                items.append(ActionMenuItem(L("İzinler (chmod)…"), enabled: connected) {
                    Task { await session.chmod(entry) }
                })
            }
        }
        if !chosen.isEmpty {
            items.append(ActionMenuItem(L("Sil…"), enabled: connected) {
                Task { await session.delete(.remote, entries: chosen) }
            })
        }
        if let entry = single, entry.isDir {
            items.append(.separator())
            items.append(ActionMenuItem(L("Bilgisayardaki açık klasörü buraya otomatik eşitle…"),
                                        enabled: session.existsInCore) {
                session.addSyncRule(localDir: session.local.path, remoteDir: entry.path)
            })
        }
        items.append(.separator())
        items.append(ActionMenuItem(L("Yenile"), enabled: connected) {
            pane.refresh()
        })
        return items
    }

    // MARK: - Dragging rows out

    /// Local rows are dragged as file URLs (to the remote pane or to
    /// Finder), remote rows as an internal type only the local pane takes.
    /// The table drags the whole selection when the dragged row is in it.
    func tableView(_ tableView: NSTableView, pasteboardWriterForRow row: Int) -> NSPasteboardWriting? {
        guard let session = session, row >= 0, row < rows.count else {
            return nil
        }
        let entry = rows[row]
        if pane.isRemote {
            let item = NSPasteboardItem()
            item.setString(DropSupport.remotePayload(sessionID: session.coreID, paths: [entry.path]),
                           forType: DropSupport.remotePathsType)
            return item
        }
        return NSURL(fileURLWithPath: entry.path)
    }

    // MARK: - Dropping

    /// Files dropped on a folder row go into that folder, anywhere else
    /// into the folder the pane shows.
    func tableView(_ tableView: NSTableView, validateDrop info: NSDraggingInfo, proposedRow row: Int,
                   proposedDropOperation dropOperation: NSTableView.DropOperation) -> NSDragOperation {
        guard session != nil, !pane.path.isEmpty, accepts(info) else {
            return []
        }
        if dropOperation == .on, row >= 0, row < rows.count, rows[row].isDir {
            return .copy
        }
        tableView.setDropRow(-1, dropOperation: .on)
        return .copy
    }

    func tableView(_ tableView: NSTableView, acceptDrop info: NSDraggingInfo, row: Int,
                   dropOperation: NSTableView.DropOperation) -> Bool {
        guard let session = session, accepts(info) else {
            return false
        }
        var target = pane.path
        if dropOperation == .on, row >= 0, row < rows.count, rows[row].isDir {
            target = rows[row].path
        }
        guard !target.isEmpty else {
            return false
        }
        let pasteboard = info.draggingPasteboard
        if pane.isRemote {
            let options: [NSPasteboard.ReadingOptionKey: Any] = [.urlReadingFileURLsOnly: true]
            let urls = pasteboard.readObjects(forClasses: [NSURL.self], options: options) as? [URL] ?? []
            let paths = urls.map { url in url.path }
            guard !paths.isEmpty else {
                return false
            }
            session.uploadFiles(paths, to: target)
            return true
        }
        var paths: [String] = []
        for item in pasteboard.pasteboardItems ?? [] {
            guard let text = item.string(forType: DropSupport.remotePathsType),
                  let payload = DropSupport.parseRemotePayload(text),
                  payload.sessionID == session.coreID else {
                continue
            }
            paths.append(contentsOf: payload.paths)
        }
        guard !paths.isEmpty else {
            return false
        }
        session.downloadPaths(paths, to: target)
        return true
    }

    private func accepts(_ info: NSDraggingInfo) -> Bool {
        let types = info.draggingPasteboard.types ?? []
        return pane.isRemote ? types.contains(.fileURL) : types.contains(DropSupport.remotePathsType)
    }
}

/// The table: Return opens the selection, and it reports when it gains or
/// loses the keyboard focus.
@MainActor
final class PaneTableView: NSTableView {
    var onReturn: (() -> Void)?
    var onFocusChange: ((Bool) -> Void)?

    override func keyDown(with event: NSEvent) {
        let modifiers = event.modifierFlags.intersection(.deviceIndependentFlagsMask)
            .subtracting([.numericPad, .function, .capsLock])
        if modifiers.isEmpty && (event.keyCode == 36 || event.keyCode == 76) {
            onReturn?()
            return
        }
        super.keyDown(with: event)
    }

    override func becomeFirstResponder() -> Bool {
        let accepted = super.becomeFirstResponder()
        if accepted {
            onFocusChange?(true)
        }
        return accepted
    }

    override func resignFirstResponder() -> Bool {
        let accepted = super.resignFirstResponder()
        if accepted {
            onFocusChange?(false)
        }
        return accepted
    }
}

/// Icon and name.
@MainActor
final class FileNameCellView: NSTableCellView {
    private let icon = NSImageView()
    private let label = NSTextField(labelWithString: "")
    private var isFolder = false

    init(identifier: NSUserInterfaceItemIdentifier) {
        super.init(frame: .zero)
        self.identifier = identifier
        icon.translatesAutoresizingMaskIntoConstraints = false
        icon.imageScaling = .scaleProportionallyDown
        label.translatesAutoresizingMaskIntoConstraints = false
        label.lineBreakMode = .byTruncatingMiddle
        label.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        addSubview(icon)
        addSubview(label)
        imageView = icon
        textField = label
        NSLayoutConstraint.activate([
            icon.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 2),
            icon.centerYAnchor.constraint(equalTo: centerYAnchor),
            icon.widthAnchor.constraint(equalToConstant: 16),
            icon.heightAnchor.constraint(equalToConstant: 16),
            label.leadingAnchor.constraint(equalTo: icon.trailingAnchor, constant: 6),
            label.trailingAnchor.constraint(lessThanOrEqualTo: trailingAnchor, constant: -2),
            label.centerYAnchor.constraint(equalTo: centerYAnchor),
        ])
    }

    required init?(coder: NSCoder) {
        fatalError("FileNameCellView is created in code")
    }

    func show(_ entry: Entry) {
        isFolder = entry.isDir
        let symbol: String
        if entry.isDir {
            symbol = entry.isLink ? "folder.badge.questionmark" : "folder.fill"
        } else if entry.isLink {
            symbol = "arrowshape.turn.up.right"
        } else {
            symbol = "doc"
        }
        icon.image = NSImage(systemSymbolName: symbol, accessibilityDescription: nil)
        label.stringValue = entry.name
        label.toolTip = entry.name
        label.textColor = entry.hidden ? .secondaryLabelColor : .labelColor
        updateTint()
    }

    override var backgroundStyle: NSView.BackgroundStyle {
        didSet {
            updateTint()
        }
    }

    /// Folders in the accent color, other icons gray; white on a selected row.
    private func updateTint() {
        if backgroundStyle == .emphasized {
            icon.contentTintColor = .alternateSelectedControlTextColor
        } else {
            icon.contentTintColor = isFolder ? .controlAccentColor : .secondaryLabelColor
        }
    }
}

/// One line of secondary text.
@MainActor
final class FileTextCellView: NSTableCellView {
    init(identifier: NSUserInterfaceItemIdentifier, font: NSFont, alignment: NSTextAlignment) {
        super.init(frame: .zero)
        self.identifier = identifier
        let field = NSTextField(labelWithString: "")
        field.translatesAutoresizingMaskIntoConstraints = false
        field.font = font
        field.alignment = alignment
        field.textColor = .secondaryLabelColor
        field.lineBreakMode = .byTruncatingTail
        field.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        addSubview(field)
        textField = field
        NSLayoutConstraint.activate([
            field.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 2),
            field.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -2),
            field.centerYAnchor.constraint(equalTo: centerYAnchor),
        ])
    }

    required init?(coder: NSCoder) {
        fatalError("FileTextCellView is created in code")
    }
}

/// A menu item that runs a closure.
@MainActor
final class ActionMenuItem: NSMenuItem {
    private let handler: () -> Void

    init(_ title: String, enabled: Bool = true, handler: @escaping () -> Void) {
        self.handler = handler
        super.init(title: title, action: #selector(run), keyEquivalent: "")
        target = self
        isEnabled = enabled
    }

    required init(coder: NSCoder) {
        fatalError("ActionMenuItem is created in code")
    }

    @objc private func run() {
        handler()
    }
}

/// The internal drag type of remote rows (dragged to the local pane).
enum DropSupport {
    static let remotePathsType = NSPasteboard.PasteboardType("net.sunnetci.macSFTPClient.remote-paths")
    static let remoteMarker = "macsftpclient-remote-paths"

    struct RemotePayload {
        var sessionID: String
        var paths: [String]
    }

    static func remotePayload(sessionID: String, paths: [String]) -> String {
        return ([remoteMarker, sessionID] + paths).joined(separator: "\n")
    }

    static func parseRemotePayload(_ text: String) -> RemotePayload? {
        let lines = text.components(separatedBy: "\n")
        guard lines.count >= 3, lines[0] == remoteMarker else {
            return nil
        }
        let paths = lines.dropFirst(2).filter { line in !line.isEmpty }
        return RemotePayload(sessionID: lines[1], paths: Array(paths))
    }
}
