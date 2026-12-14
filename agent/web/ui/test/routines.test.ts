// SPDX-License-Identifier: GPL-3.0-or-later
// Home's Routines card: recent runs, the away line, when the card shows.
import { describe, expect, test } from 'vitest';
import { clock } from '../src/lib/devices';
import { awayLine, recentRuns, showCard } from '../src/lib/routines';
import type { Rule, RuleRun } from '../src/lib/rules';

const NOW = new Date(2026, 11, 14, 18, 30).getTime();
const iso = (minAgo: number) => new Date(NOW - minAgo * 60e3).toISOString();
const rule = (id: string, type: Rule['trigger']['type'], enabled = true): Rule =>
  ({ id, name: id, enabled, trigger: { type }, conditions: [], actions: [{ type: 'pause_media' }] });
const leave = rule('r:leave', 'leave_home'), night = rule('r:night', 'time');
const run = (minAgo: number, ruleId: string, o: Partial<RuleRun> = {}): RuleRun =>
  ({ time: iso(minAgo), ruleId, name: 'Leaving', trigger: 'Pixel 8 left home', ok: true, message: 'done', ...o });

describe('recentRuns', () => {
  test('newest first, what set it off, how long ago, the rule to open', () => {
    const rows = recentRuns([run(12, 'r:leave'), run(90, 'r:night', { name: 'Bedtime', trigger: 'It\'s 23:30' })], [leave, night], NOW);
    expect(rows.map((r) => [r.name, r.what, r.when, r.rule, r.icon, r.failed])).toEqual([
      ['Leaving', 'Pixel 8 left home', '12 min ago', 'r:leave', 'home', ''],
      ['Bedtime', 'It’s 23:30', '1 h ago', 'r:night', 'timer', ''],
    ]);
  });
  test('a failed run says what went wrong', () => {
    const [a, b] = recentRuns([run(0.5, 'r:leave', { ok: false, message: '1 of 3 done · Desk is offline' }), run(2, 'r:leave', { ok: false, message: '' })], [leave], NOW);
    expect(a.failed).toBe('1 of 3 done · Desk is offline');
    expect(b.failed).toBe('It didn’t finish');
    expect(a.when).toBe('just now');
  });
  test('only the past 24 h, at most 5, a deleted rule opens nothing', () => {
    const runs = [0, 1, 2, 3, 4, 5, 6].map((m) => run(m * 60, 'r:gone'));
    expect(recentRuns(runs, [leave], NOW)).toHaveLength(5);
    expect(recentRuns(runs, [leave], NOW, 2)).toHaveLength(2);
    expect(recentRuns(runs, [leave], NOW)[0]).toMatchObject({ rule: '', icon: 'sparkles' });
    expect(recentRuns([run(24 * 60 + 1, 'r:leave'), run(-5, 'r:leave'), { ...run(1, 'r:leave'), time: 'nope' }], [leave], NOW)).toEqual([]);
    expect(recentRuns([run(-0.5, 'r:leave')], [leave], NOW)[0].when).toBe('just now'); // a little clock skew
    expect(recentRuns(null, null, NOW)).toEqual([]);
  });
});

describe('awayLine', () => {
  test('"Away since" the time the last phone left', () => {
    const t = iso(26);
    expect(awayLine(t, NOW)).toBe(`Away since ${clock(t, NOW)}`);
    expect(awayLine(t, NOW)).toMatch(/18[:.]04|6[:.]04/);
  });
  test('nothing when not away or nonsense', () => {
    for (const v of [undefined, null, '', 'soon', iso(-10)]) expect(awayLine(v, NOW), String(v)).toBe('');
  });
});

describe('showCard', () => {
  test('with the feature on and a rule turned on, or one that ran today', () => {
    expect(showCard(true, [leave], 0)).toBe(true);
    expect(showCard(false, [leave], 3)).toBe(false);
    expect(showCard(true, [], 0)).toBe(false);
    expect(showCard(true, null, 0)).toBe(false); // not loaded yet
    expect(showCard(true, [rule('r:x', 'time', false)], 0)).toBe(false);
    expect(showCard(true, [rule('r:x', 'time', false)], 1)).toBe(true);
  });
});
