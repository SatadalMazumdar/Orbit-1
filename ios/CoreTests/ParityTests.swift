// SPDX-License-Identifier: GPL-3.0-or-later
import Foundation
import XCTest
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif
#if canImport(OrbitCore)
@testable import OrbitCore
#else
@testable import Orbit
#endif

/// The iPhone's Android-parity features: clipboard sync, commands, Home, calendar, battery, Do Not Disturb sync and
/// screenshots (Core only; fakes, nothing reaches a PC).
final class ParityTests: XCTestCase {
    private var suite = ""

    override func setUp() {
        suite = "parity-tests-\(UUID().uuidString)"
        OrbitOff.store = UserDefaults(suiteName: suite)!
    }

    override func tearDown() {
        OrbitOff.store.removePersistentDomain(forName: suite)
        OrbitOff.store = .standard
    }

    private func client(_ t: FakeTransport) -> AgentClient {
        var c = AgentClient(host: "100.101.102.103", port: 17800, token: "tok", name: "Desk")
        c.transport = t
        c.tailscaleUp = { true }
        return c
    }

    private func body(_ req: URLRequest?) throws -> [String: Any] {
        try XCTUnwrap(JSONSerialization.jsonObject(with: try XCTUnwrap(req?.httpBody)) as? [String: Any])
    }

    // MARK: Features

    func testNewFeaturesThatNeedAPermissionStartOff() {
        XCTAssertFalse(Features.isOn("calendar"))
        XCTAssertFalse(Features.isOn("clipboard"))
        XCTAssertFalse(Features.isOn("screenshots"))
        XCTAssertTrue(Features.isOn("remote"))
        XCTAssertTrue(Features.isOn("commands"))
        Features.set("calendar", on: true)
        XCTAssertTrue(Features.isOn("calendar"))
        Features.set("calendar", on: false)
        XCTAssertFalse(Features.isOn("calendar"))
        Features.set("home", on: false)
        XCTAssertFalse(Features.isOn("home"))
    }

    // MARK: Clipboard sync

    func testClipSyncSendsOnlyNewTextAndNeverAnEcho() {
        var c = ClipSync()
        XCTAssertFalse(c.changed(5), "the first look only records")
        XCTAssertFalse(c.changed(5))
        XCTAssertTrue(c.changed(6))
        XCTAssertTrue(c.shouldSend("hello", hash: "h1", types: ["public.utf8-plain-text"]))
        XCTAssertFalse(c.shouldSend("hello", hash: "h1", types: []), "same text twice")
        XCTAssertFalse(c.shouldSend("pw", hash: "h2", types: [ClipSync.concealedType]), "a password manager's secret")
        XCTAssertFalse(c.shouldSend("  \n", hash: "h3", types: []))
        XCTAssertFalse(c.shouldSend(String(repeating: "a", count: ClipSync.maxBytes + 1), hash: "h4", types: []))
        c.received(hash: "h5", changeCount: 9)
        XCTAssertFalse(c.changed(9), "Orbit's own write isn't a change")
        XCTAssertFalse(c.shouldSend("from pc", hash: "h5", types: []), "never sent back")

        let m = ClipSync.message("hello", hash: "h1", from: "ios-1", now: Date())
        XCTAssertEqual(m.type, "clipboard")
        XCTAssertEqual(m.to, "*")
        XCTAssertEqual(m.body?.auto, true)
        XCTAssertEqual(m.body?.hash, "h1")
    }

    func testAnAutomaticClipGoesOnTheClipboardOnlyWithTheFeatureOn() {
        let m = Msg(id: "a1", type: "clipboard", from: "pc", fromName: "Desk", to: "*", time: IDs.iso(Date()),
                    body: MsgBody(text: "copied", auto: true, hash: "hh"))
        var off = InboxState()
        off.apply([m], now: Date())
        XCTAssertNil(off.autoClip)
        XCTAssertEqual(off.received.count, 1, "off: shown, copied on a tap as before")

        Features.set("clipboard", on: true)
        var on = InboxState()
        on.apply([m], now: Date())
        XCTAssertTrue(on.received.isEmpty)
        XCTAssertEqual(on.takeAutoClip()?.text, "copied")
        XCTAssertNil(on.takeAutoClip(), "once")

        var secret = InboxState()
        var s = m
        s.id = "a2"
        s.body?.sensitive = true
        secret.apply([s], now: Date())
        XCTAssertNil(secret.autoClip, "a code is never applied by itself")
    }

    // MARK: Commands

