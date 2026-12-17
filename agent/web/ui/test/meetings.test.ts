// SPDX-License-Identifier: GPL-3.0-or-later
// The Meetings page (src/lib/meetings.ts, PROTOCOL 49.9): the list made safe, by day, searched, what each row says,
// the now line, where it exists, and which meeting an "open" points at.
import { describe, expect, it } from 'vitest';
import { byDay, dayLabel, firstLine, isMeetingPath, lengthWords, matches, meetingListOf, meetingOne, meetingsHere, nowWords, rowState,
  setLine, whichMeeting, withWords, type Meeting } from '../src/lib/meetings';
import { FEATURES } from '../src/lib/features';

const base = meetingOne({ id: 'x', recorded: true })!;
const m = (o: Partial<Meeting>): Meeting => ({ ...base, ...o });
const local = (d: number, h: number) => new Date(2026, 11, d, h, 0).toISOString();

describe('the list', () => {
  it('keeps only well-formed meetings, with safe fields', () => {
    expect(meetingListOf(null)).toEqual({ meetings: [], total: 0, more: false, model: { id: '', name: '' } });
    const l = meetingListOf({ meetings: [null, { id: '' }, { id: 4 }, {
      id: '2026-12-01 — Pricing review', recorded: true, note: 'Meetings/2026-12-01 — Pricing review.md', folder: 'Meetings/2026-12-01 — Pricing review',
      start: '2026-12-01T10:00:00+05:30', secs: 2465.7, title: 'Pricing review', call: 'Teams', with: ['Sam', 3, '', 'Priya'], summary: 'Prices stay.',
      notes: true, transcript: true, shots: 2, pictures: ['0001.jpg'], sound: ['audio-me.wav'], soundUntil: '2026-12-31T10:00:00+05:30',
      reading: { id: '2026-12-01 — Pricing review', again: true, done: 118, total: 341, words: 'Reading again, 118 of 341' }, kept: { done: 3, total: 0 },
    }], total: 9, more: true, model: { id: 'whisper-large', name: 'Whisper large-v3' } });
    expect(l.total).toBe(9);
    expect(l.more).toBe(true);
    expect(l.model.name).toBe('Whisper large-v3');
    expect(l.meetings).toHaveLength(1);
    const x = l.meetings[0];
    expect(x.with).toEqual(['Sam', 'Priya']);
    expect(x.secs).toBe(2465);
    expect(x.reading?.done).toBe(118);
    expect(x.kept).toBeNull(); // nothing of nothing
    expect(meetingOne({ id: 'a' })!.title).toBe('a');
  });

  it('groups by day, newest first as given', () => {
    const now = new Date(2026, 11, 9, 18, 0);
    expect(dayLabel(new Date(2026, 11, 9, 9), now)).toBe('Today');
    expect(dayLabel(new Date(2026, 11, 8, 23), now)).toBe('Yesterday');
    expect(dayLabel(new Date(2026, 11, 1, 9), now)).not.toMatch(/Today|Yesterday|2026/);
    expect(dayLabel(new Date(2025, 11, 1, 9), now)).toMatch(/2025/);
    const g = byDay([m({ id: 'a', start: local(9, 14) }), m({ id: 'b', start: local(9, 9) }), m({ id: 'c', start: local(8, 9) }), m({ id: 'd', start: '' })], now);
    expect(g.map((d) => [d.day, d.items.map((x) => x.id).join('')])).toEqual([['Today', 'ab'], ['Yesterday', 'c'], ['Earlier', 'd']]);
  });

  it('searches titles, people and summaries', () => {
    const x = m({ title: 'Pricing review', with: ['Sam Lee'], summary: 'Prices stay; March launch.', call: 'Teams' });
    expect(matches(x, '')).toBe(true);
    expect(matches(x, 'pricing')).toBe(true);
    expect(matches(x, 'sam march')).toBe(true);
    expect(matches(x, 'teams')).toBe(true);
    expect(matches(x, 'sam april')).toBe(false);
  });

  it('says length, who and the first line', () => {
    expect([0, 20, 2465, 3600, 3723].map(lengthWords)).toEqual(['', 'under a minute', '41 min', '1 h', '1 h 2 min']);
    expect(withWords([])).toBe('');
    expect(withWords(['Sam', 'Priya'])).toBe('Sam and Priya');
    expect(withWords(['A', 'B', 'C', 'D', 'E'])).toBe('A, B and 3 others');
    expect(firstLine('Prices stay. The plan ships in March.')).toBe('Prices stay.');
    expect(firstLine('One line\nanother')).toBe('One line');
    expect(firstLine('v1.2 ships')).toBe('v1.2 ships');
  });
});

