// SPDX-License-Identifier: GPL-3.0-or-later
// The Ask Claude chat (src/lib/claudechat.ts, PROTOCOL 49.14): the view's parser, the words, the poll interval and the
// requests the sheet sends.
import { afterEach, describe, expect, it, vi } from 'vitest';
import { askBody, askChat, CHAT_MAX, continueChat, counter, getChat, newChat, parseChat, pasteWhere, pastWhen, placeLabel, POLL, pollMs, shortId,
  stopChat, terminalChat, turnLine, type ChatTurn } from '../src/lib/claudechat';
import { parseSheetIntent, sheetIntent } from '../src/lib/launcher';

const turn = (o: Partial<ChatTurn> = {}): ChatTurn => ({ id: 1, q: 'Weather in Paris?', a: '', state: 'done', status: '', error: '', at: 0, voice: false, ...o });

describe('parseChat', () => {
  it('reads a whole view', () => {
    const raw = {
      on: true, busy: true, meeting: false, session: '0b6c1d2e-aaaa-bbbb-cccc-1234567890ab', where: 'wsl', dir: '/home/me', web: true,
      resume: 'claude --resume 0b6c1d2e-aaaa-bbbb-cccc-1234567890ab --fork-session',
      turns: [{ id: 3, q: 'Hi', a: 'Hello', state: 'asking', status: 'Searching the web…', error: '', at: 1765180000000, voice: true }],
      past: [{ session: 'old-1', title: 'First question', at: 1765170000000, meeting: true, where: 'pc', dir: 'C:\\x', resume: 'claude --resume old-1 --fork-session' }],
      mcp: ['github', 'linear'],
    };
    expect(parseChat(raw)).toEqual(raw);
  });
  it('fills what is missing and reads wrong types safely', () => {
    expect(parseChat(null)).toEqual({ on: false, busy: false, meeting: false, session: '', where: 'pc', dir: '', web: false, resume: '', turns: [], past: [], mcp: [] });
    expect(parseChat('x').turns).toEqual([]);
    const v = parseChat({
      on: 'yes', busy: 1, where: 'mars', session: 42, turns: [
        { id: 1, q: 'A', a: 7, state: 'thinking', at: 'now', voice: 'true' },
        { id: 'two', q: 'B' }, // no number id
        { id: 3, q: '' }, // no question
        null, 'turn',
      ],
      past: [{ session: '', title: 'gone' }, { session: 's1', where: 'wsl', at: -1 }, 5],
    });
    expect(v.on).toBe(false);
    expect(v.busy).toBe(false);
    expect(v.where).toBe('pc');
    expect(v.session).toBe('');
    expect(v.turns).toEqual([{ id: 1, q: 'A', a: '', state: 'done', status: '', error: '', at: 0, voice: false }]);
    expect(v.past).toEqual([{ session: 's1', title: '', at: -1, meeting: false, where: 'wsl', dir: '', resume: '' }]);
  });
  it('keeps the newest 100 turns and the newest 20 past ones', () => {
    const v = parseChat({
      turns: Array.from({ length: 105 }, (_, i) => ({ id: i, q: `q${i}` })),
      past: Array.from({ length: 25 }, (_, i) => ({ session: `s${i}` })),
    });
    expect(v.turns.length).toBe(100);
    expect(v.turns[0].id).toBe(5);
    expect(v.turns[99].id).toBe(104);
    expect(v.past.length).toBe(20);
    expect(v.past[0].session).toBe('s0'); // newest first, as the agent sends them
  });
});

describe('words', () => {
  it('shortens the id', () => {
    expect(shortId('0b6c1d2e-aaaa-bbbb-cccc-1234567890ab')).toBe('0b6c1d2e');
    expect(shortId('abc')).toBe('abc');
    expect(shortId('')).toBe('');
  });
  it('says what a turn is doing, or why it ended', () => {
    expect(turnLine(turn({ state: 'asking' }))).toEqual({ text: 'Thinking…', tone: '' });
    expect(turnLine(turn({ state: 'asking', status: 'Searching the web…' }))).toEqual({ text: 'Searching the web…', tone: '' });
    expect(turnLine(turn({ state: 'asking', a: 'It will' }))).toEqual({ text: '', tone: '' });
    expect(turnLine(turn({ state: 'stopped', a: 'It will' }))).toEqual({ text: 'Stopped', tone: '' });
    expect(turnLine(turn({ state: 'stopped' }))).toEqual({ text: 'Stopped before Claude answered', tone: '' });
    expect(turnLine(turn({ state: 'error', error: 'Claude Code stopped unexpectedly.' }))).toEqual({ text: 'Claude Code stopped unexpectedly.', tone: 'err' });
    expect(turnLine(turn({ state: 'error' })).text).toBe('Claude couldn’t answer this one.');
    expect(turnLine(turn({ a: 'Sunny' }))).toEqual({ text: '', tone: '' });
  });
  it('names the place and where to paste the command', () => {
    expect(placeLabel('pc', 'this PC')).toBe('On this PC');
    expect(placeLabel('wsl', 'this PC')).toBe('In WSL');
    expect(pasteWhere('pc', 'this Mac')).toBe('Paste it in a terminal on this Mac');
    expect(pasteWhere('wsl', 'this PC')).toBe('Paste it in your WSL terminal');
  });
  it('says when an earlier conversation was', () => {
    const now = Date.parse('2026-12-08T12:00:00Z');
    expect(pastWhen(now - 5 * 60_000, now)).toBe('5 min ago');
    expect(pastWhen(0, now)).toBe('');
  });
  it('counts characters only near the limit', () => {
    expect(counter(0)).toBe('');
    expect(counter(CHAT_MAX - 201)).toBe('');
    expect(counter(CHAT_MAX - 200)).toBe(`1800 / ${CHAT_MAX}`);
    expect(counter(CHAT_MAX)).toBe(`${CHAT_MAX} / ${CHAT_MAX}`);
  });
});

