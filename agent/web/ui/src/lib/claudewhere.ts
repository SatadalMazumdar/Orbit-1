// SPDX-License-Identifier: GPL-3.0-or-later
// Where Claude Code runs for Ask Claude (PROTOCOL 49.13): on this computer, or inside WSL on a Windows PC, in one of
// its distributions and a Linux folder there. Settings → Voice → Ask Claude shows the choice only when WSL is there
// (or is still chosen). Pure; covered by test/claudewhere.test.ts.
import type { VoiceClaude } from './voice';

// ClaudeWSL is GET /api/voice claude.wsl: whether WSL is on this PC, its distributions and the default one; notes says
// that Claude Code there can't read Orbit Notes (the vault's drive isn't mounted in the chosen distribution).
export interface ClaudeWSL { available: boolean; distros: string[]; default: string; notes?: string }
export type ClaudeWhere = '' | 'wsl';

// wslOf: claude.wsl made safe (an older agent, a Mac or Linux leave it out: not available).
export function wslOf(raw: unknown): ClaudeWSL {
  const w = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>;
  const distros = (Array.isArray(w.distros) ? w.distros : []).filter((d): d is string => typeof d === 'string' && d !== '');
  return { available: w.available === true, distros, default: typeof w.default === 'string' ? w.default : '',
    ...(typeof w.notes === 'string' && w.notes ? { notes: w.notes } : {}) };
}

type Place = Pick<VoiceClaude, 'where' | 'distro' | 'wslDir' | 'wslHome' | 'wsl'>;
const inWSL = (c: Place) => c.where === 'wsl';

// distroName: the distribution Claude Code runs in ('' when WSL isn't chosen or none is known).
export const distroName = (c: Place) => (inWSL(c) ? c.distro || c.wsl?.default || '' : '');

// placeName: where Claude Code runs, in a sentence ("this PC", "WSL (Ubuntu-20.04)").
export function placeName(c: Place, here: string): string {
  if (!inWSL(c)) return here;
  const d = distroName(c);
  return d ? `WSL (${d})` : 'WSL';
}

// placeAt: "on this PC" or "in WSL (Ubuntu-20.04)", for sentences about where Claude Code is.
export const placeAt = (c: Place, here: string) => (inWSL(c) ? `in ${placeName(c, here)}` : `on ${here}`);

// whereRows: which rows Settings shows. where: the choice itself (WSL is there, or still chosen after it went);
// distro: a select when WSL has several distributions (or the chosen one isn't there any more), its name as text when
// one; wslDir: the Linux folder; pcDir: the folder on this computer.
export function whereRows(c: Place): { where: boolean; distro: 'select' | 'text' | ''; wslDir: boolean; pcDir: boolean } {
  const wsl = c.wsl ?? { available: false, distros: [], default: '' };
  const on = inWSL(c), where = wsl.available || on;
  const gone = !!c.distro && !wsl.distros.includes(c.distro);
  const distro = !on ? '' : wsl.distros.length > 1 || gone ? 'select' : wsl.distros.length === 1 ? 'text' : '';
  return { where, distro, wslDir: on, pcDir: !on };
}

// distroChoice: the select's value. '' stands for WSL's default distribution, so naming the default is the same.
export const distroChoice = (c: Place) => (c.distro && c.distro !== c.wsl?.default ? c.distro : '');

// The PUT /api/voice bodies for each field (the agent checks every value and answers 400 with a sentence).
export const whereBody = (where: ClaudeWhere) => ({ claude: { where } });
export const distroBody = (distro: string) => ({ claude: { distro } });
export const wslDirBody = (wslDir: string) => ({ claude: { wslDir: wslDir.trim() } });

// whereSaved: the toast after a change of place.
export const whereSaved = (c: Place, here: string) => `Claude Code runs ${placeAt(c, here)}`;
