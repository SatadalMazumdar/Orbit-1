// SPDX-License-Identifier: GPL-3.0-or-later
// Your words (Settings → Voice → Dictation → Your words, PROTOCOL 49.18): corrections (heard → meant) and words
// (how one is spelled) that Dictation applies to what it types. Kept on this PC only. wordsOf, wordsFind, wordLabel
// and wordHow are pure — tested in test/dictwords.test.ts.
import { api } from './api';

export type WordHow = 'hand' | 'fix' | 'spoken';
export type Word = { id: string; heard: string; meant: string; how: WordHow; at: string; uses: number; used: string };
export type Words = { words: Word[]; max: number };

const str = (x: unknown) => (typeof x === 'string' ? x : '');
const HOWS: WordHow[] = ['hand', 'fix', 'spoken'];

// wordsOf reads the words view (null: an older Orbit). Newest first, as the agent sends them.
export function wordsOf(x: any): Words | null {
  if (!x || typeof x !== 'object' || !Array.isArray(x.words)) return null;
  const words = x.words.filter((w: any) => w && typeof w.id === 'string' && typeof w.meant === 'string' && w.meant)
    .map((w: any): Word => ({ id: w.id, heard: str(w.heard), meant: w.meant, how: HOWS.find((h) => h === w.how) ?? 'hand',
      at: str(w.at), uses: typeof w.uses === 'number' && w.uses > 0 ? w.uses : 0, used: str(w.used) }));
  return { words, max: typeof x.max === 'number' && x.max > 0 ? x.max : 500 };
}

// wordLabel is how an entry reads in the list: "ignite → Ignyte" for a correction, "Ignyte" for a word.
export const wordLabel = (w: Pick<Word, 'heard' | 'meant'>) => (w.heard ? `${w.heard} → ${w.meant}` : w.meant);

// wordHow is how it was learned, with how often it has been used.
export function wordHow(w: Word): string {
  const how = { hand: 'Added by you', fix: 'From a fix in the panel', spoken: 'Said while dictating' }[w.how];
  return w.uses ? `${how} · used ${w.uses === 1 ? 'once' : `${w.uses} times`}` : how;
}

// wordsFind is the entries whose heard or meant side has q in it (any case), in the order given.
export function wordsFind(list: Word[], q: string): Word[] {
  const s = q.trim().toLowerCase();
  return s ? list.filter((w) => w.heard.toLowerCase().includes(s) || w.meant.toLowerCase().includes(s)) : list;
}

export type WordPatch = { heard: string; meant: string };
const one = (id: string) => `/api/voice/words/${encodeURIComponent(id)}`;
export const getWords = () => api('/api/voice/words').then(wordsOf);
export const addWord = (p: WordPatch) => api('/api/voice/words', { method: 'POST', body: p }).then(wordsOf);
export const editWord = (id: string, p: WordPatch) => api(one(id), { method: 'PUT', body: p }).then(wordsOf);
export const deleteWord = (id: string) => api(one(id), { method: 'DELETE' }).then(wordsOf);
export const deleteWords = () => api('/api/voice/words', { method: 'DELETE' }).then(wordsOf);
