// SPDX-License-Identifier: GPL-3.0-or-later
// What can be done to a recorded meeting (PROTOCOL 49.9), for the Meetings page (components/Meetings.svelte, list in
// lib/meetings.ts): Write notes has Claude write its notes as at the meeting's end (on the island when done); Read
// again reads it again from its sound (going on from a Read again that stopped); Write notes now / Stop ends what is
// being read after a meeting; its sound or the whole meeting can be deleted (to the vault's trash). Reading is the
// state of one pass, as GET /api/voice/meeting/list and …/notes report it. Covered by test/meetnotes.test.ts.
import { api, post } from './api';

// Reading is a pass reading a meeting: after it (what the reader skipped), or again (Read again from the sound), its
// progress in words ("Reading what was skipped, 12 of 56, about 3 min left"), about how many seconds it still reads
// (left: 0 until the speed so far tells), and once ended what happened. Several run side by side.
export interface Reading { id: string; again: boolean; done: number; total: number; waiting: boolean; left: number; words: string; ended: boolean; result: string }

const str = (v: unknown) => (typeof v === 'string' ? v : '');
const num = (v: unknown) => (typeof v === 'number' && v > 0 ? Math.floor(v) : 0);

// readingOne is one pass made safe (null: not one).
export function readingOne(raw: unknown): Reading | null {
  if (!raw || typeof raw !== 'object') return null;
  const o = raw as Record<string, unknown>;
  if (typeof o.id !== 'string' || !o.id) return null;
  return { id: o.id, again: o.again === true, done: num(o.done), total: num(o.total), waiting: o.waiting === true, left: num(o.left),
    words: str(o.words), ended: o.ended === true, result: str(o.result) };
}

// readingOf: GET /notes' reading list made safe (an older agent has none).
export function readingOf(raw: unknown): Reading[] {
  const l = raw && typeof raw === 'object' ? (raw as Record<string, unknown>).reading : undefined;
  return Array.isArray(l) ? l.map(readingOne).filter((r): r is Reading => !!r) : [];
}

// readingHint is a pass's line: its progress, or what happened.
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

// writeNotes has Claude write its notes; again: it has notes, which go to the vault's trash first.
export const writeNotes = (id: string, again = false) => post<{ ok: boolean }>('/api/voice/meeting/notes', again ? { id, again } : { id });
export const readAgain = (id: string) => post<{ ok: boolean }>('/api/voice/meeting/again', { id });
export const notesNow = (id: string) => post<{ ok: boolean }>('/api/voice/meeting/now', { id });
export const deleteSound = (id: string) => api<{ ok: boolean }>('/api/voice/meeting/sound', { method: 'DELETE', body: { id } });
export const deleteMeeting = (id: string) => api<{ ok: boolean }>('/api/voice/meeting', { method: 'DELETE', body: { id } });
