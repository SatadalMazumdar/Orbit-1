// SPDX-License-Identifier: GPL-3.0-or-later
// Mock of GET|PUT /api/sharemouse (SHARE-CONTRACT 2) for `npm run dev`, with the agent's rules (clamp, "inner",
// "overlap", "unknown", "bad": lib/sharemouse.ts judge). Scenes, by ORBIT_MOCK_SHARE=<scene> at start or
// POST /api/mock/sharemouse {"scene": "<scene>"} at run time (it sends the "sharemouse" event):
//   one     one screen, a phone placed on its right, a Mac not placed (the default)
//   two     two screens of different heights, both devices placed
//   none    nothing to place: no other PC, no Android phone
//   mac     this PC can't share its own mouse (Mac, Linux for now)
//   states  one device in each state that isn't ready
//   now     the mouse is on the phone
//   ways    phones on both ways of control (CTRL-CONTRACT 3): Pixel 8 on the Orbit app, Galaxy A55 on the Orbit app
//           but off on the phone, Pixel on Wireless debugging not set up; a Mac
//   many    twelve PCs and phones placed around two screens (there is no limit on how many)
// A phone's "via", and in every scene but "states" its state ("setup" with its "why"), come from the phone control
// mock (mock/phonecontrol.ts), so changing its way on the page changes its row.
// POST {"now": "<id>"|""} moves the mouse there; "quiet": true sends no event (an open page then sends a place the
// changed screens refuse: the page's 400). Never built.
import type { ServerResponse } from 'node:http';
import { judge, type Share } from '../src/lib/sharemouse.ts';
import { A55, MANY_PHONES, PIXEL } from './phonecontrol.ts';

const PHONE = { w: 432, h: 960 }, MAC = { w: 1920, h: 1080 }, LAPTOP = { w: 1536, h: 960 };
const S0 = { index: 0, x: 0, y: 0, w: 2560, h: 1440, primary: true };
const S1 = { index: 1, x: 2560, y: 180, w: 1920, h: 1080, primary: false };

function sceneOf(name: string): Share {
  const base = { can: true, on: true, clipboard: true, accept: true, back: 'Ctrl+Alt+Esc', now: '' };
  const pixel = { id: 'android-3f2a9c71d0e4b5a6', name: 'Pixel 8', kind: 'phone' as const, os: 'android', tile: PHONE };
  const mac = { id: 'mac-studio-7c41', name: 'Studio Mac', kind: 'pc' as const, os: 'mac', tile: MAC };
  switch (name) {
    case 'two': return { ...base, screens: [S0, S1], devices: [
      { ...pixel, state: 'ready', place: { screen: 1, edge: 'right', at: 60 } },
      { ...mac, state: 'ready', place: { screen: 0, edge: 'top', at: 320 } }] };
    case 'none': return { ...base, screens: [S0], devices: [] };
    case 'mac': return { ...base, can: false, screens: [], devices: [] };
    case 'states': return { ...base, screens: [S0], devices: [
      { ...pixel, state: 'setup', place: { screen: 0, edge: 'right', at: 240 } },
      { id: 'android-9b1c4e7f20a35d68', name: 'Pixel', kind: 'phone', os: 'android', tile: PHONE, state: 'offline', place: { screen: 0, edge: 'left', at: 240 } },
      { ...mac, state: 'ask', place: { screen: 0, edge: 'top', at: 320 } },
      { id: '5e6f7a8b9c0d1e2f', name: 'Laptop', kind: 'pc', os: 'windows', tile: LAPTOP, state: 'update', place: { screen: 0, edge: 'bottom', at: 512 } },
      { id: 'm-old-pc', name: 'Old PC', kind: 'pc', os: 'windows', tile: MAC, state: 'refused' }] };
    case 'ways': return { ...base, screens: [S0], devices: [
      { ...pixel, state: 'ready', place: { screen: 0, edge: 'right', at: 240 } },
      { id: A55, name: 'Galaxy A55', kind: 'phone', os: 'android', tile: PHONE, state: 'ready', place: { screen: 0, edge: 'left', at: 240 } },
      { id: PIXEL, name: 'Pixel', kind: 'phone', os: 'android', tile: PHONE, state: 'ready', place: { screen: 0, edge: 'bottom', at: 1064 } },
      { ...mac, state: 'ready', place: { screen: 0, edge: 'top', at: 320 } }] };
    case 'many': {
      const ph = (id: string, name: string, screen: number, edge: 'left' | 'right' | 'top' | 'bottom', at: number) =>
        ({ id, name, kind: 'phone' as const, os: 'android', tile: PHONE, state: 'ready' as const, place: { screen, edge, at } });
      const [p7, s23, op, moto, nth, tab] = MANY_PHONES;
      return { ...base, screens: [S0, S1], devices: [
        { ...mac, state: 'ready', place: { screen: 0, edge: 'left', at: 180 } },
        { id: '5e6f7a8b9c0d1e2f', name: 'Laptop', kind: 'pc', os: 'windows', tile: LAPTOP, state: 'ready', place: { screen: 0, edge: 'top', at: 0 } },
        { ...pixel, state: 'ready', place: { screen: 0, edge: 'top', at: 1600 } },
        ph(A55, 'Galaxy A55', 0, 'top', 2080),
        { id: 'office-pc-0a0b', name: 'Office PC', kind: 'pc', os: 'windows', tile: MAC, state: 'ask', place: { screen: 0, edge: 'bottom', at: 0 } },
        ph(p7.id, p7.name, 0, 'bottom', 2048),
        ph(PIXEL, 'Pixel', 1, 'top', 0), ph(s23.id, s23.name, 1, 'top', 480), ph(op.id, op.name, 1, 'top', 960), ph(moto.id, moto.name, 1, 'top', 1440),
        { id: 'work-laptop-1c2d', name: 'Work laptop', kind: 'pc', os: 'windows', tile: LAPTOP, state: 'ready', place: { screen: 1, edge: 'right', at: 60 } },
        ph(nth.id, nth.name, 1, 'bottom', 240),
        ph(tab.id, tab.name, 1, 'bottom', 960)] };
    }
    case 'now': return { ...base, now: pixel.id, screens: [S0], devices: [
      { ...pixel, state: 'ready', place: { screen: 0, edge: 'right', at: 240 } },
      { ...mac, state: 'ready', place: { screen: 0, edge: 'left', at: 180 } }] };
    default: return { ...base, screens: [S0], devices: [
      { ...pixel, state: 'ready', place: { screen: 0, edge: 'right', at: 240 } },
      { ...mac, state: 'ask' }] };
  }
}

