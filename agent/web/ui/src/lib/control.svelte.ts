// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen's view of the agent (PROTOCOL 55): one GET /api/app/control every 2 s while the page shows,
// shared by the screen (its layout: a change saved in Settings shows within two seconds, no reload) and Listen (is
// a dictation on). The layout is replaced only when it changed, so nothing redraws for an identical one.
import { every } from './saver.svelte'; // Orbit power saver (PROTOCOL 18)
import { getControl, type ControlView } from './control';
import { defaultLayout, normLayout, type Layout } from './controllayout';
import { session } from './session.svelte';

export const POLL_MS = 2000;

export const ctl = $state({ view: null as ControlView | null, layout: defaultLayout() as Layout, dictating: false });

let users = 0, timer = () => {}, last = '', seq = 0;

export async function loadControl() {
  const n = ++seq;
  try {
    const v = await getControl();
    if (n !== seq) return; // a newer read went out meanwhile
    ctl.view = v;
    ctl.dictating = !!v.dictating;
    const s = JSON.stringify(v.layout ?? null);
    if (s !== last) { last = s; ctl.layout = normLayout(v.layout); }
  } catch { /* the agent restarting: keep what shows */ }
}

// setDictating: what Listen's own request answered (the next read confirms it).
export const setDictating = (on: boolean) => { seq++; ctl.dictating = on; };

const visible = () => { if (document.visibilityState === 'visible') loadControl(); };

// watchControl: reads while someone on the page needs it; the returned function stops when the last one leaves.
export function watchControl(): () => void {
  if (users++ === 0) {
    loadControl();
    timer = every(visible, POLL_MS); // Orbit power saver: SLOW times less often
    document.addEventListener('visibilitychange', visible);
  }
  let done = false;
  return () => {
    if (done) return;
    done = true;
    if (--users === 0) { timer(); document.removeEventListener('visibilitychange', visible); }
  };
}

// openDeskHere: the control page (as the desk clock where the layout or the display says so) in this dashboard
// window, full screen where the browser allows it: how a Mac or a Linux PC, which have no control screen window,
// show it (PROTOCOL 55.5). Called from a click (the browser allows full screen only then). leaveDeskHere comes back.
export function openDeskHere() {
  session.deskHere = true;
  session.control = true;
  document.documentElement.requestFullscreen?.().catch(() => {});
}
export function leaveDeskHere() {
  if (document.fullscreenElement) document.exitFullscreen?.().catch(() => {});
  session.deskHere = false;
  session.control = false;
}
