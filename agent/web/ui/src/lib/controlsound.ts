// SPDX-License-Identifier: GPL-3.0-or-later
// The control screen's sounds (PROTOCOL 55.4): one short sound per alert level, made with Web Audio from the notes
// below — no audio files. A set is one timbre; its four levels differ by rhythm and by where the notes go: done
// rises quickly, your turn rises like a question, caution falls, urgent knocks three times. Every sound is under
// SOUND_MAX seconds and can't clip (peakBound). The schedules are data, covered by test/controlsound.test.ts;
// renderSound draws one into an OfflineAudioContext, so it can be measured without being heard.
import { LEVELS, SOUND_SETS, type Level, type SoundSet } from './controllayout';

// A note: when it starts (s), its pitch (Hz), how long it rings until it is silent (s), how loud its start is (0-1).
export interface Note { t: number; f: number; d: number; g: number }
// A timbre: the wave, its overtones as [pitch ratio, share] (the shares add up to 1), how fast a note starts (s).
export interface Timbre { wave: OscillatorType; parts: [number, number][]; attack: number }

export const SOUND_MAX = 1.2;

export const TIMBRES: Record<SoundSet, Timbre> = {
  mallet: { wave: 'sine', parts: [[1, 0.8], [4, 0.14], [9.2, 0.06]], attack: 0.004 }, // a soft marimba bar
  arcade: { wave: 'triangle', parts: [[1, 0.72], [2, 0.2], [3, 0.08]], attack: 0.002 }, // a bright chip tone
  glass: { wave: 'sine', parts: [[1, 0.7], [2.76, 0.2], [5.4, 0.1]], attack: 0.006 }, // a struck glass
};

const E5 = 659.25, G5 = 783.99, A5 = 880, B5 = 987.77, C5 = 523.25, D5 = 587.33, Cs5 = 554.37, C6 = 1046.5, D6 = 1174.66, E6 = 1318.51, G6 = 1567.98, A4 = 440, Fs5 = 739.99;
export const SOUNDS: Record<SoundSet, Record<Level, Note[]>> = {
  mallet: {
    done: [{ t: 0, f: E5, d: 0.3, g: 0.42 }, { t: 0.11, f: B5, d: 0.46, g: 0.46 }],
    turn: [{ t: 0, f: D5, d: 0.34, g: 0.44 }, { t: 0.2, f: A5, d: 0.3, g: 0.4 }, { t: 0.4, f: D6, d: 0.42, g: 0.34 }],
    caution: [{ t: 0, f: G5, d: 0.3, g: 0.5 }, { t: 0.25, f: Cs5, d: 0.55, g: 0.5 }],
    urgent: [{ t: 0, f: A5, d: 0.2, g: 0.5 }, { t: 0.17, f: A5, d: 0.2, g: 0.5 }, { t: 0.34, f: D6, d: 0.5, g: 0.52 }],
  },
  arcade: {
    done: [{ t: 0, f: C6, d: 0.1, g: 0.4 }, { t: 0.09, f: G6, d: 0.24, g: 0.4 }],
    turn: [{ t: 0, f: E5, d: 0.14, g: 0.4 }, { t: 0.16, f: B5, d: 0.14, g: 0.4 }, { t: 0.32, f: E6, d: 0.26, g: 0.34 }],
    caution: [{ t: 0, f: A5, d: 0.2, g: 0.46 }, { t: 0.22, f: D5, d: 0.36, g: 0.46 }],
    urgent: [{ t: 0, f: C6, d: 0.12, g: 0.46 }, { t: 0.15, f: C6, d: 0.12, g: 0.46 }, { t: 0.3, f: G6, d: 0.34, g: 0.48 }],
  },
  glass: {
    done: [{ t: 0, f: G5, d: 0.5, g: 0.36 }, { t: 0.14, f: D6, d: 0.8, g: 0.4 }],
    turn: [{ t: 0, f: C5, d: 0.5, g: 0.36 }, { t: 0.24, f: G5, d: 0.5, g: 0.34 }, { t: 0.48, f: C6, d: 0.66, g: 0.3 }],
    caution: [{ t: 0, f: Fs5, d: 0.44, g: 0.44 }, { t: 0.3, f: A4, d: 0.8, g: 0.44 }],
    urgent: [{ t: 0, f: B5, d: 0.3, g: 0.44 }, { t: 0.2, f: B5, d: 0.3, g: 0.44 }, { t: 0.4, f: E6, d: 0.7, g: 0.46 }],
  },
};

// soundLength: from the first note's start to the last note's silence, s.
export const soundLength = (notes: Note[]) => Math.max(0, ...notes.map((n) => n.t + n.d));
// rhythm: when the notes start, in hundredths of a second: what tells one level from another by ear.
export const rhythm = (notes: Note[]) => notes.map((n) => Math.round(n.t * 100));
// shape: rising (1), falling (-1) or level (0) from each note to the next.
export const shape = (notes: Note[]) => notes.slice(1).map((n, i) => Math.sign(n.f - notes[i].f));

