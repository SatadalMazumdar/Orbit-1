// SPDX-License-Identifier: GPL-3.0-or-later
// Recorded meetings without notes (src/lib/meetnotes.ts, PROTOCOL 49.9): the list made safe and the line under each.
import { describe, expect, it } from 'vitest';
import { noNotesHint, noNotesOf } from '../src/lib/meetnotes';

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
});
