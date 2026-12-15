// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen as an agent monitor (PROTOCOL 55.3): what GET /api/app/control says about the agent sessions,
// joined with the Agent inbox's messages into one card per session (its state in words, what it is doing, since
// when, the question to answer), the one line on top that answers "does anything need me?", and how the cards share
// the room they have. Everything here is pure and covered by test/controlagents.test.ts.
import { ms, waiting, type AgentMsg } from './agentmsg.svelte';
import type { Level } from './controllayout';

// ---- what the agent serves ------------------------------------------------------------------------------------

export type SessionState = 'idle' | 'working' | 'needs' | 'done';
export interface MonSession {
  id: string; agent: string; project: string; state: SessionState; detail: string; source: 'hook' | 'mcp';
  started: string; updated: string; since: string; // since: when its state last changed
  step: string; // its last step in one line ("Bash · npm run build"), '' for none
  progress: { done: number; total: number } | null; // its own task list, when it has one
  muted: boolean; // the agent is muted: its card shows, nothing alerts
  also: string[]; // sessions shown as this one (the same work seen through MCP): their messages belong here
}
export type Hush = '' | 'off' | 'gaming' | 'game' | 'paused' | 'quiet';
export interface Monitor { sessions: MonSession[]; hush: Hush; dnd: boolean; film: boolean }

const STATES = ['idle', 'working', 'needs', 'done'], HUSH = ['off', 'gaming', 'game', 'paused', 'quiet'];
const str = (v: unknown, max: number) => (typeof v === 'string' ? v.slice(0, max) : '');
const time = (v: unknown) => (typeof v === 'string' && !v.startsWith('0001-') && !isNaN(Date.parse(v)) ? v : '');

// normMonitor: the "agents" and "film" members of GET /api/app/control → a well-formed Monitor (an older agent sends
// neither: no sessions, nothing quiet).
export function normMonitor(agents: unknown, film: unknown): Monitor {
  const a = (agents && typeof agents === 'object' ? agents : {}) as Record<string, unknown>;
  const sessions = (Array.isArray(a.sessions) ? a.sessions : []).flatMap((x): MonSession[] => {
    const s = x as Record<string, unknown> | null;
    if (!s || typeof s !== 'object' || typeof s.id !== 'string' || !s.id) return [];
    const p = s.progress as { done?: unknown; total?: unknown } | undefined;
    const total = Number(p?.total), done = Number(p?.done);
    const updated = time(s.updated) || new Date(0).toISOString();
    return [{
      id: s.id, agent: str(s.agent, 80) || 'An agent', project: str(s.project, 80), state: STATES.includes(s.state as string) ? (s.state as SessionState) : 'working',
      detail: str(s.detail, 200), source: s.source === 'mcp' ? 'mcp' : 'hook', started: time(s.started) || updated, updated, since: time(s.since) || updated,
      step: str(s.step, 200), progress: Number.isInteger(total) && total > 0 && Number.isInteger(done) && done >= 0 && done <= total ? { done, total } : null,
      muted: s.muted === true, also: (Array.isArray(s.also) ? s.also : []).filter((i): i is string => typeof i === 'string' && !!i).slice(0, 8),
    }];
  });
  return { sessions, hush: HUSH.includes(a.hush as string) ? (a.hush as Hush) : '', dnd: a.dnd === true, film: film === true };
}

// ---- one card per session -------------------------------------------------------------------------------------

export type CardState = 'working' | 'turn' | 'caution' | 'done' | 'idle';
export interface Card {
  id: string; agent: string; project: string;
  state: CardState;
  label: string; // the state in words
  line: string; // what it is doing, asks or last said (hidden in Privacy mode by the page)
  since: number; // when this state began, ms
  ask: AgentMsg | null; // the open question that can be answered on the screen
  note: AgentMsg | null; // the alert or report behind a caution
  calling: boolean; // its question rings the phones
  urgent: boolean; // … or its alert is an urgent one
  terminal: boolean; // it waits, and only its own terminal can answer
  progress: { done: number; total: number } | null;
  muted: boolean;
  steps: string[]; // the hero card's few lines: just the last step for now
}

