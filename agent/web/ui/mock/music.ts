// SPDX-License-Identifier: GPL-3.0-or-later
// Dev mock of the music screen's stream (PROTOCOL 58, GET /api/app/music/stream) for `npm run dev`, so the control
// screen's music mode (CtlMusic) can be designed without Orbit.exe. Off unless ORBIT_MOCK_MUSIC is set:
//   ORBIT_MOCK_MUSIC=upbeat         music plays in that mood (calm, sad, upbeat, energetic, or 1 for none yet)
//   ORBIT_MOCK_MUSIC=calm,nolyrics  no captions: the now-playing state
// Lines are made-up words (never a real song's), one every 2.6 s, every third one featured, revealed word by word
// within 450 ms like the agent's; frames are a made-up spectrum with a beat at the track's tempo.
import type { ServerResponse } from 'node:http';
import { deflateSync } from 'node:zlib';

// made-up cover art: a 96×96 PNG, a sunset gradient with a sun (the page takes only PNG or JPEG data URIs)
function artPng(): string {
  const n = 96, raw = Buffer.alloc(n * (n * 3 + 1));
  const lerp = (a: number[], b: number[], k: number) => a.map((x, i) => Math.round(x + (b[i] - x) * k));
  for (let y = 0; y < n; y++) {
    raw[y * (n * 3 + 1)] = 0;
    for (let x = 0; x < n; x++) {
      const k = (x + y) / (2 * n);
      let c = k < 0.55 ? lerp([255, 138, 91], [194, 65, 122], k / 0.55) : lerp([194, 65, 122], [43, 26, 94], (k - 0.55) / 0.45);
      if ((x - 62) ** 2 + (y - 34) ** 2 < 14 ** 2) c = [255, 209, 102];
      if (y > 74 + 6 * Math.sin(x / 15)) c = lerp(c, [28, 14, 22], 0.7);
      raw.set(c, y * (n * 3 + 1) + 1 + x * 3);
    }
  }
  const crcT = Array.from({ length: 256 }, (_, i) => { let c = i; for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1; return c >>> 0; });
  const crc = (b: Buffer) => { let c = 0xffffffff; for (const x of b) c = crcT[(c ^ x) & 255] ^ (c >>> 8); return (c ^ 0xffffffff) >>> 0; };
  const chunk = (type: string, data: Buffer) => {
    const len = Buffer.alloc(4), td = Buffer.concat([Buffer.from(type), data]), c = Buffer.alloc(4);
    len.writeUInt32BE(data.length); c.writeUInt32BE(crc(td));
    return Buffer.concat([len, td, c]);
  };
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(n, 0); ihdr.writeUInt32BE(n, 4); ihdr[8] = 8; ihdr[9] = 2;
  const png = Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk('IHDR', ihdr), chunk('IDAT', deflateSync(raw)), chunk('IEND', Buffer.alloc(0))]);
  return 'data:image/png;base64,' + png.toString('base64');
}
const ART = artPng();

const LYRICS: [string, boolean][] = [
  ['Streetlights hum a song we used to know', false],
  ['Every window glowing gold', false],
  ['Hold on, hold on tonight', true],
  ['We run until the morning finds us here', false],
  ['Paper hearts on a rooftop wire', false],
  ['Oh oh, we are the fire', true],
];

export function musicMock(spec: string | undefined) {
  if (!spec) return (_p: string, _res: ServerResponse) => false;
  const [mood0, ...flags] = spec.split(',');
  const mood = ['calm', 'sad', 'upbeat', 'energetic'].includes(mood0) ? mood0 : undefined;
  const lyrics = !flags.includes('nolyrics');
  const tempo = mood === 'energetic' ? 128 : mood === 'upbeat' ? 112 : mood ? 76 : 100;
  let nextId = 1, wordId = 1;
  const lines: { id: number; words: { id: number; t: string; d?: number }[]; featured: boolean; done: boolean; why?: string[] }[] = [];
  const state = () => ({
    playing: true, title: 'Paper Hearts', artist: 'The Night Arcade', app: 'Spotify', art: flags.includes('noart') ? undefined : ART,
    mood, guess: mood, tempo, source: lyrics ? 'livecaptions' : undefined, lines, control: ['captions', 'visualizer', 'nowplaying'],
  });
  const subs = new Set<ServerResponse>();
  const send = (res: ServerResponse, type: string, data: unknown) => res.write(`event: ${type}\ndata: ${JSON.stringify(data)}\n\n`);
  let k = 0;
  // a line comes in two updates, like the source's text growing: the first words, then the rest
  const step = () => {
    const [text, featured] = LYRICS[k % LYRICS.length];
    const ws = text.split(' ');
    const half = Math.ceil(ws.length / 2);
    const add = (part: string[]) => part.map((t, i) => ({ id: wordId++, t, d: Math.round((i * 450) / Math.max(1, part.length)) }));
    if (lines.length) lines[lines.length - 1].done = true;
    const l = { id: nextId++, words: add(ws.slice(0, half)), featured, done: false, why: featured ? ['hook'] : undefined };
    lines.push(l);
    while (lines.length > 4) lines.shift();
    for (const r of subs) send(r, 's', state());
    setTimeout(() => { l.words = [...l.words, ...add(ws.slice(half))]; for (const r of subs) send(r, 's', state()); }, 900).unref();
    k++;
  };
  if (lyrics) { step(); step(); step(); setInterval(step, 2600).unref(); }
  const t0 = Date.now();
  setInterval(() => {
    if (!subs.size) return;
    const t = (Date.now() - t0) / 1000, beat = (t * tempo) / 60, ph = beat % 1, p = Math.max(0, 1 - ph * 3);
    const b = Array.from({ length: 16 }, (_, i) => Math.max(0, Math.min(255, Math.round(
      (200 - i * 9) * (0.55 + 0.45 * Math.sin(t * (1.3 + i * 0.37) + i)) * (i < 4 ? 0.6 + 0.4 * p : 1)))));
    const f = { b, l: 0.6, p, beat: ph < 0.05 || undefined };
    for (const r of subs) send(r, 'f', f);
  }, 33).unref();
  return (p: string, res: ServerResponse) => {
    if (p !== '/api/app/music/stream') return false;
    res.writeHead(200, { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-store' });
    send(res, 's', state());
    subs.add(res);
    res.on('close', () => subs.delete(res));
    return true;
  };
}
