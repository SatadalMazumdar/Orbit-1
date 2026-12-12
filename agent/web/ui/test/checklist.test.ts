// SPDX-License-Identifier: GPL-3.0-or-later
import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { DAY, addStep, allDone, expired, goesWhen, keepLonger, liveChecklists, madeBy, metaOf, parseChecklist, parseMade, progressText, tickStep, type ChecklistInfo } from '../src/lib/checklist';
import { splitFrontMatter } from '../src/lib/markdown';

// What the PC writes (internal/vault/checklist.go ChecklistContent), and the properties the server reads from it.
const SRC = '---\ntype: checklist\nmade: 2026-12-12T13:40:00Z\nby: Claude Code\nkeep: 7\n---\nBefore Friday.\n\n' +
  '- [ ] Back up the database\n- [x] Run the migration\n  Takes 5 min.\n  Watch the logs.\n- [ ] Tell the team\n';
const PROPS = { type: 'checklist', made: '2026-12-12T13:40:00Z', by: 'Claude Code', keep: 7 };
const MADE = Date.parse('2026-12-12T13:40:00Z');

describe('checklist: parse', () => {
  it('reads the front matter, the intro, the steps and their notes', () => {
    const c = parseChecklist(SRC, PROPS)!;
    expect(c.info).toEqual({ made: MADE, by: 'Claude Code', keep: 7, expires: MADE + 7 * DAY, done: 1, steps: 3 });
    expect(c.intro).toBe('Before Friday.');
    expect(c.steps.map((s) => [s.text, s.done, s.note, s.line, s.end, s.n])).toEqual([
      ['Back up the database', false, '', 8, 8, 0], ['Run the migration', true, 'Takes 5 min.\nWatch the logs.', 9, 11, 1], ['Tell the team', false, '', 12, 12, 2]]);
    expect(SRC.split('\n')[9]).toBe('- [x] Run the migration');
  });
  it('is null for a note that is not a checklist', () => {
    expect(parseChecklist('- [ ] a\n', {})).toBeNull();
    expect(parseChecklist('---\ntype: note\n---\n- [ ] a\n', { type: 'note' })).toBeNull();
  });
  it('keeps other text between steps, in place; indented text after it is not a note', () => {
    const src = '---\ntype: Checklist\n---\n# Trip\n\nPack light.\n- [X] Passport\n\n    in the drawer\nSome text.\n  more text\n  - [ ] nested\n* [ ] Charger\n- [ ]\r\n';
    const c = parseChecklist(src, { type: 'Checklist' })!;
    expect(c.intro).toBe('Pack light.'); // the title heading isn't repeated
    expect(c.parts.map((p) => (p.kind === 'step' ? `step:${p.text}:${p.note}` : `text:${p.text}`))).toEqual([
      'step:Passport:in the drawer', 'text:Some text.\n  more text\n  - [ ] nested', 'step:Charger:', 'step::']);
    expect(c.info.done).toBe(1);
    expect(c.info).toMatchObject({ keep: 0, expires: undefined }); // no keep: kept until deleted
  });
});

