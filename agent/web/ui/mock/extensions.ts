// SPDX-License-Identifier: GPL-3.0-or-later
// Mock of the dashboard's extensions API (docs/EXTENSIONS.md 6) for `npm run dev`: a connected build tool with
// commands and a card on the island, a timer that isn't running, and one connect request waiting. Never built.
import type { IncomingMessage, ServerResponse } from 'node:http';

type Json = Record<string, any>;
const ago = (ms: number) => new Date(Date.now() - ms).toISOString();
const hex = (n: number) => Array.from({ length: n }, () => Math.floor(Math.random() * 16).toString(16)).join('');
const token = () => `orbx_${Buffer.from(hex(64), 'hex').toString('base64url').slice(0, 43)}`;
// a small SVG icon as a data URI (what an extension may send instead of an icon name)
const SVG_ICON = `data:image/svg+xml;base64,${Buffer.from('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="8" fill="#7c3aed"/><path d="M9 22l7-12 7 12z" fill="#fff"/></svg>').toString('base64')}`;

export function extMock(publish: (type: string, data: unknown) => void) {
  const exts: Json[] = [
    { id: 'dev.example.build', name: 'Build watcher', version: '1.2.0', description: 'Shows your builds on the island with a progress bar, and a Stop button.', author: 'Sam',
      homepage: 'https://example.com/build-watcher', icon: 'terminal', open: 'http://127.0.0.1:4100', kind: 'service', enabled: true,
      asked: ['notify', 'island', 'commands', 'devices'], permissions: ['notify', 'island', 'commands'], state: 'connected', connectedAt: ago(42 * 60000),
      addedAt: ago(6 * 864e5), cards: 1,
      commands: [
        { id: 'build', title: 'Run the build', hint: 'go test ./...', icon: 'play', keywords: ['test', 'ci'] },
        { id: 'stop', title: 'Stop the build', icon: 'close', keywords: ['cancel'] },
      ] },
    { id: 'io.example.tea', name: 'Tea timer', version: '0.3.1', description: 'A countdown on the island while your tea brews.', author: 'Example Labs',
      icon: SVG_ICON, kind: 'service', enabled: true, asked: ['island', 'notify'], permissions: ['island', 'notify'], state: 'idle', addedAt: ago(2 * 864e5) },
  ];
  let pending: Json[] = [
    { request: hex(16), at: ago(5000), manifest: { id: 'com.example.render', name: 'Render queue', version: '2.0.0', description: 'Your video renders, with progress, on the island.', author: 'Priya', icon: 'image', permissions: ['notify', 'broadcast', 'island', 'commands'] } },
  ];
  const state = () => ({ extensions: exts, pending });
  const changed = () => publish('extensions', state());
  const find = (id: string) => exts.find((e) => e.id === id);

  function json(res: ServerResponse, code: number, v: unknown) {
    res.statusCode = code;
    res.setHeader('Content-Type', 'application/json');
    res.end(JSON.stringify(v));
  }

  // handle answers /api/extensions/…; false = not an extensions route.
  function handle(p: string, m: string, b: Json, _req: IncomingMessage, res: ServerResponse): boolean {
    if (!p.startsWith('/api/extensions')) return false;
    if (p === '/api/extensions' && m === 'GET') { json(res, 200, state()); return true; }
    const pm = /^\/api\/extensions\/pending\/([^/]+)$/.exec(p);
    if (pm && m === 'POST') {
      const r = pending.find((x) => x.request === decodeURIComponent(pm[1]));
      if (!r) { json(res, 404, { error: 'that request is gone' }); return true; }
      pending = pending.filter((x) => x !== r);
      if (b.allow) {
        const mf = r.manifest, asked = mf.permissions;
        const granted = Array.isArray(b.permissions) ? asked.filter((x: string) => b.permissions.includes(x)) : asked;
        exts.push({ ...mf, kind: 'service', enabled: true, asked, permissions: granted, state: 'connected', connectedAt: new Date().toISOString(), addedAt: new Date().toISOString() });
      }
      json(res, 200, { ok: true });
      changed();
      return true;
    }
    if (p === '/api/extensions/add' && m === 'POST') {
      const mf = b.manifest || {};
      if (typeof mf.id !== 'string' || !/^[a-z0-9][a-z0-9.-]{2,63}$/.test(mf.id) || mf.id.startsWith('orbit.')) { json(res, 400, { error: 'id must be 3–64 characters of a–z, 0–9, "." and "-"' }); return true; }
      if (mf.run) { json(res, 400, { error: 'run is not supported: Orbit starts no extension programs' }); return true; }
      const asked = (Array.isArray(mf.permissions) ? mf.permissions : []).filter((x: string) => ['notify', 'broadcast', 'island', 'commands', 'devices'].includes(x));
      const e = { id: mf.id, name: String(mf.name || mf.id).slice(0, 40), version: mf.version || '', description: mf.description || '', author: mf.author || '', icon: mf.icon || 'puzzle',
        kind: 'service', enabled: true, asked, permissions: asked, state: 'idle', addedAt: new Date().toISOString() };
      const i = exts.findIndex((x) => x.id === e.id);
      if (i >= 0) exts[i] = e; else exts.push(e);
      json(res, 200, { extension: e, token: token() });
      changed();
      return true;
    }
    const em = /^\/api\/extensions\/([^/]+)(?:\/(token|action))?$/.exec(p);
    const e = em ? find(decodeURIComponent(em[1])) : undefined;
    if (!em || !e) { json(res, 404, { error: 'unknown extension' }); return true; }
    const sub = em[2];
    if (!sub && m === 'PATCH') {
      if (typeof b.enabled === 'boolean') {
        e.enabled = b.enabled;
        e.state = !b.enabled ? 'off' : e.id === 'dev.example.build' ? 'connected' : 'idle';
        if (!b.enabled) { e.commands = undefined; e.cards = 0; } // gone at once when switched off
      }
      if (Array.isArray(b.permissions)) e.permissions = e.asked.filter((x: string) => b.permissions.includes(x));
      json(res, 200, e);
      changed();
      return true;
    }
    if (!sub && m === 'DELETE') { exts.splice(exts.indexOf(e), 1); json(res, 200, { ok: true }); changed(); return true; }
    if (sub === 'token') { json(res, 200, { token: token() }); return true; }
    if (sub === 'action') {
      if (e.state !== 'connected') { json(res, 409, { error: `${e.name} isn't connected` }); return true; }
      console.log(`[mock] action → ${e.id}:`, JSON.stringify(b));
      json(res, 200, { ok: true });
      return true;
    }
    json(res, 405, { error: 'method not allowed' });
    return true;
  }

  return { state, handle };
}
