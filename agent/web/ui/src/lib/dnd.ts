// SPDX-License-Identifier: GPL-3.0-or-later
// Do Not Disturb (PROTOCOL 33): what still gets through while it is on (config.dnd), the phone apps the picker
// lists (GET /api/dnd/apps), and the app picker's filter (shared with the pop-up app list). Pure functions, tested in
// test/dnd.test.ts. Do Not Disturb is on during quiet hours, while pop-ups are paused, and while a phone's own Do
// Not Disturb is on with Do Not Disturb sync (the agent's dnd.go).
import { normQuiet, pauseHour, paused } from './quiet';
import type { Config, Quiet } from './types';

const isObj = (v: unknown): v is Record<string, any> => !!v && typeof v === 'object' && !Array.isArray(v);

export type DNDCalls = 'all' | 'starred' | 'none';
export interface DNDPrefs { allowApps: string[]; calls: DNDCalls; repeatCallers: boolean }
export interface PhoneApp { pkg: string; app: string }
export const MAX_DND_APPS = 64; // the agent's config.MaxDNDApps

// dndPrefsOf: config.dnd with its defaults (no apps, every call, repeat callers through). Every call is the
// default because quiet hours never kept a call off the PC before Do Not Disturb had exceptions.
export function dndPrefsOf(cfg: Config | null | undefined): DNDPrefs {
  const f = isObj(cfg?.dnd) ? cfg!.dnd as Record<string, unknown> : {};
  const apps = (Array.isArray(f.allowApps) ? f.allowApps : []).filter((p: unknown): p is string => typeof p === 'string' && p !== '');
  return {
    allowApps: [...new Set(apps)].slice(0, MAX_DND_APPS),
    calls: f.calls === 'starred' || f.calls === 'none' ? f.calls : 'all',
    repeatCallers: f.repeatCallers !== false,
  };
}

// normApps: GET /api/dnd/apps rows (pkg required; the name falls back to the package), deduped by pkg.
export function normApps(v: unknown): PhoneApp[] {
  const out: PhoneApp[] = [];
  for (const a of Array.isArray(v) ? v : []) {
    const pkg = isObj(a) && typeof a.pkg === 'string' ? a.pkg.slice(0, 200) : '';
    if (!pkg || out.some((x) => x.pkg === pkg)) continue;
    out.push({ pkg, app: (typeof a.app === 'string' && a.app.trim()) ? a.app.trim().slice(0, 100) : pkg });
  }
  return out;
}

// filterApps: the picker's list. Every word of q in the app's name or package (case and accents ignored); the
// chosen ones first (so they stay in view), then by name. Chosen packages the agent no longer lists still show.
export function filterApps(apps: PhoneApp[], q: string, chosen: string[] = []): PhoneApp[] {
  const fold = (s: string) => s.toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, '');
  const words = fold(q).split(/\s+/).filter(Boolean);
  const all = [...apps, ...chosen.filter((p) => !apps.some((a) => a.pkg === p)).map((p) => ({ pkg: p, app: p }))];
  return all.filter((a) => { const s = fold(`${a.app} ${a.pkg}`); return words.every((w) => s.includes(w)); })
    .sort((a, b) => Number(chosen.includes(b.pkg)) - Number(chosen.includes(a.pkg)) || a.app.localeCompare(b.app));
}

// DND_CALLS: the "Calls from" choices.
export const DND_CALLS: [DNDCalls, string][] = [['all', 'Everyone'], ['starred', 'Starred contacts'], ['none', 'No one']];

// dndToggled: the quiet value after the Do Not Disturb shortcut or palette row (the old Focus one): a pause that is
// running ends, else Do Not Disturb turns on for an hour. Quiet hours stay as they are. Same as the agent's ToggleDND.
export function dndToggled(q: Quiet | undefined, now: number): { quiet: Quiet; on: boolean } {
  const n = normQuiet(q);
  const base: Quiet = { hours: n.hours, from: n.from, to: n.to };
  return paused(n, now) ? { quiet: base, on: false } : { quiet: { ...base, until: pauseHour(now) }, on: true };
}