describe('checklist: tick and add', () => {
  it('ticking changes only that line', () => {
    const c = parseChecklist(SRC, PROPS)!;
    const once = tickStep(SRC, c.steps[0].line);
    expect(once).toBe(SRC.replace('- [ ] Back up', '- [x] Back up'));
    expect(tickStep(once, c.steps[0].line)).toBe(SRC);
    expect(tickStep(SRC, c.steps[1].line)).toBe(SRC.replace('- [x] Run', '- [ ] Run'));
    expect(tickStep(SRC, 10)).toBe(SRC); // a note line, not a step
    expect(tickStep(SRC, 99)).toBe(SRC);
    const crlf = SRC.replace(/\n/g, '\r\n');
    expect(tickStep(crlf, 8)).toBe(crlf.replace('- [ ] Back up', '- [x] Back up'));
  });
  it('adds a step after the last step and its note, with its bullet; nothing else changes', () => {
    expect(addStep(SRC, '  Celebrate \n now ')).toBe(SRC + '- [ ] Celebrate now\n');
    expect(addStep('---\ntype: checklist\n---\n- [ ] a', 'b')).toBe('---\ntype: checklist\n---\n- [ ] a\n- [ ] b\n');
    expect(addStep(SRC, '  ')).toBe(SRC);
    // text after the steps stays after the new one
    const tail = '---\ntype: checklist\n---\n* [ ] a\n  note\n\n  more\n\nThanks!\n';
    expect(addStep(tail, 'b')).toBe('---\ntype: checklist\n---\n* [ ] a\n  note\n\n  more\n* [ ] b\n\nThanks!\n');
    // Windows line ends stay Windows line ends
    const crlf = '---\r\ntype: checklist\r\n---\r\n- [x] a\r\nEnd.\r\n';
    expect(addStep(crlf, 'b')).toBe('---\r\ntype: checklist\r\n---\r\n- [x] a\r\n- [ ] b\r\nEnd.\r\n');
    // a task in a code block is no step: the new one goes after the last real step
    const code = '---\ntype: checklist\n---\n- [ ] a\n\n```\n- [ ] code\n```\n';
    expect(addStep(code, 'b')).toBe('---\ntype: checklist\n---\n- [ ] a\n- [ ] b\n\n```\n- [ ] code\n```\n');
    // no steps: after the text, with a blank line before it
    expect(addStep('---\ntype: checklist\n---\nIntro.\n', 'a')).toBe('---\ntype: checklist\n---\nIntro.\n\n- [ ] a\n');
    expect(addStep('---\ntype: checklist\n---\nIntro.\n\n', 'a')).toBe('---\ntype: checklist\n---\nIntro.\n\n- [ ] a\n');
    expect(addStep('Intro.', 'a')).toBe('Intro.\n\n- [ ] a\n');
  });
});

describe('checklist: expiry and words', () => {
  it('reads made and keep like the PC does', () => {
    expect(parseMade('2026-12-12')).toBe(Date.parse('2026-12-12T00:00:00Z'));
    expect(parseMade('2026-12-12T13:40')).toBe(Date.parse('2026-12-12T13:40:00Z'));
    expect(parseMade('2026-12-12T19:10:00+05:30')).toBe(MADE);
    expect(parseMade('yesterday')).toBe(0);
    expect(parseMade(42)).toBe(0);
    expect(metaOf({ made: 'yesterday', keep: 1 }).expires).toBeUndefined();
    expect(metaOf({ made: '2026-12-12T13:40:00Z', keep: 'soon' })).toMatchObject({ keep: 0, expires: undefined });
    expect(metaOf({ made: '2026-12-12T13:40:00Z' })).toMatchObject({ keep: 0, expires: undefined }); // missing: kept until deleted
    expect(metaOf({ made: '2026-12-12T13:40:00Z', keep: 2.5 })).toMatchObject({ keep: 0, expires: undefined });
    expect(metaOf({ made: '2026-12-12T13:40:00Z', keep: -1 })).toMatchObject({ keep: 0, expires: undefined });
    expect(metaOf({ made: '2026-12-12T13:40:00Z', keep: '2' })).toMatchObject({ keep: 2, expires: MADE + 2 * DAY });
    expect(metaOf({ made: '2026-12-12T13:40:00Z', keep: 0 }).expires).toBeUndefined();
    expect(metaOf({ made: '2026-12-12T13:40:00Z', keep: 1 }).expires).toBe(MADE + DAY);
  });
  it('expires when made + keep days has passed', () => {
    const c = { expires: MADE + DAY };
    expect(expired(c, MADE + DAY - 1)).toBe(false);
    expect(expired(c, MADE + DAY)).toBe(true);
    expect(expired({}, MADE + 1000 * DAY)).toBe(false);
  });
  it('says when it goes', () => {
    const at = (y: number, m: number, d: number, h = 12) => new Date(y, m - 1, d, h).getTime();
    expect(goesWhen({}, at(2026, 12, 12))).toBe('Kept until you delete it');
    expect(goesWhen({ expires: at(2026, 12, 12, 20) }, at(2026, 12, 12, 9))).toBe('Removed today');
    expect(goesWhen({ expires: at(2026, 12, 13, 1) }, at(2026, 12, 12, 23))).toBe('Removed tomorrow');
    expect(goesWhen({ expires: at(2026, 12, 17, 8) }, at(2026, 12, 12, 23))).toBe('Removed in 5 days');
  });
  it('progress, who, keep longer', () => {
    expect(progressText({ done: 3, steps: 7 })).toBe('3 of 7 done');
    expect(allDone({ done: 2, steps: 2 })).toBe(true);
    expect(allDone({ done: 0, steps: 0 })).toBe(false);
    expect(madeBy('Claude Code')).toBe('From Claude Code');
    expect(madeBy('You')).toBe('Made by you');
    expect(madeBy()).toBe('');
    expect(keepLonger(7)).toBe(14);
    expect(keepLonger(0)).toBe(0);
  });
  it('lists the live ones, newest first', () => {
    const e = (path: string, made: number, expires?: number) => ({ path, checklist: { made, expires, keep: 1, done: 0, steps: 1 } });
    const list: { path: string; checklist?: ChecklistInfo }[] = [e('old.md', MADE - DAY, MADE + DAY), e('gone.md', MADE - 9 * DAY, MADE - 1), { path: 'plain.md' }, e('new.md', MADE)];
    expect(liveChecklists(list, MADE).map((x) => x.path)).toEqual(['new.md', 'old.md']);
  });
});

