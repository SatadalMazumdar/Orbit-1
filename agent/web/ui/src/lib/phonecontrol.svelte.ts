// SPDX-License-Identifier: GPL-3.0-or-later
// How this PC controls each phone, live (CTRL-CONTRACT 3): GET /api/phonecontrol when a view that shows it opens, when
// the window gets focus and on the agent's "phonecontrol" event (no body: refetch); PUT for a change, drawn at once and
// put back as the agent has it if it says no. One list for every view (the Phone screen page, the Shared mouse page's
// phone rows, the phone's viewer). An agent without the route (older) leaves `known` false: every view then works as
// before, over Wireless debugging. The words are lib/phonecontrol.ts.
import { api } from './api';
import { normPhoneControl, withVia, type PhoneCtl, type Via } from './phonecontrol';
import { onShareEvent } from './sharemouse.svelte';
import { toast } from './ui.svelte';

export const pc = $state({
  list: [] as PhoneCtl[],
  known: false, // the agent answered (it knows the choice)
  loaded: false, // a first answer came, or failed
  err: '',
  busy: '', // the phone whose choice is being saved
});
let seq = 0, inflight: Promise<void> | null = null, watchers = 0;

export const phoneCtl = (id: string) => pc.list.find((p) => p.id === id);

// loadPhoneControl: one fetch at a time; a call while one runs shares it.
export function loadPhoneControl(): Promise<void> {
  if (inflight) return inflight;
  const n = ++seq;
  inflight = (async () => {
    try {
      const r = normPhoneControl(await api('/api/phonecontrol'));
      if (n === seq) { pc.list = r; pc.known = true; pc.err = ''; }
    } catch (e) {
      if (n === seq && !pc.known) pc.err = (e as { status?: number }).status === 404 ? '' : (e as Error).message; // 404: an older agent
    } finally { pc.loaded = true; inflight = null; }
  })();
  return inflight;
}

export function onPhoneControlEvent() { if (watchers) loadPhoneControl(); }

// watchPhoneControl: a view that shows the choice: loads now and again when the window comes back. Returns the undo.
export function watchPhoneControl(): () => void {
  watchers++;
  loadPhoneControl();
  const again = () => { if (document.visibilityState === 'visible') loadPhoneControl(); };
  addEventListener('focus', again);
  document.addEventListener('visibilitychange', again);
  return () => { watchers--; removeEventListener('focus', again); document.removeEventListener('visibilitychange', again); };
}

// setVia: this phone is controlled through `via` from now on. The agent ends any Phone screen or shared mouse session
// on it; the next one uses the new way.
export async function setVia(id: string, via: Via): Promise<boolean> {
  const cur = phoneCtl(id);
  if (!cur || cur.via === via) return true;
  const before = pc.list;
  pc.list = withVia(pc.list, id, via);
  pc.busy = id;
  const n = ++seq;
  try {
    const r = normPhoneControl(await api('/api/phonecontrol', { method: 'PUT', body: { id, via } }));
    if (n === seq) pc.list = r;
    onShareEvent(); // the Shared mouse page's rows say the way too
    return true;
  } catch (e) {
    if (n === seq) pc.list = before;
    toast((e as Error).message, { error: true });
    return false;
  } finally { if (pc.busy === id) pc.busy = ''; }
}
