// SPDX-License-Identifier: GPL-3.0-or-later
// The music screen's live stream (GET /api/app/music/stream, PROTOCOL 58): the state is reactive; the frames (~30 a
// second) are kept outside Svelte's reactivity so only the canvas that reads them on its animation frame does work.
import type { Frame, MusicState } from './music';
import { session } from './session.svelte';

export const music = $state<{ state: MusicState; connected: boolean }>({ state: { playing: false }, connected: false });
export const frame: { last: Frame | null; at: number } = { last: null, at: 0 };

let es: EventSource | null = null, users = 0, retry = 0;

function open() {
  es = new EventSource('/api/app/music/stream');
  es.addEventListener('s', (e) => { try { music.state = JSON.parse((e as MessageEvent).data); music.connected = true; } catch { /* a bad event: skip */ } });
  es.addEventListener('f', (e) => { try { frame.last = JSON.parse((e as MessageEvent).data); frame.at = performance.now(); } catch { /* skip */ } });
  es.onerror = () => {
    music.connected = false;
    es?.close();
    es = null;
    if (users > 0) retry = window.setTimeout(open, 3000);
  };
}

// watchMusic opens the stream while someone uses it; the returned function lets go.
export function watchMusic(): () => void {
  if (session.desk) return () => {}; // the desktop clock shows no music (and keeps no stream open: see store.svelte.ts)
  if (users++ === 0 && typeof EventSource !== 'undefined') open();
  return () => {
    if (--users > 0) return;
    clearTimeout(retry);
    es?.close();
    es = null;
    music.connected = false;
    music.state = { playing: false };
  };
}
