// SPDX-License-Identifier: GPL-3.0-or-later
// Recorded meetings without notes (src/lib/meetnotes.ts, PROTOCOL 49.9): the list made safe and the line under each.
import { describe, expect, it } from 'vitest';
import { noNotesHint, noNotesOf, readingHint, readingOf, soundOf } from '../src/lib/meetnotes';

describe('meetings without notes', () => {
  it('keeps only well-formed meetings', () => {
    expect(noNotesOf(null)).toEqual([]);
    expect(noNotesOf({ meetings: 'x' })).toEqual([]);
    expect(noNotesOf({ meetings: [null, { id: '' }, { id: 5 }, { id: '2026-12-09 11-05 Teams call', start: '2026-12-09T11:05:00Z', call: 'Teams', shots: 3, writing: false, failed: 'Claude: no' }] }))
      .toEqual([{ id: '2026-12-09 11-05 Teams call', start: '2026-12-09T11:05:00Z', call: 'Teams', shots: 3, writing: false, failed: 'Claude: no' }]);
    expect(noNotesOf({ meetings: [{ id: 'a', shots: -2, writing: 'yes' }] })).toEqual([{ id: 'a', start: '', call: '', shots: 0, writing: false, failed: '' }]);
  });
  it('says what is there and why there are no notes', () => {
    const m = { id: 'a', start: '', call: '', shots: 3, writing: false, failed: '' };
    expect(noNotesHint(m)).toBe('Transcript and 3 screenshots, no notes');
    expect(noNotesHint({ ...m, shots: 1, failed: 'Claude: overloaded' })).toBe('Transcript and 1 screenshot, no notes: Claude: overloaded');
    expect(noNotesHint({ ...m, shots: 0 })).toBe('Transcript, no notes');
    expect(noNotesHint({ ...m, writing: true })).toBe('Claude is writing its notes…');
  });
  it('reads what is being read after a meeting and the recordings with sound', () => {
    expect(readingOf(null)).toEqual([]);
    expect(soundOf({ sound: 'x' })).toEqual([]);
    const raw = { reading: [{ id: 'a', again: false, done: 12, total: 56, waiting: false, words: 'Reading what was skipped, 12 of 56', ended: false },
      { id: 'b', again: true, done: -1, total: 'x', ended: true, result: '54 parts read, 2 had no speech' }, { id: '' }],
    sound: [{ id: 'c', start: '2026-12-09T13:41:00Z', call: 'Teams', notes: true }, { id: 4 }] };
    expect(readingOf(raw)).toEqual([
      { id: 'a', again: false, done: 12, total: 56, waiting: false, words: 'Reading what was skipped, 12 of 56', ended: false, result: '' },
      { id: 'b', again: true, done: 0, total: 0, waiting: false, words: '', ended: true, result: '54 parts read, 2 had no speech' }]);
    expect(soundOf(raw)).toEqual([{ id: 'c', start: '2026-12-09T13:41:00Z', call: 'Teams', notes: true }]);
    const [a, b] = readingOf(raw);
    expect(readingHint(a)).toBe('Reading what was skipped, 12 of 56');
    expect(readingHint(b)).toBe('54 parts read, 2 had no speech');
    expect(readingHint({ ...a, words: '', again: true })).toBe('Reading the meeting again');
  });
});
