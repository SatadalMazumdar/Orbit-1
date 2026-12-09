// SPDX-License-Identifier: GPL-3.0-or-later
import Foundation

/// How to use each setting: one line on what it does and an example to try (agent/web/ui/src/lib/shared/howto.json,
/// bundled as an app resource by project.yml). The iPhone reads only its "phone" half, keyed by SettingsIndex ids,
/// and shows an entry only when it isn't `only: "android"`, with its `ios` words where it has them.
struct HowTo: Equatable {
    var how: String
    var eg: String

    struct Words: Codable, Equatable {
        var how: String?
        var eg: String?
    }

    struct Entry: Codable, Equatable {
        var how: String?
        var eg: String?
        var only: String?
        var ios: Words?
    }

    private struct File: Codable {
        var phone: [String: Entry]?
    }

    static let maxHow = 90
    static let maxEg = 100
    static let placeholders: Set<String> = ["{here}", "{mod}", "{os}"]

    /// The raw "phone" half; empty for missing or bad data (no how-tos then, never a crash).
    static func entries(_ data: Data?) -> [String: Entry] {
        guard let data, let f = try? JSONDecoder().decode(File.self, from: data) else { return [:] }
        return f.phone ?? [:]
    }

    static func fill(_ s: String) -> String {
        s.replacingOccurrences(of: "{here}", with: "this iPhone")
            .replacingOccurrences(of: "{mod}", with: "Ctrl")
            .replacingOccurrences(of: "{os}", with: "iOS")
    }

    /// The iPhone's how-to for an entry; nil when it is Android's only, or blank.
    static func of(_ e: Entry?) -> HowTo? {
        guard let e, e.only == nil || e.only == "ios" else { return nil }
        let how = e.ios?.how.flatMap { $0.isEmpty ? nil : $0 } ?? e.how ?? ""
        let eg = e.ios?.eg.flatMap { $0.isEmpty ? nil : $0 } ?? e.eg ?? ""
        guard !how.isEmpty else { return nil }
        return HowTo(how: fill(how), eg: fill(eg))
    }

    /// Every how-to the iPhone shows, filled.
    static func parse(_ data: Data?) -> [String: HowTo] {
        entries(data).compactMapValues { of($0) }
    }
}
