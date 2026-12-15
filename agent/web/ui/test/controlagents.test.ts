// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen as an agent monitor (src/lib/controlagents.ts, PROTOCOL 55.3): the sessions the agent serves,
// one card per session, the line on top and how the cards share their room.
import { describe, expect, test } from 'vitest';
import type { AgentMsg } from '../src/lib/agentmsg.svelte';
import { AGENT, AGENT_ROWS, agentGrid, agentsLeast, attention, cards, normMonitor, sessionOf, sinceText, span, summary, type MonSession } from '../src/lib/controlagents';

const T = Date.parse('2026-12-15T10:00:00Z');
const iso = (agoS: number) => new Date(T - agoS * 1000).toISOString();
const sess = (id: string, o: Partial<MonSession> = {}): MonSession => ({
  id, agent: 'Claude Code', project: id, state: 'working', detail: '', source: 'hook', started: iso(600), updated: iso(10), since: iso(300),
  step: 'Bash · npm test', progress: null, muted: false, also: [], ...o,
});
const msg = (o: Partial<AgentMsg>): AgentMsg => ({
  id: 'm1', kind: 'question', agent: 'Claude Code', title: 'Deploy now?', state: 'open', device: 'Desk PC', created: iso(120), read: false,
  options: ['Yes', 'No'], expires: new Date(T + 600000).toISOString(), ...o,
} as AgentMsg);

describe('normMonitor', () => {
  test('an older agent sends nothing: no sessions, nothing quiet', () => {
    expect(normMonitor(undefined, undefined)).toEqual({ sessions: [], hush: '', dnd: false, film: false });
  });
  test('reads what it can and drops what it can’t', () => {
    const m = normMonitor({ sessions: [
      { id: 'orbit-mcp:a', agent: 'Codex', project: 'api', state: 'needs', since: iso(30), updated: iso(30), progress: { done: 3, total: 7 }, muted: true, also: ['x', 3] },
      { id: '' }, null, { id: 'b', state: 'weird', progress: { done: 9, total: 3 } },
    ], hush: 'gaming', dnd: true }, true);
    expect(m.sessions).toHaveLength(2);
    expect(m.sessions[0]).toMatchObject({ agent: 'Codex', state: 'needs', progress: { done: 3, total: 7 }, muted: true, also: ['x'] });
    expect(m.sessions[1]).toMatchObject({ agent: 'An agent', state: 'working', progress: null });
    expect(m).toMatchObject({ hush: 'gaming', dnd: true, film: true });
    expect(normMonitor({ hush: 'nap' }, 'yes')).toMatchObject({ hush: '', film: false });
  });
});

describe('cards', () => {
  test('one per session, in the order they started, with their state in words', () => {
    const list = cards([
      sess('b', { started: iso(100) }),
      sess('a', { started: iso(900), state: 'done', detail: 'Fixed the login test.' }),
      sess('c', { started: iso(50), state: 'idle' }),
    ], [], T);
    expect(list.map((c) => [c.id, c.state, c.label])).toEqual([['a', 'done', 'Done'], ['b', 'working', 'Working'], ['c', 'idle', 'Ready']]);
    expect(list[0].line).toBe('Fixed the login test.');
    expect(list[1].line).toBe('Bash · npm test');
  });
  test('a session that waits is your turn; its open question is the one to answer', () => {
    const [c] = cards([sess('orbit-mcp:a', { state: 'working' })], [msg({ session: 'orbit-mcp:a' })], T);
    expect(c).toMatchObject({ state: 'turn', label: 'Your turn', line: 'Deploy now?', terminal: false });
    expect(c.ask?.id).toBe('m1');
    expect(c.since).toBe(T - 120000);
    const [p] = cards([sess('a', { state: 'needs', detail: 'Bash: rm -rf dist' })], [], T);
    expect(p).toMatchObject({ state: 'turn', line: 'Bash: rm -rf dist', terminal: true });
    const [q] = cards([sess('a')], [msg({ session: 'a', tool: 'Bash' })], T);
    expect(q.label).toBe('Needs permission');
  });
  test('a call outranks a plain question; it is urgent', () => {
    const [c] = cards([sess('a')], [msg({ id: 'q', session: 'a', created: iso(500) }), msg({ id: 'k', session: 'a', call: 'priority', created: iso(60) })], T);
    expect(c).toMatchObject({ state: 'turn', label: 'Calling you', calling: true, urgent: true });
    expect(c.ask?.id).toBe('k');
  });
  test('an unread error is caution, a stop without finishing too', () => {
    const [c] = cards([sess('a')], [msg({ id: 'e', kind: 'alert', level: 'error', title: 'Build failed', session: 'a' })], T);
    expect(c).toMatchObject({ state: 'caution', label: 'Error', line: 'Build failed' });
    const [s] = cards([sess('a', { state: 'done', detail: 'Stopped: rate limited' })], [], T);
    expect(s).toMatchObject({ state: 'caution', label: 'Stopped', line: 'rate limited' });
    const [r] = cards([sess('a')], [msg({ id: 'e', kind: 'alert', level: 'error', title: 'Build failed', session: 'a', read: true })], T);
    expect(r.state).toBe('working');
  });
  test('progress only while working, and only the agent’s own', () => {
    expect(cards([sess('a', { progress: { done: 2, total: 5 } })], [], T)[0].progress).toEqual({ done: 2, total: 5 });
    expect(cards([sess('a', { state: 'done', progress: { done: 5, total: 5 } })], [], T)[0].progress).toBeNull();
  });
});