export const who = (c: Pick<Card, 'agent' | 'project'>) => (c.project ? `${c.agent} in ${c.project}` : c.agent);
const fold = (s: string) => s.trim().toLowerCase();
const STOPPED = /^stopped\b/i;
// troubled: an alert or a report that says something went wrong, and wasn't read yet.
const troubled = (m: AgentMsg) => !m.read && m.kind !== 'question' && (m.urgent || m.level === 'warn' || m.level === 'error');

// sessionOf: which shown session a message belongs to: the one it names (or one shown in its place), else the only
// session of that agent's name; '' when it can't be told.
export function sessionOf(m: Pick<AgentMsg, 'agent' | 'session'>, sessions: MonSession[]): string {
  if (m.session) {
    const s = sessions.find((x) => x.id === m.session || x.also.includes(m.session!));
    if (s) return s.id;
  }
  const same = sessions.filter((x) => fold(x.agent) === fold(m.agent));
  return !m.session && same.length === 1 ? same[0].id : '';
}

// cards: one per session, in the order they started (a card keeps its place while its state changes).
export function cards(sessions: MonSession[], msgs: AgentMsg[], now: number): Card[] {
  const mine = new Map<string, AgentMsg[]>();
  for (const m of msgs) {
    if (!(waiting(m, now) || troubled(m))) continue;
    const id = sessionOf(m, sessions);
    if (id) mine.set(id, [...(mine.get(id) || []), m]);
  }
  return [...sessions].sort((a, b) => ms(a.started) - ms(b.started) || (a.id < b.id ? -1 : 1)).map((s): Card => {
    const own = mine.get(s.id) || [];
    const asks = own.filter((m) => waiting(m, now)).sort((a, b) => Number(!!b.call) - Number(!!a.call) || ms(a.created) - ms(b.created));
    const ask = asks[0] || null;
    const note = own.filter(troubled).sort((a, b) => ms(b.created) - ms(a.created))[0] || null;
    const stopped = s.state === 'done' && STOPPED.test(s.detail);
    const state: CardState = ask || s.state === 'needs' ? 'turn' : note || stopped ? 'caution' : s.state === 'done' ? 'done' : s.state === 'working' ? 'working' : 'idle';
    const calling = !!ask?.call, terminal = state === 'turn' && !ask;
    const label = state === 'turn' ? (calling ? 'Calling you' : ask?.tool ? 'Needs permission' : 'Your turn')
      : state === 'caution' ? (note ? (note.urgent ? 'Urgent' : note.level === 'error' ? 'Error' : 'Needs a look') : 'Stopped')
        : state === 'done' ? 'Done' : state === 'working' ? 'Working' : 'Ready';
    const line = state === 'turn' ? (ask ? ask.title : s.detail || 'Waiting for your answer')
      : state === 'caution' ? (note ? note.title : s.detail.replace(/^stopped:?\s*/i, '') || 'It stopped before it finished')
        : state === 'done' ? s.detail || 'Finished' : state === 'working' ? s.step || s.detail : '';
    const since = state === 'turn' && ask ? ms(ask.created) : state === 'caution' && note ? ms(note.created) : ms(s.since) || ms(s.updated);
    return { id: s.id, agent: s.agent, project: s.project, state, label, line, since, ask, note, calling, urgent: calling || !!ask?.urgent || !!note?.urgent,
      terminal, progress: state === 'working' ? s.progress : null, muted: s.muted, steps: s.step && state === 'working' && s.detail && s.detail !== s.step ? [s.detail] : [] };
  });
}

