// SPDX-License-Identifier: GPL-3.0-or-later
import Foundation

/// What Home shows, as plain functions so the choices are tested (the same rules as the Android app's Home): the
/// greeting, the status line, the devices of the top view (Simple or Rings) and where the ring puts them. Every
/// input is data Home already has. Foundation only (Orbit/Core).
enum HomeGlance {
    /// The top view, chosen in Settings → Home view.
    enum Style: String, CaseIterable, Identifiable {
        case simple, rings
        var id: String { rawValue }
        var label: String { self == .simple ? "Simple" : "Rings" }
    }

    enum Tone: Equatable { case good, warn, quiet }

    struct Status: Equatable {
        var text: String
        var tone: Tone
    }

    /// Battery at or under this, not charging: red; at or under `warnBattery`: orange (as the battery badge).
    static let lowBattery = 15
    static let warnBattery = 30

    /// Morning until noon, afternoon until six, evening after (a 2 a.m. "Good night" reads like a goodbye).
    static func greeting(hour: Int) -> String {
        switch hour {
        case 5...11: return "Good morning"
        case 12...17: return "Good afternoon"
        default: return "Good evening"
        }
    }

    /// The devices that count for the status line: no accessories (earbuds in their case are not "offline" news),
    /// nothing hidden. This iPhone is never in the list (Store drops it).
    static func main(_ visible: [Device]) -> [Device] {
        visible.filter { !($0.hidden ?? false) && !$0.isAccessory }
    }

    /// The one line under the greeting.
    static func status(_ visible: [Device], noPCs: Bool, loading: Bool) -> Status {
        if noPCs { return Status(text: "Pair a PC to get started", tone: .quiet) }
        let others = main(visible)
        if others.isEmpty {
            return Status(text: loading ? "Checking your devices…" : "No other devices yet", tone: .quiet)
        }
        let offline = others.filter { !$0.isOnline }
        if offline.isEmpty {
            return others.count == 1 ? Status(text: "\(others[0].name) is connected", tone: .good)
                : Status(text: "All \(others.count) devices connected", tone: .good)
        }
        if offline.count == others.count && others.count > 1 { return Status(text: "None of your devices answer", tone: .warn) }
        switch offline.count {
        case 1: return Status(text: "\(offline[0].name) is offline", tone: .warn)
        case 2: return Status(text: "\(offline[0].name) and \(offline[1].name) are offline", tone: .warn)
        default: return Status(text: "\(offline.count) devices are offline", tone: .warn)
        }
    }

    // MARK: the top views

    /// Most devices a top view draws; past it the rest share one "+N" that scrolls to the full list below.
    static let topMax = 10

    /// Everything visible, accessories after the rest, the list's order kept within each group.
    static func topDevices(_ visible: [Device]) -> [Device] {
        let shown = visible.filter { !($0.hidden ?? false) }
        return shown.filter { !$0.isAccessory } + shown.filter { $0.isAccessory }
    }

    /// `shown` devices, then one "+more" bubble when there are more than `max` (`slots` counts it).
    struct Overflow: Equatable {
        var shown: Int
        var more: Int
        var slots: Int { shown + (more > 0 ? 1 : 0) }
    }

    static func overflow(_ n: Int, max: Int = topMax) -> Overflow {
        n <= max ? Overflow(shown: n, more: 0) : Overflow(shown: max - 1, more: n - (max - 1))
    }

    /// The ring's middle line: "2 of 3 online" (no accessories), or the status text when there is nothing to count.
    static func centre(_ visible: [Device], noPCs: Bool, loading: Bool) -> String {
        let m = main(visible)
        if m.isEmpty { return status(visible, noPCs: noPCs, loading: loading).text }
        return "\(m.filter(\.isOnline).count) of \(m.count) online"
    }

    /// An accessory counts as here only while it is connected.
    static func here(_ d: Device) -> Bool { d.isAccessory ? d.isOnline && d.connected != false : d.isOnline }

    /// Charging counts only while the device is here: a stale "charging" from an offline device would be a lie.
    static func charging(_ d: Device) -> Bool { (d.battery?.charging ?? false) && here(d) }

    /// The battery level 0…100, or nil when the device reports none.
    static func level(_ d: Device) -> Int? { d.battery?.level.map { min(max($0, 0), 100) } }

    enum RingTone: Equatable { case live, warn, bad, offline }

    /// How a device's ring looks: `fraction` filled (a full thin ring without a battery), and its colour.
    struct Ring: Equatable {
        var fraction: Double
        var thin: Bool
        var tone: RingTone
    }

