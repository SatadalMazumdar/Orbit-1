// SPDX-License-Identifier: GPL-3.0-or-later
// The practice drill (lib/drill.ts): which steps show on which computer, why one can't run and what fixes it, the
// step state machine, the undo decisions and “heard after the step started”. Fakes only: no Orbit, no clipboard.
import { describe, expect, test } from 'vitest';
import {
  CHECK, ackAfter, FIX, SAMPLE, START, STEP_IDS, blockWords, clipUndo, drillNext, drillSteps, drillSummary, heardAfter, offAgain, phones, planOf, progress,
  ringTarget, sampleClips, sendTarget, startDrill, stepOf, stepWords, summaryLine, voiceCtx, type Block, type DrillCtx, type DrillEvent, type DrillState,
} from '../src/lib/drill';
import { I } from '../src/lib/icons';
import type { Clip } from '../src/lib/clips';
import type { Device } from '../src/lib/types';

const SELF = 'self';
const desk: Device = { id: SELF, name: 'Desk', kind: 'pc', source: 'self', agent: true, online: true };
const pixel: Device = { id: 'px', name: 'Pixel', kind: 'phone', source: 'report', online: true, actions: ['ring'] };
const old: Device = { id: 'op', name: 'Old phone', kind: 'phone', source: 'report', online: false, actions: ['ring'] };
const tsPhone: Device = { id: 'ts', name: 'Tailscale phone', kind: 'phone', source: 'tailscale', online: true };
const buds: Device = { id: 'acc:b', name: 'Buds', kind: 'phone', source: 'accessory', parentId: 'px', actions: ['ring'] };

const VOICE_ON = { supported: true, on: true, micMissing: false, gaming: false };
const ctx = (o: Partial<DrillCtx> = {}): DrillCtx => ({
  os: 'windows', ringPhone: 'Pixel', sendPhone: 'Pixel', privacy: { on: false, paused: false }, island: { on: true, snoozed: false }, voice: VOICE_ON, ...o,
});
const ids = (c: DrillCtx) => drillSteps(c).map((p) => p.id);
const blocks = (c: DrillCtx) => Object.fromEntries(drillSteps(c).map((p) => [p.id, [p.block, p.fix]]));

describe('which steps show', () => {
  test('Windows and the Mac get every step, in order', () => {
    expect(ids(ctx())).toEqual(STEP_IDS);
    expect(ids(ctx({ os: 'darwin' }))).toEqual(STEP_IDS);
    expect(STEP_IDS.at(-1)).toBe('pause'); // devices can't reach the PC while paused: last
  });
  test('Linux has no island', () => {
    expect(ids(ctx({ os: 'linux' }))).not.toContain('island');
  });
  test('voice only where the agent supports it, and once it is known', () => {
    expect(ids(ctx({ voice: null }))).not.toContain('voice');
    expect(ids(ctx({ voice: { ...VOICE_ON, supported: false } }))).not.toContain('voice');
    expect(ids(ctx({ voice: { ...VOICE_ON, on: false } }))).toContain('voice'); // off: shown, with the fix
  });
  test('an Orbit without privacy mode has neither privacy nor pause', () => {
    expect(ids(ctx({ privacy: null }))).toEqual(['palette', 'ring', 'clip', 'island', 'voice']);
  });
  test('no paired phone still lists the phone steps (blocked, with Pair)', () => {
    expect(ids(ctx({ ringPhone: '', sendPhone: '' }))).toContain('ring');
  });
});

describe('blocked steps say why and what fixes it', () => {
  test('everything runs on a set-up PC', () => {
    expect(Object.values(blocks(ctx())).every(([b]) => b === '')).toBe(true);
  });
  test('no phone: Pair', () => {
    const b = blocks(ctx({ ringPhone: '', sendPhone: '' }));
    expect(b.ring).toEqual(['phone', 'pair']);
    expect(b.clip).toEqual(['phone', 'pair']);
    expect(blocks(ctx({ sendPhone: '' })).ring).toEqual(['', '']); // a phone that rings but can't take the clipboard
  });
  test('the island off or snoozed', () => {
    expect(blocks(ctx({ island: { on: false, snoozed: false } })).island).toEqual(['island_off', 'i-media']);
    expect(blocks(ctx({ island: { on: true, snoozed: true } })).island).toEqual(['snoozed', 'i-snooze']);
  });
  test('voice off, gaming mode, no microphone', () => {
    expect(blocks(ctx({ voice: { ...VOICE_ON, on: false } })).voice).toEqual(['voice_off', 'voice']);
    expect(blocks(ctx({ voice: { ...VOICE_ON, gaming: true } })).voice).toEqual(['gaming', '']);
    expect(blocks(ctx({ voice: { ...VOICE_ON, micMissing: true } })).voice).toEqual(['mic', 'voice-mic']);
  });
  test('already paused: nothing to try', () => {
    expect(blocks(ctx({ privacy: { on: false, paused: true } })).pause).toEqual(['paused', '']);
  });
  test('a fix made meanwhile unblocks the step', () => {
    expect(planOf('ring', ctx({ ringPhone: '' })).block).toBe('phone');
    expect(planOf('ring', ctx()).block).toBe('');
  });
  test('every block has words, and a button only when there is a place to open', () => {
    for (const b of Object.keys(FIX) as Block[]) {
      const w = blockWords(b);
      expect(w.why).toMatch(/\.$/);
      expect(!!w.go).toBe(!!FIX[b]);
    }
  });
});

