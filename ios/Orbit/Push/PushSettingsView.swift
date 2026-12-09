// SPDX-License-Identifier: GPL-3.0-or-later
import SwiftUI

/// Settings → "Notifications while closed": iPhone push through a relay (docs/PROTOCOL.md 44), a preview, off by
/// default. It needs a relay someone runs (orbit-relay, agent/cmd/orbit-relay) and a build signed for push.
@MainActor
struct PushSettingsSection: View {
    @ObservedObject private var push = PushCenter.shared

    var body: some View {
        Section {
            HowToRows(section: "push")
            Toggle("Notifications while closed", isOn: Binding(get: { push.on }, set: { on in
                Task {
                    if on { await push.turnOn() } else { await push.turnOff() }
                }
            }))
            .disabled(push.working)
            .howToTarget("push")
            if !push.on {
                TextField("Relay address (https://…)", text: $push.relay)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .keyboardType(.URL)
            }
            if let s = push.status {
                Text(s).font(.footnote).foregroundStyle(.secondary)
            }
            if push.on {
                Button("Register again") { Task { await push.sync(force: true) } }
                    .disabled(push.working)
            }
        } header: {
            HowToTitle("Notifications while closed (preview)", section: "push")
        } footer: {
            Text("Your PCs send agent questions, links, text, files and Find my phone through a relay to Apple’s push service, end-to-end encrypted: only this iPhone can read them. Turn on iPhone push in Orbit on each PC too (Settings → Labs). Find my phone can’t ring through the silent switch.")
        }
    }
}
