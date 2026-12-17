// SPDX-License-Identifier: GPL-3.0-or-later
// Home's "Set up Orbit" bar, live (docs/ONBOARDING.md 5; the steps and counts are lib/setupbar.ts). The agent keeps
// where it is (config "setupBar", GET and PUT /api/config), read when Home opens. open: the count chip opened it (it
// shows then even when done or put away); at: the step shown, from 0 to the last feature, then "Finishing up".
import { api } from './api';
import { NO_BAR, barOf, decide, firstOpen, type SetupBar } from './setupbar';
import type { ShownHere } from './featuregroups';

export const bar = $state({ loaded: false, state: NO_BAR as SetupBar, open: false, at: 0 });

let loading: Promise<void> | null = null;
// loadBar: once per page load; the bar starts at the first feature not decided yet.
export function loadBar(steps: () => ShownHere[]) {
  loading ??= api<{ setupBar?: unknown }>('/api/config').then((c) => {
    bar.state = barOf(c?.setupBar);
    bar.at = firstOpen(steps(), bar.state.seen);
    bar.loaded = true;
  }).catch(() => { loading = null; });
}

function save(next: SetupBar) {
  bar.state = next;
  api('/api/config', { method: 'PUT', body: { setupBar: next } }).catch(() => {});
}

// openBar: the count chip: back where it left off (the first feature not decided), and no longer put away.
export function openBar(steps: ShownHere[]) {
  bar.at = firstOpen(steps, bar.state.seen);
  bar.open = true;
  if (bar.state.later) save({ ...bar.state, later: false });
}
// laterBar: Later: put away until the chip opens it.
export function laterBar() {
  bar.open = false;
  save({ ...bar.state, later: true });
}
// doneBar: Done on the last step: closed for good.
export function doneBar() {
  bar.open = false;
  save({ ...bar.state, done: true, later: false });
}
// decided: a step was decided (turned on, kept, set up or not wanted): remembered, then the next step.
export function decided(id: string, steps: ShownHere[]) {
  save(decide(bar.state, id));
  bar.at = Math.min(bar.at + 1, steps.length);
}
export const backBar = () => { bar.at = Math.max(0, bar.at - 1); };
