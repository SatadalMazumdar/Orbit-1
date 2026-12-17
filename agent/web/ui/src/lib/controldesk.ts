// SPDX-License-Identifier: GPL-3.0-or-later
// The desk clock (PROTOCOL 55.5): the control screen as a clock for a small display, an old tablet or a cheap 3.5" to
// 7" USB or HDMI panel. The clock is the screen, as large as fits, edge to edge in the layout's face and theme;
// around it, quietly, only what fits: the date, the next calendar event, what plays (a tap plays or pauses), a dot
// per busy agent, and a line with the phones' batteries. It dims to the Night theme's red in the layout's night
// hours. The layout turns it on (desk.on); a display too small for the controls (under 800 × 480, or 480 × 800
// standing) shows it either way, so nothing is ever cut there. A tap brings the controls where they fit, else one
// row of the few that matter (CtlDesk.svelte). Everything here is pure, covered by test/controldesk.test.ts.

// The least display the full control screen is drawn for (css px): 800 × 480 lying, 480 × 800 standing. A square
// display (720 × 720) is short either way, so it gets the desk clock.
export const FULL_MIN = { long: 800, short: 480 };

// fullFits: the controls fit a w × h display (the columns, or the portrait page).
export function fullFits(w: number, h: number): boolean {
  if (!(w > 0) || !(h > 0)) return true; // not measured yet: as before
  return Math.max(w, h) >= FULL_MIN.long && Math.min(w, h) >= FULL_MIN.short;
}

// deskShows: the desk clock is the screen: the layout says so, or the display is too small for the controls.
export const deskShows = (on: boolean, w: number, h: number) => on || !fullFits(w, h);

// nightNow: hour (0 to 23) is in the night hours, from up to to (across midnight when from > to); from === to never.
export function nightNow(n: { from: number; to: number }, hour: number): boolean {
  if (n.from === n.to) return false;
  return n.from < n.to ? hour >= n.from && hour < n.to : hour >= n.from || hour < n.to;
}

// What may stand around the clock, in the order they give way when the display is short (the first goes first):
// the batteries line, the next event, what plays, the agents' dots, the date.
export const DESK_GIVE = ['info', 'next', 'media', 'agents', 'date'] as const;
export type DeskPart = (typeof DESK_GIVE)[number];
// A part's least width in lines (L, below) when it shares the footer row (the agents': their dots alone, BRIEF_W);
// its height in lines.
const WIDE: Record<DeskPart, number> = { info: 8, next: 0, media: 10, agents: 3.5, date: 0 };
const TALL = { date: 1.5, next: 1.3, chip: 2.2, mini: 2.9, gap: 0.6 };

// BRIEF_W: a footer row narrower than this (css px) shows the agents as their dots alone, without their line.
export const BRIEF_W = 560;

export interface DeskPlan {
  line: number; // L: the px of one line of text (the unit everything quiet is drawn in)
  pad: number; // px around the screen
  wide: boolean; // the footer's chips share one row (a display wider than tall); else each has its own row
  clock: number; // px of height the clock's box has (CtlClock fits its width as well)
  show: DeskPart[]; // what shows, in DESK_GIVE order
  mini: boolean; // the row of controls (a tap on a display too small for the controls) stands at the foot
}

// lineOf: the px of one quiet line on a w × h display: it grows with the shorter side, from 13 px (a 320 × 240
// panel) to 34 px (a big one), so the date reads from across a desk.
export const lineOf = (w: number, h: number) => Math.round(Math.max(13, Math.min(34, Math.min(w, h) * 0.055)));

