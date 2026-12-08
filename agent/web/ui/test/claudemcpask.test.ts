// SPDX-License-Identifier: GPL-3.0-or-later
import { afterEach, describe, expect, it, vi } from 'vitest';
import { mcpLine, parseChat } from '../src/lib/claudechat';
import { MCP_ASK, MCP_ASK_WARN, mcpAskBody, mcpAskHint, mcpAskOf, mcpAskSaved } from '../src/lib/claudeagent';
import { getVoice, putVoice } from '../src/lib/voice';

afterEach(() => vi.unstubAllGlobals());

describe('MCP servers outside meetings', () => {
  it('reads the chat’s servers safely', () => {
    expect(parseChat({ mcp: ['github', 3, '', 'linear'] }).mcp).toEqual(['github', 'linear']);
    expect(parseChat({ mcp: 'github' }).mcp).toEqual([]);
    expect(parseChat({}).mcp).toEqual([]);
  });
  it('says how many the chat may use', () => {
    expect(mcpLine(0)).toBe('');
    expect(mcpLine(1)).toBe('Can use 1 MCP server');
    expect(mcpLine(12)).toBe('Can use 12 MCP servers');
  });
  it('offers none, the ticked ones and all, and reads anything else as none', () => {
    expect(MCP_ASK.map((o) => o.id)).toEqual(['', 'ticked', 'all']);
    expect(mcpAskOf('all')).toBe('all');
    expect(mcpAskOf('ticked')).toBe('ticked');
    expect(mcpAskOf('everything')).toBe('');
    expect(mcpAskOf(undefined)).toBe('');
  });
  it('words the choice plainly', () => {
    expect(mcpAskHint('', 'on this PC')).toBe('When you ask Claude outside a meeting, it uses no MCP servers.');
    expect(mcpAskHint('all', 'in WSL (Ubuntu)')).toContain('every MCP server Claude Code has in WSL (Ubuntu).');
    expect(MCP_ASK_WARN).toContain('without asking you first');
    expect(mcpAskSaved('all')).toBe('Claude can use all MCP servers outside meetings');
    expect(mcpAskSaved('')).toBe('Claude uses no MCP servers outside meetings');
  });
  it('saves the choice and reads it back, none from an older agent', async () => {
    const f = vi.fn(async (_url: string, _init?: RequestInit) =>
      new Response(JSON.stringify({ enabled: true, claude: { enabled: true, mcpAsk: 'all' } }), { status: 200 }));
    vi.stubGlobal('fetch', f);
    const v = await putVoice(mcpAskBody('all'));
    expect(v.claude.mcpAsk).toBe('all');
    expect(f.mock.calls.map((c) => [String(c[0]).replace(/^.*\/api/, '/api'), c[1]?.method, JSON.parse(String(c[1]?.body))]))
      .toEqual([['/api/voice', 'PUT', { claude: { mcpAsk: 'all' } }]]);
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ claude: { enabled: true } }), { status: 200 })));
    expect((await getVoice()).claude.mcpAsk).toBe('');
  });
});