describe('context from live data', () => {
  test('the phones: the chosen one, else an online one; accessories and Tailscale-only phones are not used', () => {
    expect(phones([desk, old, pixel, buds], SELF, '')).toEqual({ ring: 'Pixel', send: 'Pixel' });
    expect(phones([desk, old, pixel], SELF, 'op')).toEqual({ ring: 'Old phone', send: 'Old phone' });
    expect(phones([desk, tsPhone], SELF, '')).toEqual({ ring: '', send: '' });
    expect(phones([desk], SELF, '')).toEqual({ ring: '', send: '' });
    expect(ringTarget([buds], '')).toBeNull();
    expect(sendTarget([desk, { ...pixel, hidden: true }], SELF, '')).toBeNull();
  });
  test('voice settings: off until downloaded and switched on', () => {
    expect(voiceCtx(null)).toBeNull();
    const st = { supported: true, installed: true, installing: false, listening: true };
    expect(voiceCtx({ enabled: true, status: st })).toEqual(VOICE_ON);
    expect(voiceCtx({ enabled: true, status: { ...st, installed: false } })?.on).toBe(false);
    expect(voiceCtx({ enabled: false, status: st })?.on).toBe(false);
    expect(voiceCtx({ enabled: true, status: { ...st, micMissing: true, gaming: true } })).toMatchObject({ micMissing: true, gaming: true });
  });
});

