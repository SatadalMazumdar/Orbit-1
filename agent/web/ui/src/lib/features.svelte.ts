// SPDX-License-Identifier: GPL-3.0-or-later
// Features' live state (Settings → Features, PROTOCOL 48.5; the table is lib/features.ts). Which features are off
// comes with the config event ("offFeatures", in live.config), so every dashboard follows a change made anywhere;
// GET /api/features is read when the page opens. reveal: a feature turned on from a row that sets it up first shows
// its page and that row for this visit even while it is still off, so it can be set up. page: the feature whose page
// Settings shows now ('' none).
import type { Snippet } from 'svelte';
import { api } from './api';
import { applyConfig, live } from './store.svelte';
import { FEATURE_UI, offOf } from './features';
import { toast } from './ui.svelte';

export const feats = $state({ loaded: false, busy: '', reveal: '', page: '' });

// A feature's master row (lib/features.ts FEATURE_UI.master: the row whose switch is the feature's own switch) on the
// feature's own page: the row isn't drawn there; its component hands its switch here (master) and the page's top
// switch is that switch, with the row's anchor, its state, its behaviour (a warning first, a download, a toast) and
// its lines (line: rendered under the feature's line). onPage: the row's component is on its feature's page, so it
// leaves the row out (and gives the row's anchor to what used to follow it, data-anchor, lib/simpleview.ts).
export interface MasterSwitch { on: boolean; disabled?: boolean; flip: () => void; line?: Snippet }
export const masters: Record<string, MasterSwitch | undefined> = $state({});
export const onPage = (feat: string) => feats.page === feat;
export function master(feat: string, get: () => MasterSwitch | null | undefined) {
  $effect(() => {
    if (feats.page !== feat) return;
    const m = get();
    if (!m) return;
    masters[feat] = m;
    return () => { delete masters[feat]; };
  });
}

// offNow: the features off on this computer now (reactive: reads live.config).
export const offNow = (): Set<string> => {
  const off = offOf(live.config);
  if (feats.reveal) off.delete(feats.reveal);
  return off;
};
export const featureOn = (id: string) => !offOf(live.config).has(id);

type List = { features?: { id: string; on: boolean }[] };
const offFrom = (r: List) => (r.features || []).filter((f) => !f.on).map((f) => f.id);

export async function loadFeatures() {
  try { const r = await api<List>('/api/features'); applyConfig({ offFeatures: offFrom(r) }); feats.loaded = true; } catch { /* keep what the stream said */ }
}

// flipFeature: a feature's switch (its row in Settings → Features, or the top of its page). A feature that needs
// setting up first opens its setup row on its page instead (open: a Settings deep link), which turns it on once set up.
export function flipFeature(id: string, name: string, on: boolean, open: (to: string) => void) {
  const setup = FEATURE_UI[id]?.setup;
  if (on && setup) { feats.reveal = id; open(setup); return; }
  setFeature(id, on, name);
}

// setFeature turns one feature on or off here. The switch shows the new state at once and goes back on an error.
export async function setFeature(id: string, on: boolean, name = '') {
  const before = [...offOf(live.config)];
  applyConfig({ offFeatures: on ? before.filter((x) => x !== id) : [...before.filter((x) => x !== id), id] });
  feats.busy = id;
  try {
    const r = await api<List>('/api/features', { method: 'PUT', body: { id, on } });
    applyConfig({ offFeatures: offFrom(r) });
    if (name) toast(on ? `${name} on` : `${name} off`);
  } catch (e) {
    applyConfig({ offFeatures: before });
    toast((e as Error).message, { error: true });
  } finally { feats.busy = ''; }
}
