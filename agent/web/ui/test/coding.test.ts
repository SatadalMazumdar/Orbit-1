// SPDX-License-Identifier: GPL-3.0-or-later
// Coding mode on the dashboard (lib/coding.ts, PROTOCOL 53): the chip, the shortcut's line, how long, the settings
// page's checks, the hogs list's buttons; and its steps in Scenes and Smart triggers.
import { describe, expect, it, test } from 'vitest';
import {
  CODING_FOR, actionBody, cleanPatterns, cleanWindow, codingChip, codingText, countdown, daysText, durLabel, hogButtons, hogLine, hogStage, matchPattern,
  meterLine, money, numberIn, parseDuration, patternProblem, problemText, toggleDay, windowProblem, windowText, presenceText, autoText, type CodingHog, type CodingStatus,
} from '../src/lib/coding';
import { cleanStep } from '../src/lib/scenes';
import { cleanRule, describeAction, newRule } from '../src/lib/rules';

const at = (h: number, m = 0) => { const d = new Date(2026, 11, 13, h, m); return d; };
const NOW = at(23, 0).getTime();
const iso = (d: Date) => d.toISOString();

describe('the header chip', () => {
  test('off says nothing; auto, until, test and manual say how', () => {
    expect(codingChip(null)).toBe('');
    expect(codingChip({ on: false, schedule: 'auto' }, NOW)).toBe('');
    expect(codingChip({ on: true, source: 'auto', schedule: 'auto' }, NOW)).toBe('Coding mode · auto');
    expect(codingChip({ on: true, source: 'manual', until: iso(new Date(2026, 11, 14, 9, 0)) }, NOW)).toBe('Coding mode · until 09:00');
    expect(codingChip({ on: true, source: 'test', until: iso(at(23, 5)) }, NOW)).toBe('Coding mode · test until 23:05');
    expect(codingChip({ on: true, source: 'manual' }, NOW)).toBe('Coding mode · on');
  });
  test('an agent’s pause shows who; one that ended shows nothing', () => {
    const p: CodingStatus = { on: false, source: 'pause', pausedUntil: iso(at(23, 20)), pausedBy: 'Claude Code' };
    expect(codingChip(p, NOW)).toBe('Coding mode · paused by Claude Code');
    expect(codingChip({ ...p, pausedBy: '' }, NOW)).toBe('Coding mode · paused until 23:20');
    expect(codingChip(p, at(23, 30).getTime())).toBe('');
  });
  test('watts and today’s cost only with the meter, in its currency', () => {
    expect(codingChip({ on: true, source: 'auto', watts: 95.6, costToday: 11.2, currency: 'INR' }, NOW)).toBe('Coding mode · auto · 96 W · ₹11 today');
    expect(codingChip({ on: true, source: 'auto', watts: 80 }, NOW)).toBe('Coding mode · auto · 80 W');
    expect(money(4.46, 'INR')).toBe('₹4.5');
    expect(money(12, 'usd')).toBe('$12');
    expect(money(3, 'CHF')).toBe('CHF 3');
  });
  test('the meter’s line on the settings page', () => {
    const m = { kwhToday: 1.236, cheapKWhToday: 0.5, costToday: 18.4, currency: 'INR', hasKey: true };
    expect(meterLine({ ...m, watts: 96.4 })).toBe('96 W · 1.24 kWh today · ₹18');
    expect(meterLine(m)).toBe('1.24 kWh today · ₹18');
    expect(meterLine({ ...m, kwhToday: 12.34 })).toBe('12.3 kWh today · ₹18');
    expect(meterLine(undefined)).toBe('');
  });
  test('the shortcut’s second line', () => {
    expect(codingText(null, false)).toBe('');
    expect(codingText(undefined, true)).toBe('Off');
    expect(codingText({ on: true, source: 'auto' }, true)).toBe('On · auto');
    expect(codingText({ on: true, source: 'manual', until: iso(at(23, 30)) }, true, NOW)).toBe('On until 23:30');
    expect(codingText({ on: false, pausedUntil: iso(at(23, 20)) }, true, NOW)).toBe('Paused until 23:20');
  });
});

