// SPDX-License-Identifier: GPL-3.0-or-later
import Foundation

/// Features (docs/FEATURES.md): one switch per thing Orbit does on this iPhone, on the Features section at the top of
/// Settings. The words are the dashboard's file agent/web/ui/src/lib/shared/features.json (bundled by project.yml); the
/// iPhone reads the entries whose `on` lists "ios", with its `ios` words where it has them. Off: the
/// feature does nothing and shows nothing; its settings are kept. Push already had a switch (PushCenter.on): its row
/// is that switch. The others are new, here, per device and never synced; nothing stored = on.
enum Features {
    static let maxName = 28
    static let maxLine = 90

    struct Feature: Equatable {
        let id: String
        let name: String
        let line: String
    }

    /// What the iPhone's table says about one feature: what its switch is and what it hides.
    struct Row: Equatable {
        let id: String
        let isNew: Bool
        let hides: String
    }

    /// The iPhone's table; CoreTests fail when features.json and this disagree.
    static let rows: [Row] = [
        Row(id: "screen", isNew: true, hides: "Screen on a PC's page and in Quick search"),
        Row(id: "files", isNew: true, hides: "Send and the share sheet's target"),
        Row(id: "find", isNew: true, hides: "Ring on a PC's page; a PC ringing this iPhone"),
        Row(id: "media", isNew: true, hides: "Play, pause and skip on Home and a PC's page"),
        Row(id: "notes", isNew: true, hides: "Notes on Home"),
        Row(id: "meetings", isNew: true, hides: "Meetings on Home and its screen"),
        Row(id: "agents", isNew: true, hides: "Agents on Home and AI agents' questions"),
        Row(id: "phone-mic", isNew: true, hides: "Phone microphone on a PC's page"),
        Row(id: "push", isNew: false, hides: "Notifications while closed (PushCenter.on)"),
    ]

    static let offKey = "features.off"

    /// The new switches that are off (OrbitOff.store: the App Group's defaults).
    static var off: Set<String> { Set(OrbitOff.store.stringArray(forKey: offKey) ?? []) }

    static func isOn(_ id: String) -> Bool { !off.contains(id) }

    static func set(_ id: String, on: Bool) {
        guard rows.contains(where: { $0.id == id && $0.isNew }) else { return }
        var s = off
        if on { s.remove(id) } else { s.insert(id) }
        OrbitOff.store.set(Array(s).sorted(), forKey: offKey)
    }

    /// The feature a PC action belongs to, or nil (power, volume…).
    static func of(action: String) -> String? {
        switch action {
        case "screen", "touchpad": return "screen"
        case "ring", "ring_stop": return "find"
        case "play_pause", "next", "previous", "pause_media": return "media"
        default: return nil
        }
    }

    private struct Words: Codable { var name: String?; var line: String? }
    private struct Entry: Codable { var id: String; var name: String; var line: String; var on: [String]?; var ios: Words? }
    private struct File: Codable { var features: [Entry] }

    /// The iPhone's features, in the file's order; empty for a missing or bad file (no Features section, no crash).
    static func parse(_ data: Data?) -> [Feature] {
        guard let data, let f = try? JSONDecoder().decode(File.self, from: data) else { return [] }
        return f.features.filter { $0.on?.contains("ios") == true }.map {
            Feature(id: $0.id, name: $0.ios?.name ?? $0.name, line: $0.ios?.line ?? $0.line)
        }
    }

    /// Why `s` breaks the words rules, or empty: no straight quotes, no names Orbit never uses, sentence case.
    static func wordProblems(_ s: String) -> [String] {
        var out: [String] = []
        if s.contains("'") || s.contains("\"") { out.append("straight quote") }
        for w in ["Dynamic Island", "Pomodoro", "the app"] where s.range(of: w, options: .caseInsensitive) != nil { out.append(w) }
        if let c = s.first, !c.isUppercase { out.append("not sentence case") }
        return out
    }

    static func problems(_ f: Feature) -> [String] {
        var out: [String] = []
        if f.name.isEmpty || f.name.count > maxName { out.append("\(f.id): name \(f.name.count) characters") }
        if f.line.isEmpty || f.line.count > maxLine { out.append("\(f.id): line \(f.line.count) characters") }
        out += (wordProblems(f.name) + wordProblems(f.line)).map { "\(f.id): \($0)" }
        return out
    }
}
