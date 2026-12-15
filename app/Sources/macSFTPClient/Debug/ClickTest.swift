// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

#if DEBUG
import AppKit
import ApplicationServices
import SwiftUI

/// Mouse checks for the file tables (debug builds only), started with
/// MSC_SCREENSHOT_SET=clicks after the screenshot tour has connected to
/// the demo server. The clicks are mouse events posted to the app's own
/// event queue, so AppKit and SwiftUI handle them like clicks made with a
/// mouse. Results go to stderr and to clicks.txt (PASS/FAIL lines).
@MainActor
enum ClickTest {
    private static var lines: [String] = []

    private enum Spot {
        case text   // on the file name
        case blank  // in the name column, right of the name
        case size   // in the size column
    }

    static func run(window: NSWindow, session: SessionModel, outputDir: String) async {
        let local = session.local
        let remote = session.remote
        let remoteHome = remote.path
        let localHome = local.path
        // Files only this Mac has, for the upload checks (no "replace?" question).
        let uploadName = "yeni-sayfa.html"
        let dragName = "surukle.txt"
        for name in [uploadName, dragName] {
            try? "<p>\(name)</p>\n".write(toFile: localHome + "/" + name, atomically: true, encoding: .utf8)
        }
        local.refresh()
        _ = await ScreenshotTour.waitFor(seconds: 5, { local.rows.contains(where: { $0.name == dragName }) ? true : nil })
        guard await ScreenshotTour.waitFor(seconds: 10, { tables(window, session) }) != nil else {
            describeTables(window)
            record(false, "find tables", "no table shows the pane rows")
            save(outputDir)
            return
        }
        describeTables(window)
        ScreenshotTour.log("accessibility permission: \(AXIsProcessTrusted())")

        // Single clicks.
        await reset(remote)
        await click(window, session, .remote, "README.md", .text)
        expectSelection("click on name", remote, ["README.md"])

        await click(window, session, .remote, "config.php", .blank)
        expectSelection("click right of name", remote, ["config.php"])

        await click(window, session, .remote, "robots.txt", .size)
        expectSelection("click in size column", remote, ["robots.txt"])

        await click(window, session, .remote, "README.md", .text, flags: .command)
        expectSelection("command-click on name adds", remote, ["README.md", "robots.txt"])

        await click(window, session, .remote, "README.md", .text, flags: .command)
        expectSelection("command-click on name removes", remote, ["robots.txt"])

        await reset(remote)
        await click(window, session, .remote, "README.md", .text)
        await click(window, session, .remote, "robots.txt", .text, flags: .shift)
        expectSelection("shift-click on name", remote, names(remote, from: "README.md", to: "robots.txt"))

        // Double-clicks on folders open them.
        for (folder, spot, label) in [("assets", Spot.text, "on name"),
                                      ("includes", Spot.blank, "right of name"),
                                      ("uploads", Spot.size, "in size column")] {
            await reset(remote)
            let target = remote.child(folder)
            await click(window, session, .remote, folder, spot, count: 2)
            let opened = await ScreenshotTour.waitFor(seconds: 5, { remote.path == target && !remote.loading ? true : nil }) != nil
            record(opened, "double-click folder " + label, "path \(remote.path), expected \(target)")
            await goBack(remote, to: remoteHome)
        }

        // Return opens the selected folder.
        await reset(remote)
        await click(window, session, .remote, "assets", .text)
        let assets = remote.child("assets")
        pressReturn(window)
        let returned = await ScreenshotTour.waitFor(seconds: 5, { remote.path == assets && !remote.loading ? true : nil }) != nil
        record(returned, "Return opens the selected folder", "path \(remote.path), expected \(assets)")
        await goBack(remote, to: remoteHome)

        // Column headers sort.
        await clickHeader(window, session, .remote, column: 1)
        let bySize = remote.sortOrder.first?.keyPath == (\Entry.size as PartialKeyPath<Entry>)
        record(bySize, "click on the Size header sorts by size", "first rows \(remote.rows.prefix(4).map { $0.name })")
        await clickHeader(window, session, .remote, column: 0)
        let byName = remote.sortOrder.first?.keyPath == (\Entry.sortName as PartialKeyPath<Entry>)
            && remote.sortOrder.first?.order == .forward
        record(byName, "click on the Name header sorts by name", "first rows \(remote.rows.prefix(4).map { $0.name })")

        // Moving between the panes: one click selects in the other pane.
        await reset(local)
        await click(window, session, .local, "README.md", .text)
        expectSelection("click in the other pane", local, ["README.md"])
        record(session.focusedPane == .local, "focus follows the click", "focused pane \(String(describing: session.focusedPane))")
        await click(window, session, .remote, "config.php", .text)
        expectSelection("click back in the first pane", remote, ["config.php"])
        record(session.focusedPane == .remote, "focus follows the click back", "focused pane \(String(describing: session.focusedPane))")

        // Context menus.
        let edit = L("Düzenle")
        let download = L("Bilgisayara indir")
        let newFolder = L("Yeni klasör…")
        await reset(remote)
        await click(window, session, .remote, "README.md", .text)
        await click(window, session, .remote, "config.php", .text, flags: .command)
        var items = await rightClick(window, session, .remote, row: "sitemap.xml")
        record(items.contains(edit) && items.contains(download), "right-click on a row outside the selection",
               "menu \(items)")
        items = await rightClick(window, session, .remote, row: "config.php")
        record(!items.contains(edit) && items.contains(download), "right-click on the selection",
               "menu \(items)")
        expectSelection("right-clicks keep the selection", remote, ["README.md", "config.php"])
        let includes = remote.child("includes")
        remote.load(includes)
        _ = await ScreenshotTour.waitFor(seconds: 5, { remote.path == includes && !remote.loading ? true : nil })
        await ScreenshotTour.pause(0.5)
        items = await rightClick(window, session, .remote, row: nil)
        record(!items.contains(download) && items.contains(newFolder), "right-click below the rows",
               "menu \(items)")
        await goBack(remote, to: remoteHome)

        // Double-clicks on files: a remote text file opens in the editor,
        // a local file is uploaded.
        await reset(remote)
        await click(window, session, .remote, "robots.txt", .text, count: 2)
        let editor = await ScreenshotTour.waitFor(seconds: 8, { ScreenshotTour.editorWindow(besides: window) })
        record(editor != nil, "double-click remote text file opens the editor", editor == nil ? "no editor window" : "editor open")
        if let editor = editor {
            editor.performClose(nil)
            await ScreenshotTour.pause(1)
            window.makeKeyAndOrderFront(nil)
            await ScreenshotTour.pause(0.5)
        }

        await reset(local)
        let before = session.transfers.count
        await click(window, session, .local, uploadName, .text, count: 2)
        let queued = await ScreenshotTour.waitFor(seconds: 8, { session.transfers.count > before ? true : nil }) != nil
        record(queued, "double-click local file uploads it", "transfers \(before) -> \(session.transfers.count)")

        if local.path != localHome {
            local.load(localHome, recordHistory: false)
        }
        await ScreenshotTour.pause(1)
        await ScreenshotTour.capture(window, "clicks")
        save(outputDir)

        // Dragging rows between the panes. A local file dropped on a remote
        // file row goes into the remote folder; a remote file dropped on a
        // local folder row goes into that folder.
        await reset(local)
        await reset(remote)
        await drag(window, session, from: (.local, dragName), to: (.remote, "README.md"))
        let uploaded = await ScreenshotTour.waitFor(seconds: 10, {
            remote.rows.contains(where: { $0.name == dragName }) ? true : nil
        }) != nil
        record(uploaded, "drag a local file to the server pane", "remote rows \(remote.rows.map { $0.name })")

        let downloadedPath = localHome + "/assets/sitemap.xml"
        await drag(window, session, from: (.remote, "sitemap.xml"), to: (.local, "assets"))
        let downloaded = await ScreenshotTour.waitFor(seconds: 10, {
            FileManager.default.fileExists(atPath: downloadedPath) ? true : nil
        }) != nil
        record(downloaded, "drag a server file onto a local folder", downloaded ? downloadedPath : "no " + downloadedPath)
        save(outputDir)
    }

