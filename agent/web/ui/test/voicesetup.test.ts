// SPDX-License-Identifier: GPL-3.0-or-later
import { describe, expect, it } from 'vitest';
import { claudeSetupLine, fixLabel, setupShown, setupStarted, type VoiceSetup, type VoiceWithSetup } from '../src/lib/voicesetup';

const steps = (state: 'todo' | 'done') => ['download', 'mic', 'pick', 'test', 'on'].map((id) => ({ id, label: id, state }));
const setup = (o: Partial<VoiceSetup> = {}): VoiceSetup => ({ running: false, ready: false, steps: steps('todo'), ...o });
const v = (o: Partial<VoiceWithSetup> = {}) => ({ enabled: false, status: { supported: true }, setup: setup(), ...o }) as VoiceWithSetup;

describe('voice setup', () => {
  it('shows on a Mac while voice is off, or while it runs or just finished', () => {
    expect(setupShown(v(), true)).toBe(true);
    expect(setupShown(v(), false)).toBe(false);
    expect(setupShown(v({ enabled: true }), true)).toBe(false);
    expect(setupShown(v({ enabled: true, setup: setup({ ready: true }) }), true)).toBe(true);
    expect(setupShown(v({ setup: undefined }), true)).toBe(false); // an older agent
    expect(setupShown(null, true)).toBe(false);
  });
  it('lists the steps once one ran', () => {
    expect(setupStarted(setup())).toBe(false);
    expect(setupStarted(setup({ running: true }))).toBe(true);
    expect(setupStarted(setup({ steps: [{ id: 'download', label: '', state: 'failed' }] }))).toBe(true);
  });
  it('names the settings page', () => {
    expect(fixLabel('mic', true)).toBe('Open System Settings');
    expect(fixLabel('mic', false)).toBe('Open Settings');
  });
  it('says where Claude Code is', () => {
    expect(claudeSetupLine('/opt/homebrew/bin/claude')).toContain('/opt/homebrew/bin/claude');
    expect(claudeSetupLine('')).toContain('isn’t installed');
  });
});
