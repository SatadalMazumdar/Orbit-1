// SPDX-License-Identifier: GPL-3.0-or-later
import { describe, expect, it } from 'vitest';
import { claudeUse, nothingCounted, price, shortCount, usageCells, USAGE_PERIODS, waitText } from '../src/lib/usage';

describe('usage on the AI agents page (PROTOCOL 49.21)', () => {
  it('reads Claude’s figures of a report', () => {
    const r = { derived: { claude: { calls: 21, tokensIn: 40_000, tokensOut: 1_200, cacheReadTokens: 900_000, costUSD: 0.4213, reported: 20, avgWaitSec: 11.7 } } };
    expect(claudeUse(r)).toEqual({ calls: 21, tokens: 41_200, costUSD: 0.4213, reported: 20, avgWaitSec: 11.7 });
    const zero = { calls: 0, tokens: 0, costUSD: 0, reported: 0, avgWaitSec: 0 };
    expect(claudeUse(null)).toEqual(zero);
    expect(claudeUse({ derived: {} })).toEqual(zero);
    expect(claudeUse({ derived: { claude: { calls: -3, tokensIn: 'x', costUSD: NaN } } })).toEqual(zero);
  });
  it('writes token counts short', () => {
    expect([0, 950, 999, 1000, 1_200, 9_960, 12_345, 999_600, 1_234_567, 3_400_000_000].map(shortCount))
      .toEqual(['0', '950', '999', '1K', '1.2K', '10K', '12K', '1M', '1.2M', '3.4B']);
  });
  it('writes prices and waits plainly', () => {
    expect([0, 0.004, 0.005, 0.42, 12.345, 128.4, 1234.5].map(price)).toEqual(['$0.00', 'under $0.01', '$0.01', '$0.42', '$12.35', '$128', '$1,235']);
    expect([0, 4.24, 59.9, 90, 600].map(waitText)).toEqual(['—', '4.2 s', '59.9 s', '1.5 min', '10 min']);
  });
  it('shows a dash where nothing was counted, and says when a price wasn’t reported', () => {
    const v = (u: Parameters<typeof usageCells>[0]) => usageCells(u).map((c) => c.value);
    expect(usageCells({ calls: 0, tokens: 0, costUSD: 0, reported: 0, avgWaitSec: 0 }).map((c) => c.label)).toEqual(['Claude calls', 'Tokens', 'Price', 'Average wait']);
    expect(v({ calls: 0, tokens: 0, costUSD: 0, reported: 0, avgWaitSec: 0 })).toEqual(['0', '—', '—', '—']);
    expect(v({ calls: 4, tokens: 0, costUSD: 0, reported: 0, avgWaitSec: 3 })).toEqual(['4', '—', 'Not reported', '3 s']);
    expect(v({ calls: 21, tokens: 41_200, costUSD: 0.4213, reported: 20, avgWaitSec: 11.7 })).toEqual(['21', '41K', '$0.42', '11.7 s']);
  });
  it('knows when nothing was counted yet', () => {
    const p = (calls: number) => USAGE_PERIODS.map((x) => ({ ...x, use: { calls, tokens: 0, costUSD: 0, reported: 0, avgWaitSec: 0 } }));
    expect(nothingCounted(p(0))).toBe(true);
    expect(nothingCounted(p(1))).toBe(false);
    expect(USAGE_PERIODS.map((x) => x.days)).toEqual([1, 7, 30]);
  });
});
