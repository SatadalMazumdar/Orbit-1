// SPDX-License-Identifier: GPL-3.0-or-later
// Home's look and sections as this window keeps them: one JSON value in localStorage (prefs.ts K.home), like the
// shortcut order and the other things remembered on this PC. Every change is saved at once, so Home behind
// Customise is already up to date. The rules are lib/homelook.ts.
import { K, load, save } from './prefs';
import { lookOf, move, moveTo, readLayout, reset, toStored, toggle, withLook, withStyle, type BlockId, type HomeLayout } from './homelook';

export const home = $state<{ layout: HomeLayout }>({ layout: readLayout(load(K.home, null)) });

function set(next: HomeLayout) {
  if (next === home.layout) return;
  home.layout = next;
  save(K.home, toStored(next));
}

export const pickLook = (id: string) => { const l = lookOf(id); if (l) set(withLook(home.layout, l)); };
export const setBlockOn = (id: BlockId, on: boolean) => set(toggle(home.layout, id, on));
export const setBlockStyle = (id: BlockId, style: string) => set(withStyle(home.layout, id, style));
export const moveBlock = (id: BlockId, by: number) => set(move(home.layout, id, by));
export const moveBlockTo = (from: number, to: number) => set(moveTo(home.layout, from, to));
export const resetLook = () => set(reset(home.layout));