describe('sessionOf', () => {
  const list = [sess('orbit-mcp:a', { also: ['orbit-mcp:mcp-1'] }), sess('orbit-mcp:b', { agent: 'Codex' })];
  test('by the session it names, or one shown in its place', () => {
    expect(sessionOf({ agent: 'x', session: 'orbit-mcp:a' }, list)).toBe('orbit-mcp:a');
    expect(sessionOf({ agent: 'x', session: 'orbit-mcp:mcp-1' }, list)).toBe('orbit-mcp:a');
  });
  test('else the only session of that agent; never a guess between two', () => {
    expect(sessionOf({ agent: 'codex' }, list)).toBe('orbit-mcp:b');
    expect(sessionOf({ agent: 'Claude Code' }, [...list, sess('c')])).toBe('');
    expect(sessionOf({ agent: 'Codex', session: 'gone' }, list)).toBe('');
  });
});

describe('times', () => {
  test('span and sinceText', () => {
    expect(span(40_000)).toBe('40 s');
    expect(span(4 * 60_000 + 5000)).toBe('4 min');
    expect(span(3_900_000)).toBe('1 h 05 min');
    expect(sinceText({ state: 'working', since: T - 720_000 }, T)).toBe('for 12 min');
    expect(sinceText({ state: 'turn', since: T - 240_000 }, T)).toBe('waiting 4 min');
    expect(sinceText({ state: 'done', since: T - 10_000 }, T)).toBe('just now');
    expect(sinceText({ state: 'done', since: T - 1_200_000 }, T)).toBe('20 min ago');
    expect(sinceText({ state: 'idle', since: T }, T)).toBe('');
  });
});

describe('attention: does anything need me?', () => {
  test('all quiet, with how many work', () => {
    expect(attention([], null, new Set(), T)).toEqual({ level: 'quiet', text: 'All quiet', sub: '', n: 0 });
    expect(attention(cards([sess('a'), sess('b')], [], T), null, new Set(), T).sub).toBe('2 agents working');
  });
  test('an agent without a card: its message speaks when the cards say nothing, or when it is urgent', () => {
    expect(attention([], null, new Set(), T, false, [{ level: 'caution', who: 'Codex' }])).toEqual({ level: 'caution', text: 'Codex needs a look', sub: '', n: 1 });
    const waiting = cards([sess('a', { state: 'needs', since: iso(60) })], [], T);
    expect(attention(waiting, null, new Set(), T, false, [{ level: 'done', who: 'Codex' }]).level).toBe('turn');
    expect(attention(waiting, null, new Set(), T, false, [{ level: 'urgent', who: 'Codex' }, { level: 'done', who: 'Gemini' }])).toEqual({ level: 'urgent', text: 'Codex: urgent', sub: '', n: 1 });
  });
  test('who waited longest leads', () => {
    const list = cards([sess('a', { state: 'needs', since: iso(60) }), sess('b', { state: 'needs', since: iso(240), project: 'orbit' })], [], T);
    expect(attention(list, null, new Set(), T)).toEqual({ level: 'turn', text: '2 need you', sub: 'Claude Code in orbit waiting 4 min', n: 2 });
    expect(attention(list.slice(0, 1), null, new Set(), T)).toMatchObject({ level: 'turn', text: 'Claude Code in a needs you', n: 1 });
  });
  test('a ringing phone first, then a calling agent; Privacy mode hides the caller', () => {
    const list = cards([sess('a')], [msg({ session: 'a', call: 'call' })], T);
    expect(attention(list, { who: 'Mom', phone: 'Pixel 8' }, new Set(), T)).toMatchObject({ level: 'urgent', text: 'Mom is calling' });
    expect(attention(list, { who: 'Mom', phone: 'Pixel 8' }, new Set(), T, true).text).toBe('Incoming call');
    expect(attention(list, null, new Set(), T)).toMatchObject({ level: 'urgent', text: 'Claude Code in a is calling you', sub: 'Deploy now?' });
    expect(attention(list, null, new Set(), T, true).sub).toBe('');
  });
  test('an urgent alert outranks a wait', () => {
    const list = cards([sess('a', { state: 'needs' }), sess('b', { agent: 'Codex' })], [msg({ id: 'e', kind: 'alert', agent: 'Codex', urgent: true, title: 'Prod is down' })], T);
    expect(attention(list, null, new Set(), T)).toMatchObject({ level: 'urgent', text: 'Codex in b: urgent', sub: 'Prod is down' });
  });
  test('a muted agent never asks for attention', () => {
    expect(attention(cards([sess('a', { state: 'needs', muted: true })], [], T), null, new Set(), T).level).toBe('quiet');
  });
  test('a finish is news until seen', () => {
    const list = cards([sess('a', { state: 'done', since: iso(30) })], [], T);
    expect(attention(list, null, new Set(['a']), T)).toMatchObject({ level: 'done', text: 'Claude Code in a finished', sub: 'just now' });
    expect(attention(list, null, new Set(), T).level).toBe('quiet');
  });
  test('summary', () => {
    expect(summary(cards([sess('a'), sess('b', { state: 'needs' }), sess('c', { state: 'done' }), sess('d', { state: 'done' })], [], T))).toBe('1 waiting · 1 working · 2 done');
    expect(summary([])).toBe('');
  });
});

