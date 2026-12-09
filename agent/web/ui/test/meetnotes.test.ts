// SPDX-License-Identifier: GPL-3.0-or-later
// What is being read of a meeting (src/lib/meetnotes.ts, PROTOCOL 49.9): the passes made safe and their lines.
import { describe, expect, it } from 'vitest';
import { leftWords, readingAll, readingHint, readingOf, readingOne } from '../src/lib/meetnotes';

describe('what can be done to a meeting', () => {
  it('reads what is being read after a meeting', () => {
    expect(readingOf(null)).toEqual([]);
    expect(readingOf({ reading: 'x' })).toEqual([]);
    const raw = { reading: [{ id: 'a', again: false, done: 12, total: 56, waiting: false, words: 'Reading what was skipped, 12 of 56', ended: false },
      { id: 'b', again: true, done: -1, total: 'x', ended: true, result: '54 parts read, 2 had no speech' }, { id: '' }, null] };
    expect(readingOf(raw)).toEqual([
      { id: 'a', again: false, done: 12, total: 56, waiting: false, left: 0, words: 'Reading what was skipped, 12 of 56', ended: false, result: '' },
      { id: 'b', again: true, done: 0, total: 0, waiting: false, left: 0, words: '', ended: true, result: '54 parts read, 2 had no speech' }]);
    expect(readingOne({ id: 5 })).toBeNull();
    const [a, b] = readingOf(raw);
    expect(readingHint(a)).toBe('Reading what was skipped, 12 of 56');
    expect(readingHint(b)).toBe('54 parts read, 2 had no speech');
    expect(readingHint({ ...a, words: '', again: true })).toBe('Reading again');
  });
  it('says the meetings being read side by side in one line, with the time left', () => {
    const r = { id: 'a', again: true, done: 120, total: 342, waiting: false, left: 0, words: 'Reading again, 120 of 342', ended: false, result: '' };
    expect(readingAll([r])).toBe('');
    expect(readingAll([{ ...r, left: 300 }, { ...r, id: 'b', done: 190, total: 258, left: 470 }, { ...r, id: 'c', ended: true }])).toBe('Reading 2 meetings, 310 of 600, about 8 min left');
    expect(readingAll([r, { ...r, id: 'b', done: 190, total: 258, left: 470 }])).toBe('Reading 2 meetings, 310 of 600'); // one waits its turn
    expect(readingOf({ reading: [{ id: 'a', left: 95.4 }] })[0].left).toBe(95);
    expect([0, 40, 90].map(leftWords)).toEqual(['', ', under a minute left', ', about 2 min left']);
  });
});
