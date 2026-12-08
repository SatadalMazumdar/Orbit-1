// SPDX-License-Identifier: GPL-3.0-or-later
import SwiftUI

@MainActor
struct HomeView: View {
    @EnvironmentObject var store: Store
    @State private var showPair = false
    @State private var showSettings = false
    @State private var showSend = false
    @State private var confirmScene: SceneItem?
    @State private var path = NavigationPath()
    @AppStorage("homeStyle") private var style: HomeGlance.Style = .simple
    @Environment(\.dynamicTypeSize) private var typeSize

    var body: some View {
        NavigationStack(path: $path) {
            Group {
                if store.agents.isEmpty {
                    WelcomeView(showPair: $showPair)
                } else {
                    deviceList
                }
            }
            // "Good morning" once a PC is paired (the time of day is read whenever Home redraws, every refresh).
            .navigationTitle(store.agents.isEmpty ? "Orbit" : HomeGlance.greeting(hour: Calendar.current.component(.hour, from: Date())))
            .navigationDestination(for: DeviceRoute.self) { DevicePage(id: $0.id) }
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button { showSettings = true } label: { Image(systemName: "gearshape") }
                        .accessibilityLabel("Settings")
                }
                ToolbarItemGroup(placement: .topBarTrailing) {
                    if !store.agents.isEmpty {
                        Button { showSend = true } label: { Image(systemName: "paperplane") }
                            .accessibilityLabel("Send to your PCs")
                    }
                    Button { showPair = true } label: { Image(systemName: "plus") }
                        .accessibilityLabel("Pair a PC")
                }
            }
            .sheet(isPresented: $showPair) { PairView() }
            .sheet(isPresented: $showSettings) { SettingsView() }
            .sheet(isPresented: $showSend) { SendView() }
            .sheet(item: Binding(get: { store.pendingLink.map(LinkBox.init) },
                                 set: { if $0 == nil { store.pendingLink = nil } })) { box in
                ConfirmPairView(link: box.link)
            }
            .fullScreenCover(isPresented: Binding(get: { !store.welcomeDone }, set: { if !$0 { store.welcomeDone = true } })) {
                PermissionsView(firstRun: true)
            }
            .fullScreenCover(isPresented: Binding(get: { store.inbox.ringingFrom != nil }, set: { if !$0 { store.stopRinging() } })) {
                RingView()
            }
            .confirmationDialog(confirmScene.map { "Run \($0.scene.name)?" } ?? "",
                                isPresented: Binding(get: { confirmScene != nil }, set: { if !$0 { confirmScene = nil } }),
                                titleVisibility: .visible) {
                if let s = confirmScene {
                    Button("Run \(s.scene.name)", role: .destructive) { Task { await store.runScene(s) } }
                }
            } message: {
                Text("It shuts down, restarts or signs out a PC.")
            }
            .overlay(alignment: .bottom) { ToastView() }
        }
    }

    private func open(_ d: Device) { path.append(DeviceRoute(id: d.id)) }

    private var deviceList: some View {
        ScrollViewReader { proxy in
        List {
            Section {
                HomeStatusLine(status: HomeGlance.status(store.devices, noPCs: store.agents.isEmpty, loading: store.refreshing))
                    .listRowBackground(Color.clear)
                    .listRowInsets(EdgeInsets(top: 0, leading: 4, bottom: 4, trailing: 4))
            }
            let topDevices = HomeGlance.topDevices(store.devices)
            if !topDevices.isEmpty {
                Section {
                    // "+N more" scrolls to the full list below.
                    let more = {
                        if let first = store.devices.first(where: { !$0.isAccessory }) {
                            withAnimation { proxy.scrollTo("row-" + first.id, anchor: .top) }
                        }
                    }
                    if style == .rings && !typeSize.isAccessibilitySize {
                        let main = HomeGlance.main(store.devices)
                        RingsView(devices: topDevices,
                                  centre: HomeGlance.centre(store.devices, noPCs: false, loading: store.refreshing),
                                  online: main.isEmpty ? 0 : Double(main.filter(\.isOnline).count) / Double(main.count),
                                  open: { open($0) }, more: more)
                    } else {
                        SimpleGrid(devices: topDevices, open: { open($0) }, more: more)
                    }
                }
                .listRowBackground(Color.clear)
                .listRowInsets(EdgeInsets())
            }
            // The home network (when on) stands in for Tailscale: the error then says what failed.
            if !store.tailscaleUp && !store.home.enabled {
                Section {
                    Label("Tailscale isn't connected on this iPhone. Open Tailscale and turn it on.", systemImage: "network.slash")
                        .font(.footnote)
                        .foregroundStyle(.orange)
                    Link("Open Tailscale", destination: PermissionsView.tailscaleURL)
                        .font(.footnote.weight(.semibold))
                }
            } else if let err = store.lastError {
                Section {
                    Label(err, systemImage: "exclamationmark.triangle")
                        .font(.footnote)
                        .foregroundStyle(.orange)
                }
            }
            ForEach(store.needsPair) { a in
                Section {
                    VStack(alignment: .leading, spacing: 6) {
                        Label("\(a.name) doesn't know this iPhone any more", systemImage: "link.badge.plus")
                            .font(.subheadline.weight(.semibold))
                        Text("It was removed in Orbit on that PC. Open **Pair a device** there and scan the code with this iPhone's Camera.")
                            .font(.footnote).foregroundStyle(.secondary)
                        Button("Remove \(a.name) from this iPhone", role: .destructive) { store.unpair(a) }
                            .font(.footnote)
                    }
                }
            }
            if !store.inbox.received.isEmpty {
                Section("From your devices") {
                    ForEach(store.inbox.received) { ReceivedRow(item: $0) }
                }
            }
            Section {
                NavigationLink {
                    NotesView()
                } label: {
                    Label("Notes", systemImage: "note.text")
                }
            }
            if store.openQuestions > 0 || !store.agentItems.isEmpty {
                Section {
                    NavigationLink {
                        AgentInboxView()
                    } label: {
                        HStack {
                            Label("AI agents", systemImage: "sparkles")
                            Spacer()
                            if store.openQuestions > 0 {
                                Text(store.openQuestions == 1 ? "1 question" : "\(store.openQuestions) questions")
                                    .font(.caption.weight(.semibold))
                                    .padding(.horizontal, 8).padding(.vertical, 3)
                                    .background(Capsule().fill(Color.accentColor.opacity(0.18)))
                            }
                        }
                    }
                }
            }
            let top = store.devices.filter { !$0.isAccessory }
            ForEach(top) { d in
                Section {
                    DeviceRow(device: d, open: { open(d) })
                        .id("row-" + d.id)
                    if store.isPaired(d), d.media != nil || d.volume != nil {
                        PlayerRow(device: d)
                    }
                    ForEach(store.devices.filter { $0.parentId == d.id }) { acc in
                        DeviceRow(device: acc)
                    }
                }
            }
            let orphans = store.devices.filter { $0.isAccessory && !top.map(\.id).contains($0.parentId ?? "") }
            if !orphans.isEmpty {
                Section("Accessories") {
                    ForEach(orphans) { DeviceRow(device: $0) }
                }
            }
            if !store.scenes.isEmpty {
                Section("Shortcuts") {
                    ForEach(store.scenes) { s in
                        Button {
                            if s.scene.isDestructive { confirmScene = s } else { Task { await store.runScene(s) } }
                        } label: {
                            Label(s.scene.name, systemImage: "sparkles.rectangle.stack")
                        }
                    }
                }
            }
            if store.devices.isEmpty {
                Text(store.refreshing ? "Loading…" : "No devices yet. Pull to refresh.")
                    .foregroundStyle(.secondary)
            }
        }
        .listStyle(.insetGrouped)
        .refreshable { await store.refresh(force: true) }
        }
    }
}

