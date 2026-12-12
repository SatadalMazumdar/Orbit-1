// SPDX-License-Identifier: GPL-3.0-or-later
// Meeting reminders from the phone's calendar (PROTOCOL 25.1): the island settings with their defaults.
import type { Config } from './types';

const isObj = (v: unknown): v is Record<string, any> => !!v && typeof v === 'object' && !Array.isArray(v);

// meetingOf: island.meetings (on unless false) and island.meetingLead (1 to 15 minutes, default 5).
export function meetingOf(cfg: Config | null | undefined): { meetings: boolean; lead: number } {
  const i = isObj(cfg?.island) ? (cfg!.island as Record<string, unknown>) : {};
  const lead = i.meetingLead;
  return { meetings: i.meetings !== false, lead: typeof lead === 'number' && Number.isInteger(lead) && lead >= 1 && lead <= 15 ? lead : 5 };
}
