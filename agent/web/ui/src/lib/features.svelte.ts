// SPDX-License-Identifier: GPL-3.0-or-later
// Features' live state (Settings → Features, PROTOCOL 48.5; the table is lib/features.ts). Which features are off
// comes with the config event ("offFeatures", in live.config), so every dashboard follows a change made anywhere;
// GET /api/features is read when the page opens. reveal: a feature turned on from a row that sets it up first shows
// that row for this visit even while it is still off, so it can be set up.
import { api } from './api';
import { applyConfig, live } from './store.svelte';
import { offOf } from './features';
import { toast } from './ui.svelte';

export const feats = $state({ loaded: false, busy: '', reveal: '' });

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
