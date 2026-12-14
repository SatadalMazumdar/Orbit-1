// SPDX-License-Identifier: GPL-3.0-or-later
// Arranging the control screen's blocks from Settings (src/lib/controllayout.ts toggleBlock, moveBlock, movePortrait):
// every result is a layout checkLayout accepts.
import { describe, expect, test } from 'vitest';
import { blockOn, checkLayout, defaultLayout, moveBlock, movePortrait, portraitOrder, toggleBlock, type Layout } from '../src/lib/controllayout';

const ok = (l: Layout) => expect(checkLayout(l)).toEqual({ layout: l, error: '' });
const cols = (l: Layout) => l.columns.map((c) => c.blocks);

describe('toggleBlock', () => {
  test('hide and show again: the agents on top of the first column, the rest at the foot of the last', () => {
    const d = defaultLayout();
    const a = toggleBlock(d, 'agents', false);
    expect(blockOn(a, 'agents')).toBe(false);
    ok(a);
    expect(cols(toggleBlock(a, 'agents', true))[0][0]).toBe('agents');
    const c = toggleBlock(d, 'clock', true);
    expect(cols(c).at(-1)!.at(-1)).toBe('clock');
    ok(c);
  });
  test('an empty column goes; the last block stays', () => {
    let l: Layout = { ...defaultLayout(), columns: [{ width: 50, blocks: ['agents'] }, { width: 50, blocks: ['media'] }] };
    l = toggleBlock(l, 'media', false);
    expect(cols(l)).toEqual([['agents']]);
    expect(toggleBlock(l, 'agents', false)).toBe(l);
  });
  test('the portrait list follows', () => {
    const l = { ...defaultLayout(), portrait: ['agents', 'media'] as Layout['portrait'] };
    expect(toggleBlock(l, 'media', false).portrait).toEqual(['agents']);
    expect(toggleBlock(l, 'clock', true).portrait).toEqual(['agents', 'media', 'clock']);
    expect(toggleBlock(defaultLayout(), 'clock', true).portrait).toEqual([]); // automatic stays automatic
  });
});

describe('moveBlock', () => {
  test('within a column, and across columns at its ends', () => {
    const d = defaultLayout();
    expect(cols(moveBlock(d, 'media', -1))[0]).toEqual(['media', 'agents']);
    const across = moveBlock(d, 'media', 1);
    expect(cols(across)[0]).toEqual(['agents']);
    expect(cols(across)[1][0]).toBe('media');
    ok(across);
    expect(moveBlock(d, 'agents', -1)).toBe(d); // the very first goes nowhere
  });
  test('an emptied column goes', () => {
    const l: Layout = { ...defaultLayout(), columns: [{ width: 50, blocks: ['agents'] }, { width: 50, blocks: ['media'] }] };
    expect(cols(moveBlock(l, 'agents', 1))).toEqual([['agents', 'media']]);
  });
});

describe('movePortrait', () => {
  test('the automatic order becomes the layout’s own', () => {
    const d = defaultLayout();
    const auto = portraitOrder(d);
    const l = movePortrait(d, auto[1], -1);
    expect(l.portrait.slice(0, 2)).toEqual([auto[1], auto[0]]);
    ok(l);
    expect(movePortrait(d, auto[0], -1)).toBe(d);
  });
});
