// SPDX-License-Identifier: GPL-3.0-or-later
import { describe, expect, it } from 'vitest';
import { fileKind, nextSpeed, speedLabel, textOf } from '../src/lib/fileview';
import { renderMarkdown } from '../src/lib/markdown';

describe('fileKind', () => {
  it('reads the kind from the extension, any case', () => {
    for (const [p, k] of [
      ['Meetings/m/audio-me.wav', 'sound'], ['a.MP3', 'sound'], ['a.m4a', 'sound'], ['a.aac', 'sound'], ['a.ogg', 'sound'], ['a.opus', 'sound'], ['a.flac', 'sound'],
      ['a.mp4', 'video'], ['a.webm', 'video'], ['a.mkv', 'video'], ['a.MOV', 'video'],
      ['Files/Invoice.pdf', 'pdf'], ['shots/0001.jpg', 'picture'], ['a.png', 'picture'], ['a.webp', 'picture'],
      ['build.log', 'text'], ['a.txt', 'text'], ['a.csv', 'text'], ['a.json', 'text'], ['a.yaml', 'text'], ['a.xml', 'text'], ['main.go', 'text'],
      ['a.svg', 'text'], ['a.html', 'text'], ['transcript.md', 'note'],
      ['backup.zip', 'other'], ['setup.exe', 'other'], ['README', 'other'], ['.hidden', 'other'], ['folder.v2/file', 'other'],
    ] as const) expect(fileKind(p), p).toBe(k);
  });
});

describe('speed', () => {
  it('goes 1×, 1.5×, 2× and round again', () => {
    expect(nextSpeed(1)).toBe(1.5);
    expect(nextSpeed(1.5)).toBe(2);
    expect(nextSpeed(2)).toBe(1);
    expect(nextSpeed(0.75)).toBe(1); // a speed set elsewhere starts the round
    expect(speedLabel(1.5)).toBe('1.5×');
  });
});

describe('textOf', () => {
  it('reads UTF-8 without its BOM, and anything else as Latin-1', () => {
    expect(textOf(new Uint8Array([0xef, 0xbb, 0xbf, 0x68, 0xc3, 0xa9]))).toBe('hé');
    expect(textOf(new Uint8Array([0x63, 0x61, 0x66, 0xe9]))).toBe('café');
  });
});

describe('links to files in a note', () => {
  const md = (src: string, o: Parameters<typeof renderMarkdown>[1] = {}) => renderMarkdown(src, { dir: 'Meetings', ...o });

  it('a sound file gets a player right at its link', () => {
    const h = md('- [My microphone](2026-12-09%20%E2%80%94%20Pricing/audio-me.wav)');
    expect(h).toContain('data-path="Meetings/2026-12-09 — Pricing/audio-me.wav"');
    expect(h).toContain('<span class="snd"><audio controls preload="metadata" src="/api/vault/file?path=Meetings%2F2026-12-09%20%E2%80%94%20Pricing%2Faudio-me.wav" aria-label="My microphone">');
    expect(h).toContain('class="rate"');
    expect(h.indexOf('</a>')).toBeLessThan(h.indexOf('<span class="snd">')); // the link, then its player
  });

  it('the resolver wins over the folder', () => {
    const h = md('[me](x.wav)', { resolve: (t) => (t === 'x.wav' ? 'Elsewhere/x.wav' : null) });
    expect(h).toContain('data-path="Elsewhere/x.wav"');
    expect(h).toContain('Elsewhere%2Fx.wav');
  });

  it('a wiki link to a sound file plays too', () => {
    expect(md('[[talk.mp3]]', { resolve: () => 'Files/talk.mp3' })).toContain('<audio');
  });

  it('video, PDF and text open in Notes (a vault link with its path), with no player', () => {
    for (const f of ['clip.mp4', 'report.pdf', 'build.log']) {
      const h = md(`[x](${f})`);
      expect(h, f).toContain(`data-path="Meetings/${f}"`);
      expect(h, f).not.toContain('<audio');
      expect(h, f).not.toContain(' missing');
    }
  });

  it('a missing note stays a missing note; unknown files are left to the resolver', () => {
    expect(md('[x](Idea)')).toContain('class="wl missing"');
    expect(md('[x](backup.zip)')).toContain('class="wl missing"');
  });

  it('never outside the vault, never a player in a PDF, web links unchanged', () => {
    expect(md('[x](../../a.wav)')).not.toContain('<audio');
    const p = md('[My microphone](audio-me.wav)', { print: true });
    expect(p).not.toContain('<audio');
    expect(p).toContain('<span class="wl">My microphone</span>');
    expect(md('[talk](https://example.com/a.mp3)')).toBe('<p><a href="https://example.com/a.mp3" target="_blank" rel="noopener noreferrer">talk</a></p>');
  });

  it('escapes what it writes', () => {
    const h = md('[a"<b>](x".wav)');
    expect(h).not.toContain('<b>');
    expect(h).not.toContain('x".wav');
  });
});
