// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import AppKit
import Carbon

/// What the core needs to know about the Mac keyboard for Remote Desktop:
/// keys travel as positions (macOS key codes), and Windows turns them into
/// characters with the layout that matches the Mac's.
enum MacKeyboard {
    /// The input source ID of the current keyboard layout, such as
    /// "com.apple.keylayout.Turkish-QWERTY-PC"; "" if unknown.
    static func inputSourceID() -> String {
        guard let source = TISCopyCurrentKeyboardLayoutInputSource()?.takeRetainedValue(),
              let raw = TISGetInputSourceProperty(source, kTISPropertyInputSourceID) else {
            return ""
        }
        let id = Unmanaged<CFString>.fromOpaque(raw).takeUnretainedValue()
        return id as String
    }

    /// True for an ISO keyboard (an extra key right of the left Shift), on
    /// which macOS reports two keys the other way round from a PC.
    static func isISO() -> Bool {
        return KBGetLayoutType(Int16(LMGetKbdType())) == UInt32(kKeyboardISO)
    }
}