// The cases every reader (Go, TypeScript, Kotlin) must agree on. The properties come from the front matter the way
// the PC's server reads them: a number is a number, everything else a string.
describe('checklist: the shared cases', () => {
  type Case = { name: string; text: string; now: string; expect: { checklist: boolean; by?: string; intro?: string; expired?: boolean; steps?: { text: string; done: boolean; note: string }[] } };
  const file = new URL('../src/lib/shared/checklist-cases.json', import.meta.url);
  const { cases } = JSON.parse(readFileSync(file, 'utf8')) as { cases: Case[] };
  const propsOf = (text: string): Record<string, unknown> => {
    const { fm } = splitFrontMatter(text);
    const out: Record<string, unknown> = {};
    for (const l of (fm || '').split(/\r?\n/)) {
      const m = /^([A-Za-z_][\w-]*):[ \t]*(.*?)[ \t]*$/.exec(l);
      if (m) out[m[1]] = /^-?\d+(\.\d+)?$/.test(m[2]) ? Number(m[2]) : m[2];
    }
    return out;
  };
  it('there are enough of them', () => expect(cases.length).toBeGreaterThanOrEqual(10));
  for (const c of cases) {
    it(c.name, () => {
      const got = parseChecklist(c.text, propsOf(c.text));
      if (!c.expect.checklist) { expect(got).toBeNull(); return; }
      expect(got).not.toBeNull();
      expect(got!.info.by || '').toBe(c.expect.by);
      expect(got!.intro).toBe(c.expect.intro);
      expect(expired(got!.info, Date.parse(c.now))).toBe(c.expect.expired);
      expect(got!.steps.map((s) => ({ text: s.text, done: s.done, note: s.note }))).toEqual(c.expect.steps);
      // each step's line is that step in the text, and ticking it flips just that step
      const lines = c.text.split('\n');
      for (const s of got!.steps) {
        expect(lines[s.line].replace(/\r$/, '')).toMatch(/^[-*+] \[[ xX]\]/);
        const t = parseChecklist(tickStep(c.text, s.line), propsOf(c.text))!;
        expect(t.steps.map((x) => x.done)).toEqual(got!.steps.map((x) => (x.n === s.n ? !x.done : x.done)));
      }
    });
  }
});
