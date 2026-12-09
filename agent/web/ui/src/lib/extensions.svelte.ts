// SPDX-License-Identifier: GPL-3.0-or-later
// Orbit Extensions in the dashboard (docs/EXTENSIONS.md 6): the live list (hello.extensions and the `extensions`
// event, or GET /api/extensions) and the dashboard API calls. Must not import store.svelte.ts (it imports this).
import { api, enc, post, type ApiError } from './api';
import { normExtensions, type Ext, type ExtList } from './extensions';
import { toast } from './ui.svelte';

export const xs = $state({
  list: [] as Ext[],
  pending: [] as ExtList['pending'],
  loaded: false,
});

function apply(v: unknown) {
  const r = normExtensions(v);
  if (!r) return;
  xs.list = r.extensions;
  xs.pending = r.pending;
  xs.loaded = true;
}

export function onExtensionsEvent(type: string, data: unknown) {
  if (type === 'hello' && data && typeof data === 'object' && 'extensions' in data) apply((data as Record<string, unknown>).extensions);
  else if (type === 'extensions') apply(data);
}

export async function loadExtensions() {
  try { apply(await api<ExtList>('/api/extensions', { timeout: 8000 })); } catch { /* an older agent */ }
}

export const extById = (id: string) => xs.list.find((e) => e.id === id);
const pendingOf = (request: string) => xs.pending.find((p) => p.request === request);

const fail = (e: unknown) => { toast((e as Error).message, { error: true }); };
// put: an extension the agent answered with, shown at once (the `extensions` event follows).
function put(e: unknown) {
  const x = normExtensions({ extensions: [e] })?.extensions[0];
  if (!x) return;
  const i = xs.list.findIndex((y) => y.id === x.id);
  if (i >= 0) xs.list[i] = x; else xs.list.push(x);
}

// answer: Allow (with the switched-on permissions) or Deny a connect request.
export async function answer(request: string, allow: boolean, permissions?: string[]): Promise<boolean> {
  const p = pendingOf(request);
  try {
    await post(`/api/extensions/pending/${enc(request)}`, allow ? { allow, permissions } : { allow });
    xs.pending = xs.pending.filter((x) => x.request !== request);
    toast(allow ? `${p?.manifest.name || 'The extension'} is connected` : `Denied ${p?.manifest.name || 'the request'}`);
    loadExtensions();
    return true;
  } catch (e) {
    if ((e as ApiError).status === 404) {
      xs.pending = xs.pending.filter((x) => x.request !== request);
      toast('That request expired — ask the app to connect again', { error: true });
    } else fail(e);
    return false;
  }
}

// addManually: a pasted manifest; the token comes back once to paste into the app.
export async function addManually(manifest: Record<string, unknown>): Promise<{ ext: Ext | null; token: string } | null> {
  try {
    const r = await post<{ extension?: unknown; token?: string }>('/api/extensions/add', { manifest });
    put(r.extension);
    const ext = normExtensions({ extensions: [r.extension] })?.extensions[0] || null;
    toast(`Added ${ext?.name || 'the extension'}`);
    return { ext, token: typeof r.token === 'string' ? r.token : '' };
  } catch (e) { fail(e); return null; }
}

export async function patchExt(id: string, body: { enabled?: boolean; permissions?: string[] }, msg = ''): Promise<boolean> {
  try {
    put(await api(`/api/extensions/${enc(id)}`, { method: 'PATCH', body }));
    if (msg) toast(msg);
    return true;
  } catch (e) { fail(e); return false; }
}

export async function removeExt(id: string): Promise<boolean> {
  const name = extById(id)?.name || 'The extension';
  try {
    await api(`/api/extensions/${enc(id)}`, { method: 'DELETE' });
    xs.list = xs.list.filter((e) => e.id !== id);
    toast(`${name} removed`);
    return true;
  } catch (e) { fail(e); return false; }
}

export async function newToken(id: string): Promise<string> {
  try { const r = await post<{ token?: string }>(`/api/extensions/${enc(id)}/token`, {}); return typeof r.token === 'string' ? r.token : ''; }
  catch (e) { fail(e); return ''; }
}

// runCommand: a palette or launcher command, sent to the extension as an `action` event.
export async function runCommand(id: string, command: string): Promise<boolean> {
  try { await post(`/api/extensions/${enc(id)}/action`, { source: 'command', command }); return true; }
  catch (e) {
    const name = extById(id)?.name || 'The extension';
    toast((e as ApiError).status === 409 ? `${name} isn’t connected right now` : (e as Error).message, { error: true });
    return false;
  }
}

// openLink: an extension's `open` link or homepage in the browser (like every external link in the dashboard).
export const openLink = (url: string) => post('/api/app/open', { url }).catch(fail);