describe('what a row says', () => {
  const list = [m({ id: '2026-12-01 10-00 Teams call', title: 'Pricing review' })];
  it('reading, waiting, writing, stopped, no notes', () => {
    expect(rowState(m({ recording: true }))).toEqual({ text: 'Recording now', tone: 'live' });
    const r = { id: 'x', again: true, done: 118, total: 341, waiting: false, left: 720, words: '', ended: false, result: '' };
    expect(rowState(m({ reading: r }))).toEqual({ text: 'Reading… 118 of 341, about 12 min left', tone: 'busy', act: 'stop' });
    expect(rowState(m({ reading: { ...r, again: false } }))?.act).toBe('now');
    expect(rowState(m({ reading: { ...r, waiting: true, words: 'Reading again: waiting for ‘2026-12-01 10-00 Teams call’ to be read first' } }), list)?.text)
      .toBe('Waiting for ‘Pricing review’ to be read first');
    expect(rowState(m({ reading: { ...r, waiting: true, words: 'Reading again: waiting for the meeting to end' } }))?.text).toBe('Waiting for the meeting to end');
    expect(rowState(m({ writing: true }))?.text).toBe('Claude is writing the notes…');
    expect(rowState(m({ kept: { done: 118, total: 341 }, sound: ['audio-me.wav'] }))).toEqual({ text: 'Read again stopped at 118 of 341', tone: 'warn', act: 'continue' });
    expect(rowState(m({ kept: { done: 1, total: 2 } }))?.act).toBeUndefined(); // no sound: nothing to go on with
    expect(rowState(m({ transcript: true }))).toEqual({ text: 'No notes yet', tone: 'warn', act: 'notes' });
    expect(rowState(m({ transcript: true, failed: 'Claude: overloaded' }))?.text).toBe('No notes yet: Claude: overloaded');
    expect(rowState(m({ sound: ['audio-me.wav'] }))).toEqual({ text: 'No transcript yet', tone: 'warn', act: 'again' });
    expect(rowState(m({ notes: true, transcript: true }))).toBeNull();
    expect(rowState(m({ recorded: false, notes: true }))).toBeNull();
    expect(rowState(m({ reading: { ...r, ended: true }, notes: true }))).toBeNull();
  });
});

describe('now', () => {
  const v = { auto: true, autoMode: 'start' as const, record: true, on: true, call: 'Teams', since: new Date(Date.UTC(2026, 11, 9, 10)).toISOString(), recording: 'on' as const };
  it('says what is set, each part only when true', () => {
    expect(setLine(v, true)).toBe('Starts by itself on calls · records sound · notes by Claude');
    expect(setLine({ ...v, record: false }, true)).toBe('Starts by itself on calls');
    expect(setLine({ ...v, autoMode: 'off' }, false)).toBe('Records sound');
    expect(setLine({ ...v, autoMode: 'ask', record: false }, false)).toBe('Asks when a call starts');
    expect(setLine({ auto: false, record: false }, true)).toBe('');
  });
  it('says the meeting on', () => {
    const at = Date.UTC(2026, 11, 9, 10, 12);
    expect(nowWords(v as any, at)).toEqual({ title: 'Teams call', line: '12 min · Recording' });
    expect(nowWords({ ...v, paused: true } as any, at).line).toBe('12 min · Paused');
    expect(nowWords({ ...v, call: '', recording: undefined } as any, at)).toEqual({ title: 'Meeting', line: '12 min · Listening, not recording' });
    expect(nowWords({ ...v, recording: 'asking' } as any, at).line).toBe('12 min · Not recording yet');
  });
});

describe('where it is', () => {
  it('on Windows, a Mac and Linux, and only while Meetings is on', () => {
    expect(meetingsHere('windows', true)).toBe(true);
    expect(meetingsHere('darwin', true)).toBe(true);
    expect(meetingsHere('linux', true)).toBe(true);
    for (const os of ['windows', 'darwin', 'linux']) expect(meetingsHere(os, false), os).toBe(false);
    const f = FEATURES.find((x) => x.id === 'meetings')!;
    expect(f.on).toEqual(expect.arrayContaining(['win', 'mac', 'linux']));
  });
  it('finds the meeting an open points at', () => {
    const list = [m({ id: 'a', note: 'Meetings/a.md', folder: 'Meetings/a' }), m({ id: 'b', recorded: false, note: 'Meetings/b.md' })];
    expect(whichMeeting(list, 'Meetings/a.md')).toBe('a');
    expect(whichMeeting(list, 'Meetings/a/transcript.md')).toBe('a');
    expect(whichMeeting(list, 'Meetings/ab/transcript.md')).toBe('');
    expect(whichMeeting(list, 'b')).toBe('b');
    expect(whichMeeting(list, '')).toBe('');
    expect(isMeetingPath('Meetings/a/transcript.md')).toBe(true);
    expect(isMeetingPath('Projects/Meetings.md')).toBe(false);
  });
});