describe('agentGrid: nothing is ever cut', () => {
  const u = 16, ids = (n: number, quiet = 0) => Array.from({ length: n }, (_, i) => ({ id: `s${i}`, quiet: i < quiet }));
  test('none, one hero, two or three equal cards', () => {
    expect(agentGrid(800, 500, u, []).main).toEqual([]);
    expect(agentGrid(800, 500, u, ids(1))).toMatchObject({ size: 'hero', main: ['s0'] });
    const two = agentGrid(800, 500, u, ids(2));
    expect(two.main).toHaveLength(2);
    expect(two.cols * two.rows).toBeGreaterThanOrEqual(2);
    expect(agentGrid(800, 500, u, ids(3)).more).toEqual([]);
  });
  test('portrait: full-width rows only', () => {
    for (const n of [2, 3, 6]) expect(agentGrid(600, 900, u, ids(n), true).cols).toBe(1);
  });
  test('every card fits its box', () => {
    for (const [w, h] of [[300, 200], [800, 500], [1200, 400], [500, 1200], [2000, 300]]) for (const n of [1, 2, 3, 4, 6, 7, 9, 14, 40]) {
      const g = agentGrid(w, h, u, ids(n, Math.floor(n / 2)));
      if (!g.main.length) continue;
      const gap = AGENT.gap * u, chips = g.rest.length ? AGENT.chips * u + gap : 0;
      expect(g.rows * g.row + (g.rows - 1) * gap + chips, `${w}x${h} n=${n}`).toBeLessThanOrEqual(h + 1);
      expect(g.main.length + (g.more.length ? 1 : 0), `${w}x${h} n=${n}`).toBeLessThanOrEqual(g.cols * g.rows);
      expect(g.main.length + g.more.length + g.rest.length).toBe(n);
    }
  });
  test('seven or more that don’t fit: the quiet ones become chips; what’s left is counted', () => {
    const g = agentGrid(700, 180, u, ids(9, 5));
    expect(g.rest).toEqual(['s0', 's1', 's2', 's3', 's4']);
    expect(g.main.every((id) => !g.rest.includes(id))).toBe(true);
    const many = agentGrid(400, 200, u, ids(40));
    expect(many.more.length).toBeGreaterThan(0);
  });
  test('stable places: a card keeps its place when another’s state changes', () => {
    const a = agentGrid(900, 500, u, ids(5)), b = agentGrid(900, 500, u, ids(5).map((x, i) => ({ ...x, quiet: i === 2 })));
    expect(a.main).toEqual(b.main);
  });
  test('too many for the room: the ones that need the user keep their cards, each in its place', () => {
    // room for two rows: one card and "+N more"
    const list = ids(4).map((x, i) => ({ ...x, quiet: i === 0, hot: i === 2 }));
    const g = agentGrid(500, 2 * AGENT.xs * u + AGENT.gap * u, u, list, true);
    expect(g.main).toEqual(['s2']);
    expect(g.more).toEqual(['s0', 's1', 's3']);
    // room for three rows: the waiting one and the first at work, in their order; the finished one is counted
    const three = agentGrid(500, 3 * AGENT.xs * u + 2 * AGENT.gap * u, u, list, true);
    expect(three.main).toEqual(['s1', 's2']);
    expect(three.more).toEqual(['s0', 's3']);
  });
  test('agentsLeast: on a tall display a row for each agent, up to six; else nothing more than usual', () => {
    expect(agentsLeast(3, false)).toBe(0);
    expect(agentsLeast(0, true)).toBe(0);
    expect(agentsLeast(1, true)).toBe(0);
    expect(agentsLeast(3, true)).toBeCloseTo(AGENT.head + 3 * AGENT.xs + 2 * AGENT.gap + 0.1);
    expect(agentsLeast(40, true)).toBe(agentsLeast(AGENT_ROWS, true));
    // … and that height holds every one of them as a row
    for (const n of [2, 3, 6]) {
      const g = agentGrid(500, (agentsLeast(n, true) - AGENT.head) * u, u, ids(n), true);
      expect(g.more, `n=${n}`).toEqual([]);
      expect(g.main).toHaveLength(n);
    }
  });
});
