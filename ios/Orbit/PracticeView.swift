// SPDX-License-Identifier: GPL-3.0-or-later
import SwiftUI

/// Learn Orbit (Settings → About, and offered once the first PC is paired): one step at a time (Core/Practice.swift), each one real and harmless, each skippable.
/// The volume goes back up when the person goes on, stops or closes. Nothing runs until a button is pressed.
struct PracticeView: View {
    @EnvironmentObject var store: Store
    @Environment(\.dismiss) private var dismiss
    @State private var state = Practice.State(Practice.Step.allCases)
    /// The volume went down on this PC and isn't back up yet.
    @State private var lowered: PairedAgent?

    private var pc: PairedAgent? { store.practicePC()?.agent }

    private var ctx: Practice.Ctx {
        guard let p = store.practicePC() else { return Practice.Ctx() }
        let acts = p.device?.actions ?? []
        return Practice.Ctx(pc: p.agent.name, pcOnline: p.device?.isOnline == true,
                            pcVolume: acts.contains("volume_down") && acts.contains("volume_up"))
    }

    var body: some View {
        NavigationStack {
            VStack(alignment: .leading, spacing: 16) {
                if let step = state.step {
                    stepView(step)
                } else {
                    Text(Practice.summaryLine(state)).font(.title3.weight(.semibold))
                    Button("Done") { dismiss() }.buttonStyle(.borderedProminent)
                    Spacer()
                }
            }
            .padding(24)
            .frame(maxWidth: .infinity, alignment: .leading)
            .navigationTitle("Learn Orbit")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Close") { dismiss() } } }
        }
        .onDisappear { putBack() }
    }

    @ViewBuilder private func stepView(_ step: Practice.Step) -> some View {
        let c = ctx
        let w = Practice.words(step, c)
        let block = Practice.blockOf(step, c)
        Text(state.progress).font(.footnote).foregroundStyle(.secondary)
        Text(w.title).font(.title2.weight(.semibold))
        Text(w.how)
        if let block, state.cur == .todo {
            Label(Practice.blockWords(block, c).why, systemImage: "exclamationmark.circle").foregroundStyle(.orange)
        }
        switch state.cur {
        case .todo:
            Button(w.go) { run(step, blocked: block != nil) }
                .buttonStyle(.borderedProminent)
                .disabled(block != nil)
        case .doing:
            HStack(spacing: 8) { ProgressView(); Text(w.wait).foregroundStyle(.secondary) }
        case .asking:
            Text(w.ask).font(.headline)
            HStack {
                Button("Yes") { state = Practice.next(state, .yes) }.buttonStyle(.borderedProminent)
                Button("No") { state = Practice.next(state, .no) }.buttonStyle(.bordered)
            }
        case .done:
            Text(w.done).foregroundStyle(.secondary)
            Button("Next") { leave(.next) }.buttonStyle(.borderedProminent)
        case .failed:
            Text(w.no).foregroundStyle(.secondary)
            HStack {
                Button("Try again") { putBack(); state = Practice.next(state, .retry) }.buttonStyle(.bordered)
                Button("Next") { leave(.next) }.buttonStyle(.borderedProminent)
            }
        case .skipped:
            EmptyView()
        }
        Spacer()
        HStack {
            if state.cur != .done && state.cur != .failed { Button("Skip") { leave(.skip) } }
            Spacer()
            Button("Stop", role: .destructive) { leave(.stop) }
        }
    }

    private func run(_ step: Practice.Step, blocked: Bool) {
        state = Practice.next(state, .go, blocked: blocked)
        guard state.cur == .doing, let a = pc else { return }
        Task {
            let ok: Bool
            switch step {
            case .text: ok = await store.send(Practice.sample, to: a.id)
            case .volume:
                ok = await store.practiceAction("volume_down", on: a)
                if ok { lowered = a }
            case .find: ok = true
            }
            state = Practice.next(state, ok ? .acted : .fail)
        }
    }

    /// On to the next step (or the end), putting back what this one changed.
    private func leave(_ ev: Practice.Event) {
        putBack()
        state = Practice.next(state, ev)
    }

    private func putBack() {
        guard let a = lowered else { return }
        lowered = nil
        Task { _ = await store.practiceAction("volume_up", on: a) }
    }
}