describe('how long', () => {
  test('the menu’s choices become the action’s value or until', () => {
    expect(CODING_FOR.map(actionBody)).toEqual([{ value: 30 }, { value: 60 }, { value: 120 }, { until: '09:00' }, {}]);
  });
  test('typed durations', () => {
    expect(['2h', '2 hours', '30m', '30 min', '1h30', '1h 30m', '1.5h', '90', ' 45 minutes '].map(parseDuration)).toEqual([120, 120, 30, 30, 90, 90, 90, 90, 45]);
    expect(['', 'soon', '0', '25h', '1441', '-5', null, undefined].map(parseDuration)).toEqual([0, 0, 0, 0, 0, 0, 0, 0]);
    expect(parseDuration('24h')).toBe(1440);
  });
  test('labels', () => {
    expect([30, 60, 90, 120, 480].map(durLabel)).toEqual(['30 min', '1 hour', '1 h 30 min', '2 hours', '8 hours']);
  });
});

describe('settings checks', () => {
  test('cheap hours: times, days, a window across midnight', () => {
    const w = { name: ' Night rate ', start: '22:00', end: '06:00', days: ['sun', 'mon', 'mon'] };
    expect(windowProblem(w)).toBe('');
    expect(cleanWindow(w)).toEqual({ name: 'Night rate', start: '22:00', end: '06:00', days: ['mon', 'sun'] });
    expect(windowText(cleanWindow(w))).toBe('22:00–06:00 next day · Mon, Sun');
    expect(windowProblem({ ...w, start: '9:00' })).toBe('Pick a start and an end time');
    expect(windowProblem({ ...w, end: '22:00' })).toBe('The start and the end can’t be the same');
    expect(windowProblem({ ...w, days: [] })).toBe('Pick at least one day');
    expect(daysText(['mon', 'tue', 'wed', 'thu', 'fri'])).toBe('Mon–Fri');
    expect(daysText(['sun', 'sat'])).toBe('weekends');
    expect(daysText(['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'])).toBe('every day');
    expect(toggleDay(['fri', 'mon'], 'wed')).toEqual(['mon', 'wed', 'fri']);
    expect(toggleDay(['mon', 'wed'], 'mon')).toEqual(['wed']);
  });
  test('program lists: names, not folders; each once, any case', () => {
    expect(patternProblem('node.exe', ['Code.exe'])).toBe('');
    expect(patternProblem('  ', [])).toMatch(/Type a program name/);
    expect(patternProblem('C:\\tools\\x.exe', [])).toMatch(/not a folder/);
    expect(patternProblem('NODE.EXE', ['node.exe'])).toMatch(/already/);
    expect(cleanPatterns([' a.exe', 'A.EXE', '', 'b/c', 3, 'claude*'])).toEqual(['a.exe', 'claude*']);
    expect(cleanPatterns(Array.from({ length: 120 }, (_, i) => `p${i}.exe`))).toHaveLength(100);
  });
  test('patterns match like the agent’s', () => {
    expect(matchPattern('claude*', 'claude.exe')).toBe(true);
    expect(matchPattern('python*.exe', 'Python3.12.exe')).toBe(true);
    expect(matchPattern('Code', 'code.exe')).toBe(true);
    expect(matchPattern('node.exe', 'nodemon.exe')).toBe(false);
    expect(matchPattern('vmmem?', 'vmmemWSL')).toBe(false);
  });
  test('numbers within their limits', () => {
    expect(numberIn('10', 'idleMinutes')).toBe(10);
    expect(numberIn('0', 'idleMinutes')).toBeNull();
    expect(numberIn('abc', 'cpuMaxPercent')).toBeNull();
    expect(numberIn('29', 'cpuMaxPercent')).toBeNull();
    expect(numberIn(0, 'screenOffAfterMinutes')).toBe(0);
    expect(numberIn('14.155', 'cheapRatePerUnit', false)).toBe(14.16);
    expect(numberIn('0', 'maxKillsPerHour')).toBe(0);
  });
  test('the agent’s problems name the setting', () => {
    expect(problemText("schedule.idleMinutes: 0 isn't between 1 and 240; using 10")).toBe("Idle time: 0 isn't between 1 and 240; using 10");
    expect(problemText('schedule.cheapWindows[1].start: "9" isn\'t a time like 09:00; using no window')).toBe('Cheap hours 2: "9" isn\'t a time like 09:00; using no window');
    expect(problemText('something else')).toBe('something else');
  });
});

