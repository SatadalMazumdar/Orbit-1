// SPDX-License-Identifier: GPL-3.0-or-later
// Checklists (docs/NOTES.md 8): a short-lived note of steps (front matter type: checklist, made, by, keep) that the
// user follows and ticks in a full-page view (notes/ChecklistView.svelte). Pure: what the view shows, ticking one
// step (only that line changes), adding a step, and when it goes. The agent's Go side and Android read it the same
// way (internal/vault/checklist.go has the rules); the cases all three agree on are in lib/shared/checklist-cases.json,
// and test/checklist.test.ts runs them.
import { splitFrontMatter } from './markdown';

export interface ChecklistInfo { made?: number; by?: string; keep: number; expires?: number; done: number; steps: number }
// line: the step's line in the whole content (0-based); end: the last line of it and its note
export interface Step { kind: 'step'; text: string; done: boolean; note: string; line: number; end: number; n: number }
export interface TextPart { kind: 'text'; text: string }
export type Part = Step | TextPart;
export interface Checklist { info: ChecklistInfo; intro: string; parts: Part[]; steps: Step[] }

export const DAY = 86400000;
export const KEEP_DEFAULT = 7; // the "Keep checklists for" setting's default (a note without keep is kept until deleted)
export const KEEP_MORE = 7; // "Keep longer": 7 more days
// "Keep checklists for" (Settings → Notes): days; 0 = until I delete them
export const KEEP_CHOICES: { days: number; label: string }[] = [
  { days: 1, label: '1 day' }, { days: 3, label: '3 days' }, { days: 7, label: '7 days' }, { days: 30, label: '30 days' }, { days: 0, label: 'Until I delete them' },
];

