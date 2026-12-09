// SPDX-License-Identifier: GPL-3.0-or-later
import Foundation
import XCTest
#if canImport(OrbitCore)
@testable import OrbitCore
#else
@testable import Orbit
#endif

/// Feature pages (FEATPAGES): Settings → Features → a row opens that feature's page, and a setting that names a
/// feature (SettingsIndex `feature`) is on that page and in no section of Settings' list.
final class FeaturePagesTests: XCTestCase {
    private static let root = URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent()
        .deletingLastPathComponent()

    private func iosFeatures() throws -> [Features.Feature] {
        let data = try Data(contentsOf: Self.root.appendingPathComponent("agent/web/ui/src/lib/shared/features.json"))
        return Features.parse(data)
    }

    func testTheIndexDecidesThePage() {
        for i in SettingsIndex.items {
            if let f = i.feature {
                XCTAssertEqual(i.section, SettingsIndex.page(f), i.id)
                XCTAssertEqual(SettingsIndex.feature(ofPage: i.section), f, i.id)
            } else {
                XCTAssertNil(SettingsIndex.feature(ofPage: i.section), i.id)
            }
        }
        XCTAssertEqual(SettingsIndex.page("push"), "feature:push")
        XCTAssertNil(SettingsIndex.feature(ofPage: "phone"))
    }

    func testEveryPageIsAnIPhoneFeature() throws {
        let ids = Set(try iosFeatures().map(\.id))
        XCTAssertFalse(ids.isEmpty)
        for i in SettingsIndex.items {
            if let f = i.feature { XCTAssertTrue(ids.contains(f), "\(i.id): \(f) isn't an iPhone feature") }
        }
    }

    // An old section id opens where its rows went; a section that stays opens itself.
    func testOldSectionsResolve() {
        XCTAssertEqual(SettingsIndex.resolve("push"), SettingsIndex.page("push"))
        XCTAssertEqual(SettingsIndex.resolve("phone"), "phone")
        for (old, to) in SettingsIndex.moved {
            XCTAssertTrue(SettingsIndex.items.allSatisfy { $0.section != old }, "\(old) still has rows")
            XCTAssertTrue(SettingsIndex.items.contains { $0.section == to }, "\(to) has no rows")
        }
    }

    // The page's "How to" and Simple: the same items, the same Simple flags; nothing of the page in another section.
    func testAPageShowsOnlyItsOwnSettings() {
        let push = SettingsIndex.page("push")
        XCTAssertEqual(SettingsIndex.shown(push, advanced: false).map(\.id), ["push"])
        XCTAssertEqual(SettingsIndex.advancedCount(push), 0)
        XCTAssertTrue(SettingsIndex.shown(push, advanced: true, off: ["push"]).isEmpty)
        for s in ["pcs", "home", "connections", "privacy", "phone", "about"] {
            XCTAssertTrue(SettingsIndex.shown(s, advanced: true).allSatisfy { $0.feature == nil }, s)
        }
        // Simple shows the same settings as before: 10 of 13.
        XCTAssertEqual(SettingsIndex.items.filter(\.simple).count, 10)
        XCTAssertEqual(SettingsIndex.items.count, 13)
    }
}
