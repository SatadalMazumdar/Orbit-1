// SPDX-License-Identifier: GPL-3.0-or-later
import SwiftUI

struct SettingsView: View {
    /// What the iPhone app can't do (README "iPhone (experimental)" lists the same, with the reasons).
    static let iPhoneLimits = [
        "Runs only while open: no background status, widgets or rings while closed",
        "No notification mirroring, SMS or calls from your PCs (iOS doesn't let apps read them)",
        "No automatic clipboard sync: send it with Send, receive with Copy",
        "No files yet",
        "No left-behind alerts, location sharing or accessory battery",
        "No Orbit Notes yet",
    ]

    @EnvironmentObject var store: Store
    @Environment(\.dismiss) private var dismiss
    @State private var showPermissions = false
    @State private var showCustomise = false
    @AppStorage(HomeLayout.key) private var homeLayout = ""
    /// Simple (what a new install shows) or Advanced, as in Settings on the PC and on Android: this iPhone's own
    /// choice. Simple leaves out Home network, the Orbit ID and the list of what iPhone can't do; hiding changes nothing.
    @AppStorage("settingsAdvanced") private var advanced = false

    var body: some View {
        NavigationStack {
            List {
                Section {
                    Picker("View", selection: $advanced) {
                        Text("Simple").tag(false)
                        Text("Advanced").tag(true)
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                }
                Section("Paired PCs") {
                    if store.agents.isEmpty { Text("None yet").foregroundStyle(.secondary) }
                    ForEach(store.agents) { a in
                        VStack(alignment: .leading) {
                            Text(a.name)
                            Text(store.health.needsPair.contains(a.id) ? "Removed on the PC: pair it again"
                                 : a.host.isEmpty ? "Home network" : "\(a.host):\(String(a.port))")
                                .font(.caption.monospaced()).foregroundStyle(.secondary)
                        }
                        .swipeActions {
                            Button("Remove", role: .destructive) { store.unpair(a) }
                        }
                    }
                }
                Section("Home") {
                    // The same sheet as Customise Home in Home's bar.
                    Button { showCustomise = true } label: {
                        HStack {
                            Text("Home look").foregroundStyle(.primary)
                            Spacer()
                            Text(HomePrefs.summary(HomePrefs.read(homeLayout))).foregroundStyle(.secondary)
                            Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(.tertiary)
                        }
                    }
                }
                if advanced { HomeNetworkSection(home: store.home) }
                Section {
                    Button { showPermissions = true } label: { Label("Permissions and privacy", systemImage: "hand.raised") }
                } footer: {
                    Text(Privacy.line)
                }
                PushSettingsSection()
                Section {
                    LabeledContent("Name", value: store.phoneName)
                    if advanced { LabeledContent("Orbit ID", value: store.phoneId) }
                    LabeledContent("Version", value: Store.version)
                } header: {
                    Text("This iPhone")
                } footer: {
                    if !advanced { moreInAdvanced(1) }
                }
                Section {
                    HStack {
                        Text("Orbit for iPhone")
                        Spacer()
                        Text("Experimental")
                            .font(.caption.weight(.semibold))
                            .padding(.horizontal, 8).padding(.vertical, 3)
                            .background(Capsule().fill(Color.orange.opacity(0.18)))
                            .foregroundStyle(.orange)
                            .accessibilityLabel("Experimental")
                    }
                    if advanced {
                    Text("While it is open it shows your devices with battery and online state, runs lock, sleep, media, volume, power, wake, ring and shortcuts, sends text and links to your PCs, shows what they send you, and answers your AI agents' questions.")
                        .font(.footnote).foregroundStyle(.secondary)
                    VStack(alignment: .leading, spacing: 4) {
                        Text("Not available on iPhone").font(.footnote.weight(.semibold))
                        ForEach(SettingsView.iPhoneLimits, id: \.self) { l in
                            Label(l, systemImage: "minus.circle").font(.footnote).foregroundStyle(.secondary)
                        }
                    }
                    }
                    // Licence: Orbit's own code only (the iPhone app has no third-party code); a Markdown link in Text.
                    Text("Copyright © Orbit contributors. Orbit is free software under the GNU GPL, version 3 or later, and comes with no warranty. [Licence](https://www.gnu.org/licenses/gpl-3.0.html) · [App Store permission](https://github.com/pyANSH/Orbit/blob/main/LICENSE-APPSTORE.md) · [Source code](https://github.com/pyANSH/Orbit)")
                        .font(.footnote).foregroundStyle(.secondary)
                    // Privacy: the privacy page (PRIVACY.md in the repository), in the browser.
                    Link(destination: URL(string: "https://github.com/pyANSH/Orbit/blob/main/PRIVACY.md")!) {
                        Label("Privacy", systemImage: "hand.raised")
                    }
                } header: {
                    Text("About")
                } footer: {
                    if !advanced { moreInAdvanced(1) }
                }
            }
            .navigationTitle("Settings")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } } }
            .sheet(isPresented: $showPermissions) { PermissionsView(firstRun: false) }
            .sheet(isPresented: $showCustomise) { HomeCustomise() }
        }
    }

    /// The quiet last line of a section in Simple: shows Advanced; the list stays where it is.
    private func moreInAdvanced(_ count: Int) -> some View {
        Button("\(count) more in Advanced") { advanced = true }
            .font(.footnote)
    }
}
