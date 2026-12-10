// SPDX-License-Identifier: GPL-3.0-or-later
// The practice drill (components/Drill.svelte): a short guided run a person starts with a button (Quick start →
// Learn Orbit, Settings → About). Each step does one real, harmless thing, checks that it worked — from real data where
// there is some (the palette opened, privacy mode on, a voice command heard), else by asking “Did it work?” — and
// puts back what it changed when the person moves on or stops. Only steps this computer can do are listed; a step
// that can't run yet says why and which setting fixes it. Pure: the words, which steps show, the step state
// machine and the undo decisions; Drill.svelte does the calls.
import { canSend, isPhone, pickPhone, ringPhones } from './devices';
import type { Clip } from './clips';
import { FEATURE_UI } from './features';
import type { Host } from './host';
import type { Device } from './types';
import type { VoiceHeard, VoiceSettings, VoiceStatus } from './voice';

export type StepId = 'palette' | 'ring' | 'clip' | 'privacy' | 'island' | 'voice' | 'pause';
// in the order the drill runs them; pause last, since paired devices can't reach this PC while it's on
export const STEP_IDS: StepId[] = ['palette', 'ring', 'clip', 'privacy', 'island', 'voice', 'pause'];

// How a step starts: 'watch' waits for the person to do it (armed as soon as it shows); 'act' waits for Do it.
// How it's checked: 'auto' from real data, 'ask' by asking the person.
export const START: Record<StepId, 'watch' | 'act'> = { palette: 'watch', ring: 'act', clip: 'act', privacy: 'act', island: 'act', voice: 'watch', pause: 'act' };
export const CHECK: Record<StepId, 'auto' | 'ask'> = { palette: 'auto', ring: 'ask', clip: 'ask', privacy: 'auto', island: 'ask', voice: 'auto', pause: 'auto' };

// What the drill knows about this computer, from the live store (Drill.svelte drillCtx).
export interface DrillCtx {
  os: Host['os'];
  ringPhone: string; // the name of the phone Ring reaches ('' none)
  sendPhone: string; // the name of the phone the clipboard goes to ('' none)
  privacy: { on: boolean; paused: boolean } | null; // null: an Orbit without privacy mode and pause
  island: { on: boolean; snoozed: boolean };
  voice: { supported: boolean; on: boolean; micMissing: boolean; gaming: boolean } | null; // null: not known (yet)
  off?: Set<string>; // features turned off in Settings → Features: their steps aren't listed (lib/features.ts FEATURE_UI)
}

// Why a step can't run here now, and the Settings place (ui.sheetArg) that fixes it ('' none).
export type Block = 'phone' | 'island_off' | 'snoozed' | 'voice_off' | 'mic' | 'gaming' | 'paused';
export const FIX: Record<Block, string> = { phone: 'pair', island_off: 'i-media', snoozed: 'i-snooze', voice_off: 'voice', mic: 'voice-mic', gaming: '', paused: '' };

export interface StepPlan { id: StepId; block: Block | ''; fix: string }

// shown: only what this computer really has. The island runs on Windows and the Mac; voice commands where the agent
// says they're supported; privacy mode and pause on an Orbit that has them; nothing of a feature that is off.
function shown(id: StepId, c: DrillCtx): boolean {
  if (c.off?.size && Object.entries(FEATURE_UI).some(([f, u]) => u.drill?.includes(id) && c.off!.has(f))) return false;
  if (id === 'island') return c.os === 'darwin' || c.os === 'windows';
  if (id === 'voice') return !!c.voice?.supported;
  if (id === 'privacy' || id === 'pause') return c.privacy !== null;
  return true;
}

function blockOf(id: StepId, c: DrillCtx): Block | '' {
  switch (id) {
    case 'ring': return c.ringPhone ? '' : 'phone';
    case 'clip': return c.sendPhone ? '' : 'phone';
    case 'island': return !c.island.on ? 'island_off' : c.island.snoozed ? 'snoozed' : '';
    case 'voice': return !c.voice?.on ? 'voice_off' : c.voice.gaming ? 'gaming' : c.voice.micMissing ? 'mic' : '';
    case 'pause': return c.privacy?.paused ? 'paused' : '';
    default: return '';
  }
}

