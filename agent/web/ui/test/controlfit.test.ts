// SPDX-License-Identifier: GPL-3.0-or-later
// What gives way on the control screen (src/lib/controlfit.ts) and the dot-matrix clock's digits (controlclock.ts).
import { describe, expect, test } from 'vitest';
import { dotGlyph } from '../src/lib/controlclock';
import { GIVE, pickGone } from '../src/lib/controlfit';

describe('pickGone: whole blocks give way, the least important first', () => {
  const col = [{ id: 'agents', give: GIVE.agents, h: 300 }, { id: 'media', give: GIVE.media, h: 200 }, { id: 'phones', give: GIVE.phones, h: 150 }, { id: 'notifications', give: GIVE.notifications, h: 120 }];
  test('nothing goes when all fit', () => { expect(pickGone(col, 1000, 10)).toEqual([]); });
  test('the notifications first, then the phones', () => {
    expect(pickGone(col, 700, 10)).toEqual(['notifications']);
    expect(pickGone(col, 600, 10)).toEqual(['notifications', 'phones']);
  });
  test('the agents stay to the last; one block is never taken away', () => {
    expect(pickGone(col, 100, 10)).toEqual(['notifications', 'phones', 'media']);
    expect(pickGone([{ id: 'x', give: 9, h: 999 }], 10, 0)).toEqual([]);
  });
  test('equal ranks: the lower one goes first', () => {
    expect(pickGone([{ id: 'a', give: 7, h: 100 }, { id: 'b', give: 7, h: 100 }, { id: 'c', give: 1, h: 100 }], 250, 0)).toEqual(['b']);
  });
  test('the agents are the last to give way', () => {
    expect(Math.min(...Object.values(GIVE))).toBe(GIVE.agents);
  });
});

describe('dotGlyph', () => {
  test('every digit is 5 × 7, distinct, the colon one dot wide', () => {
    const seen = new Set<string>();
    for (const d of '0123456789') {
      const g = dotGlyph(d);
      expect(g.w).toBe(5);
      expect(g.dots.every(([x, y]) => x >= 0 && x < 5 && y >= 0 && y < 7)).toBe(true);
      seen.add(JSON.stringify(g.dots));
    }
    expect(seen.size).toBe(10);
    expect(dotGlyph(':')).toEqual({ w: 1, dots: [[0, 2], [0, 4]] });
    expect(dotGlyph('x')).toEqual({ w: 1, dots: [] }); // anything else: a blank
  });
});
