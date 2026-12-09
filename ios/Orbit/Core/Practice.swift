// SPDX-License-Identifier: GPL-3.0-or-later
import Foundation

/// Practice on the iPhone (Settings → About → Practice), like the dashboard's drill and Android's: a short run a person
/// starts with a button. Each step does one real, harmless thing, asks whether it worked, and puts back what it
/// changed when the person goes on or stops. Only what an iPhone can do is listed: it can't send its notifications to
/// a PC and has no privacy mode, so those steps aren't here. Pure: steps, blocks, state machine, undo and words;
/// PracticeView makes the calls.
enum Practice {
    enum Step: String, CaseIterable { case text, volume, find }

    /// The text the first step puts on the PC's clipboard.
    static let sample = "Hello from your phone"

    /// What practice knows now: the PC the steps use ("" = none paired), whether it is online and lists volume.
    struct Ctx: Equatable {
        var pc = ""
        var pcOnline = false
        var pcVolume = false
    }

    enum Block: Equatable { case pair, offline, noVolume }

    static func blockOf(_ step: Step, _ c: Ctx) -> Block? {
        if c.pc.isEmpty { return .pair }
        if step == .find { return nil }
        if !c.pcOnline { return .offline }
        if step == .volume && !c.pcVolume { return .noVolume }
        return nil
    }

    // MARK: state machine

    enum Status: Equatable { case todo, doing, asking, done, skipped, failed }
    enum Event { case go, acted, yes, no, fail, skip, retry, next, stop }

    /// `find` only shows where Ring is; the others ask “Did it work?”.
    static func asks(_ step: Step) -> Bool { step != .find }

    struct State: Equatable {
        var steps: [Step]
        var i = 0
        var cur: Status = .todo
        var results: [Step: Status] = [:]
        var over: Bool

        init(_ steps: [Step]) {
            self.steps = steps
            over = steps.isEmpty
        }

        var step: Step? { over || i >= steps.count ? nil : steps[i] }
        /// “2 of 3”.
        var progress: String { "\(min(i + 1, steps.count)) of \(steps.count)" }
    }

    private static func final(_ s: Status) -> Bool { s == .done || s == .skipped || s == .failed }

    private static func advance(_ s: State, _ r: Status) -> State {
        var n = s
        n.results[s.steps[s.i]] = r
        n.i = s.i + 1
        n.cur = .todo
        n.over = n.i >= s.steps.count
        return n
    }

    /// The state after `ev`; `blocked`: the step can't run now. An event that doesn't fit changes nothing.
    static func next(_ s: State, _ ev: Event, blocked: Bool = false) -> State {
        guard let step = s.step else { return s }
        var n = s
        switch ev {
        case .go: if s.cur == .todo && !blocked { n.cur = asks(step) ? .doing : .done }
        case .acted: if s.cur == .doing { n.cur = .asking }
        case .yes: if s.cur == .asking { n.cur = .done }
        case .no: if s.cur == .asking { n.cur = .failed }
        case .fail: if s.cur == .doing || s.cur == .asking { n.cur = .failed }
        case .retry: if s.cur == .failed { n.cur = .todo }
        case .skip: return final(s.cur) ? s : advance(s, .skipped)
        case .next: return s.cur == .done || s.cur == .failed ? advance(s, s.cur) : s
        case .stop:
            n.results[step] = final(s.cur) ? s.cur : .skipped
            n.over = true
        }
        return n
    }

    static func doneCount(_ s: State) -> Int { s.steps.filter { s.results[$0] == .done }.count }

    static func summaryLine(_ s: State) -> String {
        let done = doneCount(s)
        if s.steps.isEmpty { return "Nothing to practise on this iPhone yet." }
        if done == s.steps.count { return "All done. You’ve tried everything here." }
        return "\(done) of \(s.steps.count) done. Try the rest any time: Settings → About → Practice."
    }

    // MARK: words

    struct Words: Equatable {
        var title, how, go, wait, ask, done, no: String
    }

    static func words(_ step: Step, _ c: Ctx) -> Words {
        let pc = c.pc.isEmpty ? "your PC" : c.pc
        switch step {
        case .text:
            return Words(title: "Send text to your PC", how: "Orbit puts “\(sample)” on \(pc)’s clipboard.",
                         go: "Send", wait: "Sending…", ask: "Did it arrive? Paste on \(pc) to check.",
                         done: "To send text any time, use Send on Home. The sample stays in \(pc)’s clipboard history.",
                         no: "Check that \(pc) is online and lets this iPhone use the clipboard (on the PC: Settings → Paired devices).")
        case .volume:
            return Words(title: "Control your PC’s volume", how: "Orbit turns \(pc)’s volume down one step, and back up when you go on.",
                         go: "Turn it down", wait: "Turning it down…", ask: "Did \(pc)’s volume go down?",
                         done: "Open a PC on Home for volume and more. It goes back up when you go on.",
                         no: "Check that \(pc) is online and lets this iPhone control media (on the PC: Settings → Paired devices).")
        case .find:
            return Words(title: "Find this iPhone",
                         how: "Lost it? Open Orbit on \(pc): this iPhone’s tile on Home has Ring. It rings while Orbit is open here.",
                         go: "Got it", wait: "", ask: "", done: "Try Ring from \(pc) next time you can’t find it.", no: "")
        }
    }

    /// Why a step can't run now; `fix` = the button's label ("" when nothing on this iPhone fixes it).
    static func blockWords(_ b: Block, _ c: Ctx) -> (why: String, fix: String) {
        let pc = c.pc.isEmpty ? "Your PC" : c.pc
        switch b {
        case .pair: return ("Pair a PC first.", "")
        case .offline: return ("\(pc) is offline. Open Orbit on it, on the same Wi-Fi as this iPhone.", "")
        case .noVolume: return ("\(pc) can’t change its volume from Orbit.", "")
        }
    }
}