// planOf: one step's live state (a phone paired meanwhile unblocks it).
export function planOf(id: StepId, c: DrillCtx): StepPlan {
  const block = blockOf(id, c);
  return { id, block, fix: block ? FIX[block] : '' };
}
// drillSteps: the steps to list on this computer, in order.
export const drillSteps = (c: DrillCtx): StepPlan[] => STEP_IDS.filter((id) => shown(id, c)).map((id) => planOf(id, c));

// ---- context from live data ----

// ringTarget: the phone Ring reaches (the one Find my phone picks). sendTarget: the phone the clipboard goes to.
export const ringTarget = (devs: Device[], pref: string) => pickPhone(ringPhones(devs), pref);
export const sendTarget = (devs: Device[], selfId: string, pref: string) => pickPhone(devs.filter((d) => isPhone(d) && !d.hidden && canSend(d, selfId)), pref);
// phones: those two phones' names ('' when there is none), for DrillCtx and the words.
export function phones(devs: Device[], selfId: string, pref: string): { ring: string; send: string } {
  const name = (d: Device | null) => (d ? String(d.name || d.id) : '');
  return { ring: name(ringTarget(devs, pref)), send: name(sendTarget(devs, selfId, pref)) };
}

// voiceCtx: GET /api/voice in the drill's terms. Off covers "not downloaded yet" too: both are fixed in Settings.
export function voiceCtx(v: Pick<VoiceSettings, 'enabled' | 'status'> | null): DrillCtx['voice'] {
  if (!v) return null;
  const s = v.status;
  return { supported: !!s?.supported, on: !!v.enabled && !!s?.installed, micMissing: !!s?.micMissing, gaming: !!s?.gaming };
}

// ackAfter: the phone confirmed it (it rang, or the text arrived) after the step sent it. acks: extra.acks.
export function ackAfter(acks: Record<string, Partial<Record<'ring' | 'clipboard', number>>>, device: string, of: 'ring' | 'clipboard', since: number): boolean {
  const t = device && Object.hasOwn(acks, device) ? acks[device][of] : undefined;
  return typeof t === 'number' && since > 0 && t >= since;
}

// ---- the state machine ----

export type Status = 'todo' | 'doing' | 'asking' | 'done' | 'skipped' | 'failed';
export type Result = 'done' | 'skipped' | 'failed';
export interface DrillState {
  ids: StepId[]; // fixed when the drill starts
  i: number; // the step on screen
  cur: Status; // its status
  since: number; // when it started (the agent's clock, ms): what's heard before doesn't count
  results: Partial<Record<StepId, Result>>;
  over: boolean; // the closing summary
}
export type DrillEvent =
  | { t: 'do'; at: number } // armed (watch) or Do it pressed (act)
  | { t: 'acted' } // the action went through: now ask the person (ask steps)
  | { t: 'seen' } // real data shows it worked (auto steps)
  | { t: 'yes' } | { t: 'no' } // the answer to “Did it work?”
  | { t: 'fail' } // the call failed
  | { t: 'skip' } // on to the next step, this one skipped
  | { t: 'retry' } // a failed step, again
  | { t: 'next' } // on to the next step after done or failed
  | { t: 'stop' }; // the summary now

export const startDrill = (ids: StepId[]): DrillState => ({ ids: [...ids], i: 0, cur: 'todo', since: 0, results: {}, over: ids.length === 0 });
export const stepOf = (s: DrillState): StepId | null => (s.over ? null : s.ids[s.i] ?? null);
const final = (st: Status): st is Result => st === 'done' || st === 'skipped' || st === 'failed';

function advance(s: DrillState, r: Result): DrillState {
  const id = s.ids[s.i];
  const i = s.i + 1;
  return { ...s, results: { ...s.results, [id]: r }, i, cur: 'todo', since: 0, over: i >= s.ids.length };
}

