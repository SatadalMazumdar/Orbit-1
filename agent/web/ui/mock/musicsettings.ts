// SPDX-License-Identifier: GPL-3.0-or-later
// The music screen and the desktop clock (PROTOCOL 58) for Settings → Control screen, as server/music.go and
// server/deskclock.go answer them. ORBIT_MOCK_MUSIC_SET picks the scene: chrome (default: a song, captioned by Chrome's
// Live Caption), windows (by Windows Live Captions), none (a song, nothing captioning), off (the music screen off).
import type { ServerResponse } from 'node:http';

export function musicSettingsMock() {
  const scene = process.env.ORBIT_MOCK_MUSIC_SET || 'chrome';
  const source = scene === 'chrome' ? 'browser' : scene === 'windows' ? 'livecaptions' : '';
  const mv = {
    supported: true, enabled: scene !== 'off', captions: 'auto', speech: 'auto', startLiveCaptions: false, mood: 'auto', control: 'on',
    liveCaptions: { installed: true, running: scene === 'windows' }, speechInstalled: true,
    state: { playing: true, title: 'Midnight City', artist: 'M83', app: 'Spotify', mood: 'upbeat', guess: 'upbeat', tempo: 105, source, lines: [] },
  };
  const dv = {
    supported: true, enabled: false, monitor: '', place: 'bottom-right', size: 'medium', seconds: false, hour12: null, music: true,
    displays: [{ id: '\\\\.\\DISPLAY1', x: 0, y: 0, w: 2560, h: 1440, primary: true }], status: { shown: false, windows: 0, monitors: [], animated: false, paints: 0, rebuilds: 0 },
  };
  const json = (res: ServerResponse, v: unknown) => { res.statusCode = 200; res.setHeader('Content-Type', 'application/json'); res.end(JSON.stringify(v)); return true; };
  return function handle(p: string, m: string, b: any, res: ServerResponse): boolean {
    if (p === '/api/app/music') {
      if (m === 'PUT') {
        for (const k of ['enabled', 'startLiveCaptions'] as const) if (typeof b?.[k] === 'boolean') mv[k] = b[k];
        for (const k of ['captions', 'speech', 'mood', 'control'] as const) if (typeof b?.[k] === 'string') mv[k] = b[k];
        mv.state.source = mv.captions === 'off' ? '' : source;
      }
      if (m === 'POST' && b?.op === 'livecaptions') { mv.liveCaptions.running = true; return json(res, { ok: true }); }
      return json(res, mv);
    }
    if (p === '/api/app/deskclock') {
      if (m === 'PUT') for (const [k, v] of Object.entries(b || {})) if (k in dv) (dv as Record<string, unknown>)[k] = v;
      return json(res, dv);
    }
    return false;
  };
}
