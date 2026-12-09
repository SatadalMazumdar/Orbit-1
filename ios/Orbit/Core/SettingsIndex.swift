// SPDX-License-Identifier: GPL-3.0-or-later
import Foundation

/// The iPhone's Settings (SettingsView), as an index: each section and the settings in it, with a stable `id` that keys
/// its how-to (howto.json "phone", the same file the dashboard and Android read). `simple` = Simple shows it too.
/// Only what the iPhone has is here: a setting it lacks has no entry, so no how-to shows for it.
enum SettingsIndex {
    struct Item: Equatable {
        let id: String
        let section: String
        let label: String
        let simple: Bool
        /// The Features switch it belongs to (features.json id), or nil: off hides it.
        var feature: String? = nil
    }

    static let items: [Item] = [
        // The first rows of Settings (OrbitPower.swift); never a feature's.
        Item(id: "orbit-off", section: "power", label: "Turn Orbit off", simple: true),
        Item(id: "features", section: "features", label: "Features", simple: true),
        Item(id: "paired-pcs", section: "pcs", label: "Paired PCs", simple: true),
        Item(id: "home-look", section: "home", label: "Home look", simple: true),
        Item(id: "home-network", section: "connections", label: "Home network", simple: false),
        Item(id: "permissions", section: "privacy", label: "Permissions and privacy", simple: true),
        Item(id: "push", section: "push", label: "Notifications while closed", simple: true, feature: "push"),
        Item(id: "name", section: "phone", label: "Name", simple: true),
        Item(id: "orbit-id", section: "phone", label: "Orbit ID", simple: false),
        Item(id: "version", section: "phone", label: "Version", simple: true),
        Item(id: "iphone-limits", section: "about", label: "Not available on iPhone", simple: false),
        Item(id: "licences", section: "about", label: "Licence", simple: true),
        Item(id: "privacy-page", section: "about", label: "Privacy", simple: true),
    ]

    /// The settings of `section` showing now: in Simple only the Simple ones, in Advanced all, in index order; none of
    /// a feature that is `off` (Features).
    static func shown(_ section: String, advanced: Bool, off: Set<String> = []) -> [Item] {
        items.filter { $0.section == section && (advanced || $0.simple) && !($0.feature.map(off.contains) ?? false) }
    }
}
