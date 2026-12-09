// SPDX-License-Identifier: GPL-3.0-or-later
// Files of Orbit Notes opened inside Orbit (docs/NOTES.md): what kind a file is, from its extension, decides how
// Notes shows it: pictures large, sound and video in the browser's own player, a PDF in the browser's own viewer,
// text as text. Anything else gets its name, size and Download. The phone uses the same table
// (android/shared/.../VaultFiles.kt).

export type FileKind = 'note' | 'picture' | 'sound' | 'video' | 'pdf' | 'text' | 'other';

const SOUND = ['wav', 'mp3', 'm4a', 'aac', 'ogg', 'opus', 'flac'];
const VIDEO = ['mp4', 'webm', 'mkv', 'mov'];
const PICTURE = ['png', 'jpg', 'jpeg', 'gif', 'webp', 'avif', 'bmp']; // SVG is text here: it is never rendered
const TEXT = [
  'txt', 'log', 'csv', 'tsv', 'json', 'jsonl', 'yaml', 'yml', 'xml', 'toml', 'ini', 'conf', 'cfg', 'srt', 'vtt',
  'js', 'mjs', 'cjs', 'ts', 'tsx', 'jsx', 'py', 'go', 'rs', 'java', 'kt', 'kts', 'swift', 'c', 'h', 'cc', 'cpp',
  'hpp', 'cs', 'rb', 'php', 'sh', 'bash', 'zsh', 'ps1', 'bat', 'cmd', 'sql', 'css', 'scss', 'html', 'htm', 'svg',
  'svelte', 'vue', 'lua', 'dart', 'gradle', 'properties', 'diff', 'patch', 'tex',
];

const ext = (p: string) => { const b = p.slice(p.lastIndexOf('/') + 1), i = b.lastIndexOf('.'); return i > 0 ? b.slice(i + 1).toLowerCase() : ''; };

export function fileKind(path: string): FileKind {
  const x = ext(path);
  if (x === 'md') return 'note';
  if (PICTURE.includes(x)) return 'picture';
  if (SOUND.includes(x)) return 'sound';
  if (VIDEO.includes(x)) return 'video';
  if (x === 'pdf') return 'pdf';
  if (TEXT.includes(x)) return 'text';
  return 'other';
}

/** A text file larger than this isn't shown in the page (Download instead). */
export const TEXT_MAX = 2 << 20;

/** Playback speeds offered next to a player. */
export const SPEEDS = [1, 1.5, 2] as const;

/** The speed after [rate] (back to 1× after the last). */
export const nextSpeed = (rate: number) => SPEEDS[(SPEEDS.findIndex((s) => Math.abs(s - rate) < 0.01) + 1) % SPEEDS.length];

export const speedLabel = (rate: number) => `${rate}×`;

/** Decodes a text file's bytes: UTF-8 (a BOM is dropped), else Latin-1, so any file shows something. */
export function textOf(bytes: Uint8Array): string {
  try { return new TextDecoder('utf-8', { fatal: true }).decode(bytes).replace(/^﻿/, ''); }
  catch { return new TextDecoder('latin1').decode(bytes); }
}

// soundPlayer: the small player written next to a link to a sound file in a note's reading view (lib/markdown.ts):
// the browser's own controls and a speed button (NoteView handles its click). Never in a PDF.
export function soundPlayer(url: string, label: string, esc: (s: string) => string): string {
  return `<span class="snd"><audio controls preload="metadata" src="${esc(url)}" aria-label="${esc(label)}"></audio>` +
    `<button type="button" class="rate" data-rate="1" aria-label="Playback speed 1×" title="Playback speed">1×</button></span>`;
}
