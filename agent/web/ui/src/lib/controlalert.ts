// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen's alerts (PROTOCOL 55.4): what Orbit tells it becomes one of four levels (done, your turn,
// caution, urgent), each with its own light around the display's edges and its own sound. An alert names who it is
// about, pulses on its level's schedule, stays marked until it is seen (a tap or a click anywhere) and leaves when
// what raised it is over (the agent moved on, the call ended). What may show and sound follows what Orbit already
// has: an agent's quiet time, a muted agent, Do Not Disturb, and film mode. Everything here is pure (time is passed
// in) and covered by test/controlalert.test.ts.
import { waiting, type AgentMsg } from './agentmsg.svelte';
import { who, type Card, type Hush, type Ringing } from './controlagents';
import { LEVELS, type Alerts, type Level } from './controllayout';

export const RANK: Record<Level, number> = { done: 0, turn: 1, caution: 2, urgent: 3 };
export const top = (a: Level, b: Level): Level => (RANK[a] >= RANK[b] ? a : b);

// Each level's colour on a dark and on a light screen. Colour is never the only sign: the rhythm (PULSE), the
// glyph and the words say the same.
export const LEVEL_COLORS: Record<Level, { dark: string; light: string }> = {
  done: { dark: '#34d399', light: '#047857' },
  turn: { dark: '#4da3ff', light: '#1d6fd8' },
  caution: { dark: '#ffb020', light: '#a16207' },
  urgent: { dark: '#ff4d4d', light: '#dc2626' },
};
export const LEVEL_ICONS: Record<Level, string> = { done: 'check', turn: 'help', caution: 'alert', urgent: 'call' };

// EDGE_FRAMES: one pulse of a level's edge light as points [ms, brightness 0-1], joined by soft curves. CtlEdge
// plays exactly these (edgeFrames), so what is tested here is what shows. Nothing is a hard flash: every beat rises
// for at least 180 ms and falls slower, and no two beats start less than a second apart (WCAG 2.3.1 allows three
// flashes a second; this is one at most).
//   done:    one rise, a hold, a long fade
//   turn:    two slow breaths
//   caution: two knocks a second apart, then a long fade
//   urgent:  one throb, again and again while it lasts (0.6 a second)
export const EDGE_FRAMES: Record<Level, [number, number][]> = {
  done: [[0, 0], [180, 1], [680, 1], [1380, 0]],
  turn: [[0, 0], [400, 1], [1200, 0.15], [1600, 1], [2400, 0]],
  caution: [[0, 0], [250, 1], [700, 0.33], [1000, 0.33], [1250, 1], [1500, 1], [3000, 0]],
  urgent: [[0, 0.35], [600, 1], [1600, 0.35]],
};
// PULSE: how long one pulse takes and when its beats (rises from a low) start, ms: read from EDGE_FRAMES.
export const PULSE = Object.fromEntries(LEVELS.map((l) => {
  const f = EDGE_FRAMES[l];
  return [l, { ms: f[f.length - 1][0], beats: f.filter(([, o], i) => i < f.length - 1 && f[i + 1][1] > o && (i === 0 || f[i - 1][1] >= o)).map(([t]) => t) }];
})) as Record<Level, { ms: number; beats: number[] }>;
// CALM_MS: with reduced motion every pulse is one soft fade in and out of this length, and urgent a steady light.
export const CALM_MS = 1000;
export const STEADY = 0.4; // the dim light that stays after the pulses, and urgent's with reduced motion (0.7)
// edgeFrames: a pulse as Web Animations keyframes and its timing. calm: reduced motion.
export function edgeFrames(level: Level, calm = false): { frames: { offset: number; opacity: number; easing: string }[]; ms: number; loop: boolean } {
  const f: [number, number][] = calm ? [[0, 0], [CALM_MS * 0.4, 0.8], [CALM_MS, 0]] : EDGE_FRAMES[level];
  const ms = f[f.length - 1][0];
  return { frames: f.map(([t, o]) => ({ offset: t / ms, opacity: o, easing: 'ease-in-out' })), ms, loop: level === 'urgent' && !calm };
}

// REPEAT: when a level pulses, in seconds after it was raised, and what stays once the pulses are over while it
// still wasn't seen: "mark" (only the card's mark), "steady" (a dim light at the edges), "throb" (urgent never stops
// by itself: its light throbs all the while, and its sound comes again at these times, a little louder each of the
// first three, then once every `every` seconds).
export const REPEAT: Record<Level, { at: number[]; every?: number; then: 'mark' | 'steady' | 'throb' }> = {
  done: { at: [0], then: 'mark' },
  turn: { at: [0, 60, 180], then: 'steady' },
  caution: { at: [0, 45, 90, 135, 180], then: 'steady' },
  urgent: { at: [0, 30, 90], every: 60, then: 'throb' },
};
// TRY_MS: how long a "Try it" from Settings stays on the screen.
export const TRY_MS = 7000;

