<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Developer (docs/PROTOCOL.md 28): the Downloads watch. This PC's dashboard only.
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { master, onPage } from '../lib/features.svelte'; // on its feature's page, the page's top switch is this row's
  import { getDevFlow, putDevFlow, type DevFlowSettings } from '../lib/devflow.svelte';
  import { toast } from '../lib/ui.svelte';

  let st = $state<DevFlowSettings | null>(null), busy = $state(false);
  onMount(() => { getDevFlow().then((v) => (st = v)).catch(() => {}); });

  const flip = () => st && save({ watchDownloads: !st.watchDownloads }, st.watchDownloads ? 'Download alerts off' : 'Download alerts on');
  master('downloads', () => st && { on: st.watchDownloads, disabled: busy, flip, line: watchLine });

  async function save(patch: Partial<DevFlowSettings>, msg: string) {
    busy = true;
    try { st = await putDevFlow(patch); toast(msg); } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; }
  }
</script>

{#snippet watchLine()}<small>Watches your Downloads folder for downloads that take 30 seconds or more.</small>{/snippet}

{#if st && !onPage('downloads')}
  <h3 class="label" id="s-dev">Developer</h3>
  <div class="group">
    <div class="row" id="s-dev-downloads"><Icon name="upload" /><span class="grow">Tell my phones when a download finishes{@render watchLine()}</span>
      <button type="button" class="switch" role="switch" aria-checked={st.watchDownloads} aria-label="Tell my phones when a download finishes" disabled={busy}
        onclick={flip}></button></div>
  </div>
{/if}

<style>
  .label { padding: 14px 4px 2px; scroll-margin-top: 8px; }
</style>
