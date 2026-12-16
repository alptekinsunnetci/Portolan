// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import Foundation

/// Translates a user-visible text. The key is the Turkish source text and
/// must be a string literal so tools/genstrings can extract it. Format
/// specifiers: %@ for strings, %ld for integers (pass Int values).
func L(_ key: String, _ args: CVarArg...) -> String {
    let format = NSLocalizedString(key, comment: "")
    if args.isEmpty {
        return format
    }
    return String(format: format, locale: Locale.current, arguments: args)
}

/// Languages offered in Settings. The code is written to AppleLanguages;
/// nil means "follow the system".
struct AppLanguage: Identifiable, Hashable {
    let code: String?
    let name: String
    var id: String { code ?? "system" }

    /// Names are written in their own language and are not translated,
    /// except the system default entry which is built at runtime.
    static let fixed: [AppLanguage] = [
        AppLanguage(code: "tr", name: "Türkçe"),
        AppLanguage(code: "en", name: "English"),
        AppLanguage(code: "de", name: "Deutsch"),
        AppLanguage(code: "ru", name: "Русский"),
        AppLanguage(code: "az", name: "Azərbaycan dili"),
    ]

    /// The code currently forced for this app, or nil when it follows the system.
    static var currentOverride: String? {
        guard let list = UserDefaults.standard.array(forKey: "AppleLanguages") as? [String],
              let first = list.first else {
            return nil
        }
        // AppleLanguages may also come from the global domain; only treat it
        // as an override when it is one of ours and set for this app.
        let persistent = UserDefaults.standard.persistentDomain(forName: Bundle.main.bundleIdentifier ?? "")
        guard persistent?["AppleLanguages"] != nil else {
            return nil
        }
        return AppLanguage.normalize(first)
    }

    /// Maps a locale identifier such as "tr-TR" to one of tr, en, de, ru, az.
    static func normalize(_ identifier: String) -> String? {
        let lower = identifier.lowercased()
        for code in ["tr", "en", "de", "ru", "az"] {
            if lower == code || lower.hasPrefix(code + "-") || lower.hasPrefix(code + "_") {
                return code
            }
        }
        return nil
    }

    /// The language given to the Go core: the language the app's own texts
    /// are shown in, so both halves match.
    static var coreLanguage: String {
        if let first = Bundle.main.preferredLocalizations.first,
           let code = normalize(first) {
            return code
        }
        return "en"
    }
}
