// SPDX-License-Identifier: GPL-3.0-or-later
import Foundation
import XCTest
#if canImport(OrbitCore)
@testable import OrbitCore
#else
@testable import Orbit
#endif

/// The ring and clipboard `ack` (Core/Ack.swift, PROTOCOL 50) and practice (Core/Practice.swift). Fakes only: nothing
/// rings, nothing is posted to a real PC.
final class LearnTests: XCTestCase {
    // MARK: ack (PROTOCOL 50)

    private let paired: Set<String> = ["pc1"]
    private let now = Date(timeIntervalSince1970: 1_765_270_000)

    private func ring(id: String = "1a2b3c4d5e6f7081", from: String? = "pc1", relayedBy: String? = nil, type: String = "ring") -> Msg {
        Msg(id: id, type: type, from: from, fromName: "Desk", to: "ios-1", time: IDs.iso(now), body: MsgBody(), relayedBy: relayedBy)
    }

    func testAckGoesStraightToTheSenderWithItsId() throws {
        let a = try XCTUnwrap(Ack.make(answering: ring(), phoneId: "ios-1", pairedPCs: paired, now: now))
        XCTAssertEqual(a.type, "ack")
        XCTAssertEqual(a.to, "pc1")
        XCTAssertEqual(a.from, "ios-1")
        XCTAssertEqual(a.body?.of, "ring")
        XCTAssertEqual(a.body?.id, "1a2b3c4d5e6f7081")
        XCTAssertEqual(a.id.count, 16)
        XCTAssertNotEqual(a.id, "1a2b3c4d5e6f7081")
        let body = try JSONSerialization.jsonObject(with: JSONEncoder().encode(a.body)) as? [String: String]
        XCTAssertEqual(body, ["of": "ring", "id": "1a2b3c4d5e6f7081"])
        XCTAssertEqual(Ack.make(answering: ring(type: "clipboard"), phoneId: "ios-1", pairedPCs: paired, now: now)?.body?.of, "clipboard")
    }

    func testNoAckTheAgentWouldDrop() {
        XCTAssertNil(Ack.make(answering: ring(type: "share"), phoneId: "ios-1", pairedPCs: paired, now: now))
        XCTAssertNil(Ack.make(answering: ring(from: "pc2"), phoneId: "ios-1", pairedPCs: paired, now: now)) // not paired
        XCTAssertNil(Ack.make(answering: ring(from: "*"), phoneId: "ios-1", pairedPCs: ["*"], now: now))
        XCTAssertNil(Ack.make(answering: ring(from: nil), phoneId: "ios-1", pairedPCs: paired, now: now))
        XCTAssertNil(Ack.make(answering: ring(relayedBy: "pc9"), phoneId: "ios-1", pairedPCs: paired, now: now))
        XCTAssertNotNil(Ack.make(answering: ring(relayedBy: "pc1"), phoneId: "ios-1", pairedPCs: paired, now: now))
        XCTAssertNil(Ack.make(answering: ring(id: String(repeating: "a", count: 65)), phoneId: "ios-1", pairedPCs: paired, now: now))
        XCTAssertNil(Ack.make(answering: ring(id: "a b"), phoneId: "ios-1", pairedPCs: paired, now: now))
        XCTAssertNotNil(Ack.make(answering: ring(id: String(repeating: "a", count: 64)), phoneId: "ios-1", pairedPCs: paired, now: now))
    }

    func testAckOnceAndOnlyWhileFresh() {
        var log = AckLog()
        XCTAssertTrue(log.first("ring", "m1"))
        XCTAssertFalse(log.first("ring", "m1"))
        XCTAssertTrue(log.first("clipboard", "m1"))
        XCTAssertTrue(Ack.fresh(now, now: now.addingTimeInterval(29)))
        XCTAssertFalse(Ack.fresh(now, now: now.addingTimeInterval(31)))
        XCTAssertFalse(Ack.fresh(now, now: now.addingTimeInterval(-1)))
    }

    private struct Down: Error {}
    private struct Answered: Error {}

