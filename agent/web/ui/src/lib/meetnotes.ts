// SPDX-License-Identifier: GPL-3.0-or-later
// Recorded meetings without notes (PROTOCOL 49.9): Settings → Voice commands → Recording lists them with Write notes,
// which has Claude write their notes as at the meeting's end (on the island when done). It also shows what is being
// read after a meeting (what the reader skipped, or a whole recording again, with Write notes now / Stop) and the
// recordings whose sound is still there, with Read again from the sound. Covered by test/meetnotes.test.ts.
import { api, post } from './api';

// NoNotes is one of GET /api/voice/meeting/notes' meetings: its folder's name (id), when it started, the call app,
// its screenshots, whether its notes are being written and why the last try failed.
export interface NoNotes { id: string; start: string; call: string; shots: number; writing: boolean; failed: string }

// noNotesOf: the list made safe (an older agent has no such API: none).
export function noNotesOf(raw: unknown): NoNotes[] {
  const list = raw && typeof raw === 'object' && Array.isArray((raw as { meetings?: unknown }).meetings) ? (raw as { meetings: unknown[] }).meetings : [];
  const out: NoNotes[] = [];
  for (const m of list) {
    if (!m || typeof m !== 'object') continue;
    const o = m as Record<string, unknown>;
    if (typeof o.id !== 'string' || !o.id) continue;
    out.push({ id: o.id, start: typeof o.start === 'string' ? o.start : '', call: typeof o.call === 'string' ? o.call : '',
      shots: typeof o.shots === 'number' && o.shots > 0 ? Math.floor(o.shots) : 0, writing: o.writing === true,
      failed: typeof o.failed === 'string' ? o.failed : '' });
  }
  return out;
}

// noNotesHint is the line under a meeting: why it has no notes, or what's in it.
export function noNotesHint(m: NoNotes): string {
  if (m.writing) return 'Claude is writing its notes…';
  const what = `Transcript${m.shots ? ` and ${m.shots} screenshot${m.shots === 1 ? '' : 's'}` : ''}, no notes`;
  return m.failed ? `${what}: ${m.failed}` : what;
}

// Reading is one of GET /api/voice/meeting/notes' reading: a pass after a meeting (again: Read again from the sound),
// its progress in words ("Reading what was skipped, 12 of 56, about 3 min left"), about how many seconds it still
// reads (left: 0 until the speed so far tells), and once ended what happened. Several run side by side.
export interface Reading { id: string; again: boolean; done: number; total: number; waiting: boolean; left: number; words: string; ended: boolean; result: string }

// Sound is a recording whose sound is still there (notes: it has notes, which Read again writes anew).
export interface Sound { id: string; start: string; call: string; notes: boolean }

const str = (v: unknown) => (typeof v === 'string' ? v : '');
const num = (v: unknown) => (typeof v === 'number' && v > 0 ? Math.floor(v) : 0);
const listOf = (raw: unknown, key: string): Record<string, unknown>[] => {
  const l = raw && typeof raw === 'object' ? (raw as Record<string, unknown>)[key] : undefined;
  return Array.isArray(l) ? l.filter((m): m is Record<string, unknown> => !!m && typeof m === 'object' && typeof (m as { id?: unknown }).id === 'string' && !!(m as { id: string }).id) : [];
};

// readingOf and soundOf: those lists made safe (an older agent has none).
export function readingOf(raw: unknown): Reading[] {
  return listOf(raw, 'reading').map((o) => ({ id: o.id as string, again: o.again === true, done: num(o.done), total: num(o.total),
    waiting: o.waiting === true, left: num(o.left), words: str(o.words), ended: o.ended === true, result: str(o.result) }));
}
export function soundOf(raw: unknown): Sound[] {
  return listOf(raw, 'sound').map((o) => ({ id: o.id as string, start: str(o.start), call: str(o.call), notes: o.notes === true }));
}

// readingHint is the line under a meeting being read: its progress, or what happened.
export function readingHint(r: Reading): string {
  if (r.ended) return r.result || 'Done';
  return r.words || (r.again ? 'Reading again' : 'Reading what was skipped');
}

// leftWords is ", about 8 min left" (", under a minute left"; "" when it can't be told), as the island says it.
export function leftWords(secs: number): string {
  if (secs <= 0) return '';
  if (secs < 60) return ', under a minute left';
  return `, about ${Math.floor((secs + 30) / 60)} min left`;
}

// readingAll is one line for the meetings being read when there are several ("Reading 2 meetings, 310 of 600, about
// 8 min left"); "" for one or none (its own row says it). The time only when each one tells its own (they read at
// once): one waiting for its turn has none yet.
export function readingAll(list: Reading[]): string {
  const on = list.filter((r) => !r.ended);
  if (on.length < 2) return '';
  const sum = (f: (r: Reading) => number) => on.reduce((n, r) => n + f(r), 0);
  const left = on.every((r) => r.left > 0) ? Math.max(...on.map((r) => r.left)) : 0;
  return `Reading ${on.length} meetings, ${sum((r) => r.done)} of ${sum((r) => r.total)}${leftWords(left)}`;
}

export interface MeetLists { noNotes: NoNotes[]; reading: Reading[]; sound: Sound[] }
export const getMeetLists = () => api<unknown>('/api/voice/meeting/notes')
  .then((raw): MeetLists => ({ noNotes: noNotesOf(raw), reading: readingOf(raw), sound: soundOf(raw) }));
export const writeNotes = (id: string) => post<{ ok: boolean }>('/api/voice/meeting/notes', { id });
export const readAgain = (id: string) => post<{ ok: boolean }>('/api/voice/meeting/again', { id });
export const notesNow = (id: string) => post<{ ok: boolean }>('/api/voice/meeting/now', { id });