    // MARK: - Tables

    private static func allTables(_ window: NSWindow) -> [NSTableView] {
        guard let root = window.contentView?.superview ?? window.contentView else {
            return []
        }
        var found: [NSTableView] = []
        var stack: [NSView] = [root]
        while let view = stack.popLast() {
            if let table = view as? NSTableView, !table.isHiddenOrHasHiddenAncestor {
                found.append(table)
            }
            stack.append(contentsOf: view.subviews)
        }
        return found
    }

    private static func frameInWindow(_ view: NSView) -> NSRect {
        return view.convert(view.bounds, to: nil)
    }

    /// The local and the remote file table (the tables with a "Modified"
    /// column), left to right, once they show as many rows as the panes.
    private static func tables(_ window: NSWindow, _ session: SessionModel) -> (local: NSTableView, remote: NSTableView)? {
        let candidates = allTables(window)
            .filter { t in t.tableColumns.contains(where: { c in c.title == L("Değiştirilme") }) }
            .sorted { a, b in frameInWindow(a).minX < frameInWindow(b).minX }
        guard let first = candidates.first, let last = candidates.last, first !== last,
              first.numberOfRows == session.local.rows.count,
              last.numberOfRows == session.remote.rows.count else {
            return nil
        }
        return (first, last)
    }