export interface Alert {
  key: string; // what raised it (a card's state, a message, a call): the same thing never raises two
  level: Level;
  who: string; // who it is about: "Claude Code in orbit", the caller
  card: string; // the card it marks ('' for none)
  at: number; // when it was raised, ms
  fired: number; // how many of its pulses went out
  seen: boolean; // acknowledged: no more light or sound, no mark
  test: boolean; // a "Try it" from Settings: it leaves by itself
}
export interface Source { key: string; level: Level; who: string; card: string; test?: boolean }

// dueAt: when the alert's pulse number n is due (ms), or null when it has no more.
export function dueAt(a: Pick<Alert, 'level' | 'at'>, n: number): number | null {
  const r = REPEAT[a.level];
  if (n < r.at.length) return a.at + r.at[n] * 1000;
  return r.every ? a.at + (r.at[r.at.length - 1] + (n - r.at.length + 1) * r.every) * 1000 : null;
}

export interface Fire { key: string; level: Level; step: number } // step: which pulse of the alert (0 the first)

// sync: the alerts after looking at what is true now. A source not known yet raises an alert (quietly: seen at once,
// when `seed` is set — what was already so when the screen opened is no news, except somebody waiting or calling);
// a source whose level rose starts again at the new level; an alert whose source is gone leaves; a "Try it" leaves
// after TRY_MS.
export function sync(list: Alert[], sources: Source[], now: number, seed = false): Alert[] {
  const by = new Map(list.map((a) => [a.key, a]));
  const out: Alert[] = [];
  for (const s of sources) {
    const was = by.get(s.key);
    if (was && RANK[was.level] >= RANK[s.level]) { out.push(was.who === s.who && was.card === s.card ? was : { ...was, who: s.who, card: s.card }); continue; }
    out.push({ key: s.key, level: s.level, who: s.who, card: s.card, at: now, fired: 0, seen: seed && RANK[s.level] === RANK.done, test: !!s.test });
  }
  for (const a of list) if (a.test && now - a.at < TRY_MS && !a.seen && !out.some((x) => x.key === a.key)) out.push(a);
  return out;
}

// step: the pulses that came due by now (one per alert at most: a screen that slept doesn't fire a backlog).
export function step(list: Alert[], now: number): { list: Alert[]; fire: Fire[] } {
  const fire: Fire[] = [];
  const next = list.map((a) => {
    if (a.seen) return a;
    let n = a.fired, due = dueAt(a, n), hit = -1;
    while (due !== null && due <= now) { hit = n; n++; due = dueAt(a, n); }
    if (hit < 0) return a;
    fire.push({ key: a.key, level: a.level, step: hit });
    return { ...a, fired: n };
  });
  return { list: fire.length ? next : list, fire };
}

// ack: a tap or a click anywhere: everything is seen.
export const ack = (list: Alert[]): Alert[] => (list.some((a) => !a.seen) ? list.map((a) => (a.seen ? a : { ...a, seen: true })) : list);

// Edge: what the light at the edges does right now. pulse: one run of the level's rhythm (n tells one run from the
// next); steady: a dim light that stays; throb: urgent's, until it is seen or over.
export interface Edge { level: Level; mode: 'pulse' | 'steady' | 'throb'; key: string; n: number }
export function edgeOf(list: Alert[], now: number): Edge | null {
  let out: Edge | null = null;
  for (const a of list) {
    if (a.seen || !a.fired) continue;
    const last = dueAt(a, a.fired - 1) ?? a.at, r = REPEAT[a.level];
    const mode: Edge['mode'] | null = r.then === 'throb' ? 'throb' : now - last < PULSE[a.level].ms ? 'pulse' : r.then === 'steady' ? 'steady' : null;
    if (!mode) continue;
    const e: Edge = { level: a.level, mode, key: a.key, n: a.fired };
    // the highest level wins; within one, a pulse before a steady light
    if (!out || RANK[e.level] > RANK[out.level] || (e.level === out.level && e.mode === 'pulse' && out.mode === 'steady')) out = e;
  }
  return out;
}
// marks: the cards with an alert that wasn't seen yet, and its level.
export function marks(list: Alert[]): Map<string, Level> {
  const out = new Map<string, Level>();
  for (const a of list) if (!a.seen && a.card) out.set(a.card, out.has(a.card) ? top(out.get(a.card)!, a.level) : a.level);
  return out;
}
export const unseen = (list: Alert[]) => new Set(list.filter((a) => !a.seen && a.card).map((a) => a.card));