    func testDeliverRetriesOnlyUnreachableAndStopsAt30s() async throws {
        let ack = try XCTUnwrap(Ack.make(answering: ring(), phoneId: "ios-1", pairedPCs: paired, now: now))
        var clock = now
        var posts: [Msg] = []
        // unreachable twice, then it arrives
        var left = 2
        let ok = await Ack.deliver(ack, at: now, post: { m in
            posts.append(m)
            if left > 0 { left -= 1; throw Down() }
        }, answered: { $0 is Answered }, now: { clock }, sleep: { clock = clock.addingTimeInterval($0) })
        XCTAssertTrue(ok)
        XCTAssertEqual(posts.count, 3)
        XCTAssertEqual(Set(posts.map(\.to)), ["pc1"])
        // the PC answered with an error: never again
        posts = []
        clock = now
        let refused = await Ack.deliver(ack, at: now, post: { m in posts.append(m); throw Answered() },
                                        answered: { $0 is Answered }, now: { clock }, sleep: { clock = clock.addingTimeInterval($0) })
        XCTAssertFalse(refused)
        XCTAssertEqual(posts.count, 1)
        // never reachable: given up within 30 s
        posts = []
        clock = now
        let late = await Ack.deliver(ack, at: now, post: { m in posts.append(m); throw Down() },
                                     answered: { $0 is Answered }, now: { clock }, sleep: { clock = clock.addingTimeInterval($0) })
        XCTAssertFalse(late)
        XCTAssertLessThanOrEqual(clock.timeIntervalSince(now), Ack.ttl)
        XCTAssertEqual(posts.count, 11) // at 0, 3 … 30 s
        // too late before the first try
        clock = now.addingTimeInterval(40)
        posts = []
        let stale = await Ack.deliver(ack, at: now, post: { m in posts.append(m) }, answered: { _ in true }, now: { clock }, sleep: { _ in })
        XCTAssertFalse(stale)
        XCTAssertTrue(posts.isEmpty)
    }

    func testInboxKeepsWhatToConfirm() {
        var s = InboxState()
        s.apply([ring()], now: now)
        XCTAssertTrue(s.isRinging(now))
        let r = s.takeRing()
        XCTAssertEqual(r?.msg.id, "1a2b3c4d5e6f7081")
        XCTAssertEqual(r?.at, now)
        XCTAssertNil(s.takeRing()) // once
        var c = InboxState()
        c.apply([Msg(id: "2222222222222222", type: "clipboard", from: "pc1", fromName: "Desk", to: "ios-1", time: IDs.iso(now),
                     body: MsgBody(text: "Hello from Orbit practice"))], now: now)
        XCTAssertEqual(c.received.first?.source?.id, "2222222222222222")
        XCTAssertEqual(c.received.first?.arrived, now)
        c.stopRinging()
        XCTAssertNil(c.takeRing())
    }

    // MARK: practice

    func testPracticeStepsAndBlocks() {
        XCTAssertEqual(Practice.Step.allCases, [.text, .volume, .find]) // no notification step: an iPhone can't send them
        let none = Practice.Ctx()
        XCTAssertEqual(Practice.blockOf(.text, none), .pair)
        XCTAssertEqual(Practice.blockOf(.find, none), .pair)
        let off = Practice.Ctx(pc: "Desk", pcOnline: false, pcVolume: true)
        XCTAssertEqual(Practice.blockOf(.text, off), .offline)
        XCTAssertNil(Practice.blockOf(.find, off))
        let noVol = Practice.Ctx(pc: "Desk", pcOnline: true, pcVolume: false)
        XCTAssertNil(Practice.blockOf(.text, noVol))
        XCTAssertEqual(Practice.blockOf(.volume, noVol), .noVolume)
    }

    func testPracticeStateMachine() {
        var s = Practice.State(Practice.Step.allCases)
        XCTAssertEqual(s.progress, "1 of 3")
        XCTAssertEqual(Practice.next(s, .go, blocked: true), s)
        s = Practice.next(s, .go)
        XCTAssertEqual(s.cur, .doing)
        s = Practice.next(s, .acted)
        XCTAssertEqual(s.cur, .asking)
        s = Practice.next(s, .yes)
        s = Practice.next(s, .next)
        XCTAssertEqual(s.step, .volume)
        s = Practice.next(s, .skip)
        XCTAssertEqual(s.step, .find)
        s = Practice.next(s, .go)
        XCTAssertEqual(s.cur, .done) // nothing to ask
        s = Practice.next(s, .next)
        XCTAssertTrue(s.over)
        XCTAssertEqual(Practice.summaryLine(s), "2 of 3 done. Try the rest any time: Settings → About → Practice.")
        var t = Practice.next(Practice.State(Practice.Step.allCases), .stop)
        XCTAssertTrue(t.over)
        XCTAssertEqual(t.results[.text], .skipped)
        t = Practice.next(t, .go)
        XCTAssertTrue(t.over)
        XCTAssertEqual(Practice.summaryLine(Practice.State([])), "Nothing to practise on this iPhone yet.")
    }

    func testPracticeWordsArePlain() {
        let c = Practice.Ctx(pc: "Desk", pcOnline: true, pcVolume: true)
        for step in Practice.Step.allCases {
            let w = Practice.words(step, c)
            for s in [w.title, w.how, w.go, w.wait, w.ask, w.done, w.no] {
                XCTAssertNil(s.range(of: #"dynamic island|pomodoro|\bthe app\b"#, options: [.regularExpression, .caseInsensitive]), s)
                XCTAssertFalse(s.contains("\"") || s.contains("'"), s)
            }
        }
        XCTAssertTrue(Practice.words(.text, c).how.contains("“Hello from your phone”"))
    }
}
