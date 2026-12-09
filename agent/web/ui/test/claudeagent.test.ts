// SPDX-License-Identifier: GPL-3.0-or-later
import { describe, expect, it } from 'vitest';
import { modelChoice, modelToSave, MODEL_OTHER, toggled } from '../src/lib/claudeagent';

describe('claude model', () => {
  it('maps saved models to choices', () => {
    expect(modelChoice('')).toBe('opus');
    expect(modelChoice('opus')).toBe('opus');
    expect(modelChoice('Fable')).toBe('fable');
    expect(modelChoice('sonnet')).toBe('sonnet');
    expect(modelChoice('claude-sonnet-4-5')).toBe(MODEL_OTHER);
  });
  it('saves Opus as the default', () => {
    expect(modelToSave('opus')).toBe('');
    expect(modelToSave('haiku')).toBe('haiku');
  });
});

describe('MCP servers in meetings', () => {
  it('ticks and unticks, keeping the rest', () => {
    const m = { servers: [{ name: 'github', on: false }], allowed: ['gone'], found: true };
    expect(toggled(m, 'github', true)).toEqual(['gone', 'github']);
    expect(toggled({ ...m, allowed: ['gone', 'github'] }, 'github', false)).toEqual(['gone']);
  });
});