    private static func describeTables(_ window: NSWindow) {
        for t in allTables(window) {
            let columns = t.tableColumns.map { c in "\(c.title)=\(Int(c.width))" }.joined(separator: ", ")
            ScreenshotTour.log("table \(type(of: t)) rows \(t.numberOfRows) frame \(frameInWindow(t)) columns [\(columns)]")
        }
    }

    // MARK: - Mouse

    private static func post(_ type: NSEvent.EventType, _ point: NSPoint, _ window: NSWindow,
                             clicks: Int, flags: NSEvent.ModifierFlags) {
        guard let event = NSEvent.mouseEvent(with: type, location: point, modifierFlags: flags,
                                             timestamp: ProcessInfo.processInfo.systemUptime,
                                             windowNumber: window.windowNumber, context: nil,
                                             eventNumber: 0, clickCount: clicks, pressure: 1) else {
            return
        }
        NSApp.postEvent(event, atStart: false)
    }

    /// A window point in global display coordinates (origin top left).
    private static func globalPoint(_ point: NSPoint, _ window: NSWindow) -> CGPoint {
        let screenPoint = window.convertPoint(toScreen: point)
        let height = NSScreen.screens.first?.frame.height ?? 0
        return CGPoint(x: screenPoint.x, y: height - screenPoint.y)
    }

    /// Moves the pointer too, for code that asks where the mouse is.
    private static func warp(_ point: NSPoint, _ window: NSWindow) {
        CGWarpMouseCursorPosition(globalPoint(point, window))
    }

    private static func point(_ table: NSTableView, row: Int, _ spot: Spot) -> NSPoint {
        let cell: NSRect
        let x: CGFloat
        switch spot {
        case .text:
            cell = table.frameOfCell(atColumn: 0, row: row)
            x = cell.minX + 30
        case .blank:
            cell = table.frameOfCell(atColumn: 0, row: row)
            x = cell.maxX - 8
        case .size:
            cell = table.frameOfCell(atColumn: 1, row: row)
            x = cell.midX
        }
        return table.convert(NSPoint(x: x, y: cell.midY), to: nil)
    }

    private static func click(_ window: NSWindow, _ session: SessionModel, _ side: PaneSide, _ name: String,
                              _ spot: Spot, count: Int = 1, flags: NSEvent.ModifierFlags = []) async {
        let pane = session.pane(side)
        guard let found = tables(window, session),
              let row = pane.rows.firstIndex(where: { $0.name == name }) else {
            record(false, "click \(name)", "row or table not found")
            return
        }
        let table = side == .local ? found.local : found.remote
        table.scrollRowToVisible(row)
        let p = point(table, row: row, spot)
        warp(p, window)
        for n in 1...count {
            post(.leftMouseDown, p, window, clicks: n, flags: flags)
            post(.leftMouseUp, p, window, clicks: n, flags: flags)
        }
        await ScreenshotTour.pause(0.8)
    }

