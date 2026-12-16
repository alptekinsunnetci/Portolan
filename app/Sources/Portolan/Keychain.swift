// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import Foundation
import Security

/// Saved passwords and key passphrases in the login Keychain (generic
/// passwords). Account "<profileID>" holds the password and
/// "<profileID>.passphrase" the private key passphrase.
enum Keychain {
    static let service = "net.sunnetci.Portolan"
    /// Service of the items saved by macSFTPClient (the app's former name).
    /// An item is moved to `service` the first time it is read.
    static let legacyService = Migration.oldBundleID

    static func passwordAccount(_ profileID: String) -> String { profileID }
    static func passphraseAccount(_ profileID: String) -> String { profileID + ".passphrase" }

    // MARK: - Profile helpers

    static func password(for profileID: String) -> String? {
        return get(account: passwordAccount(profileID))
    }

    static func passphrase(for profileID: String) -> String? {
        return get(account: passphraseAccount(profileID))
    }

    @discardableResult
    static func setPassword(_ value: String, for profileID: String) -> Bool {
        return set(value, account: passwordAccount(profileID))
    }

    @discardableResult
    static func setPassphrase(_ value: String, for profileID: String) -> Bool {
        return set(value, account: passphraseAccount(profileID))
    }

    static func deletePassword(for profileID: String) {
        delete(account: passwordAccount(profileID))
    }

    static func deletePassphrase(for profileID: String) {
        delete(account: passphraseAccount(profileID))
    }

    /// Deletes the password and the passphrase of a profile.
    static func deleteAll(for profileID: String) {
        deletePassword(for: profileID)
        deletePassphrase(for: profileID)
    }

    /// Accounts of every item saved by this app, under its current or its
    /// former name.
    static func allAccounts() -> [String] {
        var seen = Set<String>()
        return (accounts(service: service) + accounts(service: legacyService)).filter { seen.insert($0).inserted }
    }

    private static func accounts(service: String) -> [String] {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecMatchLimit as String: kSecMatchLimitAll,
            kSecReturnAttributes as String: true,
        ]
        var result: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        guard status == errSecSuccess else {
            return []
        }
        var accounts: [String] = []
        if let list = result as? [[String: Any]] {
            for item in list {
                if let account = item[kSecAttrAccount as String] as? String {
                    accounts.append(account)
                }
            }
        } else if let item = result as? [String: Any],
                  let account = item[kSecAttrAccount as String] as? String {
            accounts.append(account)
        }
        return accounts
    }

    /// Number of items saved by this app.
    static func count() -> Int {
        return allAccounts().count
    }

    /// Deletes every password and passphrase saved by this app.
    static func deleteEverything() {
        for account in allAccounts() {
            delete(account: account)
        }
        for name in [service, legacyService] {
            let query: [String: Any] = [
                kSecClass as String: kSecClassGenericPassword,
                kSecAttrService as String: name,
            ]
            SecItemDelete(query as CFDictionary)
        }
    }

    // MARK: - Primitives

    static func get(account: String) -> String? {
        if let value = read(account: account, service: service) {
            return value
        }
        guard let value = read(account: account, service: legacyService) else {
            return nil
        }
        if set(value, account: account) {
            remove(account: account, service: legacyService)
        }
        return value
    }

    private static func read(account: String, service: String) -> String? {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
            kSecMatchLimit as String: kSecMatchLimitOne,
            kSecReturnData as String: true,
        ]
        var result: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        guard status == errSecSuccess, let data = result as? Data else {
            return nil
        }
        return String(data: data, encoding: .utf8)
    }

    @discardableResult
    static func set(_ value: String, account: String) -> Bool {
        let data = Data(value.utf8)
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
        ]
        let update: [String: Any] = [
            kSecValueData as String: data,
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlock,
        ]
        var status = SecItemUpdate(query as CFDictionary, update as CFDictionary)
        if status == errSecItemNotFound {
            var add = query
            add[kSecValueData as String] = data
            add[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlock
            add[kSecAttrLabel as String] = "Portolan"
            status = SecItemAdd(add as CFDictionary, nil)
        }
        return status == errSecSuccess
    }

    static func delete(account: String) {
        remove(account: account, service: service)
        remove(account: account, service: legacyService)
    }

    private static func remove(account: String, service: String) {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
        ]
        SecItemDelete(query as CFDictionary)
    }
}
