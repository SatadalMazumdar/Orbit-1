// SPDX-License-Identifier: GPL-3.0-or-later
import { describe, expect, it } from 'vitest';
import { meetKeyHint, meetKeysOf } from '../src/lib/meetkeys';

const keys = [{ id: 'ctrl+alt+shift+m', name: 'Ctrl+Alt+Shift+M' }];

describe('meetkeys', () => {
  it('reads the two shortcuts, or none', () => {
    const k = meetKeysOf({ supported: true, meeting: { supported: true, key: '', name: '', keys }, record: { supported: false, keys: [] } });
    expect(k.meeting).toEqual({ key: '', name: '', error: '', keys });
    expect(k.record).toBeNull();
    expect(meetKeysOf({ supported: false, meeting: { supported: true, keys } }).meeting).toBeNull();
    expect(meetKeysOf({ supported: true })).toEqual({ meeting: null, record: null }); // an older Orbit
    expect(meetKeysOf(null)).toEqual({ meeting: null, record: null });
  });
  it('says what each does, with its keys, or why it is not set up', () => {
    const off = { key: '', name: '', error: '', keys };
    expect(meetKeyHint('meeting', off)).toBe('Start or end listening to a meeting from any app.');
    expect(meetKeyHint('meeting', { ...off, key: keys[0].id, name: keys[0].name })).toBe('Ctrl+Alt+Shift+M starts or ends listening to a meeting, from any app.');
    expect(meetKeyHint('record', { ...off, key: keys[0].id })).toContain('Ctrl+Alt+Shift+M starts recording');
    expect(meetKeyHint('record', { ...off, key: keys[0].id, error: 'Ctrl+Alt+Shift+M is used by another app' })).toBe('Ctrl+Alt+Shift+M is used by another app');
  });
});