const STEP = /^[-*+][ \t]+\[([ xX])\](?:[ \t]+(.*))?$/;
const FENCE = /^[ \t]*(`{3,}|~{3,})/;

export const isChecklistProps = (props: Record<string, unknown> | null | undefined) =>
  typeof props?.type === 'string' && props.type.trim().toLowerCase() === 'checklist';

// parseMade reads the made property (RFC 3339; a bare date or a time without zone counts as UTC). 0 = can't read it.
export function parseMade(v: unknown): number {
  if (typeof v !== 'string' || !v.trim()) return 0;
  let s = v.trim();
  if (/^\d{4}-\d{2}-\d{2}$/.test(s)) s += 'T00:00:00Z';
  else if (/^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}(:\d{2}(\.\d+)?)?$/.test(s)) s = s.replace(' ', 'T') + 'Z';
  else if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(:\d{2}(\.\d+)?)?(Z|[+-]\d{2}:\d{2})$/i.test(s)) return 0;
  const t = Date.parse(s);
  return Number.isFinite(t) ? t : 0;
}

// keepOf: keep as days. Missing, or anything but a whole number of 0 or more: 0, kept until deleted (never removed
// by guesswork).
function keepOf(k: unknown): number {
  const n = typeof k === 'number' ? k : typeof k === 'string' && /^\s*\d+\s*$/.test(k) ? Number(k) : NaN;
  return Number.isInteger(n) && n >= 0 ? n : 0;
}

// metaOf: made, by and keep from the properties. A made that can't be read never expires (nothing goes by
// mistake). Same rules as the PC's sweep.
export function metaOf(props: Record<string, unknown>): Omit<ChecklistInfo, 'done' | 'steps'> {
  const keep = keepOf(props.keep);
  const made = parseMade(props.made);
  const by = props.by == null ? '' : String(props.by).replace(/\s+/g, ' ').trim();
  return { made: made || undefined, by: by || undefined, keep, expires: made && keep > 0 ? made + keep * DAY : undefined };
}

// scan reads a checklist's body line by line (the rules: internal/vault/checklist.go): steps, their notes, the
// intro and the text between steps. first: the body's first line in the whole content.
function scan(body: string, first: number): { steps: Step[]; parts: Part[]; intro: string } {
  const parts: Part[] = [], steps: Step[] = [], intro: string[] = [];
  let text: string[] = [], note: string[] = [], inNote = false, fence = '';
  const flush = () => { const t = text.join('\n').trim(); if (t) parts.push({ kind: 'text', text: t }); text = []; };
  const endNote = () => {
    if (inNote && steps.length) {
      const s = steps[steps.length - 1];
      while (note.length && !note[note.length - 1].trim()) note.pop();
      s.end = s.line + note.length;
      while (note.length && !note[0].trim()) note.shift(); // nor does it start with one
      s.note = noteText(note);
    }
    note = []; inNote = false;
  };
  body.split('\n').forEach((raw, i) => {
    const l = raw.replace(/\r$/, '');
    const blank = !l.trim(), indented = /^( {2}|\t)/.test(l);
    if (inNote && !blank && !indented) endNote();
    if (!fence) {
      const m = STEP.exec(l);
      if (m) {
        endNote(); flush();
        const s: Step = { kind: 'step', text: (m[2] || '').trim(), done: m[1] !== ' ', note: '', line: first + i, end: first + i, n: steps.length };
        steps.push(s); parts.push(s); inNote = true;
        return;
      }
    }
    const f = FENCE.exec(l);
    if (f) {
      if (!fence) fence = f[1];
      else if (f[1][0] === fence[0] && f[1].length >= fence.length && l.trim() === f[1]) fence = ''; // closes it
    }
    if (inNote) note.push(l);
    else if (!steps.length) intro.push(l);
    else text.push(l);
  });
  endNote(); flush();
  // a title heading: the view shows the title already
  return { steps, parts, intro: intro.join('\n').trim().replace(/^#[ \t]+.*(\n|$)/, '').trim() };
}

// noteText: a note's lines (no blank line first or last) without their common indent (a tab counts as two spaces).
function noteText(lines: string[]): string {
  const width = (l: string) => { let w = 0; for (const c of l) { if (c === ' ') w++; else if (c === '\t') w += 2; else break; } return w; };
  const widths = lines.filter((l) => l.trim()).map(width);
  const common = widths.length ? Math.min(...widths) : 0;
  return lines.map((l) => (l.trim() ? ' '.repeat(width(l) - common) + l.replace(/^[ \t]+/, '') : '')).join('\n');
}

// bodyStart: the line the body starts on, after the front matter.
const bodyStart = (content: string, body: string) => (content.slice(0, content.length - body.length).match(/\n/g) || []).length;

// parseChecklist reads a note (content and the properties the server read from it); null = not a checklist.
// Step lines are counted in the whole content (front matter included), as tickStep takes them.
export function parseChecklist(content: string, props: Record<string, unknown>): Checklist | null {
  if (!isChecklistProps(props)) return null;
  const { body } = splitFrontMatter(content);
  const { steps, parts, intro } = scan(body, bodyStart(content, body));
  const done = steps.filter((s) => s.done).length;
  return { info: { ...metaOf(props), done, steps: steps.length }, intro, parts, steps };
}

// tickStep flips the step on line (0-based, in the whole content); nothing else changes. The content unchanged when
// that line isn't a step (the note changed meanwhile).
export function tickStep(content: string, line: number): string {
  const lines = content.split('\n');
  const l = lines[line];
  if (l === undefined || !STEP.test(l.replace(/\r$/, ''))) return content;
  const i = l.indexOf('[');
  lines[line] = l.slice(0, i + 1) + (l[i + 1] === ' ' ? 'x' : ' ') + l.slice(i + 2);
  return lines.join('\n');
}

// addStep adds one line "- [ ] text": after the last step and its note, with that step's bullet; with no steps, at the
// end after a blank line. Nothing else changes; the note's line ends (\r\n or \n) are kept.
export function addStep(content: string, text: string): string {
  const t = text.replace(/\s+/g, ' ').trim();
  if (!t) return content;
  const eol = content.includes('\r\n') ? '\r\n' : '\n';
  const { body } = splitFrontMatter(content);
  const { steps } = scan(body, bodyStart(content, body));
  const last = steps[steps.length - 1];
  if (last) {
    const lines = content.split('\n');
    const add = `${lines[last.line][0]} [ ] ${t}`;
    if (last.end >= lines.length - 1) return content + eol + add + eol; // the note's last line, with no line end after it
    lines.splice(last.end + 1, 0, add + (eol === '\r\n' ? '\r' : ''));
    return lines.join('\n');
  }
  if (!content) return `- [ ] ${t}${eol}`;
  const base = content.endsWith('\n') ? content : content + eol;
  const lines = base.split('\n');
  const blankBefore = lines.length >= 2 && !lines[lines.length - 2].trim(); // the line before the end is blank already
  return `${base}${blankBefore ? '' : eol}- [ ] ${t}${eol}`;
}

export const expired = (c: Pick<ChecklistInfo, 'expires'>, now = Date.now()) => !!c.expires && now >= c.expires;

const midnight = (t: number) => { const d = new Date(t); d.setHours(0, 0, 0, 0); return d.getTime(); };

// goesWhen: when it is removed, in words: "Removed in 5 days", "Removed tomorrow", "Removed today", or "Kept until
// you delete it". Days count by the calendar here.
export function goesWhen(c: Pick<ChecklistInfo, 'expires'>, now = Date.now()): string {
  if (!c.expires) return 'Kept until you delete it';
  const days = Math.round((midnight(c.expires) - midnight(now)) / DAY);
  if (days <= 0) return 'Removed today';
  if (days === 1) return 'Removed tomorrow';
  return `Removed in ${days} days`;
}

export const progressText = (c: Pick<ChecklistInfo, 'done' | 'steps'>) => `${c.done} of ${c.steps} done`;
export const allDone = (c: Pick<ChecklistInfo, 'done' | 'steps'>) => c.steps > 0 && c.done === c.steps;

// madeBy: who made it, for the line under the title.
export const madeBy = (by?: string) => (!by ? '' : by.toLowerCase() === 'you' ? 'Made by you' : `From ${by}`);

// keepLonger: the keep that adds KEEP_MORE days to when it goes.
export const keepLonger = (keep: number) => (keep > 0 ? keep + KEEP_MORE : 0);

// liveChecklists: the entries that are checklists and haven't expired, newest first.
export function liveChecklists<T extends { checklist?: ChecklistInfo }>(entries: T[], now = Date.now()): (T & { checklist: ChecklistInfo })[] {
  return entries.filter((e): e is T & { checklist: ChecklistInfo } => !!e.checklist && !expired(e.checklist, now))
    .sort((a, b) => (b.checklist.made || 0) - (a.checklist.made || 0));
}