    private static func clickHeader(_ window: NSWindow, _ session: SessionModel, _ side: PaneSide, column: Int) async {
        guard let found = tables(window, session) else {
            record(false, "click header \(column)", "table not found")
            return
        }
        let table = side == .local ? found.local : found.remote
        guard let header = table.headerView else {
            record(false, "click header \(column)", "no header")
            return
        }
        let rect = header.headerRect(ofColumn: column)
        let p = header.convert(NSPoint(x: rect.midX, y: rect.midY), to: nil)
        warp(p, window)
        post(.leftMouseDown, p, window, clicks: 1, flags: [])
        post(.leftMouseUp, p, window, clicks: 1, flags: [])
        await ScreenshotTour.pause(1)
    }

    private static func pressReturn(_ window: NSWindow) {
        for type in [NSEvent.EventType.keyDown, NSEvent.EventType.keyUp] {
            guard let event = NSEvent.keyEvent(with: type, location: .zero, modifierFlags: [],
                                               timestamp: ProcessInfo.processInfo.systemUptime,
                                               windowNumber: window.windowNumber, context: nil,
                                               characters: "\r", charactersIgnoringModifiers: "\r",
                                               isARepeat: false, keyCode: 36) else {
                continue
            }
            NSApp.postEvent(event, atStart: false)
        }
    }

    /// Presses the mouse on a row name, moves it onto a row name of the
    /// other table and releases it there.
    private static func drag(_ window: NSWindow, _ session: SessionModel,
                             from: (PaneSide, String), to: (PaneSide, String)) async {
        guard let found = tables(window, session),
              let fromRow = session.pane(from.0).rows.firstIndex(where: { $0.name == from.1 }),
              let toRow = session.pane(to.0).rows.firstIndex(where: { $0.name == to.1 }) else {
            record(false, "drag \(from.1)", "row or table not found")
            return
        }
        let source = from.0 == .local ? found.local : found.remote
        let destination = to.0 == .local ? found.local : found.remote
        source.scrollRowToVisible(fromRow)
        destination.scrollRowToVisible(toRow)
        let start = point(source, row: fromRow, .text)
        let end = point(destination, row: toRow, .text)
        if AXIsProcessTrusted() {
            await systemDrag(from: globalPoint(start, window), to: globalPoint(end, window))
            return
        }
        // Without the accessibility permission only the app's own queue is
        // reachable; AppKit tracks a drag through the window server, so
        // this does not usually get as far as a drop.
        warp(start, window)
        post(.leftMouseDown, start, window, clicks: 1, flags: [])
        let steps = 12
        for step in 1...steps {
            let t = CGFloat(step) / CGFloat(steps)
            let p = NSPoint(x: start.x + (end.x - start.x) * t, y: start.y + (end.y - start.y) * t)
            post(.leftMouseDragged, p, window, clicks: 1, flags: [])
        }
        warp(end, window)
        post(.leftMouseUp, end, window, clicks: 1, flags: [])
        await ScreenshotTour.pause(2)
    }

    /// A drag made of system mouse events (needs the accessibility
    /// permission), the way a mouse makes it.
    private static func systemDrag(from a: CGPoint, to b: CGPoint) async {
        let source = CGEventSource(stateID: .hidSystemState)
        func send(_ type: CGEventType, _ p: CGPoint) {
            CGEvent(mouseEventSource: source, mouseType: type, mouseCursorPosition: p, mouseButton: .left)?
                .post(tap: .cghidEventTap)
        }
        send(.mouseMoved, a)
        await ScreenshotTour.pause(0.3)
        send(.leftMouseDown, a)
        await ScreenshotTour.pause(0.3)
        let steps = 20
        for step in 1...steps {
            let t = CGFloat(step) / CGFloat(steps)
            send(.leftMouseDragged, CGPoint(x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t))
            await ScreenshotTour.pause(0.04)
        }
        await ScreenshotTour.pause(0.5)
        send(.leftMouseUp, b)
        await ScreenshotTour.pause(2)
    }