// drillNext: the state after ev. blocked: the step can't run now (a 'do' is ignored). Events that don't fit the
// current status change nothing.
export function drillNext(s: DrillState, ev: DrillEvent, blocked = false): DrillState {
  const id = stepOf(s);
  if (!id) return s;
  switch (ev.t) {
    case 'do': return s.cur === 'todo' && !blocked ? { ...s, cur: 'doing', since: ev.at } : s;
    case 'acted': return s.cur === 'doing' && CHECK[id] === 'ask' ? { ...s, cur: 'asking' } : s;
    case 'seen': return s.cur === 'doing' && CHECK[id] === 'auto' ? { ...s, cur: 'done' } : s;
    case 'yes': return s.cur === 'asking' ? { ...s, cur: 'done' } : s;
    case 'no': return s.cur === 'asking' ? { ...s, cur: 'failed' } : s;
    case 'fail': return s.cur === 'doing' || s.cur === 'asking' ? { ...s, cur: 'failed' } : s;
    case 'retry': return s.cur === 'failed' ? { ...s, cur: 'todo', since: 0 } : s;
    case 'skip': return final(s.cur) ? s : advance(s, 'skipped');
    case 'next': return s.cur === 'done' || s.cur === 'failed' ? advance(s, s.cur) : s;
    case 'stop': return { ...s, results: { ...s.results, [id]: final(s.cur) ? s.cur : 'skipped' }, over: true };
  }
}

// progress: “2 of 6”.
export const progress = (s: DrillState) => `${Math.min(s.i + 1, s.ids.length)} of ${s.ids.length}`;

// drillSummary: the closing counts, with steps never reached counted as skipped.
export function drillSummary(s: DrillState): { done: number; skipped: number; failed: number; total: number } {
  const rs = s.ids.map((id) => s.results[id] ?? 'skipped');
  return { done: rs.filter((r) => r === 'done').length, skipped: rs.filter((r) => r === 'skipped').length, failed: rs.filter((r) => r === 'failed').length, total: s.ids.length };
}

// ---- checks and undo ----

// heardAfter: the newest thing Orbit heard at or after since (the agent's clock, ms), from the voice status's last
// and recent lists; null when nothing new was heard. slack allows for the round trip.
export function heardAfter(st: Pick<VoiceStatus, 'last' | 'recent'> | null | undefined, since: number, slack = 2000): VoiceHeard | null {
  if (!st || !(since > 0)) return null;
  let best: VoiceHeard | null = null, bestAt = -Infinity;
  for (const h of [st.last, ...(Array.isArray(st.recent) ? st.recent : [])]) {
    const at = h && typeof h.heard === 'string' ? Date.parse(h.at) : NaN;
    if (Number.isFinite(at) && at >= since - slack && at > bestAt) { best = h!; bestAt = at; }
  }
  return best;
}

// The text the clip step copies and sends.
export const SAMPLE = 'Hello from Orbit practice';

// clipUndo: what to do with the clipboard after the clip step. before: what it held before the drill wrote (null:
// the browser wouldn't say); now: what it holds now (null: unknown). Something the person copied since is kept.
//   restore: write before back; clear: empty it (it still holds the sample); keep: leave it.
export type ClipUndo = 'restore' | 'clear' | 'keep';
export function clipUndo(before: string | null, now: string | null, sample = SAMPLE): ClipUndo {
  if (now !== null && now !== sample) return 'keep';
  if (before !== null) return before === sample ? 'keep' : 'restore';
  return now === sample ? 'clear' : 'keep';
}
// sampleClips: the clipboard-history rows the drill's sample left (exact text, not pinned): removed on undo.
export const sampleClips = (items: Clip[], sample = SAMPLE) => items.filter((c) => c.text === sample && !c.pinned);
// offAgain: a switch the drill turned on goes back off only if it was off before and is still on.
export const offAgain = (wasOn: boolean, isOn: boolean | undefined) => !wasOn && !!isOn;

// ---- words ----

export interface Words {
  icon: string;
  title: string;
  how: string; // what happens, before it starts
  go: string; // the Do it button ('' for a watch step without one)
  wait: string; // while it runs / Orbit waits for the person
  ask: string; // “Did it work?” ('' for auto steps)
  done: string; // after it worked
  no: string; // what to check when it didn't
}

export interface WordsCtx { mod: string; here: string; mac: boolean; ring: string; send: string }

