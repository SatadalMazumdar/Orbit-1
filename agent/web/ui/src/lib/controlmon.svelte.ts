// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen's monitor state (PROTOCOL 55.3, 55.4): the alerts the screen keeps between its once-a-second
// looks (lib/controlalert.ts sync / step / ack, all pure), the "Try it" pulses from Settings, and what plays: each
// pulse that comes due goes to the edge light (edge, below) and, when its level may sound, to the speaker
// (lib/controlsound.ts). ControlScreen.svelte calls tick() with what is true now; a tap anywhere calls seen().
import { TRY_MS, ack, edgeOf, gate, marks, step, sync, unseen, type Alert, type Edge, type Source } from './controlalert';
import { playSound } from './controlsound';
import { LEVELS, type Alerts, type Level } from './controllayout';

export const mon = $state({
  alerts: [] as Alert[],
  edge: null as Edge | null,
  dim: 1, // the edge light's brightness for its level now (film mode, Do Not Disturb: dimmer)
  marks: new Map<string, Level>(),
  unseen: new Set<string>(),
  muted: false, // the page couldn't play a sound (held back until a touch)
});

let seeded = false, tryN = -1;
let tries: { src: Source; at: number }[] = []; // Settings' tries, each shown for TRY_MS

export interface Now {
  sources: Source[];
  tried: { level: string; n: number } | null; // the screen's state "try" (Settings' Try it)
  alerts: Alerts;
  film: boolean; dnd: boolean; ringsHere: boolean;
}

// tick: look at what is true now; pulses that came due light the edges and sound.
export function tick(now: number, n: Now) {
  const tn = n.tried?.n ?? 0;
  // the first read only learns the count: a try made before the screen opened isn't played
  if (tryN >= 0 && tn !== tryN && n.tried && (LEVELS as readonly string[]).includes(n.tried.level))
    tries.push({ src: { key: `try:${tn}`, level: n.tried.level as Level, who: 'Try it', card: '', test: true }, at: now });
  tryN = tn;
  tries = tries.filter((t) => now - t.at < TRY_MS).slice(-4);
  let list = sync(mon.alerts, [...n.sources, ...tries.map((t) => t.src)], now, !seeded);
  seeded = true;
  const r = step(list, now);
  list = r.list;
  for (const f of r.fire) {
    const g = gate(f.level, n.alerts, { film: n.film, dnd: n.dnd, ringsHere: n.ringsHere && f.key.startsWith('call:') });
    if (g.sound) mon.muted = !playSound(n.alerts.sound.set, f.level, n.alerts.sound.volume, f.level === 'urgent' ? f.step : 0);
  }
  set(list, now, n);
}

function set(list: Alert[], now: number, n: Pick<Now, 'alerts' | 'film' | 'dnd'>) {
  mon.alerts = list;
  const e = edgeOf(list, now);
  const g = e ? gate(e.level, n.alerts, { film: n.film, dnd: n.dnd }) : null;
  const next = e && g && g.edge > 0 ? e : null;
  if (JSON.stringify(next) !== JSON.stringify(mon.edge)) mon.edge = next;
  mon.dim = g?.edge || 1;
  const mk = marks(list), un = unseen(list);
  if (JSON.stringify([...mk]) !== JSON.stringify([...mon.marks])) mon.marks = mk;
  if (JSON.stringify([...un]) !== JSON.stringify([...mon.unseen])) mon.unseen = un;
}

// seen: a tap or a click anywhere on the screen: every alert is acknowledged (light off, sound off, marks gone).
export function seen(now: number, n: Pick<Now, 'alerts' | 'film' | 'dnd'>) {
  if (!mon.alerts.some((a) => !a.seen)) return;
  tries = [];
  set(ack(mon.alerts), now, n);
}
