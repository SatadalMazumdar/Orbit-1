// SPDX-License-Identifier: GPL-3.0-or-later
import SwiftUI
import UIKit

/// The first page (and Settings → Permissions and privacy): everything the iPhone app needs, in one place, with
/// what it is for and its state, and the privacy promise. Nothing is forced: Continue is always there.
///
/// On iPhone, Orbit needs no system permission: it talks to your PCs over Tailscale, which iOS treats as a VPN, not
/// the local network (so no Local Network prompt), it shows nothing while closed (so no notifications), and it reads
/// the clipboard only through the system Paste button (so no paste prompt). The one thing it needs is Tailscale.
struct PermissionsView: View {
    /// The Tailscale app on the App Store (it shows Open when it is installed).
    static let tailscaleURL = URL(string: "https://apps.apple.com/app/tailscale/id1470499037")!

    let firstRun: Bool
    @EnvironmentObject var store: Store
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openURL) private var openURL
    @Environment(\.scenePhase) private var phase
    @State private var showDetails = false

    var body: some View {
        NavigationStack {
            List {
                Section {
                    VStack(alignment: .leading, spacing: 10) {
                        Label("Private by design", systemImage: "lock.shield.fill")
                            .font(.headline)
                            .foregroundStyle(.green)
                        Text(Privacy.line)
                            .font(.subheadline)
                        Button("What leaves this device") { showDetails = true }
                            .font(.footnote.weight(.semibold))
                            .buttonStyle(.borderless)
                    }
                    .padding(.vertical, 4)
                }
                Section {
                    PermissionRow(icon: "network", title: "Tailscale",
                                  why: "Connects this iPhone to your PCs and Macs, encrypted, wherever you are. Install it and sign in with the same account as your PCs.",
                                  state: store.tailscaleUp ? .on : .off(onText: "Not connected")) {
                        openURL(Self.tailscaleURL)
                    } actionTitle: {
                        store.tailscaleUp ? nil : "Open Tailscale"
                    }
                } header: {
                    Text("What Orbit needs")
                }
                Section {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("No other permissions")
                            .font(.subheadline.weight(.semibold))
                        Text("Orbit for iPhone doesn't ask for notifications, location, contacts, photos, camera, microphone, Bluetooth or Local Network. It reads your clipboard only when you tap Paste.")
                            .font(.footnote).foregroundStyle(.secondary)
                    }
                    .padding(.vertical, 2)
                    Button("Orbit in iPhone Settings") {
                        if let u = URL(string: UIApplication.openSettingsURLString) { openURL(u) }
                    }
                    .font(.footnote)
                }
                Section {
                    Button {
                        store.welcomeDone = true
                        dismiss()
                    } label: {
                        Text(firstRun ? "Continue" : "Done").frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.large)
                    .listRowBackground(Color.clear)
                    .listRowInsets(EdgeInsets())
                }
            }
            .navigationTitle(firstRun ? "Welcome to Orbit" : "Permissions and privacy")
            .navigationBarTitleDisplayMode(.inline)
            .sheet(isPresented: $showDetails) { PrivacyDetailsView() }
            .task(id: phase) {
                // Coming back from the Tailscale app: show its new state at once, then keep it current.
                guard phase == .active else { return }
                while !Task.isCancelled {
                    await store.checkTailscale()
                    try? await Task.sleep(nanoseconds: 2_000_000_000)
                }
            }
        }
    }
}

/// One row: what it is, what it is for, its state, and a button when there is something to do.
struct PermissionRow: View {
    enum Status: Equatable {
        case on
        case off(onText: String)
    }

    let icon: String
    let title: String
    let why: String
    let state: Status
    let action: () -> Void
    let actionTitle: () -> String?

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Label(title, systemImage: icon).font(.body.weight(.semibold))
                Spacer()
                switch state {
                case .on:
                    Label("Connected", systemImage: "checkmark.circle.fill")
                        .font(.caption.weight(.semibold)).foregroundStyle(.green)
                case .off(let text):
                    Label(text, systemImage: "exclamationmark.circle.fill")
                        .font(.caption.weight(.semibold)).foregroundStyle(.orange)
                }
            }
            Text(why).font(.footnote).foregroundStyle(.secondary)
            if let t = actionTitle() {
                Button(t, action: action)
                    .font(.footnote.weight(.semibold))
                    .buttonStyle(.borderless)
            }
        }
        .padding(.vertical, 4)
    }
}

/// "What leaves this device" (docs/TRANSPARENCY.md, iPhone).
struct PrivacyDetailsView: View {
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            List {
                Section {
                    Text(Privacy.line).font(.subheadline)
                }
                ForEach(Privacy.details) { d in
                    Section(d.title) {
                        Text(d.text).font(.footnote)
                    }
                }
            }
            .navigationTitle("What leaves this device")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } } }
        }
    }
}
