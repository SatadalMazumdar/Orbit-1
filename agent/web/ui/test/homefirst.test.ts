// SPDX-License-Identifier: GPL-3.0-or-later
// Home first (PROTOCOL 20.9): the one "has Tailscale" rule, the home network question, "Not at home".
import { describe, expect, test } from 'vitest';
import { askLine, awayOn, homeAsk, homeName, notAtHome, useLine } from '../src/lib/homefirst';

describe('home first', () => {
  test('awayOn is the agent\'s answer, null until known', () => {
    expect(awayOn({ tailscale: { active: true } })).toBe(true);
    expect(awayOn({ tailscale: { active: false, ip: '100.64.0.1' } })).toBe(false);
    expect(awayOn({ tailscale: {} })).toBe(false);
    expect(awayOn({ away: true, tailscale: { active: false } })).toBe(true); // GET /api/setup's field wins
    expect(awayOn({ lan: {} })).toBeNull();
    expect(awayOn(null)).toBeNull();
    expect(awayOn('x')).toBeNull();
  });
  test('homeAsk asks only what the agent says to ask', () => {
    expect(homeAsk({ lan: { ask: true, askTag: '0123456789ab', network: 'Home · gw 3c:84:6a:12:34:56 · 192.168.1.0/24' } }))
      .toEqual({ tag: '0123456789ab', name: 'Home', wired: false });
    expect(homeAsk({ lan: { ask: true, askTag: '0123456789ab', network: 'Office', wired: true } })).toEqual({ tag: '0123456789ab', name: '', wired: true });
    expect(homeAsk({ lan: { ask: false, askTag: '0123456789ab' } })).toBeNull();
    expect(homeAsk({ lan: { ask: true, askTag: '../x' } })).toBeNull();
    expect(homeAsk(null)).toBeNull();
  });
  test('the question names the Wi-Fi, or says "this network"', () => {
    expect(askLine({ name: 'Home', wired: false })).toBe('Is ‘Home’ your home network?');
    expect(askLine({ name: 'Home', wired: true })).toBe('Is this network your home network?');
    expect(useLine({ name: '', wired: false })).toBe('Use this network as your home network?');
    expect(homeName('gw 3c:84:6a:12:34:56 · 192.168.1.0/24')).toBe('');
  });
  test('a phone is "Not at home" only while away is off', () => {
    const ph = { id: 'p', kind: 'phone', online: false, source: 'report' };
    expect(notAtHome(ph, false)).toBe(true);
    expect(notAtHome(ph, true)).toBe(false);
    expect(notAtHome(ph, null)).toBe(false);
    expect(notAtHome({ ...ph, online: true }, false)).toBe(false);
    expect(notAtHome({ ...ph, off: true }, false)).toBe(false); // Orbit turned off there: "Off"
    expect(notAtHome({ ...ph, kind: 'pc' }, false)).toBe(false); // PCs: "Offline", Wake still works at home
  });
});