// envAt: a note's loudness x seconds after its start: up to g in `attack`, then down to silence at d (the curve the
// gain node is given in schedule: an exponential fall to a thousandth, cut to nothing at the end).
export function envAt(n: Note, attack: number, x: number): number {
  if (x < 0 || x >= n.d) return 0;
  if (x < attack) return (n.g * x) / attack;
  return n.g * 0.001 ** ((x - attack) / (n.d - attack));
}
// peakBound: the loudest the sound can get at full volume: at every note's start (where the sum is largest: notes
// only fall after their attack) the loudness of all notes ringing, every overtone taken in phase. 1 is the limit.
export function peakBound(notes: Note[], t: Timbre): number {
  const share = t.parts.reduce((a, [, g]) => a + Math.abs(g), 0);
  let peak = 0;
  for (const at of notes.flatMap((n) => [n.t + t.attack, n.t])) peak = Math.max(peak, notes.reduce((a, n) => a + envAt(n, t.attack, at - n.t), 0));
  return peak * share;
}

// volumeGain: the layout's volume (0 to 100) as a gain: quiet settings stay usable (a square curve), 100 is 0.66 so
// a louder repeat still has room; step: urgent's repeat number (0 the first), a quarter louder each, at most 1.5 ×.
export const volumeGain = (volume: number, step = 0) => (Math.min(100, Math.max(0, volume)) / 100) ** 2 * 0.66 * Math.min(1.5, 1 + 0.25 * Math.max(0, step));

// schedule: the notes of a level into ctx at t0, through one gain. Returns when it ends (ctx time).
export function schedule(ctx: BaseAudioContext, out: AudioNode, set: SoundSet, level: Level, gain: number, t0: number): number {
  const tim = TIMBRES[set], notes = SOUNDS[set][level];
  const master = ctx.createGain();
  master.gain.value = gain;
  master.connect(out);
  for (const n of notes) {
    const env = ctx.createGain(), at = t0 + n.t;
    env.gain.setValueAtTime(0, at);
    env.gain.linearRampToValueAtTime(n.g, at + tim.attack);
    env.gain.exponentialRampToValueAtTime(n.g * 0.001, at + n.d);
    env.gain.setValueAtTime(0, at + n.d);
    env.connect(master);
    for (const [ratio, share] of tim.parts) {
      if (n.f * ratio > 16000) continue;
      const osc = ctx.createOscillator(), part = ctx.createGain();
      osc.type = tim.wave;
      osc.frequency.value = n.f * ratio;
      part.gain.value = share;
      osc.connect(part).connect(env);
      osc.start(at);
      osc.stop(at + n.d + 0.02);
    }
  }
  return t0 + soundLength(notes);
}

// renderSound: one sound drawn without playing it: its peak (0-1), its loudness (RMS) and how long it sounds (from
// the first to the last sample above a thousandth), at the given volume.
export async function renderSound(set: SoundSet, level: Level, volume = 100, step = 0): Promise<{ set: SoundSet; level: Level; peak: number; rms: number; seconds: number; planned: number }> {
  const rate = 44100, planned = soundLength(SOUNDS[set][level]);
  const ctx = new OfflineAudioContext(1, Math.ceil((planned + 0.25) * rate), rate);
  schedule(ctx, ctx.destination, set, level, volumeGain(volume, step), 0.05);
  const data = (await ctx.startRendering()).getChannelData(0);
  let peak = 0, sum = 0, first = -1, last = -1;
  for (let i = 0; i < data.length; i++) {
    const v = Math.abs(data[i]);
    if (v > peak) peak = v;
    sum += v * v;
    if (v > 0.001) { if (first < 0) first = i; last = i; }
  }
  const r = (x: number) => Math.round(x * 1000) / 1000;
  return { set, level, peak: r(peak), rms: r(Math.sqrt(sum / data.length)), seconds: first < 0 ? 0 : r((last - first) / rate), planned: r(planned) };
}
// renderAll: every set and level (the report's table; run in a browser).
export async function renderAll(volume = 100, step = 0) {
  const out: Awaited<ReturnType<typeof renderSound>>[] = [];
  for (const set of SOUND_SETS) for (const level of LEVELS) out.push(await renderSound(set, level, volume, step));
  return out;
}

// ---- playing ----------------------------------------------------------------------------------------------------

let live: AudioContext | null = null, until = 0;
// audio: the page's one context, made when the first sound is due. The control screen's window may play without a
// click (the agent starts WebView2 so: platform/webview_guard_windows.go); a browser tab may not, and then the first
// touch on the page lets it (resumed below).
function audio(): AudioContext | null {
  if (live) return live;
  try { live = new AudioContext({ latencyHint: 'interactive' }); } catch { live = null; }
  return live;
}
// unlockSound: call on a touch: a context the browser held back starts.
export function unlockSound() { if (live && live.state === 'suspended') live.resume().catch(() => {}); }

// playSound: the level's sound now. One at a time: a sound that would start while another still rings waits for it
// to end (a burst of alerts isn't a chord). False when the page can't play (no audio, or held back until a touch).
export function playSound(set: SoundSet, level: Level, volume: number, step = 0): boolean {
  const ctx = audio();
  if (!ctx || volume <= 0) return false;
  if (ctx.state === 'suspended') { ctx.resume().catch(() => {}); if (ctx.state === 'suspended') return false; }
  const t0 = Math.max(ctx.currentTime + 0.03, until + 0.12);
  if (t0 - ctx.currentTime > 2.5) return false; // too many waiting: this one is dropped
  until = schedule(ctx, ctx.destination, set, level, volumeGain(volume, step), t0);
  return true;
}
