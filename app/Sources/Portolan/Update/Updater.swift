// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import Combine
import SwiftUI

/// Keeps Portolan up to date. The Go core (core/update) does the work:
/// it asks GitHub for the newest release, downloads the disk image, checks
/// its SHA-256, copies the app out of it, checks the copy and swaps it in.
/// This class drives the steps, shows them in the update window and opens
/// the new version. Unless turned off in Settings it checks once a day by
/// itself and shows the window when a new version is out.
@MainActor
final class Updater: ObservableObject {
    static let shared = Updater()

    enum Phase: Equatable {
        case idle
        case checking
        case upToDate
        case available
        case downloading
        /// Downloaded and checked; installing it waits for the user.
        case ready
        case installing
        case failed(String)
    }

    @Published private(set) var phase: Phase = .idle
    @Published private(set) var info: UpdateInfo? = nil
    @Published private(set) var progress: UpdateProgress? = nil
    /// Installing will ask for an administrator's password.
    @Published private(set) var needsAdmin = false
    @Published private(set) var lastCheck: Date?
    @Published var automaticChecks: Bool {
        didSet {
            UserDefaults.standard.set(automaticChecks, forKey: Keys.automatic)
            if automaticChecks {
                scheduleChecks()
            } else {
                checkLoop?.cancel()
                checkLoop = nil
            }
        }
    }

    private enum Keys {
        static let automatic = "checkForUpdates"
        static let lastCheck = "lastUpdateCheck"
        static let skipped = "skippedUpdateVersion"
        /// The version an update installed, for the notice after the restart.
        static let installed = "installedUpdateVersion"
    }

    /// How often the automatic check runs.
    private static let interval: TimeInterval = 24 * 60 * 60
    private var checkLoop: Task<Void, Never>?

    /// The page with every release, for downloading by hand.
    static let releasesURL = URL(string: "https://github.com/alptekinsunnetci/Portolan/releases/latest")

    private init() {
        let defaults = UserDefaults.standard
        automaticChecks = defaults.object(forKey: Keys.automatic) as? Bool ?? true
        lastCheck = defaults.object(forKey: Keys.lastCheck) as? Date
    }

    /// The running app bundle, which an update replaces.
    private var appPath: String { Bundle.main.bundleURL.path }

    private var isBusy: Bool {
        switch phase {
        case .checking, .downloading, .installing:
            return true
        default:
            return false
        }
    }

    // MARK: - Start

    /// Called once at launch.
    func start() {
        let path = appPath
        Task {
            // Leftovers of an update that was downloaded but not installed.
            try? await Core.shared.send("update.cleanup", UpdateAppParams(appPath: path))
        }
        #if DEBUG
        if let folder = ProcessInfo.processInfo.environment["PORTOLAN_UPDATE_TEST"], !folder.isEmpty {
            runTest(folder: folder)
            return
        }
        if ProcessInfo.processInfo.environment["MSC_SCREENSHOTS"] != nil {
            return // no update window in the middle of the UI tests
        }
        #endif
        showInstalledNotice()
        if automaticChecks {
            scheduleChecks()
        }
    }

    /// A few seconds after launch, and then every hour, checks if a day
    /// has passed since the last check.
    private func scheduleChecks() {
        checkLoop?.cancel()
        checkLoop = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 5_000_000_000)
            while !Task.isCancelled {
                self?.checkIfDue()
                try? await Task.sleep(nanoseconds: 3_600_000_000_000)
            }
        }
    }

    private func checkIfDue() {
        guard automaticChecks else {
            return
        }
        switch phase {
        case .idle, .upToDate, .failed:
            break
        default:
            return // a new version is already shown, or something runs
        }
        if let last = lastCheck, Date().timeIntervalSince(last) < Updater.interval {
            return
        }
        check(userInitiated: false)
    }

    /// After an update: says which version is now running.
    private func showInstalledNotice() {
        let defaults = UserDefaults.standard
        guard let version = defaults.string(forKey: Keys.installed) else {
            return
        }
        defaults.removeObject(forKey: Keys.installed)
        guard version == AppDelegate.appVersion else {
            return
        }
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 1_500_000_000)
            Dialogs.show(L("Güncelleme tamamlandı"), L("Portolan %@ sürümüne güncellendi.", version),
                         style: .informational)
        }
    }

    // MARK: - Steps

    /// "Check for Updates…": opens the window, which shows the result.
    func checkNow() {
        UpdateWindow.show()
        if isBusy || phase == .ready {
            return // the window shows how far it is
        }
        check(userInitiated: true)
    }

    /// "Try Again" after a failure.
    func retry() {
        check(userInitiated: true)
    }

    private func check(userInitiated: Bool) {
        phase = .checking
        Task {
            do {
                let result: UpdateInfo = try await Core.shared.call("update.check")
                info = result
                lastCheck = Date()
                UserDefaults.standard.set(lastCheck, forKey: Keys.lastCheck)
                if result.available {
                    phase = .available
                    let skipped = UserDefaults.standard.string(forKey: Keys.skipped)
                    if userInitiated || result.latestVersion != skipped {
                        UpdateWindow.show()
                    }
                } else {
                    phase = .upToDate
                }
            } catch {
                // An automatic check fails quietly (offline, say) and runs
                // again within the hour.
                phase = userInitiated ? .failed(error.localizedDescription) : .idle
            }
        }
    }

    /// "Update": downloads and checks the new version, then installs it.
    func download() {
        guard let info = info, info.available, !isBusy else {
            return
        }
        phase = .downloading
        progress = nil
        let path = appPath
        Task {
            do {
                let ready: UpdateReady = try await Core.shared.call("update.download", UpdateAppParams(appPath: path))
                needsAdmin = ready.needsAdmin
                phase = .ready
                installAndRelaunch()
            } catch let error as CoreError where error.code == .canceled {
                phase = .available
            } catch {
                phase = .failed(error.localizedDescription)
            }
        }
    }

    func cancelDownload() {
        Task {
            try? await Core.shared.send("update.cancel")
        }
    }

    /// Asks the usual questions before quitting (open transfers, unsaved
    /// files), puts the new version in place and opens it.
    func installAndRelaunch() {
        guard phase == .ready else {
            return
        }
        let path = appPath
        Task {
            let ok = await AppModel.shared.confirmQuit()
            guard ok else {
                return // stays ready: "Restart and Update" tries again
            }
            phase = .installing
            do {
                let result: UpdateInstalled = try await Core.shared.call("update.install", UpdateAppParams(appPath: path))
                UserDefaults.standard.set(result.version, forKey: Keys.installed)
                try AppDelegate.relaunch(removing: result.cleanup)
            } catch let error as CoreError where error.code == .canceled {
                phase = .ready // the administrator password was not given
            } catch {
                phase = .failed(error.localizedDescription)
            }
        }
    }

    /// "Skip This Version": the automatic check stays quiet about it.
    func skipThisVersion() {
        if let version = info?.latestVersion {
            UserDefaults.standard.set(version, forKey: Keys.skipped)
        }
        UpdateWindow.close()
    }

    /// Progress of the download, from "update" events.
    func handle(_ update: UpdateProgress) {
        if phase == .downloading {
            progress = update
        }
    }
}

