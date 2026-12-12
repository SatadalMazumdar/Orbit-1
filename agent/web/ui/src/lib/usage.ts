// SPDX-License-Identifier: GPL-3.0-or-later
// Settings → AI agents → Usage: what Claude cost Orbit on this PC (docs/PROTOCOL.md 49.21, GET /api/usage), for
// today, the last 7 and the last 30 days. Only Claude's figures of the report: calls, tokens, the price Claude Code
// reported and the average wait. The numbers never leave this PC.
import { api } from './api';

export interface ClaudeUse {
  calls: number; // questions Orbit asked Claude Code
  tokens: number; // in + out (cache reads and writes left out)
  costUSD: number; // Claude Code's estimate at list prices, for the calls in reported
  reported: number; // calls that came with tokens and a price
  avgWaitSec: number; // from the question to the answer
}
export interface UsagePeriod { days: number; label: string; use: ClaudeUse }

export const USAGE_PERIODS: { days: number; label: string }[] = [
  { days: 1, label: 'Today' }, { days: 7, label: 'Last 7 days' }, { days: 30, label: 'Last 30 days' },
];

const num = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? v : 0);

// claudeUse: Claude's figures of a usage report (an older Orbit or a bad answer: all zero).
export function claudeUse(r: any): ClaudeUse {
  const c = r?.derived?.claude;
  return { calls: Math.round(num(c?.calls)), tokens: Math.round(num(c?.tokensIn) + num(c?.tokensOut)), costUSD: num(c?.costUSD),
    reported: Math.round(num(c?.reported)), avgWaitSec: num(c?.avgWaitSec) };
}

// shortCount: 950, 1.2K, 12K, 1.2M, 3.4B.
export function shortCount(n: number): string {
  n = Math.max(0, Math.round(n));
  for (const [v, s] of [[1e9, 'B'], [1e6, 'M'], [1e3, 'K']] as const) {
    if (n >= v * 0.9995) {
      const x = n / v;
      return `${x >= 9.95 ? Math.round(x) : Math.round(x * 10) / 10}${s}`;
    }
  }
  return String(n);
}

// price: "$0.42", "$12.35", "$128", "under $0.01", "$0.00".
export function price(usd: number): string {
  if (!(usd > 0)) return '$0.00';
  if (usd < 0.005) return 'under $0.01';
  if (usd >= 100) return `$${Math.round(usd).toLocaleString('en-US')}`;
  return `$${usd.toFixed(2)}`;
}

// waitText: "4.2 s", "1.5 min".
export function waitText(sec: number): string {
  if (!(sec > 0)) return '—';
  if (sec < 60) return `${Math.round(sec * 10) / 10} s`;
  return `${Math.round(sec / 6) / 10} min`;
}

// usageCells: what the block shows for a period, in order (label, value).
export function usageCells(u: ClaudeUse): { label: string; value: string }[] {
  const none = u.calls === 0;
  return [
    { label: 'Claude calls', value: String(u.calls) },
    { label: 'Tokens', value: none || !u.reported ? '—' : shortCount(u.tokens) },
    { label: 'Price', value: none ? '—' : u.reported ? price(u.costUSD) : 'Not reported' },
    { label: 'Average wait', value: none ? '—' : waitText(u.avgWaitSec) },
  ];
}

// nothingCounted: no Claude call in any period (the longest holds the others).
export const nothingCounted = (ps: UsagePeriod[]) => ps.every((p) => p.use.calls === 0);

export async function loadUsage(): Promise<UsagePeriod[]> {
  const reps = await Promise.all(USAGE_PERIODS.map((p) => api(`/api/usage?days=${p.days}&by=total`, { timeout: 8000 })));
  return USAGE_PERIODS.map((p, i) => ({ ...p, use: claudeUse(reps[i]) }));
}