    /// Right-clicks a row (or below the rows) and returns the item titles
    /// of the menu that opens; the menu is closed again.
    private static func rightClick(_ window: NSWindow, _ session: SessionModel, _ side: PaneSide,
                                   row name: String?) async -> [String] {
        let pane = session.pane(side)
        guard let found = tables(window, session) else {
            return ["<no table>"]
        }
        let table = side == .local ? found.local : found.remote
        let p: NSPoint
        if let name = name {
            guard let row = pane.rows.firstIndex(where: { $0.name == name }) else {
                return ["<no row \(name)>"]
            }
            table.scrollRowToVisible(row)
            p = point(table, row: row, .text)
        } else {
            let last = table.rect(ofRow: table.numberOfRows - 1)
            let visible = table.visibleRect
            let y = min(last.maxY + 30, visible.maxY - 10)
            p = table.convert(NSPoint(x: visible.minX + 60, y: y), to: nil)
        }
        let spy = MenuSpy()
        spy.start()
        warp(p, window)
        post(.rightMouseDown, p, window, clicks: 1, flags: [])
        await ScreenshotTour.pause(1.5)
        spy.stop()
        return spy.titles ?? ["<no menu>"]
    }

    // MARK: - Checks

    private static func reset(_ pane: FilePaneModel) async {
        pane.selection = []
        await ScreenshotTour.pause(0.5)
    }

    private static func goBack(_ pane: FilePaneModel, to path: String) async {
        if pane.path != path {
            pane.load(path, recordHistory: false)
        }
        _ = await ScreenshotTour.waitFor(seconds: 5, { pane.path == path && !pane.loading ? true : nil })
        await ScreenshotTour.pause(0.5)
    }

    private static func names(_ pane: FilePaneModel, from: String, to: String) -> [String] {
        let all = pane.rows.map { $0.name }
        guard let a = all.firstIndex(of: from), let b = all.firstIndex(of: to) else {
            return []
        }
        return Array(all[min(a, b)...max(a, b)])
    }

    private static func expectSelection(_ name: String, _ pane: FilePaneModel, _ expected: [String]) {
        let got = pane.selectedEntries.map { $0.name }.sorted()
        record(got == expected.sorted(), name, "selection \(got), expected \(expected.sorted())")
    }

    private static func record(_ ok: Bool, _ name: String, _ detail: String) {
        let line = (ok ? "PASS " : "FAIL ") + name + ": " + detail
        lines.append(line)
        ScreenshotTour.log(line)
    }

    private static func save(_ dir: String) {
        let path = (dir as NSString).appendingPathComponent("clicks.txt")
        try? (lines.joined(separator: "\n") + "\n").write(toFile: path, atomically: true, encoding: .utf8)
    }
}

/// Notes the items of the next menu that opens, then closes it.
@MainActor
final class MenuSpy: NSObject {
    private(set) var titles: [String]? = nil
    private var menu: NSMenu? = nil

    func start() {
        NotificationCenter.default.addObserver(self, selector: #selector(menuBegan(_:)),
                                               name: NSMenu.didBeginTrackingNotification, object: nil)
    }

    func stop() {
        NotificationCenter.default.removeObserver(self)
        if titles == nil {
            closeMenu()
        }
    }

    @objc private func menuBegan(_ note: Notification) {
        guard self.menu == nil, let menu = note.object as? NSMenu else {
            return
        }
        self.menu = menu
        // The items are filled in after tracking begins; read them while
        // the menu is open.
        perform(#selector(closeMenu), with: nil, afterDelay: 0.5, inModes: [.common])
    }

    @objc private func closeMenu() {
        guard let menu = menu else {
            return
        }
        titles = menu.items.filter { item in !item.isSeparatorItem }.map { item in item.title }
        menu.cancelTracking()
    }
}
#endif