// ---- from what Orbit emits to a level ----------------------------------------------------------------------------

// msgLevel: the level of an agent's message while it wants attention (null: none): a question that waits is "your
// turn" (urgent when it is a call or was sent urgent); an unread alert is urgent when sent so, done when it brings
// good news, else caution; an unread report is done, or caution when it says something failed or needs a look.
// One the agent's quiet time kept in the inbox (quiet) is never an alert.
export function msgLevel(m: AgentMsg, now: number): Level | null {
  if (m.quiet) return null;
  if (m.kind === 'question') return waiting(m, now) ? (m.call || m.urgent ? 'urgent' : 'turn') : null;
  if (m.read) return null;
  if (m.kind === 'alert') return m.urgent ? 'urgent' : m.level === 'success' ? 'done' : 'caution';
  return m.level === 'warn' || m.level === 'error' ? 'caution' : 'done';
}
// cardLevel: the level a card's state stands for (null: working or idle, nothing to tell).
export function cardLevel(c: Pick<Card, 'state' | 'urgent'>): Level | null {
  if (c.state === 'turn') return c.urgent ? 'urgent' : 'turn';
  if (c.state === 'caution') return c.urgent ? 'urgent' : 'caution';
  return c.state === 'done' ? 'done' : null;
}

// sources: everything that wants an alert right now.
//   - a ringing phone call: urgent
//   - each card by its state (cardLevel); its key changes when the state began again, so a second finish is news
//   - each message that belongs to no card (an agent without a session), by msgLevel
// Nothing from a muted agent; while all agents are quiet (hush: quiet hours, a pause, gaming mode, Orbit off) only
// what Orbit itself let through as a call comes (a card that is calling).
export function sources(list: Card[], msgs: AgentMsg[], ring: (Ringing & { id: string }) | null, hush: Hush, now: number, sessionOf: (m: AgentMsg) => string): Source[] {
  const out: Source[] = [];
  if (ring) out.push({ key: `call:${ring.id}`, level: 'urgent', who: ring.who, card: '' });
  for (const c of list) {
    const level = cardLevel(c);
    if (!level || c.muted || (c.ask?.quiet ?? false) || (c.note?.quiet ?? false)) continue;
    if (hush && !c.calling) continue;
    out.push({ key: `card:${c.id}:${c.state}:${c.ask?.id || c.note?.id || c.since}`, level, who: who(c), card: c.id });
  }
  const shown = new Set(list.flatMap((c) => [c.ask?.id, c.note?.id]).filter(Boolean));
  for (const m of msgs) {
    const level = msgLevel(m, now);
    if (!level || shown.has(m.id)) continue;
    const card = sessionOf(m);
    if (card && list.find((c) => c.id === card)?.muted) continue;
    // a message of a session that shows: the card carries a finish or a question already; a report or good news is its own
    if (card && (m.kind === 'question' || level === 'caution' || level === 'urgent')) continue;
    out.push({ key: `msg:${m.id}`, level, who: m.agent, card });
  }
  return out;
}

// ---- what may show and sound -------------------------------------------------------------------------------------

export const DIM = 0.45; // the edge light in film mode and in Do Not Disturb

// filmNow: film mode is on: always, or (auto) while something is full screen on this PC.
export const filmNow = (a: Pick<Alerts, 'film'>, fullscreen: boolean) => a.film === 'on' || (a.film === 'auto' && fullscreen);

export interface Gate { edge: number; sound: boolean } // edge: 0 no light, DIM a dimmer one, 1
// gate: what an alert of this level may do. Its light and its sound each follow the layout's switch for the level.
// In film mode and in Do Not Disturb only urgent sounds, and the others' light is dimmer. Urgent never sounds for a
// call that already rings on this PC by itself (ringsHere).
export function gate(level: Level, a: Alerts, ctx: { film: boolean; dnd: boolean; ringsHere?: boolean }): Gate {
  const calm = ctx.film || ctx.dnd, urgent = level === 'urgent';
  return {
    edge: a.edge[level] ? (calm && !urgent ? DIM : 1) : 0,
    sound: a.sound[level] && a.sound.volume > 0 && (urgent ? !ctx.ringsHere : !calm),
  };
}
export const ALL_LEVELS = LEVELS;
