// SPDX-License-Identifier: GPL-3.0-or-later
// Recorded meetings without notes (PROTOCOL 49.9): Settings → Voice commands → Recording lists them with Write notes,
// which has Claude write their notes as at the meeting's end (on the island when done). Covered by
// test/meetnotes.test.ts.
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

export const getNoNotes = () => api<unknown>('/api/voice/meeting/notes').then(noNotesOf);
export const writeNotes = (id: string) => post<{ ok: boolean }>('/api/voice/meeting/notes', { id });