#if DEBUG
// MARK: - End-to-end test

extension Updater {
    /// Watches the phases during the test: the last steps (ready,
    /// installing, quitting) can pass faster than any polling.
    private static var testWatch: AnyCancellable?

    /// Appends a line to update.txt and to stderr.
    nonisolated private static func testRecord(_ line: String, to log: String) {
        FileHandle.standardError.write(Data(("[update] " + line + "\n").utf8))
        let old = (try? String(contentsOfFile: log, encoding: .utf8)) ?? ""
        try? (old + line + "\n").write(toFile: log, atomically: true, encoding: .utf8)
    }

    /// The check of .github/workflows/update-test.yml: a debug build with a
    /// lower version number updates itself from the real newest release on
    /// GitHub, without a click. PORTOLAN_UPDATE_TEST names a folder for
    /// update.txt (PASS/FAIL lines) and screenshots of the window. On
    /// success the process ends by opening the new version; the workflow
    /// checks that version.
    private func runTest(folder: String) {
        ScreenshotTour.outputDir = folder
        try? FileManager.default.createDirectory(atPath: folder, withIntermediateDirectories: true)
        let log = (folder as NSString).appendingPathComponent("update.txt")
        func fail(_ line: String) async {
            Updater.testRecord("FAIL " + line, to: log)
            if let window = UpdateWindow.current {
                await ScreenshotTour.capture(window, "update-failed")
            }
            exit(1)
        }
        Task { @MainActor in
            Updater.testRecord("INFO version \(AppDelegate.appVersion) at \(appPath)", to: log)
            await ScreenshotTour.pause(2)
            checkNow()
            let checked = await ScreenshotTour.waitFor(seconds: 60) { () -> Phase? in
                switch self.phase {
                case .checking, .idle:
                    return nil
                default:
                    return self.phase
                }
            }
            guard checked == .available, let info = info else {
                await fail("check: \(String(describing: checked))")
                return
            }
            Updater.testRecord("PASS check: \(info.currentVersion) -> \(info.latestVersion), \(info.sizeText)", to: log)
            await ScreenshotTour.pause(1)
            if let window = UpdateWindow.current {
                await ScreenshotTour.capture(window, "update-available")
            }
            let latest = info.latestVersion
            Updater.testWatch = $phase.sink { phase in
                switch phase {
                case .downloading:
                    Updater.testRecord("INFO downloading", to: log)
                case .ready:
                    Updater.testRecord("PASS download: \(latest) verified", to: log)
                case .installing:
                    Updater.testRecord("INFO installing and opening \(latest)", to: log)
                default:
                    break
                }
            }
            download()
            var captured = false
            let deadline = Date().addingTimeInterval(600)
            while Date() < deadline {
                switch phase {
                case .downloading:
                    if !captured, let p = progress, p.phase == UpdatePhase.downloading, p.done > 0,
                       let window = UpdateWindow.current {
                        captured = true
                        await ScreenshotTour.capture(window, "update-downloading")
                    }
                case .failed(let text):
                    await fail("download: \(text)")
                    return
                default:
                    break
                }
                await ScreenshotTour.pause(0.2)
            }
            // Installing ends this process (AppDelegate.relaunch) long before.
            await fail("timed out in \(phase)")
        }
    }
}
#endif
