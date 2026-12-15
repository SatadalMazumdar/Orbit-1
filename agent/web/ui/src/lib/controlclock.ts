// SPDX-License-Identifier: GPL-3.0-or-later
// The dot-matrix clock face's digits (components/control/CtlClock.svelte): each a 5 × 7 grid of dots, drawn as SVG
// circles, so no font file is needed. Pure; covered by test/controlclock.test.ts.

// Rows top to bottom, a 1 where a dot is lit.
const FONT: Record<string, string[]> = {
  '0': ['01110', '10001', '10011', '10101', '11001', '10001', '01110'],
  '1': ['00100', '01100', '00100', '00100', '00100', '00100', '01110'],
  '2': ['01110', '10001', '00001', '00010', '00100', '01000', '11111'],
  '3': ['11111', '00010', '00100', '00010', '00001', '10001', '01110'],
  '4': ['00010', '00110', '01010', '10010', '11111', '00010', '00010'],
  '5': ['11111', '10000', '11110', '00001', '00001', '10001', '01110'],
  '6': ['00110', '01000', '10000', '11110', '10001', '10001', '01110'],
  '7': ['11111', '00001', '00010', '00100', '01000', '01000', '01000'],
  '8': ['01110', '10001', '10001', '01110', '10001', '10001', '01110'],
  '9': ['01110', '10001', '10001', '01111', '00001', '00010', '01100'],
  ':': ['0', '0', '1', '0', '1', '0', '0'],
  '.': ['0', '0', '0', '0', '0', '0', '1'],
  ' ': ['0', '0', '0', '0', '0', '0', '0'],
};

export interface DotGlyph { w: number; dots: [number, number][] }
// dotGlyph: a character's lit dots as [column, row]; w: how many columns wide. Anything without a glyph (a letter, a
// region's own separator) is a blank one dot wide.
export function dotGlyph(c: string): DotGlyph {
  const rows = FONT[c] || FONT[' '];
  const dots: [number, number][] = [];
  rows.forEach((r, y) => [...r].forEach((b, x) => { if (b === '1') dots.push([x, y]); }));
  return { w: rows[0].length, dots };
}