const SAY: Record<string, string> = {
  inner: 'Another screen is on that side there. Put the device somewhere else.',
  overlap: 'Two devices can’t share the same part of a side.',
  unknown: 'That device isn’t one of yours any more.',
  bad: 'Orbit couldn’t read that.',
};

type PhoneShare = (id: string) => { via?: 'app' | 'adb'; state?: string; why?: 'app' | 'adb' };
export function shareMock(publish: (type: string, data: unknown) => void, on: () => boolean, phone: PhoneShare = () => ({})) {
  let scene = process.env.ORBIT_MOCK_SHARE || 'one';
  let st = sceneOf(scene);
  // a phone's way (CTRL-CONTRACT 3) and, but in "states", its state by that way
  const withWays = (devs: Share['devices']) => devs.map((d) => {
    if (d.kind !== 'phone') return d;
    const w = phone(d.id);
    if (!w.via) return d;
    if (scene === 'states') return { ...d, via: w.via, ...(d.state === 'setup' ? { why: w.via } : {}) };
    return { ...d, via: w.via, state: (w.state || d.state) as typeof d.state, ...(w.why ? { why: w.why } : {}) };
  });
  const out = () => ({ ...st, devices: withWays(st.devices), on: on() });
  const json = (res: ServerResponse, code: number, v: unknown) => { res.statusCode = code; res.setHeader('Content-Type', 'application/json'); res.end(JSON.stringify(v)); };
  return (p: string, m: string, b: any, res: ServerResponse): boolean => {
    if (p === '/api/mock/sharemouse' && m === 'POST') {
      if (typeof b.scene === 'string') { scene = b.scene; st = sceneOf(b.scene); }
      if (typeof b.now === 'string') st.now = b.now;
      if (!b.quiet) publish('sharemouse', {}); // quiet: no event, so an open page keeps what it had (to see a 400)
      json(res, 200, out());
      return true;
    }
    if (p !== '/api/sharemouse') return false;
    if (m === 'GET') { json(res, 200, out()); return true; }
    if (m !== 'PUT') { json(res, 405, { error: 'method' }); return true; }
    const next = { ...st };
    if ('clipboard' in b) { if (typeof b.clipboard !== 'boolean') { json(res, 400, { error: SAY.bad, code: 'bad' }); return true; } next.clipboard = b.clipboard; }
    if ('accept' in b) { if (typeof b.accept !== 'boolean') { json(res, 400, { error: SAY.bad, code: 'bad' }); return true; } next.accept = b.accept; }
    if ('places' in b) {
      if (!st.can) { json(res, 400, { error: SAY.bad, code: 'bad' }); return true; }
      const j = judge(st, b.places);
      if ('code' in j) { json(res, 400, { error: SAY[j.code], code: j.code }); return true; }
      next.devices = st.devices.map((d) => {
        const p = j.places.find((x) => x.id === d.id);
        const { place: _, ...rest } = d;
        return p ? { ...rest, place: { screen: p.screen, edge: p.edge, at: p.at } } : rest;
      });
    }
    st = next;
    json(res, 200, out());
    return true;
  };
}