    func testCommandsWordsAndRoutes() async throws {
        XCTAssertTrue(RunCommands.validId("abcd1234"))
        XCTAssertFalse(RunCommands.validId("../x"))
        XCTAssertFalse(RunCommands.validId("ABCD"))
        XCTAssertEqual(RunCommands.word("failed", exit: 3), "Failed, exit 3")
        XCTAssertEqual(RunCommands.took(48_000), "48 s")
        XCTAssertEqual(RunCommands.took(185_000), "3 min 5 s")
        XCTAssertEqual(RunCommands.took(400), "0.4 s")
        XCTAssertEqual(RunCommands.line(nil), "Not run yet")
        XCTAssertEqual(RunCommands.line(PhoneRun(id: "r", state: "done", exit: 0, ms: 2000)), "Worked in 2 s")
        XCTAssertTrue(RunCommands.offered(PCFeatures(on: ["commands"], off: [])))
        XCTAssertFalse(RunCommands.offered(PCFeatures(on: [], off: ["commands"])))
        XCTAssertFalse(RunCommands.offered(nil))

        let t = FakeTransport([
            .success((200, #"{"commands":[{"id":"abcd1234","name":"Build","oneTap":true}],"ask":true}"#)),
            .success((200, #"{"id":"run1","state":"running","ms":10}"#)),
        ])
        let list = try await client(t).commands()
        XCTAssertEqual(list.commands?.first?.title, "Build")
        XCTAssertEqual(list.ask, true)
        let run = try await client(t).startCommand("abcd1234")
        XCTAssertTrue(run.isRunning)
        XCTAssertEqual(t.sent.last?.url?.path, "/api/run/commands/abcd1234")
        XCTAssertEqual(t.sent.last?.httpMethod, "POST")
        do {
            _ = try await client(t).startCommand("../etc")
            XCTFail("a bad id reached a URL")
        } catch {}
        XCTAssertEqual(t.count, 2)
    }

    // MARK: Home

    func testHomeGroupsLinesAndControl() async throws {
        let json = #"{"on":true,"running":true,"devices":[{"id":"l1","name":"Desk lamp","kind":"light","state":{"online":true,"on":true,"brightness":40}},{"id":"s1","name":"Door","kind":"sensor","armed":true,"state":{"online":true,"sensor":"open"}},{"id":"x","name":"Hidden","kind":"plug","hidden":true},{"id":"w","name":"Weird","kind":"toaster","state":{"online":false}}],"cameras":[{"id":"c1","name":"Porch","armed":true,"motion":{"watching":true}}],"scenes":[{"id":"sc","name":"Movie"}]}"#
        let v = try JSONDecoder().decode(HomeState.self, from: Data(json.utf8))
        let g = SmartHome.groups(v.devices ?? [])
        XCTAssertEqual(g.map(\.0), ["Lights", "Sensors", "Other"])
        XCTAssertEqual(SmartHome.line(v.devices![0]), "On · 40%")
        XCTAssertEqual(SmartHome.line(v.devices![1]), "Open · armed")
        XCTAssertEqual(SmartHome.line(v.devices![3]), "Offline")
        XCTAssertTrue(SmartHome.switchable(v.devices![0]))
        XCTAssertFalse(SmartHome.switchable(v.devices![1]))
        XCTAssertEqual(SmartHome.motionLine(v.cameras![0]), "Watching for motion")
        XCTAssertEqual(SmartHome.nudge(21.3, up: true), 22)

        let t = FakeTransport([.success((200, #"{"online":true,"on":false}"#))])
        let s = try await client(t).homeControl("l1", HomeCommand(on: false))
        XCTAssertEqual(s.on, false)
        XCTAssertEqual(t.sent.first?.url?.path, "/api/home/devices/l1/control")
        let b = try body(t.sent.first)
        XCTAssertEqual(b["on"] as? Bool, false)
        XCTAssertNil(b["toggle"], "only the fields set are sent")
    }

    // MARK: Calendar

    func testCalendarBuildsTheSameListAsAndroid() {
        let now = Date(timeIntervalSince1970: 1_800_000_000)
        func row(_ id: String, _ begin: TimeInterval, _ len: TimeInterval, title: String? = "Standup", allDay: Bool = false,
                 declined: Bool = false, location: String? = nil, notes: String? = nil) -> CalendarSync.Row {
            CalendarSync.Row(eventId: id, begin: now.addingTimeInterval(begin), end: now.addingTimeInterval(begin + len), title: title,
                             location: location, notes: notes, url: nil, allDay: allDay, busy: true, cancelled: false, declined: declined)
        }
        let rows = [
            row("b", 3600, 900, title: " \u{7}Review\n"),
            row("a", 600, 900, location: "Room 4", notes: "Join https://example.com/x then https://meet.google.com/abc-defg-hij."),
            row("c", -7200, 900), // ended
            row("d", 100, 900, allDay: true),
            row("e", 100, 900, declined: true),
            row("f", 100, 0), // zero length
            row("a", 600, 900), // the same occurrence twice
            row("g", 7200, 900, title: ""),
        ]
        let ev = CalendarSync.build(rows, now: now)
        XCTAssertEqual(ev.map(\.title), ["Standup", "Review", "Busy"])
        XCTAssertEqual(ev[0].url, "https://meet.google.com/abc-defg-hij")
        XCTAssertEqual(ev[0].location, "Room 4")
        XCTAssertEqual(ev[0].id, "a:\(Int64(now.addingTimeInterval(600).timeIntervalSince1970 * 1000))")
        XCTAssertNil(ev[1].url)
        XCTAssertEqual(MeetingLinks.find("http://zoom.us/j/1", "see https://acme.zoom.us/j/123)."), "https://acme.zoom.us/j/123")
        XCTAssertEqual(MeetingLinks.service("https://teams.microsoft.com/l/x"), "Microsoft Teams")

        let m = CalendarSync.message(ev, from: "ios-1", now: now)
        XCTAssertEqual(m.type, "calendar_sync")
        XCTAssertEqual(m.body?.events?.count, 3)
        XCTAssertTrue(CalendarSync.due(ev, last: nil, lastAt: nil, now: now))
        XCTAssertFalse(CalendarSync.due(ev, last: ev, lastAt: now, now: now.addingTimeInterval(60)))
        XCTAssertFalse(CalendarSync.due([], last: ev, lastAt: now, now: now.addingTimeInterval(5)), "10 s apart")
        XCTAssertTrue(CalendarSync.due([], last: ev, lastAt: now, now: now.addingTimeInterval(11)))
        XCTAssertTrue(CalendarSync.due(ev, last: ev, lastAt: now, now: now.addingTimeInterval(CalendarSync.period)))
    }

    // MARK: Battery, Do Not Disturb, screenshots

    func testBatteryWatchTellsOncePerCrossing() {
        var w = BatteryWatch()
        func d(_ lvl: Int, charging: Bool = false) -> Device {
            Device(id: "pc", name: "Laptop", online: true, battery: Battery(level: lvl, charging: charging))
        }
        XCTAssertEqual(w.check([d(40)], phoneId: "ios-1").count, 0)
        XCTAssertEqual(w.check([d(15)], phoneId: "ios-1").map(\.id), ["pc"])
        XCTAssertEqual(w.check([d(12)], phoneId: "ios-1").count, 0, "once")
        XCTAssertEqual(w.check([d(12, charging: true)], phoneId: "ios-1").count, 0)
        XCTAssertEqual(w.check([d(11)], phoneId: "ios-1").count, 1, "again after charging")
        XCTAssertEqual(w.check([Device(id: "ios-1", name: "Me", battery: Battery(level: 3))], phoneId: "ios-1").count, 0)

        let r = PhoneBattery.report(id: "ios-1", name: "iPhone", version: "5", level: 140, charging: true, now: Date())
        XCTAssertEqual(r.battery?.level, 100)
        XCTAssertEqual(r.os, "ios")
    }

    func testDndSyncMessage() {
        let m = DndSync.message(on: true, phoneId: "ios-1", now: Date())
        XCTAssertEqual(m.type, "dnd_sync")
        XCTAssertEqual(m.to, "*")
        XCTAssertEqual(m.body?.on, true)
        XCTAssertEqual(m.body?.device, "ios-1")
        XCTAssertNotNil(m.body?.at)
    }

    func testScreenshotWatchSendsEachNewOneOnce() async throws {
        let now = Date()
        var w = ScreenshotWatch()
        let first = w.pick([("old", now.addingTimeInterval(-3600)), ("new", now.addingTimeInterval(-5))], now: now)
        XCTAssertEqual(first, ["new"], "the first look ever: only under a minute old")
        XCTAssertEqual(w.pick([("old", now), ("new", now), ("next", now)], now: now), ["next"])
        // Back after ten minutes away: what was taken meanwhile goes, once.
        let later = now.addingTimeInterval(600)
        var back = ScreenshotWatch(since: w.since)
        XCTAssertEqual(back.pick([("away", now.addingTimeInterval(300)), ("before", now.addingTimeInterval(-300))], now: later), ["away"])
        let tz = TimeZone(identifier: "UTC")!
        XCTAssertEqual(ScreenshotWatch.name(Date(timeIntervalSince1970: 0), ext: "png", timeZone: tz), "Screenshot 1970-01-01 00.00.00.png")

        let t = FakeTransport([.success((200, #"{"ok":true,"saved":"a.png"}"#))])
        let r = try await client(t).phoneScreenshot(Data([0x89, 0x50]), name: "Screenshot 1.png")
        XCTAssertEqual(r.saved, "a.png")
        XCTAssertEqual(t.sent.first?.value(forHTTPHeaderField: "X-Orbit-Name"), "Screenshot%201.png")
    }
}
