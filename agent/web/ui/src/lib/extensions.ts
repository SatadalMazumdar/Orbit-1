// SPDX-License-Identifier: GPL-3.0-or-later
// Orbit Extensions (docs/EXTENSIONS.md): the shapes of GET /api/extensions and the `extensions` event, and the pure
// helpers around them — normalising what the agent sends (an extension's commands are its own data, so strings are
// cut, counts capped and ids made unique before Svelte keys on them), icons, permission wording, state lines, the
// palette entries and a pasted manifest. Covered by test/extensions.test.ts.
import { I } from './icons';

export type ExtPerm = 'notify' | 'broadcast' | 'island' | 'commands' | 'devices';
export type ExtState = 'connected' | 'idle' | 'off';

export interface ExtCommand { id: string; title: string; hint: string; icon: string; keywords: string[] }

export interface Ext {
  id: string; name: string; version: string; description: string; author: string; homepage?: string; icon: string; open?: string;
  enabled: boolean; asked: string[]; permissions: string[]; state: ExtState; connectedAt?: string; commands: ExtCommand[];
  cards: number; addedAt?: string;
}
export interface ExtManifest {
  id: string; name: string; version?: string; description?: string; author?: string; homepage?: string; icon?: string; open?: string; permissions: string[];
}
export interface ExtPending { request: string; manifest: ExtManifest; at: string }
export interface ExtList { extensions: Ext[]; pending: ExtPending[] }

// The permissions this dashboard knows, in display order, with what each one lets an extension do (EXTENSIONS 3).
export const PERM_ORDER: ExtPerm[] = ['notify', 'broadcast', 'island', 'commands', 'devices'];
export function permInfo(p: string): { label: string; text: string; icon: string } {
  switch (p) {
    case 'notify': return { label: 'Notifications', text: 'Show notifications on this computer and in Orbit’s notification list. Quiet during Do Not Disturb, focus and the quiet hours for AI agents.', icon: 'bell' };
    case 'broadcast': return { label: 'Notifications on all your devices', text: 'Also send its notifications to your other computers and your phones (needs Notifications).', icon: 'send' };
    case 'island': return { label: 'Island cards', text: 'Put up to 3 cards at a time on this computer’s island, with its name on them, a progress bar and up to 3 buttons.', icon: 'app_window' };
    case 'commands': return { label: 'Commands', text: 'Add commands to the quick launcher and the search palette.', icon: 'search' };
    case 'devices': return { label: 'See your devices', text: 'Read your devices’ names, kinds, online state and battery. It can’t control them.', icon: 'users' };
  }
  return { label: p, text: 'A permission this version of Orbit doesn’t know.', icon: 'shield' };
}
// knownPerms: the asked permissions this dashboard can explain, in display order.
export const knownPerms = (asked: string[]) => PERM_ORDER.filter((p) => asked.includes(p));

const isObj = (v: unknown): v is Record<string, any> => !!v && typeof v === 'object' && !Array.isArray(v);
// cut: a display string of at most n characters (code points), '' for anything that isn't a string.
export const cut = (v: unknown, n: number) => (typeof v === 'string' ? [...v].slice(0, n).join('').trim() : '');
const strs = (v: unknown, max = 32, n = 40) => [...new Set((Array.isArray(v) ? v : []).filter((x) => typeof x === 'string' && x).map((x: string) => x.slice(0, n)))].slice(0, max);
const STATES = new Set(['connected', 'idle', 'off']);

// iconName: a dashboard icon name, or `fallback` for anything else (data URIs, unknown names).
export const iconName = (v: unknown, fallback = 'puzzle') => (typeof v === 'string' && Object.hasOwn(I, v) ? v : fallback);
const DATA_ICON = /^data:image\/(?:png|svg\+xml);base64,[A-Za-z0-9+/]+=*$/;
// extIcon: an <img> source for a PNG/SVG data URI (≤ 64 KB, EXTENSIONS 2), else a dashboard icon name.
export function extIcon(v: unknown): { src: string; name: string } {
  if (typeof v === 'string' && v.length <= 87400 && DATA_ICON.test(v)) return { src: v, name: 'puzzle' };
  return { src: '', name: iconName(v) };
}

export function cleanCommands(v: unknown): ExtCommand[] {
  const seen = new Set<string>(), out: ExtCommand[] = [];
  for (const c of Array.isArray(v) ? v : []) {
    if (!isObj(c) || typeof c.id !== 'string' || !c.id || seen.has(c.id)) continue;
    const title = cut(c.title, 60);
    if (!title) continue;
    seen.add(c.id);
    out.push({ id: c.id.slice(0, 64), title, hint: cut(c.hint, 80), icon: typeof c.icon === 'string' ? iconName(c.icon, '') : '', keywords: strs(c.keywords, 16, 40) });
    if (out.length >= 50) break;
  }
  return out;
}

