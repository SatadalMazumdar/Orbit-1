// SPDX-License-Identifier: GPL-3.0-or-later
import Foundation
import UserNotifications

// How a pushed message is shown (docs/PROTOCOL.md 44): used by the Notification Service Extension, which turns the
// relay's placeholder "Orbit / New message" into the real text, and by the app for its answer buttons.

enum PushNotification {
    /// Fills c from m. False when m is nothing to show (the placeholder then stays).
    static func apply(_ m: PushMessage, to c: UNMutableNotificationContent) -> Bool {
        guard let p = PushContent.of(m) else { return false }
        c.title = p.title
        c.subtitle = p.subtitle
        c.body = p.body
        c.threadIdentifier = m.pc
        // Only what the app needs when the notification is opened or answered. The extension keeps the sealed box
        // ("o", "t") too: the app opens it again and acts only on what is inside (PushBox.opened).
        var info: [String: Any] = ["id": m.id, "pc": m.pc, "k": m.k]
        if m.k == "link", let b = m.b { info["url"] = b }
        c.userInfo = info
        if p.timeSensitive { c.interruptionLevel = .timeSensitive }
        // Without the Critical Alerts entitlement nothing rings through the silent switch or a Focus that silences
        // Orbit; time-sensitive breaks through a Focus that allows it.
        c.sound = p.ring ? UNNotificationSound.defaultRingtone : UNNotificationSound.default
        c.categoryIdentifier = p.category
        return true
    }

    static let textAction = "text"
    static let optionPrefix = "o:"

    /// The category for p's answer buttons (an option tapped sends its text; "Reply" sends what was typed).
    /// Answering asks to unlock the iPhone first: an agent may be asking something that matters.
    static func category(_ p: PushContent) -> UNNotificationCategory? {
        guard !p.category.isEmpty else { return nil }
        var actions: [UNNotificationAction] = p.options.enumerated().map { i, o in
            UNNotificationAction(identifier: "\(optionPrefix)\(i)", title: o, options: [.authenticationRequired])
        }
        if p.allowText {
            actions.append(UNTextInputNotificationAction(identifier: textAction, title: "Reply", options: [.authenticationRequired],
                                                         textInputButtonTitle: "Send", textInputPlaceholder: "Your answer"))
        }
        return UNNotificationCategory(identifier: p.category, actions: actions, intentIdentifiers: [], options: [])
    }

    /// The answer a response carries: the option's title or the typed text; nil for a plain tap or a dismissal.
    static func answer(_ r: UNNotificationResponse) -> String? {
        if let t = r as? UNTextInputNotificationResponse {
            let s = t.userText.trimmingCharacters(in: .whitespacesAndNewlines)
            return s.isEmpty ? nil : s
        }
        guard r.actionIdentifier.hasPrefix(optionPrefix), let i = Int(r.actionIdentifier.dropFirst(optionPrefix.count)) else { return nil }
        let opts = String(r.notification.request.content.categoryIdentifier.dropFirst("agent.".count))
            .components(separatedBy: "+text").first?.components(separatedBy: "|") ?? []
        return i < opts.count ? opts[i] : nil
    }
}