export function stepWords(id: StepId, w: WordsCtx): Words {
  switch (id) {
    case 'palette': return {
      icon: 'search', title: 'Open quick search',
      how: `Press ${w.mod} K, then type “lock”. Quick search finds anything Orbit can do.`,
      go: 'Open it for me', wait: `Press ${w.mod} K now. Esc closes it; Enter would run what’s picked.`, ask: '',
      done: 'That’s quick search. Try “sleep in 30” or the name of a setting next time.',
      no: `Press ${w.mod} K anywhere in Orbit, or just start typing.`,
    };
    case 'ring': return {
      icon: 'bell', title: 'Ring your phone',
      how: `Orbit rings ${w.ring || 'your phone'}, for when it’s under a cushion.`,
      go: 'Ring', wait: 'Ringing…', ask: `Did ${w.ring || 'your phone'} ring?`,
      done: 'Ring is on your phone’s tile any time. The drill stops the ringing.',
      no: 'Check that Orbit is set up on your phone and that it’s on the internet.',
    };
    case 'clip': return {
      icon: 'clipboard', title: 'Send text to your phone',
      how: `Orbit copies “${SAMPLE}” and sends your clipboard to ${w.send || 'your phone'}. Your own clipboard comes back after.`,
      go: 'Send', wait: 'Sending…', ask: `Did it arrive? Paste anywhere on ${w.send || 'your phone'} to check.`,
      done: 'Copy anything here, then use Clipboard on your phone’s page to send it.',
      no: `Check that ${w.send || 'your phone'} is online and may use the clipboard (Settings → Permissions).`,
    };
    case 'privacy': return {
      icon: 'hide', title: 'Privacy mode',
      how: `For screen sharing. It hides texts, notifications, one-time codes and clipboard previews on ${w.here} and the island.`,
      go: 'Turn it on', wait: 'Turning it on…', ask: '',
      done: 'It’s on: nothing private pops up now. The drill puts it back how it was when you go on.',
      no: 'Try again, or open Settings → Privacy mode & pause.',
    };
    case 'island': return {
      icon: 'app_window', title: 'The island',
      how: w.mac
        ? 'Calls, music and questions show at the top of your screen, by the notch. Orbit shows a sample card there.'
        : 'Calls, music and questions show on a small bar at the edge of your screen, at the top unless you moved it. Orbit shows a sample card there.',
      go: 'Show a card', wait: 'Showing it…', ask: 'Do you see a card called “Your island”?',
      done: 'The card goes by itself. Change how the island looks in Settings → Island.',
      no: 'Check Settings → Island: it should be on and not snoozed.',
    };
    case 'voice': return {
      icon: 'mic', title: 'A voice command',
      how: `Say “Orbit, stop ringing”. Orbit listens for its name on ${w.here}. Nothing is ringing, so nothing happens: you’ll see what it heard.`,
      go: '', wait: 'Say “Orbit, stop ringing” now.', ask: '',
      done: 'Orbit heard you. Say “Orbit, find my phone” or “Orbit, pause” any time.',
      no: 'Speak close to the microphone, or check it in Settings → Integrations → Voice commands.',
    };
    case 'pause': return {
      icon: 'pause', title: 'Pause Orbit',
      how: `For a break: no calls, notifications or sync, and your devices can’t reach ${w.here}. The drill turns it back on right after.`,
      go: 'Pause', wait: 'Pausing…', ask: '',
      done: 'Orbit is paused. Find it again in Settings → Privacy mode & pause.',
      no: 'Try again, or open Settings → Privacy mode & pause.',
    };
  }
}

// blockWords: why a step can't run here now, and the fix button's label ('' when there's nothing to open).
export function blockWords(b: Block): { why: string; go: string } {
  switch (b) {
    case 'phone': return { why: 'Pair your phone first.', go: 'Pair' };
    case 'island_off': return { why: 'The island is off.', go: 'Turn on' };
    case 'snoozed': return { why: 'The island is snoozed.', go: 'Open' };
    case 'voice_off': return { why: 'Voice commands are off.', go: 'Turn on' };
    case 'mic': return { why: 'The microphone for voice commands isn’t connected.', go: 'Open' };
    case 'gaming': return { why: 'Voice commands are off while gaming mode is on.', go: '' };
    case 'paused': return { why: 'Orbit is paused already.', go: '' };
  }
}

// summaryLine: the closing words.
export function summaryLine(r: { done: number; total: number }): string {
  if (r.total === 0) return 'Nothing to practise on this computer yet.';
  if (r.done === r.total) return 'All done. You’ve tried everything here.';
  return `${r.done} of ${r.total} done. Try the rest any time: Settings → About → Learn Orbit.`;
}
