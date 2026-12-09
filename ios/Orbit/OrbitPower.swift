// SPDX-License-Identifier: GPL-3.0-or-later
import SwiftUI
import UIKit
import WidgetKit

/// The words of Turn Orbit off, the same as on Android (OrbitOffUi.kt).
enum OrbitOffText {
    static let title = "Orbit is off"
    static let turnOff = "Turn Orbit off"
    static let turnOn = "Turn Orbit on"
    static let ask = "Turn Orbit off?"
    static let askLine = "Nothing syncs, shows or makes a sound on this iPhone until you turn it on. Your PCs see it as off."
    static let offLine = "Nothing syncs, shows or makes a sound on this iPhone until you turn it on."
}

/// Turn Orbit off on this iPhone (Core/OrbitOff.swift has the switch and the one request gate).
extension Store {
    /// Off: push is unregistered while requests still go out (Apple, the relay, the PCs; its switch comes back on
    /// with Orbit), the switch is stored, the PCs get one goodbye report each (at most 2 s, then nothing), ringing
    /// stops, and the 10 s loop ends (OrbitApp's task depends on `orbitOff`). The mic and screen sessions close with
    /// their screens, which Home no longer shows; their requests are refused from here on.
    func turnOrbitOff() async {
        guard !OrbitOff.isOff else { return }
        let push = PushCenter.shared
        push.store = self
        if push.on {
            await push.turnOff()
            OrbitOff.store.set(true, forKey: OrbitOff.pushKey)
        }
        guard OrbitOff.set(true) else { return }
        orbitOff = true
        stopRinging()
        let version = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "0"
        let bye = OrbitOff.goodbye(id: phoneId, name: phoneName, version: version, time: IDs.iso(Date()))
        let clients = agents.map { client($0) }
        await OrbitOff.$bypass.withValue(true) {
            await withTaskGroup(of: Void.self) { race in
                race.addTask {
                    await withTaskGroup(of: Void.self) { all in
                        for c in clients { all.addTask { try? await c.report(bye) } }
                    }
                }
                race.addTask { try? await Task.sleep(nanoseconds: UInt64(OrbitOff.goodbyeSeconds * 1_000_000_000)) }
                await race.next()
                race.cancelAll()
            }
        }
        WidgetCenter.shared.reloadAllTimelines()
    }

    /// On: everything comes back and catches up (a refresh now), push included when it was on.
    func turnOrbitOn() async {
        guard OrbitOff.set(false) else { return }
        orbitOff = false
        if OrbitOff.store.bool(forKey: OrbitOff.pushKey) {
            OrbitOff.store.removeObject(forKey: OrbitOff.pushKey)
            PushCenter.shared.store = self
            await PushCenter.shared.turnOn()
        }
        WidgetCenter.shared.reloadAllTimelines()
        await refresh(force: true)
    }
}

/// Home while Orbit is off: what it means and Turn on. Settings stays in the bar.
struct OrbitOffView: View {
    @EnvironmentObject var store: Store
    @State private var busy = false

    var body: some View {
        VStack(spacing: 16) {
            Spacer()
            Image(systemName: "power").font(.system(size: 44, weight: .regular)).foregroundStyle(.secondary)
            Text(OrbitOffText.title).font(.title2.weight(.semibold))
            Text(OrbitOffText.offLine).font(.callout).foregroundStyle(.secondary).multilineTextAlignment(.center)
            Button {
                busy = true
                Task { await store.turnOrbitOn(); busy = false }
            } label: {
                Text(OrbitOffText.turnOn).frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .disabled(busy)
            Spacer()
        }
        .padding(24)
    }
}

/// The first rows of Settings: Turn Orbit off / on, and the Features switches.
struct OrbitPowerSection: View {
    @EnvironmentObject var store: Store
    @State private var askOff = false

    var body: some View {
        Section {
            if store.orbitOff {
                Button(OrbitOffText.turnOn) { Task { await store.turnOrbitOn() } }
            } else {
                Button(OrbitOffText.turnOff, role: .destructive) { askOff = true }
            }
        } footer: {
            Text(store.orbitOff ? OrbitOffText.offLine : "Orbit is on. Turn it off to stop everything on this iPhone.")
        }
        .confirmationDialog(OrbitOffText.ask, isPresented: $askOff, titleVisibility: .visible) {
            Button(OrbitOffText.turnOff, role: .destructive) { Task { await store.turnOrbitOff() } }
        } message: {
            Text(OrbitOffText.askLine)
        }
    }
}

/// Settings → Features: one row per feature, name and what you get, a switch. Push is its own switch (PushCenter),
/// whose row leads to the flow it always had; the others are Features' own.
struct FeaturesSection: View {
    @ObservedObject private var push = PushCenter.shared
    @State private var tick = 0
    private static let list: [Features.Feature] =
        Features.parse(Bundle.main.url(forResource: "features", withExtension: "json").flatMap { try? Data(contentsOf: $0) })

    var body: some View {
        Section {
            ForEach(Self.list, id: \.id) { f in
                Toggle(isOn: binding(f.id)) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(f.name)
                        Text(f.line).font(.caption).foregroundStyle(.secondary)
                    }
                }
            }
        } header: {
            Text("Features")
        } footer: {
            Text("Turn off what you don’t use. Its settings are kept for when you turn it back on.")
        }
        .id(tick)
    }

    private func binding(_ id: String) -> Binding<Bool> {
        if id == "push" {
            return Binding(get: { push.on }, set: { on in Task { if on { await push.turnOn() } else { await push.turnOff() } } })
        }
        return Binding(get: { Features.isOn(id) }, set: { Features.set(id, on: $0); tick += 1 })
    }
}
