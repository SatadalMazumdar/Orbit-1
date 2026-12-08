// SPDX-License-Identifier: GPL-3.0-or-later
import { describe, expect, test } from 'vitest';
import { readdirSync, readFileSync } from 'node:fs';

// Svelte drops the whitespace at the start of a block, so `{a}{#if b} · c{/if}` renders "a· c". A block that starts
// with text after a space needs `{' '}` (as in VoiceSettings: `{#if x}{' '}It also listens for:`).
describe('markup', () => {
  test('no block starts with a space that Svelte would drop', () => {
    const files = (dir: string): string[] => readdirSync(dir, { withFileTypes: true })
      .flatMap((e) => (e.isDirectory() ? files(`${dir}/${e.name}`) : e.name.endsWith('.svelte') ? [`${dir}/${e.name}`] : []));
    const bad: string[] = [];
    for (const f of files(new URL('../src', import.meta.url).pathname)) {
      readFileSync(f, 'utf8').split('\n').forEach((line, i) => {
        if (/\{(#if|:else[^}]*|#each)[^}]*\} [^\s<{]/.test(line)) bad.push(`${f.split('/src/')[1]}:${i + 1}`);
      });
    }
    expect(bad).toEqual([]);
  });
});