describe('the state machine', () => {
  const run = (s: DrillState, ...evs: DrillEvent[]) => evs.reduce((x, e) => drillNext(x, e), s);
  const AT = 1_000_000;

  test('an ask step: do it, it went through, Yes', () => {
    let s = run(startDrill(['ring', 'clip']), { t: 'do', at: AT });
    expect(s).toMatchObject({ cur: 'doing', since: AT });
    s = run(s, { t: 'seen' }); // real data doesn't decide an ask step
    expect(s.cur).toBe('doing');
    s = run(s, { t: 'acted' });
    expect(s.cur).toBe('asking');
    s = run(s, { t: 'yes' });
    expect(s.cur).toBe('done');
    s = run(s, { t: 'next' });
    expect(s).toMatchObject({ i: 1, cur: 'todo', since: 0, results: { ring: 'done' }, over: false });
    expect(stepOf(s)).toBe('clip');
    expect(progress(s)).toBe('2 of 2');
  });
  test('No fails it; Try again starts it over', () => {
    let s = run(startDrill(['island']), { t: 'do', at: AT }, { t: 'acted' }, { t: 'no' });
    expect(s.cur).toBe('failed');
    s = run(s, { t: 'retry' });
    expect(s).toMatchObject({ cur: 'todo', since: 0 });
    s = run(s, { t: 'do', at: AT + 5 }, { t: 'fail' }, { t: 'next' });
    expect(s).toMatchObject({ results: { island: 'failed' }, over: true });
  });
  test('an auto step: done when real data shows it, never by acted alone', () => {
    let s = run(startDrill(['privacy']), { t: 'do', at: AT }, { t: 'acted' });
    expect(s.cur).toBe('doing');
    s = run(s, { t: 'yes' }); // nothing to answer
    expect(s.cur).toBe('doing');
    s = run(s, { t: 'seen' });
    expect(s.cur).toBe('done');
  });
  test('a blocked step does not start', () => {
    const s = drillNext(startDrill(['ring']), { t: 'do', at: AT }, true);
    expect(s.cur).toBe('todo');
  });
  test('Skip works from any unfinished status and moves on', () => {
    for (const evs of [[], [{ t: 'do', at: AT }], [{ t: 'do', at: AT }, { t: 'acted' }]] as DrillEvent[][]) {
      const s = run(startDrill(['ring', 'clip']), ...evs, { t: 'skip' });
      expect(s).toMatchObject({ i: 1, cur: 'todo', results: { ring: 'skipped' } });
    }
    const done = run(startDrill(['palette', 'ring']), { t: 'do', at: AT }, { t: 'seen' }, { t: 'skip' });
    expect(done).toMatchObject({ i: 0, cur: 'done' }); // finished: Next records it, Skip doesn't overwrite it
  });
  test('Next only after done or failed', () => {
    const s = run(startDrill(['ring', 'clip']), { t: 'next' }, { t: 'do', at: AT }, { t: 'next' });
    expect(s).toMatchObject({ i: 0, cur: 'doing' });
  });
  test('Stop ends it: the current step counts as skipped unless it finished', () => {
    let s = run(startDrill(['palette', 'ring', 'clip']), { t: 'do', at: AT }, { t: 'seen' }, { t: 'next' }, { t: 'do', at: AT }, { t: 'stop' });
    expect(s).toMatchObject({ over: true, results: { palette: 'done', ring: 'skipped' } });
    expect(drillSummary(s)).toEqual({ done: 1, skipped: 2, failed: 0, total: 3 }); // clip never reached
    expect(stepOf(s)).toBeNull();
    expect(run(s, { t: 'do', at: AT })).toBe(s); // over: nothing changes
    s = run(startDrill(['island']), { t: 'do', at: AT }, { t: 'acted' }, { t: 'no' }, { t: 'stop' });
    expect(s.results).toEqual({ island: 'failed' });
  });
  test('no steps: straight to the summary', () => {
    const s = startDrill([]);
    expect(s.over).toBe(true);
    expect(summaryLine(drillSummary(s))).toBe('Nothing to practise on this computer yet.');
  });
  test('the summary line', () => {
    expect(summaryLine({ done: 6, total: 6 })).toBe('All done. You’ve tried everything here.');
    expect(summaryLine({ done: 2, total: 6 })).toBe('2 of 6 done. Try the rest any time: Settings → About → Learn Orbit.');
  });
  test('watch steps start by themselves and are checked from real data', () => {
    expect(STEP_IDS.filter((id) => START[id] === 'watch')).toEqual(['palette', 'voice']);
    expect(STEP_IDS.filter((id) => START[id] === 'watch').every((id) => CHECK[id] === 'auto')).toBe(true);
    expect(STEP_IDS.filter((id) => CHECK[id] === 'ask')).toEqual(['ring', 'clip', 'island']);
  });
});

describe('heard after the step started', () => {
  const since = Date.parse('2026-12-09T10:00:00Z');
  const h = (at: string, heard = 'orbit stop ringing') => ({ heard, intent: 'stop_ring', result: 'Stopped', ok: true, at });
  test('only what was heard after the start counts', () => {
    expect(heardAfter({ last: h('2026-12-09T09:59:00Z') }, since)).toBeNull();
    expect(heardAfter({ last: h('2026-12-09T10:00:03Z') }, since)?.heard).toBe('orbit stop ringing');
    expect(heardAfter({ last: h('2026-12-09T09:59:59Z') }, since)).not.toBeNull(); // within the slack
    expect(heardAfter({ last: h('2026-12-09T09:59:59Z') }, since, 0)).toBeNull();
  });
  test('the newest of last and recent', () => {
    const st = { last: h('2026-12-09T10:00:01Z', 'a'), recent: [h('2026-12-09T10:00:05Z', 'b'), h('2026-12-09T09:00:00Z', 'c')] };
    expect(heardAfter(st, since)?.heard).toBe('b');
  });
  test('nothing heard, no start, bad times', () => {
    expect(heardAfter(undefined, since)).toBeNull();
    expect(heardAfter({}, since)).toBeNull();
    expect(heardAfter({ last: h('2026-12-09T10:00:03Z') }, 0)).toBeNull(); // not started
    expect(heardAfter({ last: h('not a time') }, since)).toBeNull();
    expect(heardAfter({ recent: [null as never, h('2026-12-09T10:00:03Z')] }, since)).not.toBeNull();
  });
});

