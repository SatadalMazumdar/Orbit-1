// SPDX-License-Identifier: GPL-3.0-or-later
import SwiftUI

@main
struct OrbitApp: App {
    @UIApplicationDelegateAdaptor(OrbitAppDelegate.self) private var appDelegate
    @StateObject private var store = Store()
    @UIApplicationDelegateAdaptor(OrbitAppDelegate.self) private var appDelegate
    @Environment(\.scenePhase) private var phase

    var body: some Scene {
        WindowGroup {
            HomeView()
                .modifier(AppExtras())
                .environmentObject(store)
                // The iPhone Camera scans the PC's QR code and opens orbit://pair here. Never pairs silently:
                // the confirmation sheet shows the PC's name and address first (docs/PROTOCOL.md 19.2).
                .onOpenURL { url in
                    switch PairLink.parse(url) {
                    case .success(let link):
                        store.pendingLink = link
                    case .failure(let p):
                        if url.scheme?.lowercased() == "orbit" { store.toast = PairLink.explain(p) }
                    }
                }
                .task(id: phase) {
                    // Foreground refresh every 10 s (docs/PROTOCOL.md 8); iOS suspends the app in the background.
                    guard phase == .active else { return }
                    PushCenter.shared.store = store
                    await PushCenter.shared.sync(force: false) // iPhone push, when turned on (Push/PushCenter.swift)
                    while !Task.isCancelled {
                        await store.refresh()
                        try? await Task.sleep(nanoseconds: 10_000_000_000)
                    }
                }
        }
    }
}
