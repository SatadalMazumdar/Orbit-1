// SPDX-License-Identifier: GPL-3.0-or-later
// Dev mock of what the control screen knows about agents (PROTOCOL 55.3) for `npm run dev`: the "agents", "film" and
// "try" members of GET /api/app/control, and dev-only endpoints to show every state on the screen:
//   POST /api/mock/agents {n?, states?, film?, hush?, dnd?}
//        n sessions (0 to 40) in the given states, in turn: working | progress (working, with a plan) | turn (waits
//        for an answer or permission) | caution (stopped before it finished) | done | idle. Without states: a mix.
//        film: something is full screen; hush: why agents are quiet ('', quiet, paused, gaming, off); dnd.
//   POST /api/mock/alert {level}   raise a level now: done (a working one finishes), turn (one starts to wait),
//        caution (one stops on an error), urgent (one calls you: its card says so; the phone call is /api/demo/ring)
// Never built.
type State = 'working' | 'progress' | 'turn' | 'caution' | 'done' | 'idle';
type Session = {
  id: string; agent: string; project: string; state: string; detail: string; source: string; started: string; updated: string; since: string;
  step?: string; progress?: { done: number; total: number }; muted?: boolean; also?: string[];
};

const AGENTS = [
  ['Claude Code', 'orbit'], ['Codex', 'api'], ['Claude Code', 'site'], ['Gemini CLI', 'notes'], ['Cursor', 'billing'], ['Claude Code', 'infra'],
  ['Codex', 'mobile'], ['OpenCode', 'docs'], ['Copilot', 'search'], ['Claude Code', 'design-system'], ['Codex', 'payments'], ['Claude Code', 'ml-pipeline'],
];
const STEPS = ['Edit · src/lib/controlagents.ts', 'Bash · npm run test -- header', 'Read · docs/PROTOCOL.md', 'Grep · useSession', 'Bash · go test ./internal/server/', 'Write · migrations/0042_users.sql'];
const ASKS = ['Bash: rm -rf dist && npm run build', 'Can I push to main?', 'Edit: package.json', 'Which branch should I release from?'];
const DONE = ['Fixed the flaky login test.', 'All 312 tests pass.', 'Refactored the importer; docs updated.', 'Opened PR #418.'];
const MIX: State[] = ['turn', 'progress', 'done', 'working', 'caution', 'working', 'idle', 'done', 'progress', 'working', 'done', 'idle'];

export function controlAgentsMock() {
  const ago = (s: number) => new Date(Date.now() - s * 1000).toISOString();
  let sessions: Session[] = [];
  let film = false, hush = '', dnd = false;

  function make(i: number, st: State): Session {
    const [agent, project] = AGENTS[i % AGENTS.length];
    const started = 600 + i * 431, since = st === 'turn' ? 60 + i * 97 : 30 + i * 211;
    const base: Session = { id: `orbit-mcp:mock${i}`, agent, project: i < AGENTS.length ? project : `${project}-${Math.floor(i / AGENTS.length) + 1}`, state: 'working', detail: '', source: 'hook',
      started: ago(started), updated: ago(Math.min(since, 20)), since: ago(since), step: STEPS[i % STEPS.length] };
    switch (st) {
      case 'progress': return { ...base, progress: { done: 2 + (i % 4), total: 7 } };
      case 'turn': return { ...base, state: 'needs', detail: ASKS[i % ASKS.length], step: '' };
      case 'caution': return { ...base, state: 'done', detail: 'Stopped: 3 tests failed in auth.spec.ts' };
      case 'done': return { ...base, state: 'done', detail: DONE[i % DONE.length], since: ago(240 + i * 300) };
      case 'idle': return { ...base, state: 'idle', step: '' };
      default: return base;
    }
  }
  function set(n: number, states?: State[]) {
    sessions = Array.from({ length: Math.max(0, Math.min(40, n)) }, (_, i) => make(i, (states?.length ? states[i % states.length] : MIX[i % MIX.length])));
  }
  set(3, ['turn', 'progress', 'done']);

  function raise(level: string) {
    const now = new Date().toISOString();
    const pick = (f: (s: Session) => boolean) => sessions.find(f) || sessions[0];
    if (!sessions.length) set(1, ['working']);
    if (level === 'done') { const s = pick((x) => x.state === 'working'); Object.assign(s, { state: 'done', detail: 'Finished: all checks pass.', since: now, updated: now, progress: undefined }); }
    if (level === 'turn') { const s = pick((x) => x.state === 'working'); Object.assign(s, { state: 'needs', detail: 'Bash: npm publish --tag next', since: now, updated: now, step: '' }); }
    if (level === 'caution') { const s = pick((x) => x.state === 'working'); Object.assign(s, { state: 'done', detail: 'Stopped: the build failed (exit code 2)', since: now, updated: now }); }
  }

  return {
    // view: what GET /api/app/control adds
    view: () => ({ agents: { sessions, hush, dnd }, film }),
    // calling: the session that calls you (POST /api/mock/alert urgent), for the agent mock's message
    handle(p: string, m: string, b: any): unknown {
      if (p === '/api/mock/agents' && m === 'POST') {
        const states = Array.isArray(b?.states) ? b.states.filter((x: unknown) => typeof x === 'string') as State[] : undefined;
        if (typeof b?.n === 'number' || states) set(typeof b?.n === 'number' ? b.n : states!.length, states);
        if (typeof b?.film === 'boolean') film = b.film;
        if (typeof b?.hush === 'string') hush = b.hush;
        if (typeof b?.dnd === 'boolean') dnd = b.dnd;
        return { ok: true, n: sessions.length };
      }
      if (p === '/api/mock/alert' && m === 'POST') { raise(String(b?.level || 'done')); return { ok: true, session: sessions[0]?.id }; }
      return undefined;
    },
    first: () => sessions.find((s) => s.state === 'working') || sessions[0],
  };
}
