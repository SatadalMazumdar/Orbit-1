// SPDX-License-Identifier: GPL-3.0-or-later
// Keep on top (PROTOCOL 20.6): the window showing a phone's screen stays above other windows without taking the
// focus. The choice is remembered on this PC per kind of screen (not per phone) and applied when the viewer opens;
// the Orbit window is a normal window again when the viewer closes (a pop-out window closes with it). The agent says
// whether this window can be kept on top (native): not in a browser (Linux), nor without a window of Orbit's; then the
// page shows no button. Requests go one at a time, so a quick close never lands before the open's request.
import { post } from '../lib/api';
import { dict } from '../lib/core';
import { load, save } from '../lib/prefs';

export type TopKind = 'mirror' | 'screen' | 'app'; // app: phone app windows (AppWindow.svelte)

// Read and written straight from storage: the Orbit window and a pop-out window are separate pages.
const KEY = 'orbit.onTop';

export const topWanted = (kind: TopKind) => dict(load(KEY, null))[kind] === true;

export function rememberTop(kind: TopKind, on: boolean) {
  const all = dict(load(KEY, null), (v) => v === true);
  if (on) all[kind] = true; else delete all[kind];
  save(KEY, Object.keys(all).length ? { ...all } : null);
}

export interface OnTop { readonly can: boolean; readonly on: boolean; open(): Promise<void>; toggle(): Promise<void>; close(): void }

// onTop: the Keep on top button's state for a viewer of kind in the Orbit window, or in a pop-out window (pop).
export function onTop(kind: TopKind, pop: () => boolean): OnTop {
  const s = $state({ can: false, on: false });
  let chain: Promise<unknown> = Promise.resolve(), closed = false;
  const ask = (on: boolean) => {
    const p = chain.then(() => post<{ native?: boolean }>('/api/app/ontop', { on, pop: pop() }).then((r) => r?.native === true, () => false));
    chain = p;
    return p;
  };
  return {
    get can() { return s.can; },
    get on() { return s.on; },
    async open() {
      const on = topWanted(kind);
      const ok = await ask(on);
      if (closed) return;
      s.can = ok; s.on = ok && on;
    },
    async toggle() {
      if (!s.can) return;
      const on = !s.on;
      s.on = on;
      rememberTop(kind, on);
      if (!(await ask(on)) && !closed) { s.can = false; s.on = false; }
    },
    close() {
      closed = true;
      if (!pop()) ask(false); // the Orbit window shows Orbit again: a normal window
    },
  };
}
