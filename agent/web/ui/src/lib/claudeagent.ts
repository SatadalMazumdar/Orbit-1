// SPDX-License-Identifier: GPL-3.0-or-later
// Ask Claude's agent and model (PROTOCOL 49.7), also used for meeting answers and notes, and the user's own MCP servers
// a meeting's Claude session may use (49.8). The model is Claude Code's alias for the latest of each family, or a name
// typed in; '' is Opus.
import { api } from './api';

export const CLAUDE_MODELS = [
  { id: 'opus', label: 'Opus' },
  { id: 'fable', label: 'Fable' },
  { id: 'sonnet', label: 'Sonnet' },
  { id: 'haiku', label: 'Haiku' },
] as const;
export const MODEL_OTHER = 'other';

// modelChoice is the select's value for a saved model: one of CLAUDE_MODELS, or MODEL_OTHER for a typed-in one.
export function modelChoice(model: string): string {
  const m = model.trim().toLowerCase();
  if (m === '') return 'opus';
  return CLAUDE_MODELS.some((x) => x.id === m) ? m : MODEL_OTHER;
}

// modelToSave is what to save for a choice: '' for Opus (the default), the alias for the others.
export const modelToSave = (choice: string): string => (choice === 'opus' ? '' : choice);

// The user's MCP servers that Claude Code knows (names only), and which are allowed in meetings.
export interface ClaudeMCP { servers: { name: string; on: boolean }[]; allowed: string[]; found: boolean }
const fill = (m: Partial<ClaudeMCP>): ClaudeMCP => ({ servers: m.servers ?? [], allowed: m.allowed ?? [], found: !!m.found });
export const getClaudeMCP = () => api<ClaudeMCP>('/api/voice/claude/mcp').then(fill);
export const putClaudeMCP = (allowed: string[]) => api<ClaudeMCP>('/api/voice/claude/mcp', { method: 'PUT', body: { allowed } }).then(fill);

// toggled is the allowed list with name ticked (on) or not; names Claude Code no longer has are kept.
export function toggled(m: ClaudeMCP, name: string, on: boolean): string[] {
  const rest = m.allowed.filter((n) => n !== name);
  return on ? [...rest, name] : rest;
}

// Which MCP servers Claude may use outside meetings (PROTOCOL 49.17, config voice.claude.mcpAsk): none (the
// default), the ones ticked for meetings, or all that Claude Code has. Claude answers without asking, so the
// warning stays in view while servers are on.
export type MCPAsk = '' | 'ticked' | 'all';
export const MCP_ASK: { id: MCPAsk; label: string }[] = [
  { id: '', label: 'None' },
  { id: 'ticked', label: 'The ones ticked below' },
  { id: 'all', label: 'All of them' },
];
export const mcpAskOf = (v: unknown): MCPAsk => (v === 'ticked' || v === 'all' ? v : '');
export const mcpAskBody = (a: MCPAsk) => ({ claude: { mcpAsk: a } });

// mcpAskHint: the line under the choice; place is where Claude Code runs ("on this PC", "in WSL (Ubuntu)").
export function mcpAskHint(a: MCPAsk, place: string): string {
  if (a === 'all') return `When you ask Claude outside a meeting, it can use every MCP server Claude Code has ${place}.`;
  if (a === 'ticked') return 'When you ask Claude outside a meeting, it can use the servers ticked below.';
  return 'When you ask Claude outside a meeting, it uses no MCP servers.';
}
export const MCP_ASK_WARN = 'Claude answers without asking you first, so it can do anything these servers can: read your mail and documents, and change things where a server can. A web page it reads could steer it too.';

// mcpAskSaved: the toast after a change.
export const mcpAskSaved = (a: MCPAsk) =>
  a === 'all' ? 'Claude can use all MCP servers outside meetings' : a === 'ticked' ? 'Claude can use the ticked MCP servers outside meetings' : 'Claude uses no MCP servers outside meetings';
