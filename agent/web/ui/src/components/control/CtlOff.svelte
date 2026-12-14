<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // The control screen turns off while the PC is idle (PROTOCOL 55): black over everything, lock screen included, so
  // nothing shows on the small display while nobody is at the desk. The agent locks its session then when the app
  // lock is on. A tap wakes it; the PIN, if any, comes next.
  import { onMount } from 'svelte';
  import { WAKE_MS, controlOff, darkNow, getControl } from '../../lib/control';

  let off = $state(false), woke = $state(0), now = $state(Date.now());
  const dark = $derived(darkNow(off, woke, now));
  async function poll() {
    now = Date.now();
    try {
      const was = off;
      off = (await controlOff()).off;
      if (off && !was) getControl().catch(() => {}); // a locked session: the lock screen comes up under the dark
    } catch { /* the agent restarting: keep what was */ }
  }
  onMount(() => {
    poll();
    const i = setInterval(poll, 5000);
    return () => clearInterval(i);
  });
  function wake(e: Event) { e.preventDefault(); e.stopPropagation(); woke = now = Date.now(); setTimeout(poll, WAKE_MS + 100); }
</script>

{#if dark}
  <button type="button" class="off" tabindex="-1" aria-label="Control screen is off. Tap to wake." onpointerdown={wake} onclick={wake}></button>
{/if}

<style>
  .off { position: fixed; inset: 0; border: 0; padding: 0; z-index: 1000; background: #000; cursor: none; touch-action: none; }
</style>
