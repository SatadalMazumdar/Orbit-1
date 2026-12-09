<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // One connect request (docs/EXTENSIONS.md 4): who asks, what for — each asked permission a switch, all on — and
  // Allow / Deny. At the top of Settings → Extensions; the island's Review opens it there.
  import Icon from './Icon.svelte';
  import ExtIcon from './ExtIcon.svelte';
  import { knownPerms, permInfo, type ExtPending } from '../lib/extensions';
  import { answer } from '../lib/extensions.svelte';

  let { req }: { req: ExtPending } = $props();
  const m = $derived(req.manifest);
  const perms = $derived(knownPerms(m.permissions));
  let off = $state<string[]>([]), busy = $state(false);

  async function go(allow: boolean) {
    if (busy) return;
    busy = true;
    await answer(req.request, allow, allow ? perms.filter((p) => !off.includes(p)) : undefined);
    busy = false;
  }
</script>

<div class="rq">
  <div class="who">
    <ExtIcon icon={m.icon} size={36} />
    <div class="grow">
      <b class="nm">{m.name} <small>wants to connect to Orbit</small></b>
      <small>{[m.version && `v${m.version}`, m.author && `by ${m.author}`, m.id].filter(Boolean).join(' · ')}</small>
    </div>
  </div>
  {#if m.description}<p class="desc">{m.description}</p>{/if}
  {#if perms.length}
    <ul class="perms" aria-label="Permissions it asks for">
      {#each perms as p (p)}
        {@const info = permInfo(p)}
        {@const on = !off.includes(p)}
        <li>
          <Icon name={info.icon} size={16} />
          <span class="grow"><b>{info.label}</b><small>{info.text}</small></span>
          <button type="button" class="switch" role="switch" aria-checked={on} aria-label={info.label} disabled={busy}
            onclick={() => (off = on ? [...off, p] : off.filter((x) => x !== p))}></button>
        </li>
      {/each}
    </ul>
  {:else}
    <p class="hint">It asks for no permissions: it can only see whether it’s switched on.</p>
  {/if}
  <p class="hint">Only allow apps you trust. You can change this any time here.</p>
  <div class="bt">
    <button type="button" class="btn sm press" disabled={busy} onclick={() => go(false)}>Deny</button>
    <button type="button" class="btn sm primary press" disabled={busy} onclick={() => go(true)}>{#if busy}<span class="spin"></span>{/if}Allow</button>
  </div>
</div>

<style>
  .rq { display: grid; gap: 10px; padding: 14px; }
  .who { display: flex; align-items: center; gap: 12px; }
  .grow { flex: 1; min-width: 0; display: grid; }
  .nm { font-weight: 600; font-size: 14px; }
  .nm small { font-weight: 400; color: var(--muted); }
  .grow > small { color: var(--muted); font-size: var(--fs-meta); overflow-wrap: anywhere; }
  .desc { font-size: 13px; color: var(--muted); }
  .hint { font-size: var(--fs-meta); color: var(--muted); }
  .perms { list-style: none; padding: 0; display: grid; gap: 2px; border-radius: 12px; background: var(--raised); }
  .perms li { display: flex; align-items: center; gap: 10px; padding: 9px 12px; color: var(--muted); }
  .perms li + li { border-top: 1px solid var(--line); }
  .perms b { font-weight: 500; font-size: 13px; color: var(--text); }
  .perms small { font-size: var(--fs-meta); color: var(--muted); line-height: 1.35; }
  .bt { display: flex; justify-content: flex-end; gap: 6px; }
</style>
