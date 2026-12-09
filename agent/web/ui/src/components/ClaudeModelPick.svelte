<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // A Claude model picker for one use (PROTOCOL 49.20): the aliases with this use's default marked, or a model name
  // typed in (saved when the field is left; the agent refuses what isn't a model name). The default is saved as ''.
  import { MODEL_OTHER } from '../lib/claudeagent';
  import { modelSave, pickerOf } from '../lib/voicekey';

  let { saved, def, label, disabled = false, onsave }: {
    saved: string; def: string; label: string; disabled?: boolean; onsave: (model: string) => Promise<unknown> | void;
  } = $props();

  let other = $state(false);
  const p = $derived(pickerOf(saved, def));
  const sel = $derived(other ? MODEL_OTHER : p.value);

  function pick(e: Event) {
    const c = (e.currentTarget as HTMLSelectElement).value;
    other = c === MODEL_OTHER;
    if (!other) Promise.resolve(onsave(modelSave(c, def))).catch(() => {});
  }
  async function typed(e: Event) {
    const el = e.currentTarget as HTMLInputElement, m = el.value.trim();
    if (!m || m === saved) return;
    try { await onsave(m); other = false; } catch { el.value = p.value === MODEL_OTHER ? saved : ''; }
  }
</script>

<select class="input field" aria-label={label} value={sel} {disabled} onchange={pick}>
  {#each p.options as o (o.id)}<option value={o.id}>{o.label}</option>{/each}
</select>
{#if sel === MODEL_OTHER}
  <input class="input field" value={p.value === MODEL_OTHER ? saved : ''} placeholder="claude-sonnet-4-5" maxlength="64" spellcheck="false"
    aria-label="{label}: model name" {disabled} onchange={typed} />
{/if}
