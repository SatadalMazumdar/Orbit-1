// SPDX-License-Identifier: GPL-3.0-or-later
// Talking with Claude in Hindi and English (lib/voicelang.ts, PROTOCOL 49.15).
import { describe, expect, it, vi } from 'vitest';
import { getVoice, type VoiceSettings } from '../src/lib/voice';
import { LANGUAGES, languageLines } from '../src/lib/voicelang';
import { searchSettings, settingsItems } from '../src/lib/settings';

const model = (id: string, name: string, o: object = {}) => ({ id, name, kind: 'whisper', line: '', licence: 'MIT', downloadBytes: 563_790_207,
  memoryBytes: 1 << 30, installed: false, installing: false, chosen: false, loaded: false, ...o });
const base = (o: Partial<VoiceSettings> = {}, claude: Partial<VoiceSettings['claude']> = {}) => ({
  model: 'light', language: 'hi-en', hindi: { models: ['whisper-turbo', 'whisper-large'], voice: '' },
  models: [model('light', 'Light', { kind: 'nemo-ctc', installed: true }), model('whisper-turbo', 'Whisper large-v3-turbo'),
    model('whisper-large', 'Whisper large-v3', { downloadBytes: 1_068_482_488 })],
  claude: { enabled: true, speak: true, speakEngine: 'windows', ...claude }, ...o,
}) as unknown as VoiceSettings;

describe('Hindi and English', () => {
  it('offers English and Hindi and English', () => expect(LANGUAGES.map((l) => l.label)).toEqual(['English', 'Hindi and English']));
  it('says nothing more for English', () => expect(languageLines(base({ language: 'en' }), 'this PC')).toEqual([]));
  it('says which model it needs, and its size', () => {
    const [need, speak] = languageLines(base(), 'this PC');
    expect(need).toBe('Hindi needs Whisper large-v3-turbo or Whisper large-v3 in use above (Whisper large-v3-turbo is a 538 MB download). Until then, questions are read in English.');
    expect(speak).toBe('Answers in Hindi are shown, not read aloud: this PC has no Hindi voice.');
  });
  it('leaves out the size once it is installed', () => {
    const v = base();
    v.models[1].installed = true;
    expect(languageLines(v, 'this PC')[0]).toBe('Hindi needs Whisper large-v3-turbo or Whisper large-v3 in use above. Until then, questions are read in English.');
  });
  it('says the chosen model reads it, slower', () =>
    expect(languageLines(base({ model: 'whisper-large' }), 'this PC')[0]).toBe('Whisper large-v3 reads each question in Hindi or English, whichever you speak. Hindi takes a few seconds, longer than English.'));
  it('says who reads answers in Hindi aloud', () => {
    expect(languageLines(base({ hindi: { models: ['whisper-turbo'], voice: 'Microsoft Hemant' } }), 'this PC')[1]).toBe('Answers in Hindi are read by Microsoft Hemant.');
    expect(languageLines(base({}, { speakEngine: 'natural' }), 'this Mac')[1]).toBe('Answers in Hindi are shown, not read aloud: the natural voice reads English only.');
    expect(languageLines(base({}, { speak: false }), 'this PC')).toHaveLength(1);
    expect(languageLines(base({}, { enabled: false }), 'this PC')).toHaveLength(1);
  });
  it('takes older agents as English', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ enabled: false, models: [] }), { status: 200 })));
    const v = await getVoice();
    expect(v.language).toBe('en');
    expect(v.hindi).toEqual({ models: [], voice: '' });
    vi.unstubAllGlobals();
  });
  it('is found by search', () => {
    const win = settingsItems({ mac: false, Here: 'This PC', login: 'Start with Windows', hello: 'Windows Hello' });
    for (const q of ['hindi', 'language', 'languages']) {
      expect(searchSettings(q, win).flatMap((h) => h.items.map((i) => i.anchor)), q).toContain('voice-language');
    }
  });
});
