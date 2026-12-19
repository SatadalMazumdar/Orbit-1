// SPDX-License-Identifier: GPL-3.0-or-later
// Home's "Set up Orbit" bar, live (lib/setupbar.svelte.ts): nothing is saved before the PC's stored state is read, so
// an early click can't wipe done / later / seen; the boot JSON has it at once and a matching GET keeps the step shown.
import { describe, expect, test, vi } from 'vitest';

const puts: unknown[] = [];
let cfg: Promise<unknown> = new Promise(() => {}); // GET /api/config: pending until a test answers
vi.mock('../src/lib/api', () => ({
  api: (path: string, o?: { method?: string; body?: unknown }) => {
    if (o?.method === 'PUT') { puts.push((o.body as { setupBar: unknown }).setupBar); return Promise.resolve({}); }
    return path === '/api/config' ? cfg : Promise.reject(new Error('no'));
  },
}));
const boot: { boot: null | Record<string, unknown> } = { boot: null };
vi.mock('../src/lib/session.svelte', () => ({ session: boot }));
const { bar, decided, doneBar, laterBar, loadBar, openBar } = await import('../src/lib/setupbar.svelte');
const { barSteps } = await import('../src/lib/setupbar');

const steps = barSteps('windows');
const flushed = () => new Promise((r) => setTimeout(r, 0));

describe('the live bar', () => {
  test('before the stored state is read, no action saves or moves', async () => {
    let answer!: (v: unknown) => void;
    cfg = new Promise((r) => { answer = r; });
    loadBar(() => steps); // no boot JSON: waits on GET /api/config
    openBar(steps); laterBar(); doneBar(); decided(steps[0].id, steps);
    expect(puts).toEqual([]);
    expect(bar).toMatchObject({ loaded: false, open: false, at: 0 });
    answer({ setupBar: { later: true, seen: [steps[0].id] } });
    await flushed();
    expect(bar.loaded).toBe(true);
    expect(bar.state).toEqual({ done: false, later: true, seen: [steps[0].id] });
    expect(bar.at).toBe(1);
    // read: the chip opens it again and says so to the PC, keeping what was decided
    openBar(steps);
    expect(bar.open).toBe(true);
    expect(puts).toEqual([{ done: false, later: false, seen: [steps[0].id] }]);
    decided(steps[1].id, steps);
    expect(bar.at).toBe(2);
    expect(puts.at(-1)).toEqual({ done: false, later: false, seen: [steps[0].id, steps[1].id] });
  });
});
