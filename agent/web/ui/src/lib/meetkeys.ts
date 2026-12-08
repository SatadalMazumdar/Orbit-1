// SPDX-License-Identifier: GPL-3.0-or-later
// The meeting shortcuts (Settings → Voice → Meetings, PROTOCOL 49.10): a global shortcut that starts or stops
// listening to a meeting and one that starts or stops recording it, each off until a preset is picked. The state
// comes with GET /api/app/shell. meetKeysOf and meetKeyHint are pure — tested in test/meetkeys.test.ts.
import { api, post } from './api';

export type MeetKeyAction = 'meeting' | 'record';
export type MeetKey = { key: string; name: string; error: string; keys: { id: string; name: string }[] };

export const MEET_KEY_LABEL: Record<MeetKeyAction, string> = { meeting: 'Meeting shortcut', record: 'Recording shortcut' };

// meetKeysOf picks the two shortcuts out of GET /api/app/shell (null: not on this OS, or an older Orbit).
export function meetKeysOf(shell: any): Record<MeetKeyAction, MeetKey | null> {
  const one = (x: any): MeetKey | null => {
    if (!shell?.supported || !x || typeof x !== 'object' || !x.supported) return null;
    const keys = (Array.isArray(x.keys) ? x.keys : []).filter((k: any) => k && typeof k.id === 'string' && typeof k.name === 'string');
    if (!keys.length) return null;
    return { key: typeof x.key === 'string' ? x.key : '', name: typeof x.name === 'string' ? x.name : '',
      error: typeof x.error === 'string' ? x.error : '', keys };
  };
  return { meeting: one(shell?.meeting), record: one(shell?.record) };
}

// meetKeyHint is the hint under a shortcut: what it does, from any app.
export function meetKeyHint(a: MeetKeyAction, k: MeetKey): string {
  if (k.error) return k.error;
  const key = k.key ? k.name || k.keys.find((x) => x.id === k.key)?.name || '' : '';
  if (a === 'meeting') return key ? `${key} starts or ends listening to a meeting, from any app.` : 'Start or end listening to a meeting from any app.';
  return key
    ? `${key} starts recording (and the meeting), asking first if Ask before recording is on. Press it again to end the meeting and save the recording.`
    : 'Start recording a meeting from any app. Pressing it again ends the meeting and saves the recording.';
}

// setMeetKey picks a shortcut's preset ("" = off) → the new GET /api/app/shell.
export const setMeetKey = (a: MeetKeyAction, key: string) =>
  api('/api/app/shell', { method: 'PUT', body: a === 'meeting' ? { meetingKey: key } : { recordKey: key } });

// toggleMeet does what the shortcut does; the island shows the outcome.
export const toggleMeet = (record: boolean) => post('/api/voice/meeting/toggle', { record });
