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
    /// "How to" in each section (HowToViews.swift); Practice from About.
    @StateObject private var how = HowToState()
    @State private var showPractice = false
    /// The feature whose page is open (Settings → Features → its row).
    @State private var openFeature: String?

    var body: some View {
        NavigationStack {
            ScrollViewReader { proxy in
            List {
                // Turn Orbit off / on and Features: the first rows, in Simple and Advanced.
                OrbitPowerSection()
                FeaturesSection(open: $openFeature)
                Section {
                    Picker("View", selection: $advanced) {
                        Text("Simple").tag(false)
                        Text("Advanced").tag(true)
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                }
                Section {
                    HowToRows(section: "pcs")
                    if store.agents.isEmpty { Text("None yet").foregroundStyle(.secondary).howToTarget("paired-pcs") }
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
                        .howToTarget(a.id == store.agents.first?.id ? "paired-pcs" : nil)
                    }
                } header: {
                    HowToTitle("Paired PCs", section: "pcs")
                }
                Section {
                    HowToRows(section: "home")
                    // The same sheet as Customise Home in Home's bar.
                    Button { showCustomise = true } label: {
                        HStack {
                            Text("Home look").foregroundStyle(.primary)
                            Spacer()
                            Text(HomePrefs.summary(HomePrefs.read(homeLayout))).foregroundStyle(.secondary)
                            Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(.tertiary)
                        }
                    }
                    .howToTarget("home-look")
                } header: {
                    HowToTitle("Home", section: "home")
                }
                if advanced { HomeNetworkSection(home: store.home) }
                Section {
                    HowToRows(section: "privacy")
                    Button { showPermissions = true } label: { Label("Permissions and privacy", systemImage: "hand.raised") }
                        .howToTarget("permissions")
                } header: {
                    HowToTitle("Privacy", section: "privacy")
                } footer: {
                    Text(Privacy.line)
                }
                // Notifications while closed is on its feature's page now (Features → its row: FeaturePageView).
                Section {
                    HowToRows(section: "phone")
                    LabeledContent("Name", value: store.phoneName).howToTarget("name")
                    if advanced { LabeledContent("Orbit ID", value: store.phoneId).howToTarget("orbit-id") }
                    LabeledContent("Version", value: Store.version).howToTarget("version")
                } header: {
                    HowToTitle("This iPhone", section: "phone")
                } footer: {
                    if !advanced { moreInAdvanced(1) }
                }
                Section {
                    HowToRows(section: "about")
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
                    .howToTarget("iphone-limits")
                    }
                    // Practice: a few real things to try, each one put back after (PracticeView).
                    Button { showPractice = true } label: {
                        VStack(alignment: .leading, spacing: 2) {
                            Label("Practice", systemImage: "graduationcap")
                            Text("Get to know Orbit: a few real things to try, each one put back after")
                                .font(.footnote).foregroundStyle(.secondary)
                        }
                    }
                    // Licence: Orbit's own code only (the iPhone app has no third-party code); a Markdown link in Text.
                    Text("Copyright © Orbit contributors. Orbit is free software under the GNU GPL, version 3 or later, and comes with no warranty. [Licence](https://www.gnu.org/licenses/gpl-3.0.html) · [App Store permission](https://github.com/pyANSH/Orbit/blob/main/LICENSE-APPSTORE.md) · [Source code](https://github.com/pyANSH/Orbit)")
                        .font(.footnote).foregroundStyle(.secondary)
                        .howToTarget("licences")
                    // Privacy: the privacy page (PRIVACY.md in the repository), in the browser.
                    Link(destination: URL(string: "https://github.com/pyANSH/Orbit/blob/main/PRIVACY.md")!) {
                        Label("Privacy", systemImage: "hand.raised")
                    }
                    .howToTarget("privacy-page")
                } header: {
                    HowToTitle("About", section: "about")
                } footer: {
                    if !advanced { moreInAdvanced(1) }
                }
            }
            .onChange(of: how.target) { _, t in
                guard let t else { return }
                withAnimation { proxy.scrollTo("set-" + t, anchor: .center) }
                how.target = nil
            }
            }
            .navigationDestination(item: $openFeature) { id in
                if let f = FeaturesSection.list.first(where: { $0.id == id }) { FeaturePageView(feature: f, how: how) }
            }
            .environment(\.howTo, how)
            .onAppear { how.advanced = advanced }
            .onChange(of: advanced) { _, v in how.advanced = v }
            .navigationTitle("Settings")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } } }
            .sheet(isPresented: $showPermissions) { PermissionsView(firstRun: false) }
            .sheet(isPresented: $showCustomise) { HomeCustomise() }
            .sheet(isPresented: $showPractice) { PracticeView().environmentObject(store) }
        }
    }

    /// The quiet last line of a section in Simple: shows Advanced; the list stays where it is.
    private func moreInAdvanced(_ count: Int) -> some View {
        Button("\(count) more in Advanced") { advanced = true }
            .font(.footnote)
    }
}
