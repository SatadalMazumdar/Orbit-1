// SPDX-License-Identifier: GPL-3.0-or-later
// The music screen (PROTOCOL 58): while this PC plays music, captions, a visualizer and a mood theme. The agent does
// the work (server/music.go, internal/music): 16 spectrum bands ~30 times a second, the beat, the mood, and caption
// lines whose words keep their ids and carry a reveal delay, each line marked featured (big, animated) or plain (a
// subtitle). This file is the pure part the control screen draws with; lib/music.svelte.ts holds the live stream.
import { api, post } from './api';

export const MOODS = ['calm', 'sad', 'upbeat', 'energetic'] as const;
export type Mood = (typeof MOODS)[number];
export const MOOD_NAMES: Record<Mood, string> = { calm: 'Calm', sad: 'Melancholy', upbeat: 'Upbeat', energetic: 'Energetic' };
export const MOOD_HELP: Record<Mood, string> = {
  calm: 'Soft and slow: piano, ambient, lo-fi',
  sad: 'Slow, dark and quiet: ballads',
  upbeat: 'A steady beat: pop, funk, rock',
  energetic: 'Fast, loud, heavy bass: EDM, drum and bass',
};

// A tap on the music mode gives the controls back for this long (s).
export const MUSIC_AWAY_S = 20;

export const ROLES = ['captions', 'visualizer', 'nowplaying'] as const;
export type Role = (typeof ROLES)[number];

export interface Word { id: number; t: string; d?: number }
export interface Line { id: number; words: Word[]; featured: boolean; why?: string[]; done: boolean }
export interface MusicState {
  playing: boolean; title?: string; artist?: string; app?: string; art?: string;
  mood?: string; guess?: string; tempo?: number; source?: string; approx?: boolean;
  lines: Line[]; roles?: Record<string, Role[]>; control?: Role[];
}
export interface Frame { b: number[]; l: number; p: number; beat?: boolean }

// Where captions come from (PUT /api/app/music captions): auto (Chrome's or Edge's Live Caption first, then Windows
// Live Captions), only one of them, or none. Orbit's own speech model backs up any but off (speech).
export const CAPTIONS = ['auto', 'browser', 'windows', 'off'] as const;
export type Captions = (typeof CAPTIONS)[number];
export const CAPTION_NAMES: Record<Captions, string> = { auto: 'Auto', browser: 'Chrome', windows: 'Windows', off: 'Off' };
// Live Caption in Chrome or Edge: a web page can't open chrome:// addresses, so Settings shows it to copy.
export const BROWSER_CAPTION_URL = 'chrome://settings/accessibility';

export interface MusicView {
  supported: boolean; enabled: boolean; captions: Captions; speech: 'auto' | 'off'; startLiveCaptions: boolean;
  mood: 'auto' | Mood; control: 'on' | 'off'; liveCaptions: { installed: boolean; running: boolean }; speechInstalled: boolean; state: MusicState;
}
export interface DeskStat { shown: boolean; windows: number; monitors: string[]; layer?: string; animated: boolean; paused?: string; paints: number; rebuilds: number; error?: string }
export interface DeskView {
  supported: boolean; enabled: boolean; monitor: string; place: string; size: string; seconds: boolean; hour12: boolean | null; music: boolean;
  displays: { id: string; x: number; y: number; w: number; h: number; primary: boolean }[]; status: DeskStat;
}

export const getMusic = () => api<MusicView>('/api/app/music');
export const putMusic = (p: Partial<{ enabled: boolean; captions: string; speech: string; startLiveCaptions: boolean; mood: string; control: string }>) =>
  api<MusicView>('/api/app/music', { method: 'PUT', body: p });
export const startLiveCaptions = () => post('/api/app/music', { op: 'livecaptions' });
export const getDesk = () => api<DeskView>('/api/app/deskclock');
export const putDesk = (p: Partial<{ enabled: boolean; monitor: string; place: string; size: string; seconds: boolean; hour12: boolean | null; music: boolean }>) =>
  api<DeskView>('/api/app/deskclock', { method: 'PUT', body: p });

export const PLACES = ['top-left', 'top-right', 'bottom-left', 'bottom-right', 'full'] as const;
export const PLACE_NAMES: Record<string, string> = {
  'top-left': 'Top left', 'top-right': 'Top right', 'bottom-left': 'Bottom left', 'bottom-right': 'Bottom right', full: 'The whole desktop',
};
export const SIZES = ['small', 'medium', 'large'] as const;
export const SIZE_NAMES: Record<string, string> = { small: 'Small', medium: 'Medium', large: 'Large' };

// ---- themes: one per mood (the same colours the desktop clock draws natively: platform/deskclock.go) ----