describe('power hogs', () => {
  const h: CodingHog = { pid: 1, name: 'node.exe', cpu: 45.4, gpu: 0, minutesOver: 20, watts: 29.5, parentName: 'cmd.exe', orphaned: 'no', hog: true, stage: 'asked' };
  test('one line of numbers', () => {
    expect(hogLine(h)).toBe('45% CPU · 20 min over · about 30 W');
    expect(hogLine({ ...h, gpu: 61, minutesOver: 0, watts: 0 })).toBe('45% CPU · 61% GPU');
  });
  test('buttons by stage: never Kill for what is never killed; the countdown keeps or kills now', () => {
    expect(hogButtons(h)).toEqual(['throttle', 'kill', 'killtree', 'ignore', 'alwaysignore']);
    expect(hogButtons({ ...h, throttled: true })).toEqual(['kill', 'killtree', 'ignore', 'alwaysignore']);
    expect(hogButtons({ ...h, hard: true })).toEqual(['throttle', 'ignore', 'alwaysignore']);
    expect(hogButtons({ ...h, stage: 'warning' })).toEqual(['keep', 'alwayskeep', 'killnow']);
    expect(hogButtons({ ...h, stage: 'killed', canRestart: true })).toEqual(['restart']);
    expect(hogButtons({ ...h, stage: 'killed' })).toEqual([]);
    expect(hogButtons({ ...h, stage: 'ignored' })).toEqual([]);
  });
  test('the countdown', () => {
    const now = Date.UTC(2026, 0, 1);
    expect(countdown(new Date(now + 105_000).toISOString(), now)).toBe('1:45');
    expect(countdown(new Date(now - 1).toISOString(), now)).toBe('');
    expect(hogStage({ ...h, stage: 'warning', ends: new Date(now + 61_000).toISOString() }, now)).toBe('Closing in 1:01');
    expect(hogStage({ ...h, stage: 'asked' }, now)).toBe('');
  });
});

describe('scenes and smart triggers', () => {
  test('coding_on keeps how long; nothing else does', () => {
    expect(cleanStep({ deviceId: 'pc', action: 'coding_on', value: 120 })).toEqual({ deviceId: 'pc', action: 'coding_on', value: 120 });
    expect(cleanStep({ deviceId: 'pc', action: 'coding_on', value: 0 })).toEqual({ deviceId: 'pc', action: 'coding_on' });
    expect(cleanStep({ deviceId: 'pc', action: 'coding_on', value: 5000 })).toEqual({ deviceId: 'pc', action: 'coding_on' });
    expect(cleanStep({ deviceId: 'pc', action: 'coding_off', value: 60 })).toEqual({ deviceId: 'pc', action: 'coding_off' });
    const r = { ...newRule(), name: 'Night', actions: [{ type: 'device' as const, deviceId: 'pc', action: 'coding_on', value: 60 }] };
    expect(cleanRule(r).actions).toEqual([{ type: 'device', deviceId: 'pc', action: 'coding_on', value: 60 }]);
  });
  test('how a step reads', () => {
    const devs = [{ id: 'pc', name: 'Desk PC', actions: ['coding_on', 'coding_off'] }];
    expect(describeAction({ type: 'device', deviceId: 'pc', action: 'coding_on', value: 120 }, devs)).toBe('Coding mode on Desk PC for 2 hours');
    expect(describeAction({ type: 'device', deviceId: 'pc', action: 'coding_on' }, devs)).toBe('Coding mode on Desk PC');
    expect(describeAction({ type: 'device', deviceId: 'pc', action: 'coding_off' }, devs)).toBe('Coding mode off Desk PC');
  });
});

describe('presence and auto lines', () => {
  const now = Date.parse('2026-12-13T14:00:00Z');
  it('says how long the PC has had no input and the user has been away', () => {
    expect(presenceText({ on: false, idleSince: '2026-12-13T13:48:00Z', awaySince: '2026-12-13T13:51:00Z' }, now)).toBe('No input for 12 min · away for 9 min');
    expect(presenceText({ on: false, idleSince: '2026-12-13T12:55:00Z' }, now)).toBe('No input for 1 h 05 min');
    expect(presenceText({ on: false }, now)).toBe('');
  });
  it('counts down to auto and says when a hand choice holds it', () => {
    expect(autoText({ on: false, schedule: 'auto', autoAt: '2026-12-13T14:04:59Z' }, now)).toBe('Turns on by itself in 4:59');
    expect(autoText({ on: false, schedule: 'auto', hand: 'off' }, now)).toBe('Off by hand: auto waits');
    expect(autoText({ on: true, schedule: 'auto', autoAt: '2026-12-13T14:04:59Z' }, now)).toBe('');
  });
});
