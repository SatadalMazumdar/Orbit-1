// SPDX-License-Identifier: GPL-3.0-or-later
import SwiftUI

/// Settings' "How to" (Core/HowTo.swift, Core/SettingsIndex.swift): a button in each section's header opens a card at
/// the top of that section with one row per setting showing now (Simple or Advanced): its name, what it does, and
/// “Try: …”. A row scrolls to its setting and lights it up for a moment. Set by SettingsView through the environment;
/// without it (elsewhere) nothing extra shows.
@MainActor
final class HowToState: ObservableObject {
    /// howto.json's "phone" half for an iPhone; empty when the file is missing or bad.
    static let texts: [String: HowTo] = HowTo.parse(
        Bundle.main.url(forResource: "howto", withExtension: "json").flatMap { try? Data(contentsOf: $0) })

    @Published var open: Set<String> = []
    @Published var lit: String?
    /// A row asked to scroll to this setting (SettingsView's ScrollViewReader does it).
    @Published var target: String?
    @Published var advanced = false

    struct Row: Identifiable {
        let item: SettingsIndex.Item
        let how: HowTo
        var id: String { item.id }
    }

    func rows(_ section: String) -> [Row] {
        SettingsIndex.shown(section, advanced: advanced).compactMap { i in Self.texts[i.id].map { Row(item: i, how: $0) } }
    }

    func toggle(_ section: String) {
        if open.contains(section) { open.remove(section) } else { open.insert(section) }
    }

    func pick(_ id: String) {
        target = id
        lit = id
        Task {
            try? await Task.sleep(nanoseconds: 1_600_000_000)
            if lit == id { lit = nil }
        }
    }
}

private struct HowToKey: EnvironmentKey {
    static let defaultValue: HowToState? = nil
}

extension EnvironmentValues {
    var howTo: HowToState? {
        get { self[HowToKey.self] }
        set { self[HowToKey.self] = newValue }
    }
}

/// A section header: its title, and "How to" on the right when the section has how-tos.
struct HowToTitle: View {
    @Environment(\.howTo) private var how
    let title: String
    let section: String

    init(_ title: String, section: String) {
        self.title = title
        self.section = section
    }

    @ViewBuilder var body: some View {
        if let how {
            HowToTitleBody(how: how, title: title, section: section)
        } else {
            Text(title)
        }
    }
}

private struct HowToTitleBody: View {
    @ObservedObject var how: HowToState
    let title: String
    let section: String

    var body: some View {
        HStack {
            Text(title)
            Spacer()
            if !how.rows(section).isEmpty {
                Button(how.open.contains(section) ? "Hide" : "How to") { how.toggle(section) }
                    .font(.footnote)
                    .textCase(nil)
            }
        }
    }
}

/// The card at the top of a section, while its "How to" is open.
struct HowToRows: View {
    @Environment(\.howTo) private var how
    let section: String

    @ViewBuilder var body: some View {
        if let how { HowToRowsBody(how: how, section: section) }
    }
}

private struct HowToRowsBody: View {
    @ObservedObject var how: HowToState
    let section: String

    @ViewBuilder var body: some View {
        if how.open.contains(section) {
            ForEach(how.rows(section)) { r in
                Button { how.pick(r.item.id) } label: {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(r.item.label).font(.subheadline.weight(.semibold)).foregroundStyle(.primary)
                        Text(r.how.how).font(.footnote).foregroundStyle(.secondary)
                        Text("Try: \(r.how.eg)").font(.footnote).foregroundStyle(.secondary)
                    }
                }
            }
        }
    }
}

/// Marks the row of setting `id` (nil: none): the How to card scrolls to it and lights it up.
struct HowToTarget: ViewModifier {
    @Environment(\.howTo) private var how
    let id: String?

    @ViewBuilder func body(content: Content) -> some View {
        if let how, let id {
            content.modifier(HowToLit(how: how, id: id))
        } else {
            content
        }
    }
}

private struct HowToLit: ViewModifier {
    @ObservedObject var how: HowToState
    let id: String

    func body(content: Content) -> some View {
        content
            .id("set-" + id)
            .listRowBackground(how.lit == id ? Color.accentColor.opacity(0.16) : nil)
    }
}

extension View {
    func howToTarget(_ id: String?) -> some View { modifier(HowToTarget(id: id)) }
}