describe('undo', () => {
  test('the clipboard: the old text back when it still holds the sample', () => {
    expect(clipUndo('my text', SAMPLE)).toBe('restore');
    expect(clipUndo('', SAMPLE)).toBe('restore'); // it was empty: empty again
    expect(clipUndo('my text', null)).toBe('restore'); // can't read it now, but did before
  });
  test('the clipboard: something copied since is kept', () => {
    expect(clipUndo('my text', 'copied later')).toBe('keep');
    expect(clipUndo(null, 'copied later')).toBe('keep');
  });
  test('the clipboard: unknown before, cleared only if it still holds the sample', () => {
    expect(clipUndo(null, SAMPLE)).toBe('clear');
    expect(clipUndo(null, null)).toBe('keep');
  });
  test('the clipboard: it held the sample already', () => {
    expect(clipUndo(SAMPLE, SAMPLE)).toBe('keep');
  });
  test('the sample leaves the clipboard history, pinned rows stay', () => {
    const c = (id: string, text: string, pinned = false): Clip => ({ id, text, fromName: 'Desk', time: '', size: text.length, pinned });
    const items = [c('1', SAMPLE), c('2', 'mine'), c('3', SAMPLE, true), c('4', `${SAMPLE}!`)];
    expect(sampleClips(items).map((x) => x.id)).toEqual(['1']);
  });
  test('privacy mode and pause go back off only if the drill turned them on', () => {
    expect(offAgain(false, true)).toBe(true);
    expect(offAgain(true, true)).toBe(false); // it was on before: stays on
    expect(offAgain(false, false)).toBe(false); // already off again
    expect(offAgain(false, undefined)).toBe(false);
  });
});

describe('words', () => {
  const all = (mac: boolean, ring = 'Pixel') => STEP_IDS.map((id) => stepWords(id, { mod: mac ? '⌘' : 'Ctrl', here: mac ? 'this Mac' : 'this PC', mac, ring, send: ring }));
  const texts = (mac: boolean, ring?: string) => all(mac, ring).flatMap(({ icon: _, ...w }) => Object.values(w)).concat(
    (Object.keys(FIX) as Block[]).flatMap((b) => Object.values(blockWords(b))), summaryLine({ done: 1, total: 2 }));

  test('plain, curly quotes, sentence case, no banned names', () => {
    for (const mac of [true, false]) {
      for (const t of texts(mac)) {
        expect(t).not.toMatch(/["']/);
        expect(t).not.toMatch(/dynamic island|pomodoro/i);
        if (t) expect(t[0]).toBe(t[0].toUpperCase());
      }
    }
  });
  test('the right modifier key and computer', () => {
    expect(stepWords('palette', { mod: '⌘', here: 'this Mac', mac: true, ring: '', send: '' }).how).toContain('⌘ K');
    expect(stepWords('palette', { mod: 'Ctrl', here: 'this PC', mac: false, ring: '', send: '' }).how).toContain('Ctrl K');
    expect(stepWords('island', { mod: '⌘', here: 'this Mac', mac: true, ring: '', send: '' }).how).toContain('notch');
    expect(stepWords('island', { mod: 'Ctrl', here: 'this PC', mac: false, ring: '', send: '' }).how).not.toContain('notch');
  });
  test('the phone by name, or “your phone”', () => {
    expect(stepWords('ring', { mod: 'Ctrl', here: 'this PC', mac: false, ring: 'Pixel', send: 'Pixel' }).ask).toBe('Did Pixel ring?');
    expect(stepWords('ring', { mod: 'Ctrl', here: 'this PC', mac: false, ring: '', send: '' }).ask).toBe('Did your phone ring?');
  });
  test('ask steps ask; every step has its icon', () => {
    for (const w of all(false)) expect(I[w.icon], w.icon).toBeTruthy();
    STEP_IDS.forEach((id, k) => expect(!!all(false)[k].ask).toBe(CHECK[id] === 'ask'));
    STEP_IDS.forEach((id, k) => expect(!!all(false)[k].go || START[id] === 'watch').toBe(true));
  });
});

describe('ackAfter: the phone confirmed it rang or got the text', () => {
  test('only a confirmation from that phone, of that kind, after the step sent it', () => {
    const acks = { p1: { ring: 2000 }, p2: { clipboard: 900 } };
    expect(ackAfter(acks, 'p1', 'ring', 1500)).toBe(true);
    expect(ackAfter(acks, 'p1', 'ring', 2000)).toBe(true);
    expect(ackAfter(acks, 'p1', 'ring', 2500)).toBe(false); // an earlier ring
    expect(ackAfter(acks, 'p1', 'clipboard', 1500)).toBe(false);
    expect(ackAfter(acks, 'p2', 'clipboard', 1000)).toBe(false);
    expect(ackAfter(acks, 'p3', 'ring', 1)).toBe(false);
    expect(ackAfter(acks, '', 'ring', 1)).toBe(false);
    expect(ackAfter(acks, 'p1', 'ring', 0)).toBe(false); // nothing sent yet
    expect(ackAfter(acks, 'toString', 'ring', 1)).toBe(false);
  });
});
