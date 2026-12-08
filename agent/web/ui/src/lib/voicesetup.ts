// SPDX-License-Identifier: GPL-3.0-or-later
// One-click voice setup (docs/PROTOCOL.md 49.1): POST /api/voice/setup runs the steps (download, microphone
// permission, pick the microphone, test, turn on), each with a line of its own; a failed step is retried on its own.
// DELETE /api/voice/setup removes voice: off, and the runtime and every model deleted. GET /api/voice's "setup" is
// the state.
import { api, post } from './api';
import { getVoice, type VoiceSettings } from './voice';

export type SetupStepState = 'todo' | 'running' | 'done' | 'failed';
// fix is an OS permission whose settings page turns a failure around (POST /api/os/perms/{fix}/open)
export interface SetupStep { id: string; label: string; state: SetupStepState; detail?: string; fix?: string }
// claude: where Claude Code was found once ready ('' = not installed)
export interface VoiceSetup { running: boolean; ready: boolean; line?: string; steps: SetupStep[]; claude?: string }
export type VoiceWithSetup = VoiceSettings & { setup?: VoiceSetup };

export const getVoiceSetup = () => getVoice() as Promise<VoiceWithSetup>;
export const runVoiceSetup = (step?: string) => post<VoiceWithSetup>('/api/voice/setup', step ? { step } : {});
export const removeVoice = () => api<VoiceWithSetup>('/api/voice/setup', { method: 'DELETE', timeout: 15000 });

// setupShown: the card shows while voice isn't on yet (or a setup runs or just finished) on a Mac.
export function setupShown(v: VoiceWithSetup | null, mac: boolean): boolean {
  if (!v || !mac || !v.status.supported || !v.setup) return false;
  return !v.enabled || v.setup.running || v.setup.ready;
}

// setupStarted: some step ran already (the list shows instead of only the button).
export const setupStarted = (s: VoiceSetup | undefined) => !!s && (s.running || s.steps.some((x) => x.state !== 'todo'));

// fixLabel is the button that opens the settings page of a failed step.
export const fixLabel = (fix: string, mac: boolean) =>
  fix === 'mic' ? (mac ? 'Open System Settings' : 'Open Settings') : 'Open Settings';

// claudeSetupLine is the optional Ask Claude row once voice is ready.
export const claudeSetupLine = (path: string | undefined) => path
  ? `Claude Code found at ${path}. Turn on Ask Claude below to ask it questions by voice.`
  : 'Claude Code isn’t installed. Install it to ask Claude questions by voice.';