    static func ring(_ d: Device) -> Ring {
        let online = here(d)
        guard let lvl = level(d) else { return Ring(fraction: 1, thin: true, tone: online ? .live : .offline) }
        let tone: RingTone
        if !online { tone = .offline } else if charging(d) { tone = .live } else if lvl <= lowBattery { tone = .bad }
        else if lvl <= warnBattery { tone = .warn } else { tone = .live }
        return Ring(fraction: max(Double(lvl) / 100, 0.02), thin: false, tone: tone)
    }

    /// The short line under a device's name in the Simple view: a power action about to run, else offline, else
    /// charging with its level, else the battery, else "Online".
    static func line(_ d: Device) -> String {
        if d.isOnline, let p = d.pending, !p.action.isEmpty { return pendingVerb(p.action) }
        if !here(d) { return d.isAccessory ? "Not connected" : "Offline" }
        guard let lvl = level(d) else { return "Online" }
        return charging(d) ? "Charging · \(lvl)%" : "\(lvl)%"
    }

    /// VoiceOver line of a Simple card or ring bubble: name, online, battery, charging.
    static func describe(_ d: Device) -> String {
        var parts = [d.name, here(d) ? "online" : (d.isAccessory ? "not connected" : "offline")]
        if let lvl = level(d) { parts.append("\(lvl) percent") }
        if charging(d) { parts.append("charging") }
        return parts.joined(separator: ", ")
    }

    static func pendingVerb(_ action: String) -> String {
        switch action {
        case "shutdown": return "Shutting down"
        case "restart": return "Restarting"
        case "sleep": return "Sleeping"
        case "hibernate": return "Hibernating"
        case "logoff": return "Signing out"
        default: return Actions.label(action)
        }
    }

    // MARK: ring geometry (points)

    static let bubbleMin = 52.0
    static let bubbleMax = 76.0
    static let centreMin = 96.0
    static let centreMax = 152.0
    /// Narrower than this the ring falls back to the Simple layout.
    static let ringMinWidth = 320.0
    /// Height of the name under a bubble at the default text size.
    static let label = 18.0

    /// Unit offsets (x right, y down) of `slots` points evenly on a circle: the first at 12 o'clock, then clockwise.
    static func ringPoints(_ slots: Int) -> [(x: Double, y: Double)] {
        (0..<max(slots, 0)).map { i in
            let a = -Double.pi / 2 + 2 * Double.pi * Double(i) / Double(slots)
            return (cos(a), sin(a))
        }
    }

    /// `bubble` diameter, `radius` of the circle the bubble centres sit on, `centre` circle diameter. `fits`:
    /// neighbours don't touch even at the smallest bubble and the centre has room for its text.
    struct Geometry: Equatable {
        var bubble: Double
        var radius: Double
        var centre: Double
        var fits: Bool
    }

    /// Lays `slots` bubbles (each over a `label`-high name) on a circle in a `size` square. Bubbles shrink as slots
    /// grow so neighbours keep a gap: the chord between two centres must hold one bubble plus its label.
    static func geometry(size: Double, slots: Int, label: Double = label) -> Geometry {
        func chord(_ r: Double) -> Double { slots <= 1 ? .greatestFiniteMagnitude : 2 * r * sin(Double.pi / Double(slots)) }
        var bubble = bubbleMax
        var room = Double.greatestFiniteMagnitude
        // Bubble size and radius depend on each other; a few rounds settle it.
        for _ in 0..<4 {
            room = chord((size - bubble - label) / 2) - label - 4
            bubble = min(max(room, bubbleMin), bubbleMax)
        }
        let radius = (size - bubble - label) / 2
        let centre = min(2 * radius - bubble - label - 12, centreMax)
        return Geometry(bubble: bubble, radius: radius, centre: centre, fits: room >= bubbleMin && centre >= centreMin)
    }

    /// Whether the ring fits `width` × `height` points; false (or large accessibility text) = draw the Simple layout.
    static func ringFits(width: Double, height: Double, slots: Int, largeText: Bool) -> Bool {
        !largeText && width >= ringMinWidth && geometry(size: min(width - 32, height), slots: slots).fits
    }

    /// How many of `n` devices the ring draws in a `size` square: up to `topMax`, fewer when the bubbles wouldn't
    /// fit (the rest share the "+more" bubble), at least 3 slots.
    static func ringOverflow(_ n: Int, size: Double) -> Overflow {
        var m = topMax
        while m > 3 && !geometry(size: size, slots: overflow(n, max: m).slots).fits { m -= 1 }
        return overflow(n, max: m)
    }
}