// span: a length of time in a few words: "40 s", "4 min", "1 h 05 min".
export function span(msLong: number): string {
  const s = Math.max(0, Math.floor(msLong / 1000));
  if (s < 60) return `${s} s`;
  if (s < 3600) return `${Math.floor(s / 60)} min`;
  return `${Math.floor(s / 3600)} h ${String(Math.floor((s % 3600) / 60)).padStart(2, '0')} min`;
}
// sinceText: how long a card has been as it is, as its state reads: "for 12 min", "waiting 4 min", "20 min ago".
export function sinceText(c: Pick<Card, 'state' | 'since'>, now: number): string {
  if (!c.since || c.state === 'idle') return '';
  const t = span(now - c.since);
  return c.state === 'working' ? `for ${t}` : c.state === 'turn' ? `waiting ${t}` : now - c.since < 60000 ? 'just now' : `${t} ago`;
}

// ---- the line on top --------------------------------------------------------------------------------------------

// Attention: what the top line says. level: the alert level it speaks for ("quiet": nothing needs the user).
export interface Attention { level: Level | 'quiet'; text: string; sub: string; n: number }
export interface Ringing { who: string; phone: string }
// attention: in order — a ringing phone, an agent that calls, an urgent alert, agents that wait (how many, and the one that waited
// longest), agents that need a look, agents that finished and weren't seen yet, else all quiet with how many work.
// unseen: the ids of cards whose finish wasn't seen yet. hidden: Privacy mode (no caller, no text of a message).
export function attention(list: Card[], ring: Ringing | null, unseen: Set<string>, now: number, hidden = false, loose: Loose[] = []): Attention {
  const a = fromCards(list, ring, unseen, now, hidden);
  // a message of an agent with no card (it has no session here): urgent outranks what the cards say; else it shows
  // when the cards have nothing to say
  const RANKED = ['urgent', 'turn', 'caution', 'done'] as const;
  const m = [...loose].sort((x, y) => RANKED.indexOf(x.level) - RANKED.indexOf(y.level))[0];
  if (!m || !(a.level === 'quiet' || (m.level === 'urgent' && a.level !== 'urgent'))) return a;
  const text = m.level === 'urgent' ? `${m.who}: urgent` : m.level === 'turn' ? `${m.who} needs you` : m.level === 'caution' ? `${m.who} needs a look` : `${m.who} finished`;
  return { level: m.level, text, sub: '', n: loose.filter((x) => x.level === m.level).length };
}
// Loose: a message that wants attention from an agent without a card (controlalert.ts sources, card '').
export interface Loose { level: Level; who: string }
function fromCards(list: Card[], ring: Ringing | null, unseen: Set<string>, now: number, hidden: boolean): Attention {
  if (ring) return { level: 'urgent', text: hidden ? 'Incoming call' : `${ring.who} is calling`, sub: ring.phone, n: 1 };
  const live = list.filter((c) => !c.muted);
  const call = live.filter((c) => c.calling).sort((a, b) => a.since - b.since)[0];
  if (call) return { level: 'urgent', text: `${who(call)} is calling you`, sub: hidden ? '' : call.line, n: 1 };
  // an urgent alert outranks those that only wait
  const hot = live.filter((c) => c.urgent && c.state === 'caution').sort((a, b) => a.since - b.since);
  if (hot.length) return { level: 'urgent', text: hot.length === 1 ? `${who(hot[0])}: urgent` : `${hot.length} urgent`, sub: hidden ? '' : hot[0].line, n: hot.length };
  const turn = live.filter((c) => c.state === 'turn').sort((a, b) => a.since - b.since);
  if (turn.length === 1) return { level: turn[0].urgent ? 'urgent' : 'turn', text: `${who(turn[0])} needs you`, sub: sinceText(turn[0], now), n: 1 };
  if (turn.length) return { level: turn.some((c) => c.urgent) ? 'urgent' : 'turn', text: `${turn.length} need you`, sub: `${who(turn[0])} ${sinceText(turn[0], now)}`, n: turn.length };
  const look = live.filter((c) => c.state === 'caution').sort((a, b) => a.since - b.since);
  if (look.length === 1) return { level: look[0].urgent ? 'urgent' : 'caution', text: `${who(look[0])} ${look[0].note ? 'needs a look' : 'stopped'}`, sub: hidden ? '' : look[0].line, n: 1 };
  if (look.length) return { level: look.some((c) => c.urgent) ? 'urgent' : 'caution', text: `${look.length} need a look`, sub: who(look[0]), n: look.length };
  const done = live.filter((c) => c.state === 'done' && unseen.has(c.id)).sort((a, b) => b.since - a.since);
  if (done.length === 1) return { level: 'done', text: `${who(done[0])} finished`, sub: sinceText(done[0], now), n: 1 };
  if (done.length) return { level: 'done', text: `${done.length} finished`, sub: `${who(done[0])} ${sinceText(done[0], now)}`, n: done.length };
  const working = list.filter((c) => c.state === 'working').length;
  return { level: 'quiet', text: 'All quiet', sub: working ? `${working} ${working === 1 ? 'agent' : 'agents'} working` : '', n: 0 };
}