export interface MoodTheme { bg: string; panel: string; text: string; muted: string; a: string; b: string; bounce: number; weight: number; motion: 'drift' | 'sway' | 'bounce' | 'pulse' }
export const MOOD_THEMES: Record<Mood | '', MoodTheme> = {
  '': { bg: '#0b0d12', panel: '#161a22', text: '#f2f4f8', muted: '#8a93a6', a: '#7aa2ff', b: '#a78bfa', bounce: 0.3, weight: 600, motion: 'sway' },
  calm: { bg: '#0a1a1c', panel: '#12262a', text: '#e6f4f1', muted: '#7fa39c', a: '#7fd6c2', b: '#a7e3f0', bounce: 0.15, weight: 300, motion: 'drift' },
  sad: { bg: '#0c0f1e', panel: '#161a30', text: '#dce0f5', muted: '#7a80a8', a: '#8c9bff', b: '#5d6bc4', bounce: 0.1, weight: 300, motion: 'drift' },
  upbeat: { bg: '#1c0e16', panel: '#2a1420', text: '#fff1e8', muted: '#c49a8e', a: '#ff8a5b', b: '#ffd166', bounce: 0.6, weight: 700, motion: 'bounce' },
  energetic: { bg: '#08040f', panel: '#150c22', text: '#ffffff', muted: '#9a88b8', a: '#ff2e88', b: '#00e5ff', bounce: 1, weight: 800, motion: 'pulse' },
};
export const moodTheme = (m?: string): MoodTheme => MOOD_THEMES[(MOODS as readonly string[]).includes(m || '') ? (m as Mood) : ''];

// CSS custom properties for a mood; the page cross-fades them (transition on the properties).
export function moodVars(m?: string): Record<string, string> {
  const t = moodTheme(m);
  return { '--m-bg': t.bg, '--m-panel': t.panel, '--m-text': t.text, '--m-muted': t.muted, '--m-a': t.a, '--m-b': t.b, '--m-weight': String(t.weight) };
}

// ---- roles: what this screen shows (none given: everything) ----

export function shows(roles: Role[] | undefined | null): Record<Role, boolean> {
  const all = !roles || roles.length === 0;
  return { captions: all || roles!.includes('captions'), visualizer: all || roles!.includes('visualizer'), nowplaying: all || roles!.includes('nowplaying') };
}

// ---- captions ----

// The line to show big (the last one with words) and the one before it (dimmed).
export function currentLines(lines: Line[]): { cur: Line | null; prev: Line | null } {
  const withWords = lines.filter((l) => l.words.length > 0);
  return { cur: withWords.at(-1) || null, prev: withWords.at(-2) || null };
}

// Words of a line revealed by now: a word shows `d` ms after it was first seen (seen: word id → ms). Plain lines show
// every word at once (they're subtitles); featured lines reveal word by word.
export function revealed(line: Line, seen: Map<number, number>, now: number): Word[] {
  if (!line.featured) return line.words;
  const out: Word[] = [];
  for (const w of line.words) {
    const at = seen.get(w.id);
    if (at === undefined || now < at + (w.d || 0)) break;
    out.push(w);
  }
  return out;
}

// Notes when each word was first seen; forgets ids no longer on screen once there are many.
export function noteSeen(seen: Map<number, number>, lines: Line[], now: number, keep = 400): void {
  const live = new Set<number>();
  for (const l of lines) for (const w of l.words) { live.add(w.id); if (!seen.has(w.id)) seen.set(w.id, now); }
  if (seen.size > keep) for (const id of [...seen.keys()]) if (!live.has(id)) seen.delete(id);
}

// The lyrics view's lines: the current one (the last with words) and up to `past` before it, oldest first, dimmed and
// smaller above it. Lines keep their ids, so the page can glide them up as a new one comes.
export function recentLines(lines: Line[], past = 2): { cur: Line | null; past: Line[] } {
  const withWords = lines.filter((l) => l.words.length > 0);
  const cur = withWords.at(-1) || null;
  return { cur, past: cur ? withWords.slice(Math.max(0, withWords.length - 1 - past), -1) : [] };
}

// The words of the current line to draw visible now: a featured line's as revealed (the others' are laid out but
// hidden, so revealing never moves the text); a plain line's all at once; every word with less motion.
export function visibleWords(line: Line, seen: Map<number, number>, now: number, still: boolean): Set<number> {
  return new Set((still ? line.words : revealed(line, seen, now)).map((w) => w.id));
}

export const SOURCE_NAMES: Record<string, string> = { livecaptions: 'Windows Live Captions', browser: 'Chrome Live Caption', orbit: 'Orbit’s speech model (approximate)' };

// ---- the visualizer ----

// Bars to draw: the 16 bands mirrored so the bass stands in the middle (32 values 0..1), lifted a little on the beat.
export function bars(f: Frame | null, bounce: number): number[] {
  if (!f || !f.b?.length) return Array(32).fill(0);
  const n = f.b.length, out: number[] = [];
  const lift = 0.9 + 0.25 * (f.p || 0) * bounce;
  for (let i = 0; i < 2 * n; i++) {
    const k = i < n ? n - 1 - i : i - n;
    out.push(Math.min(1, ((f.b[k] || 0) / 255) * lift));
  }
  return out;
}

// Eases the bars toward a new frame: quick up, slower down, so they move like a meter instead of flickering.
export function easeBars(prev: number[], next: number[], up = 0.6, down = 0.18): number[] {
  return next.map((v, i) => { const p = prev[i] ?? 0; return p + (v - p) * (v > p ? up : down); });
}