private struct LinkBox: Identifiable {
    var link: PairLink
    var id: String { link.id + link.code }
}

struct WelcomeView: View {
    @Binding var showPair: Bool

    var body: some View {
        VStack(spacing: 20) {
            Image(systemName: "circle.circle")
                .font(.system(size: 64, weight: .light))
                .foregroundStyle(.secondary)
            Text("Control your PCs and Macs")
                .font(.title2.weight(.semibold))
            Text("Install Orbit on a Windows PC or Mac and connect this iPhone to the same Tailscale account. Then open **Pair a device** in Orbit on the PC and scan its QR code here or with this iPhone's Camera.")
                .multilineTextAlignment(.center)
                .foregroundStyle(.secondary)
            Button { showPair = true } label: {
                Text("Pair a PC").frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.large)
            Text(Privacy.line)
                .font(.footnote)
                .multilineTextAlignment(.center)
                .foregroundStyle(.secondary)
        }
        .padding(32)
    }
}

/// Something a PC sent: copy it, open it, or let it go.
struct ReceivedRow: View {
    @EnvironmentObject var store: Store
    @Environment(\.openURL) private var openURL
    let item: Received

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Label("\(item.title) from \(item.from)", systemImage: icon)
                .font(.subheadline.weight(.semibold))
            if item.sensitive {
                Text("A code (hidden). Copying keeps it on this iPhone for one minute.")
                    .font(.footnote).foregroundStyle(.secondary)
            } else if !item.text.isEmpty {
                Text(item.text).font(.footnote).lineLimit(4).foregroundStyle(.secondary)
            }
            HStack(spacing: 12) {
                switch item.kind {
                case .link:
                    Button("Open") {
                        if let u = URL(string: item.text) { openURL(u) }
                        store.discard(item)
                    }
                    Button("Copy") { store.copy(item) }
                case .clipboard, .text:
                    Button("Copy") { store.copy(item) }
                case .alert, .file:
                    EmptyView()
                }
                Spacer()
                Button("Dismiss", role: .cancel) { store.discard(item) }
                    .foregroundStyle(.secondary)
            }
            .buttonStyle(.borderless)
            .font(.footnote.weight(.medium))
        }
        .padding(.vertical, 2)
    }

    private var icon: String {
        switch item.kind {
        case .clipboard, .text: return "doc.on.clipboard"
        case .link: return "link"
        case .alert: return "exclamationmark.bubble"
        case .file: return "doc"
        }
    }
}

struct ToastView: View {
    @EnvironmentObject var store: Store

    var body: some View {
        if let t = store.toast {
            Text(t)
                .font(.subheadline.weight(.medium))
                .multilineTextAlignment(.center)
                .padding(.horizontal, 16).padding(.vertical, 10)
                .background(.thinMaterial, in: Capsule())
                .padding(.horizontal, 16)
                .padding(.bottom, 24)
                .transition(.move(edge: .bottom).combined(with: .opacity))
                .task(id: t) {
                    try? await Task.sleep(nanoseconds: 3_000_000_000)
                    withAnimation { store.toast = nil }
                }
        }
    }
}
