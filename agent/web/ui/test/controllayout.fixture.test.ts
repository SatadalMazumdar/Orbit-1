// SPDX-License-Identifier: GPL-3.0-or-later
// The layouts the dashboard and the agent must read the same way (PROTOCOL 55.2): controllayout.fixture.json is read
// here and by the agent's test (agent/internal/config/controllayout_fixture_test.go), so a rule changed on one side
// only fails on the other. GEN=1 writes what checkLayout answers into the file (new cases: look at the diff).
import { readFileSync, writeFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { checkLayout, defaultLayout, LAYOUT_VERSION } from '../src/lib/controllayout';

const file = new URL('./controllayout.fixture.json', import.meta.url);
type Fx = { ok: { name: string; in: unknown; out: unknown }[]; bad: { name: string; in: unknown; error: string | null }[]; kind: { name: string; in: unknown; field: string }[] };
const fx = JSON.parse(readFileSync(file, 'utf8')) as Fx;

if (process.env.GEN) {
  for (const c of fx.ok) c.out = checkLayout(c.in).layout;
  for (const c of fx.bad) c.error = checkLayout(c.in).error;
  writeFileSync(file, `${JSON.stringify(fx, null, 1)}\n`);
}

describe('control screen layouts both sides read the same way', () => {
  for (const c of fx.ok) it(`reads: ${c.name}`, () => {
    const r = checkLayout(c.in);
    expect(r.error).toBe('');
    expect(r.layout).toEqual(c.out);
    expect(r.layout!.version).toBe(LAYOUT_VERSION);
    expect(checkLayout(r.layout).layout).toEqual(r.layout); // what it answers reads as itself
  });
  for (const c of fx.bad) it(`refuses: ${c.name}`, () => {
    expect(c.error).toBeTruthy();
    expect(checkLayout(c.in)).toEqual({ layout: null, error: c.error });
  });
  for (const c of fx.kind) it(`refuses the wrong kind: ${c.name}`, () => {
    const r = checkLayout(c.in);
    expect(r.layout).toBeNull();
    expect(r.error.startsWith(`${c.field}:`)).toBe(true);
  });
  it('the first case is the default', () => { expect(fx.ok[0].out).toEqual(defaultLayout()); });
});
