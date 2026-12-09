<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Recorded meetings without notes, in Settings → Voice commands → Recording (PROTOCOL 49.9, lib/meetnotes.ts): each
  // with Write notes. Shows nothing when there are none (or the agent is older).
  import { onDestroy, onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { getNoNotes, noNotesHint, writeNotes, type NoNotes } from '../lib/meetnotes';
  import { toast } from '../lib/ui.svelte';

  let list = $state<NoNotes[]>([]);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let gone = false;

  // load reads the list, and again in a few seconds while notes are being written.
  async function load() {
    clearTimeout(timer);
    try { list = await getNoNotes(); } catch { list = []; }
    if (!gone && list.some((m) => m.writing)) timer = setTimeout(load, 3000);
  }

  async function write(m: NoNotes) {
    try {
      await writeNotes(m.id);
      toast('Claude is writing the meeting’s notes');
    } catch (e) { toast((e as Error).message, { error: true }); }
    load();
  }

  const when = (m: NoNotes) => {
    const d = new Date(m.start);
    return isNaN(d.getTime()) ? m.id : `${d.toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })} ${d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })}`;
  };

  onMount(load);
  onDestroy(() => { gone = true; clearTimeout(timer); });
</script>

{#each list as m (m.id)}
  <div class="row"><Icon name="note" /><span class="grow">{m.call ? `${m.call} call` : 'Meeting'}, {when(m)}<small>{noNotesHint(m)}</small></span>
    <button type="button" class="btn sm press" disabled={m.writing} onclick={() => write(m)}>Write notes</button></div>
{/each}
