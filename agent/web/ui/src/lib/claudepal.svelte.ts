// SPDX-License-Identifier: GPL-3.0-or-later
// The Ask Claude rows of the command palette and Quick search (PROTOCOL 49.16, lib/claudekeys.ts claudeRows): what
// they need of GET /api/voice (the language, where Claude Code runs, whether WSL is there), read when the palette
// opens, and what each row runs. The shortcut actions show their outcome on the island; the rest toast here.
import { api } from './api';
import { claudeRows, runClaudeKey, type ClaudeRow } from './claudekeys';
import { featureIds } from './features';
import { getChat, stopChat } from './claudechat';
import { whereBody, wslOf } from './claudewhere';
import { host } from './session.svelte';
import { toast } from './ui.svelte';

const st = $state<{ lang: '' | 'en' | 'hi-en'; where: '' | 'wsl' | null; wsl: boolean }>({ lang: '', where: null, wsl: false });

// loadClaudePal reads what the rows need (nothing where Ask Claude isn't, lib/shared/features.json: there are none).
export async function loadClaudePal() {
  if (!featureIds(host.os).has('claude')) return;
  try {
    const v = await api<any>('/api/voice', { timeout: 6000 });
    st.lang = v?.language === 'hi-en' ? 'hi-en' : 'en';
    st.where = v?.claude?.where === 'wsl' ? 'wsl' : '';
    st.wsl = wslOf(v?.claude?.wsl).available;
  } catch { /* an older agent, or none: the rows say less */ }
}

// copyResume copies the line that continues the running conversation in a terminal.
async function copyResume() {
  const v = await getChat();
  if (!v.resume) throw new Error('There’s no conversation to continue yet.');
  try { await navigator.clipboard.writeText(v.resume); } catch { throw new Error('Couldn’t copy. Open the chat and copy it there.'); }
  toast('Command copied');
}

function run(r: ClaudeRow): Promise<unknown> {
  switch (r.act) {
    case 'key': // the island says what happened, or why not
      return runClaudeKey(r.action!).then(() => { if (r.action === 'claudeLang') loadClaudePal(); }, () => {});
    case 'stop': return stopChat();
    case 'copy': return copyResume();
    case 'where':
      return api('/api/voice', { method: 'PUT', body: whereBody(r.to ?? '') }).then(() => {
        st.where = r.to ?? '';
        toast(r.to === 'wsl' ? 'Claude Code runs in WSL' : `Claude Code runs on ${host.here}`);
      });
  }
}

// claudePalRows: the rows as the palette lists settings-like items.
export function claudePalRows(): { label: string; icon: string; words: string; run: () => unknown }[] {
  return claudeRows({ os: host.os, lang: st.lang, where: st.where, wsl: st.wsl, here: host.here })
    .map((r) => ({ label: r.label, icon: r.icon, words: r.words, run: () => run(r) }));
}
