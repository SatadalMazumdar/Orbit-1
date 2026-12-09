// SPDX-License-Identifier: GPL-3.0-or-later
// "Away from home" (Tailscale) and the home network question, as the dashboard knows them now: GET
// /api/connections once when first wanted, again every minute while the window shows and when it comes back.
import { api, post } from './api';
import { awayOn, homeAsk, type HomeAsk } from './homefirst';

export const away = $state<{ on: boolean | null; ask: HomeAsk | null; conn: any }>({ on: null, ask: null, conn: null });

let started = false, inflight: Promise<void> | null = null;
export function loadAway(): Promise<void> {
  if (inflight) return inflight;
  inflight = api('/api/connections', { timeout: 8000 }).then((c) => {
    away.conn = c;
    away.on = awayOn(c);
    away.ask = homeAsk(c);
  }).catch(() => {}).finally(() => { inflight = null; });
  return inflight;
}
// watchAway: start keeping it fresh (idempotent); returns the first load.
export function watchAway(): Promise<void> {
  if (!started && typeof window !== 'undefined') {
    started = true;
    setInterval(() => { if (document.visibilityState === 'visible') loadAway(); }, 60000);
    document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible') loadAway(); });
  }
  return loadAway();
}
// answerHome: "Yes" (home) or "Not here" for the network the question is about (setup fixes lan.trust / lan.nothome).
export async function answerHome(tag: string, home: boolean): Promise<string> {
  try {
    const r = await post(`/api/setup/fix/lan.${home ? 'trust' : 'nothome'}.${tag}`, {}, { timeout: 30000 }); // Windows may ask for the firewall
    if (r && r.ok === false) return typeof r.error === 'string' ? r.error : 'That didn’t work';
    away.ask = null;
    setTimeout(loadAway, 1500);
    return '';
  } catch (e) { return (e as Error).message; }
}