// summary: the agents block's heading line: "2 working · 1 waiting · 3 done".
export function summary(list: Card[]): string {
  const n = (st: CardState) => list.filter((c) => c.state === st).length;
  return [[n('turn'), 'waiting'], [n('caution'), n('caution') === 1 ? 'needs a look' : 'need a look'], [n('working'), 'working'], [n('done'), 'done'], [n('idle'), 'ready']]
    .filter(([k]) => k).map(([k, w]) => `${k} ${w}`).join(' · ');
}

// ---- how the cards share their room ------------------------------------------------------------------------------

// A card's size by the height it gets: "hero" alone on the block, then lg, md, sm (a name and one line) and xs (one line).
export type CardSize = 'hero' | 'lg' | 'md' | 'sm' | 'xs';
// Least heights and widths, in the screen's unit.
export const AGENT = { gap: 0.7, head: 2.3, hero: 15, heroMax: 26, lg: 10.8, md: 7.4, sm: 5.4, xs: 3.2, minW: 12.5, chips: 2.6, chipW: 11 };
export interface AgentGrid {
  cols: number; rows: number; size: CardSize;
  row: number; // a row's height, px
  main: string[]; // the ids shown as cards, in order
  more: string[]; // cards there was no room for: "+3 more" in the last place
  rest: string[]; // finished and idle ones collapsed into one row of chips under the cards
  restShown: number; // how many of those chips fit (the others are counted)
}
const sizeOf = (h: number, u: number): CardSize => (h >= AGENT.lg * u ? 'lg' : h >= AGENT.md * u ? 'md' : h >= AGENT.sm * u ? 'sm' : 'xs');

