// SPDX-License-Identifier: GPL-3.0-or-later
import { describe, expect, it } from 'vitest';
import { dictHint, dictLine, dictOf, dictSuggestion } from '../src/lib/dictate';

const raw = {
  supported: true, on: false, hold: '', toggle: '', mic: true, installed: true, installing: false, downloadBytes: 120586240,
  keys: [{ id: 'ctrl+win', name: 'Ctrl+Win' }, { id: 'ctrl+space', name: 'Ctrl+Space' }, { id: 'ctrl+shift+win', name: 'Ctrl+Shift+Win' }],
  suggest: { hold: 'ctrl+win', toggle: 'ctrl+space' },
};

describe('dictation settings', () => {
  it('reads the view, and nothing where Dictation isn’t', () => {
    expect(dictOf(null)).toBeNull();
    expect(dictOf({ ...raw, supported: false })).toBeNull();
    expect(dictOf({ ...raw, keys: [] })).toBeNull();
    const d = dictOf({ ...raw, holdError: 7, progress: 'x' })!;
    expect(d.holdError).toBe('');
    expect(d.progress).toBe(0);
    expect(d.keys).toHaveLength(3);
  });

  it('suggests Ctrl+Win and Ctrl+Space only while nothing is picked, and never what the other picker has', () => {
    const d = dictOf(raw)!;
    expect(dictSuggestion(d, 'hold')?.name).toBe('Ctrl+Win');
    expect(dictSuggestion(d, 'toggle')?.name).toBe('Ctrl+Space');
    expect(dictSuggestion({ ...d, hold: 'ctrl+shift+win' }, 'hold')).toBeNull();
    expect(dictSuggestion({ ...d, hold: 'ctrl+space' }, 'toggle')).toBeNull();
  });

  it('says what each shortcut does, or why it isn’t set up', () => {
    const d = dictOf({ ...raw, on: true, hold: 'ctrl+win', toggle: 'ctrl+space', toggleError: 'Ctrl+Space is used by another app' })!;
    expect(dictHint(d, 'hold')).toBe('Hold Ctrl+Win, speak, and let go: the words are typed where the cursor is.');
    expect(dictHint(d, 'toggle')).toBe('Ctrl+Space is used by another app');
    expect(dictLine(d)).toEqual({ text: 'On: Ctrl+Win or Ctrl+Space from any app.', tone: 'ok' });
  });

  it('the status line', () => {
    const d = dictOf(raw)!;
    expect(dictLine(d).tone).toBe('');
    expect(dictLine({ ...d, on: true }).text).toBe('Pick a shortcut below.');
    expect(dictLine({ ...d, on: true, mic: false }).tone).toBe('err');
    expect(dictLine({ ...d, on: true, installing: true, progress: 0.42 }).text).toBe('Downloading the speech model… 42%');
    expect(dictLine({ ...d, on: true, installed: false, error: 'Couldn\'t download the speech model: offline' }).tone).toBe('err');
    expect(dictLine({ ...d, installed: false }).text).toBe('Needs a one-time 115 MB download. Recognition then runs offline.');
  });
});
