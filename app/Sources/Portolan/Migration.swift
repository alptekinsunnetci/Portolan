// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import Foundation

/// The app was called macSFTPClient up to version 1.1. Takes over what that
/// version left behind: the data folder, the preferences and (one at a
/// time, when they are read; see Keychain) the saved passwords.
enum Migration {
    static let oldName = "macSFTPClient"
    static let oldBundleID = "net.sunnetci.macSFTPClient"

    /// Moves ~/Library/Application Support/macSFTPClient to `dir`, unless
    /// `dir` already exists.
    static func moveDataFolder(to dir: URL) {
        let fm = FileManager.default
        let old = dir.deletingLastPathComponent().appendingPathComponent(oldName, isDirectory: true)
        guard !fm.fileExists(atPath: dir.path), fm.fileExists(atPath: old.path) else {
            return
        }
        try? fm.moveItem(at: old, to: dir)
    }

    /// On the first start under the new bundle identifier, copies the
    /// preferences of the old one: language, window places, sidebar.
    static func copyDefaults() {
        guard let id = Bundle.main.bundleIdentifier, id != oldBundleID else {
            return
        }
        let defaults = UserDefaults.standard
        guard defaults.persistentDomain(forName: id)?.isEmpty ?? true,
              let old = defaults.persistentDomain(forName: oldBundleID), !old.isEmpty else {
            return
        }
        defaults.setPersistentDomain(old, forName: id)
    }
}
