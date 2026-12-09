// SPDX-License-Identifier: GPL-3.0-or-later
// How to use each setting: one line and one example a person can try in ten seconds (shared/howto.json, also bundled
// by the phone apps). "pc" is keyed by the settings index ids (lib/settings.ts: a row's anchor, or a section's id
// for an item without one); "phone" by the phones' own settings index. {here}, {mod} and {os} are filled per
// device; "only": "win" | "mac" keeps a how-to to the system that has the setting; "mac" holds the Mac's own words.
import data from './shared/howto.json';

export interface HowTo { how: string; eg: string }
export interface HowToEntry extends HowTo { only?: 'win' | 'mac'; mac?: Partial<HowTo> }
export interface HowToHost { mac: boolean; win: boolean; here: string; mod: string; osName: string }

export const HOWTO_PC: Record<string, HowToEntry> = (data as { pc: Record<string, HowToEntry> }).pc;

const fill = (s: string, h: HowToHost) => s.replaceAll('{here}', h.here).replaceAll('{mod}', h.mod).replaceAll('{os}', h.osName);

// howTo: the how-to of a dashboard setting on this host, or null when it has none or isn't for this system.
export function howTo(key: string, h: HowToHost, all: Record<string, HowToEntry> = HOWTO_PC): HowTo | null {
  const e = Object.hasOwn(all, key) ? all[key] : undefined;
  if (!e || (e.only === 'win' && !h.win) || (e.only === 'mac' && !h.mac)) return null;
  const how = (h.mac && e.mac?.how) || e.how, eg = (h.mac && e.mac?.eg) || e.eg;
  return { how: fill(how, h), eg: fill(eg, h) };
}
