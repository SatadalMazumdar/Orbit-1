<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Recorded meetings without notes, in Settings → Voice commands → Recording (PROTOCOL 49.9, lib/meetnotes.ts): each
  // with Write notes. Above them, what is being read after a meeting (what the reader skipped, or a recording read
  // again) with its progress and Write notes now (Stop for Read again), and below them the recordings whose sound is
  // still there, with Read again from the sound. Shows nothing when there are none (or the agent is older).
  import { onDestroy, onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { getMeetLists, noNotesHint, notesNow, readAgain, readingAll, readingHint, writeNotes, type NoNotes, type Reading, type Sound } from '../lib/meetnotes';
  import { toast } from '../lib/ui.svelte';

  let list = $state<NoNotes[]>([]);
  let reading = $state<Reading[]>([]);
  let sound = $state<Sound[]>([]);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let gone = false;

  const busy = $derived(new Set(reading.filter((r) => !r.ended).map((r) => r.id)));
  const all = $derived(readingAll(reading)); // several read side by side: one line for them all
  const heard = $derived(new Set(sound.map((s) => s.id)));
  const noted = $derived(new Set(list.map((m) => m.id)));

  // load reads the lists, and again in a few seconds while notes are being written or a meeting is being read.
  async function load() {
    clearTimeout(timer);
    try { ({ noNotes: list, reading, sound } = await getMeetLists()); } catch { list = []; reading = []; sound = []; }
    if (!gone && (list.some((m) => m.writing) || reading.some((r) => !r.ended))) timer = setTimeout(load, 3000);
  }

  async function act(f: () => Promise<unknown>, done: string) {
    try {
      await f();
      toast(done);
    } catch (e) { toast((e as Error).message, { error: true }); }
    load();
  }

  const write = (m: NoNotes) => act(() => writeNotes(m.id), 'Claude is writing the meeting’s notes');
  const again = (id: string) => act(() => readAgain(id), 'Reading the meeting again: the transcript is replaced when it’s done');
  const now = (r: Reading) => act(() => notesNow(r.id), r.again ? 'Stopped: the transcript is as it was' : 'The notes are written from what is read');

  const when = (start: string, id: string) => {
    const d = new Date(start);
    return isNaN(d.getTime()) ? id : `${d.toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })} ${d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })}`;
  };
  const named = (m: { call: string; start: string; id: string }) => `${m.call ? `${m.call} call` : 'Meeting'}, ${when(m.start, m.id)}`;
  // nameOf is a meeting being read, by what the other lists know of it (else its folder's name).
  const nameOf = (id: string) => {
    const m = list.find((x) => x.id === id) ?? sound.find((x) => x.id === id);
    return m ? named(m) : id;
  };

  onMount(load);
  onDestroy(() => { gone = true; clearTimeout(timer); });
</script>

{#if all}<div class="row"><Icon name="list_checks" /><span class="grow">{all}</span></div>{/if}
{#each reading as r (r.id)}
  <div class="row"><Icon name={r.ended ? 'check' : 'list_checks'} /><span class="grow">{nameOf(r.id)}<small>{readingHint(r)}</small></span>
    {#if !r.ended}<button type="button" class="btn sm press" onclick={() => now(r)}>{r.again ? 'Stop' : 'Write notes now'}</button>{/if}</div>
{/each}
{#each list.filter((m) => !busy.has(m.id)) as m (m.id)}
  <div class="row"><Icon name="note" /><span class="grow">{named(m)}<small>{noNotesHint(m)}</small></span>
    {#if heard.has(m.id)}<button type="button" class="btn sm press" disabled={m.writing} onclick={() => again(m.id)}>Read again from the sound</button>{/if}
    <button type="button" class="btn sm press" disabled={m.writing} onclick={() => write(m)}>Write notes</button></div>
{/each}
{#each sound.filter((s) => !busy.has(s.id) && !noted.has(s.id)) as s (s.id)}
  <div class="row"><Icon name="mic" /><span class="grow">{named(s)}<small>{s.notes ? 'Sound kept: read it again for a new transcript and notes' : 'Sound kept: read it again for a new transcript'}</small></span>
    <button type="button" class="btn sm press" onclick={() => again(s.id)}>Read again from the sound</button></div>
{/each}