// deskPlan: how the desk clock shares a w × h display. has: what there is to show (no event, nothing playing, no
// agents: not asked for). mini: the row of controls takes the foot. The clock keeps at least about half the height
// (a third standing, where its width limits it first); the rest drop whole in DESK_GIVE order until it does, and in
// a shared footer row the chips that don't fit across drop the same way. Nothing is cut and nothing scrolls.
export function deskPlan(w: number, h: number, has: Partial<Record<DeskPart, boolean>>, mini = false): DeskPlan {
  const L = lineOf(w, h), pad = Math.round(L * 0.8), W = Math.max(0, w - 2 * pad), H = Math.max(0, h - 2 * pad);
  const wide = w >= h * 1.15;
  // the clock's least height: half the height lying (a third standing or square, where its width limits it first),
  // never more than its width wants (a time is about 2.4 times as wide as tall)
  const least = Math.min(H * (wide ? 0.5 : 0.36), W / 2.4);
  let show = DESK_GIVE.filter((p) => has[p]);
  const chips = (s: DeskPart[]) => s.filter((p) => p === 'media' || p === 'agents' || p === 'info');
  // a shared footer row: drop chips (in give order) until they fit across
  if (wide) {
    const across = (s: DeskPart[]) => { const c = chips(s); return c.reduce((a, p) => a + WIDE[p] * L, 0) + Math.max(0, c.length - 1) * L; };
    while (across(show) > W && chips(show).length) { const g = DESK_GIVE.find((p) => show.includes(p) && chips([p]).length)!; show = show.filter((p) => p !== g); }
  }
  const used = (s: DeskPart[]) => {
    const rows: number[] = [];
    if (s.includes('date')) rows.push(TALL.date);
    if (s.includes('next')) rows.push(TALL.next);
    const c = chips(s).length;
    if (mini) rows.push(TALL.mini);
    else if (c) { if (wide) rows.push(TALL.chip); else for (let i = 0; i < c; i++) rows.push(TALL.chip); }
    return rows.reduce((a, r) => a + r * L, 0) + rows.length * TALL.gap * L;
  };
  for (const g of DESK_GIVE) {
    if (H - used(show) >= least) break;
    show = show.filter((p) => p !== g);
  }
  // never taller than half its width wants: what is left centres the clock and its lines together
  return { line: L, pad, wide, clock: Math.max(0, Math.floor(Math.min(H - used(show), W / 2))), show, mini };
}

// nextLine: the next calendar event under the date: "Standup in 12 min" within the hour, "Standup now" while it
// runs, else "Standup at 16:30" (at: the start as the clock writes it). '' when there is none, it ended, or it is
// more than 12 hours away (tomorrow's first meeting isn't news at midnight).
export function nextLine(ev: { title?: string; start?: string; end?: string } | null | undefined, now: number, at: (d: Date) => string): string {
  if (!ev) return '';
  const s = Date.parse(ev.start || ''), e = Date.parse(ev.end || '');
  if (!Number.isFinite(s)) return '';
  const title = (ev.title || '').trim() || 'Busy';
  if (s <= now) return Number.isFinite(e) && e > now ? `${title} now` : '';
  const min = Math.ceil((s - now) / 60000);
  if (min > 12 * 60) return '';
  return min <= 60 ? `${title} in ${min} min` : `${title} at ${at(new Date(s))}`;
}

// battInfo: the batteries line: each phone that said its battery, "Pixel 8 82%", a low one first (20% or less and
// not charging), at most max; '' when none said.
export function battInfo(phones: { name: string; level?: number; charging?: boolean; online?: boolean }[], max = 2): string {
  const known = phones.filter((p) => typeof p.level === 'number' && Number.isFinite(p.level) && p.level >= 0);
  const low = (p: (typeof known)[number]) => (p.level! <= 20 && !p.charging ? 0 : 1);
  return known.sort((a, b) => low(a) - low(b)).slice(0, max)
    .map((p) => `${p.name} ${Math.round(Math.min(100, p.level!))}%${p.charging ? ' ⚡' : ''}`).join(' · ');
}

// MINI_MS: how long the row of controls stays after the tap that brought it.
export const MINI_MS = 8000;
// AWAKE_S: how long a tap shows the controls on a display that holds them, when the layout's idle.after is 0 (never).
export const AWAKE_S = 60;
