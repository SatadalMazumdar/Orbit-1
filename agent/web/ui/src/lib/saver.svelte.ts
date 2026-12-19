// SPDX-License-Identifier: GPL-3.0-or-later
// Orbit power saver's live state on the dashboard (lib/saver.ts): saver.on follows this PC's status (App.svelte),
// and while on <html data-saver> turns motion, transitions and blur off (app.css). Must not import store.svelte.ts.
import { api } from './api';
import { normSaver, slowMs, type SaverView } from './saver';

export const saver = $state({ on: false, v: null as SaverView | null, busy: false });

// applySaver: the mode is on (or off) here now.
export function applySaver(on: boolean) {
  if (saver.on === on) return;
  saver.on = on;
  if (typeof document !== 'undefined') document.documentElement.toggleAttribute('data-saver', on);
}

// every runs f every ms (SLOW times less often while the mode is on, looked at again each time); returns the stop.
export function every(f: () => unknown, ms: number): () => void {
  let t = 0, stopped = false;
  const next = () => { if (!stopped) t = window.setTimeout(() => { f(); next(); }, slowMs(ms, saver.on)); };
  next();
  return () => { stopped = true; clearTimeout(t); };
}

export async function loadSaver() {
  try { saver.v = normSaver(await api('/api/saver', { timeout: 8000 })); } catch { /* the page says it couldn't load */ }
}

// putSaver: PUT /api/saver ({on} or {autoBelow}); an error is the caller's to show.
export async function putSaver(body: { on?: boolean; autoBelow?: number }) {
  saver.busy = true;
  try {
    const v = normSaver(await api('/api/saver', { method: 'PUT', body }));
    if (v) { saver.v = v; applySaver(v.on); }
  } finally { saver.busy = false; }
}