// agentGrid: the cards in a w × h box (px, under the block's heading; u: the screen's unit). One card is a hero;
// two or three share the box as equal cards, stacked or side by side, whichever keeps them the better shape; more
// become a grid whose places don't move. From seven on, when they don't all fit as cards with a name and a line,
// the finished and idle ones (quiet) leave the grid for one row of chips. What still doesn't fit is counted in a
// "+N more" card: nothing is ever cut, and the ones that need the user (hot) are the last to be counted there.
// tall: a display taller than wide (full-width rows only).
export function agentGrid(w: number, h: number, u: number, list: { id: string; quiet: boolean; hot?: boolean }[], tall = false): AgentGrid {
  const ids = list.map((c) => c.id), gap = AGENT.gap * u, n = ids.length;
  const none: AgentGrid = { cols: 1, rows: 0, size: 'xs', row: 0, main: [], more: [], rest: [], restShown: 0 };
  if (!n || !(w > 0) || !(h > 0) || !(u > 0)) return none;
  if (n === 1 && h >= AGENT.hero * u) return { ...none, rows: 1, size: 'hero', row: Math.floor(Math.min(h, AGENT.heroMax * u)), main: ids };
  // the best grid for k cards in a box hh tall whose rows are at least minH: the one whose cards are largest, a
  // card counted by its height and by its width as a row of text (2.8 wide for 1 high); tall: rows of a list, never
  // taller than a large card
  const best = (k: number, hh: number, minH: number) => {
    let out: { cols: number; rows: number; row: number } | null = null, score = 0;
    for (let cols = 1; cols <= (tall ? 1 : Math.min(k, 4)); cols++) {
      const rows = Math.ceil(k / cols), cw = (w - (cols - 1) * gap) / cols, row = (hh - (rows - 1) * gap) / rows;
      if (cw < AGENT.minW * u || row < minH) continue;
      const capped = Math.min(row, (tall ? AGENT.lg * 1.15 : AGENT.heroMax * 0.6) * u), sc = Math.min(capped, cw / 2.8) + capped * 0.001;
      if (sc > score) { score = sc; out = { cols, rows, row: Math.floor(capped) }; }
    }
    return out;
  };
  const all = best(n, h, (n <= 6 ? AGENT.xs : AGENT.sm) * u);
  if (all) return { ...none, ...all, size: sizeOf(all.row, u), main: ids };
  // they don't all fit: the quiet ones become chips (seven or more), and the cards take what is left
  const quiet = n >= 7 ? list.filter((c) => c.quiet).map((c) => c.id) : [];
  const loud = ids.filter((id) => !quiet.includes(id));
  const chipsH = quiet.length ? AGENT.chips * u + gap : 0, hh = h - chipsH;
  const restShown = Math.max(0, Math.min(quiet.length, Math.floor((w + gap) / (AGENT.chipW * u + gap))));
  const rest = { rest: quiet, restShown: restShown < quiet.length ? Math.max(0, restShown - 1) : restShown };
  if (!loud.length) return { ...none, ...rest };
  const fit = best(loud.length, hh, AGENT.xs * u);
  if (fit) return { ...none, ...fit, ...rest, size: sizeOf(fit.row, u), main: loud };
  // still too many: rows of the least height, as many columns as fit, the last place counts the others
  const cols = tall ? 1 : Math.max(1, Math.min(4, Math.floor((w + gap) / (AGENT.minW * 1.4 * u + gap))));
  const rows = Math.max(1, Math.floor((hh + gap) / (AGENT.xs * u + gap))), cap = cols * rows;
  const shown = loud.length > cap ? Math.max(0, cap - 1) : loud.length;
  // who keeps a card: the ones that need the user, then the ones at work, then the rest; each stays in its place
  const rank = new Map(list.map((c) => [c.id, c.hot ? 0 : c.quiet ? 2 : 1]));
  const keep = new Set([...loud].sort((a, b) => rank.get(a)! - rank.get(b)! || loud.indexOf(a) - loud.indexOf(b)).slice(0, shown));
  return { ...none, ...rest, cols, rows, size: 'xs', row: Math.floor((hh - (rows - 1) * gap) / rows), main: loud.filter((id) => keep.has(id)), more: loud.filter((id) => !keep.has(id)) };
}
// agentsNeed: the least height (px) the agents block needs to be worth showing: its heading and one row.
export const agentsNeed = (u: number) => Math.ceil((AGENT.head + AGENT.xs) * u);
// agentsLeast: the least height (in the screen's unit) the agents block asks for on a tall display, where its cards
// are rows: its heading and a row for each of up to six agents, so the other blocks give way before an agent is
// counted in "+N more". 0: no more than the block's usual least.
export const AGENT_ROWS = 6, AGENT_SLACK = 0.1; // the slack: a height in whole pixels still holds the rows
export function agentsLeast(n: number, tall: boolean): number {
  const rows = Math.min(Math.max(0, Math.floor(n)), AGENT_ROWS);
  return tall && rows > 1 ? Math.round((AGENT.head + rows * AGENT.xs + (rows - 1) * AGENT.gap + AGENT_SLACK) * 100) / 100 : 0;
}