// safeLink: an http(s) URL to open in the browser (homepage, `open`), else ''.
export function safeLink(v: unknown): string {
  if (typeof v !== 'string' || v.length > 2048) return '';
  try { const u = new URL(v); return u.protocol === 'https:' || u.protocol === 'http:' ? u.href : ''; } catch { return ''; }
}

export function cleanExt(v: unknown): Ext | null {
  if (!isObj(v) || typeof v.id !== 'string' || !v.id) return null;
  const asked = strs(v.asked), perms = strs(v.permissions);
  const cards = Number(v.cards);
  return {
    id: v.id, name: cut(v.name, 40) || v.id, version: cut(v.version, 32), description: cut(v.description, 200), author: cut(v.author, 60),
    homepage: safeLink(v.homepage) || undefined, icon: typeof v.icon === 'string' ? v.icon : 'puzzle', open: safeLink(v.open) || undefined,
    enabled: v.enabled === true, asked: [...new Set([...asked, ...perms])], permissions: perms,
    state: STATES.has(v.state) ? v.state : v.enabled === true ? 'idle' : 'off',
    connectedAt: typeof v.connectedAt === 'string' ? v.connectedAt : undefined, commands: cleanCommands(v.commands),
    cards: Number.isInteger(cards) && cards > 0 ? Math.min(cards, 3) : 0, addedAt: typeof v.addedAt === 'string' ? v.addedAt : undefined,
  };
}

export function cleanManifest(v: unknown): ExtManifest | null {
  if (!isObj(v) || typeof v.id !== 'string' || !v.id) return null;
  return {
    id: v.id, name: cut(v.name, 40) || v.id, version: cut(v.version, 32), description: cut(v.description, 200), author: cut(v.author, 60),
    homepage: safeLink(v.homepage) || undefined, icon: typeof v.icon === 'string' ? v.icon : 'puzzle', open: safeLink(v.open) || undefined, permissions: strs(v.permissions),
  };
}

// normExtensions: GET /api/extensions, the `extensions` event or hello.extensions → the list; null when unusable.
export function normExtensions(v: unknown): ExtList | null {
  if (!isObj(v)) return null;
  const seen = new Set<string>(), extensions: Ext[] = [], pending: ExtPending[] = [];
  for (const x of Array.isArray(v.extensions) ? v.extensions : []) {
    const e = cleanExt(x);
    if (e && !seen.has(e.id)) { seen.add(e.id); extensions.push(e); }
  }
  const reqs = new Set<string>();
  for (const p of Array.isArray(v.pending) ? v.pending : []) {
    if (!isObj(p) || typeof p.request !== 'string' || !p.request || reqs.has(p.request)) continue;
    const manifest = cleanManifest(p.manifest);
    if (!manifest) continue;
    reqs.add(p.request);
    pending.push({ request: p.request, manifest, at: typeof p.at === 'string' ? p.at : '' });
  }
  return { extensions, pending };
}

// stateLine: what Settings shows next to an extension's name.
export function stateLine(e: Pick<Ext, 'state'>): { text: string; tone: '' | 'live' } {
  switch (e.state) {
    case 'connected': return { text: 'Connected', tone: 'live' };
    case 'off': return { text: 'Off', tone: '' };
  }
  return { text: 'Not connected', tone: '' };
}

// extFor: the extension a notification came from (`from` "x:<id>", EXTENSIONS 8); null for Orbit MCP and agents.
export function extFor(from: unknown, list: Ext[]): Ext | null {
  if (typeof from !== 'string' || !from.startsWith('x:')) return null;
  return list.find((e) => e.id === from.slice(2)) || null;
}

// --- the palette and the quick launcher (EXTENSIONS 8): each command with its extension's name under it ---
export interface ExtPalCmd { ext: string; extName: string; id: string; title: string; hint: string; icon: string; keywords: string[] }
export function paletteCommands(list: Ext[]): ExtPalCmd[] {
  const out: ExtPalCmd[] = [];
  for (const e of list) {
    if (!e.enabled || e.state === 'off' || !e.permissions.includes('commands')) continue;
    const fallback = extIcon(e.icon).name;
    for (const c of e.commands) out.push({ ext: e.id, extName: e.name, id: c.id, title: c.title, hint: c.hint, icon: c.icon || fallback, keywords: c.keywords });
  }
  return out;
}

// parseManifest: "Add manually" — the text of an app's orbit-extension.json → the manifest to send, or why not.
export function parseManifest(text: string): { manifest: Record<string, unknown> } | { error: string } {
  let v: unknown;
  try { v = JSON.parse(text); } catch { return { error: 'That isn’t JSON: paste the whole orbit-extension.json' }; }
  if (!isObj(v)) return { error: 'That isn’t a manifest: paste the whole orbit-extension.json' };
  if (typeof v.id !== 'string' || !v.id) return { error: 'The manifest has no "id"' };
  if (typeof v.name !== 'string' || !v.name.trim()) return { error: 'The manifest has no "name"' };
  if ('run' in v && v.run != null) return { error: 'Orbit starts no programs: run the app yourself and remove "run"' };
  return { manifest: v };
}
