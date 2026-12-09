// SPDX-License-Identifier: GPL-3.0-or-later
// Extensions (docs/EXTENSIONS.md): the list as the agent sends it, icons, wording, palette / launcher commands and a
// pasted manifest.
import { describe, expect, test, vi } from 'vitest';
import { extFor, extIcon, knownPerms, normExtensions, paletteCommands, parseManifest, permInfo, safeLink, stateLine } from '../src/lib/extensions';
import { palItems, type PalCtx } from '../src/lib/palette';
import { CATS, catOf } from '../src/lib/settings';

const build = {
  id: 'dev.example.build', name: 'Build watcher', version: '1.0.0', description: 'Builds', author: 'Sam', icon: 'terminal', open: 'http://127.0.0.1:4100', kind: 'service',
  enabled: true, asked: ['notify', 'island', 'commands'], permissions: ['notify', 'island', 'commands'], state: 'connected', addedAt: '2026-11-01T00:00:00Z', cards: 2,
  commands: [{ id: 'new-task', title: 'New task', hint: 'Add a task', keywords: ['todo', 'issue'] }],
};
const list = (...x: unknown[]) => normExtensions({ extensions: x, pending: [] })!.extensions;

describe('normExtensions', () => {
  test('keeps well-formed extensions and pending requests, drops the rest and duplicates', () => {
    const r = normExtensions({
      extensions: [build, { ...build, name: 'dup' }, { name: 'no id' }, null],
      pending: [{ request: 'r1', manifest: { id: 'x.y', name: 'Y', permissions: ['notify', 7] }, at: '2026-11-07T00:00:00Z' }, { request: 'r1', manifest: { id: 'z' } }, { request: 'r2' }],
    })!;
    expect(r.extensions.map((e) => e.name)).toEqual(['Build watcher']);
    expect(r.extensions[0].cards).toBe(2);
    expect(r.pending).toHaveLength(1);
    expect(r.pending[0].manifest.permissions).toEqual(['notify']);
    expect(normExtensions('nope')).toBeNull();
  });
  test('unknown state falls back to idle / off; links must be http(s); strings are cut', () => {
    const [a] = list({ id: 'a', name: 'A'.repeat(90), enabled: true, state: 'error', homepage: 'javascript:alert(1)', open: 'file:///etc/passwd', cards: 99 });
    expect(a.state).toBe('idle');
    expect(a.name).toHaveLength(40);
    expect(a.homepage).toBeUndefined();
    expect(a.open).toBeUndefined();
    expect(a.cards).toBe(3);
    expect(list({ id: 'b', enabled: false })[0]).toMatchObject({ state: 'off', name: 'b', commands: [], cards: 0 });
    expect(safeLink('https://example.com/x')).toBe('https://example.com/x');
  });
});

describe('wording and icons', () => {
  test('permissions in display order, the gone ones unknown', () => {
    expect(knownPerms(['devices', 'panel', 'notify', 'notes', 'island'])).toEqual(['notify', 'island', 'devices']);
    expect(permInfo('island').label).toBe('Island cards');
    expect(permInfo('panel').text).toMatch(/doesn’t know/);
    expect(stateLine({ state: 'connected' })).toEqual({ text: 'Connected', tone: 'live' });
    expect(stateLine({ state: 'idle' }).text).toBe('Not connected');
  });
  test('a data: icon is an image, a known name an icon, anything else the puzzle', () => {
    expect(extIcon('data:image/png;base64,AAAA').src).toMatch(/^data:/);
    expect(extIcon('terminal')).toEqual({ src: '', name: 'terminal' });
    expect(extIcon('data:text/html;base64,AAAA')).toEqual({ src: '', name: 'puzzle' });
  });
  test('a notification from x:<id> names its extension; Orbit MCP and agents are no extension', () => {
    const l = list(build);
    expect(extFor('x:dev.example.build', l)?.name).toBe('Build watcher');
    expect(extFor('x:orbit-mcp', l)).toBeNull();
    expect(extFor('px', l)).toBeNull();
  });
});

describe('palette and launcher commands', () => {
  const ctx = (over: Partial<PalCtx> = {}): PalCtx => ({
    devices: [], selfId: 'self', scenes: [], ringing: {}, phone: null, contacts: null, settings: [],
    act: vi.fn(), openDevice: vi.fn(), runScene: vi.fn(), dial: vi.fn(), ...over,
  });
  test('an enabled extension’s commands, with its name under the title; run sends the action', () => {
    const run = vi.fn();
    const items = palItems('new task', ctx({ ext: { commands: paletteCommands(list(build)), run } }));
    const it = items.find((i) => i.k === 'Extension')!;
    expect(it).toMatchObject({ label: 'New task', sub: 'Build watcher · Add a task', icon: 'terminal', id: 'e|dev.example.build|new-task' });
    it.run();
    expect(run).toHaveBeenCalledWith(expect.objectContaining({ ext: 'dev.example.build', id: 'new-task' }));
    // found by a keyword and by the extension's name too
    expect(palItems('todo', ctx({ ext: { commands: paletteCommands(list(build)), run } })).some((i) => i.k === 'Extension')).toBe(true);
    expect(palItems('build watcher', ctx({ ext: { commands: paletteCommands(list(build)), run } })).some((i) => i.k === 'Extension')).toBe(true);
  });
  test('gone when the extension is off or lost the permission', () => {
    expect(paletteCommands(list({ ...build, enabled: false, state: 'off' }))).toEqual([]);
    expect(paletteCommands(list({ ...build, permissions: ['notify'] }))).toEqual([]);
  });
});

describe('add manually', () => {
  test('a manifest is JSON with an id and a name, and no run', () => {
    expect(parseManifest('{"id":"dev.a","name":"A","permissions":["island"]}')).toEqual({ manifest: { id: 'dev.a', name: 'A', permissions: ['island'] } });
    expect('error' in parseManifest('nope')).toBe(true);
    expect('error' in parseManifest('[1]')).toBe(true);
    expect(parseManifest('{"name":"A"}')).toEqual({ error: 'The manifest has no "id"' });
    expect(parseManifest('{"id":"dev.a"}')).toEqual({ error: 'The manifest has no "name"' });
    expect(parseManifest('{"id":"dev.a","name":"A","run":{"command":"x"}}')).toMatchObject({ error: expect.stringMatching(/starts no programs/) });
  });
  test('Settings has an Extensions page a deep link opens', () => {
    expect(CATS.some((c) => c.id === 'extensions')).toBe(true);
    expect(catOf('extensions')).toBe('extensions');
  });
});