describe('polling', () => {
  it('reads quickly while an answer is written or a question was just sent', () => {
    expect(pollMs(true, false)).toBe(POLL.busy);
    expect(pollMs(false, true)).toBe(POLL.busy);
    expect(pollMs(false, false)).toBe(POLL.idle);
    expect(POLL).toEqual({ busy: 400, idle: 3000 });
  });
});

describe('askBody', () => {
  it('trims, and refuses empty or too long questions', () => {
    expect(askBody('  hi there \n')).toEqual({ q: 'hi there' });
    expect(askBody('   ')).toBeNull();
    expect(askBody('x'.repeat(CHAT_MAX))).toEqual({ q: 'x'.repeat(CHAT_MAX) });
    expect(askBody('x'.repeat(CHAT_MAX + 1))).toBeNull();
    expect(askBody(` ${'x'.repeat(CHAT_MAX)} `)).toEqual({ q: 'x'.repeat(CHAT_MAX) }); // the limit is after trimming
  });
});

describe('requests', () => {
  afterEach(() => vi.unstubAllGlobals());
  const stub = (answer: unknown, status = 200) => {
    const f = vi.fn(async (_u: string, _i?: RequestInit) => new Response(JSON.stringify(answer), { status }));
    vi.stubGlobal('fetch', f);
    return f;
  };
  const sent = (f: ReturnType<typeof stub>) => {
    const [url, init] = f.mock.calls[0];
    return { url, method: init?.method, body: init?.body ? JSON.parse(String(init.body)) : undefined };
  };

  it('reads the chat', async () => {
    const f = stub({ on: true, turns: [{ id: 1, q: 'Hi' }] });
    const v = await getChat();
    expect(sent(f)).toEqual({ url: '/api/voice/claude/chat', method: 'GET', body: undefined });
    expect(v.on).toBe(true);
    expect(v.turns[0].state).toBe('done');
  });
  it('asks, stops, starts a new one, continues and opens a terminal', async () => {
    let f = stub({ ok: true, turn: 4 });
    expect(await askChat('Weather?')).toEqual({ ok: true, turn: 4 });
    expect(sent(f)).toEqual({ url: '/api/voice/claude/chat', method: 'POST', body: { q: 'Weather?' } });
    f = stub({ ok: true }); await stopChat();
    expect(sent(f)).toEqual({ url: '/api/voice/claude/chat/stop', method: 'POST', body: {} });
    f = stub({ ok: true }); await newChat();
    expect(sent(f)).toEqual({ url: '/api/voice/claude/chat/new', method: 'POST', body: {} });
    f = stub({ ok: true }); await continueChat('s1');
    expect(sent(f)).toEqual({ url: '/api/voice/claude/chat/continue', method: 'POST', body: { session: 's1' } });
    f = stub({ ok: true }); await terminalChat('s1');
    expect(sent(f)).toEqual({ url: '/api/voice/claude/chat/terminal', method: 'POST', body: { session: 's1' } });
  });
  it('passes on the sentence of a refusal', async () => {
    stub({ error: 'This conversation ran in WSL. Choose WSL in Settings to continue it here.' }, 409);
    await expect(continueChat('s1')).rejects.toThrow('This conversation ran in WSL. Choose WSL in Settings to continue it here.');
    stub({ error: 'Claude Code isn’t installed on this PC.' }, 409);
    await expect(askChat('Hi')).rejects.toThrow('Claude Code isn’t installed on this PC.');
  });
});

describe('the sheet intent', () => {
  it('opens the chat from the island and other windows', () => {
    expect(sheetIntent('claude')).toBe('sheet:claude');
    expect(parseSheetIntent('sheet:claude')).toEqual({ sheet: 'claude', arg: '' });
  });
});
