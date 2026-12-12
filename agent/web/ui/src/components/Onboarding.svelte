<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // First run, and Settings → "Run setup again": the same two pages on every platform (setup/Setup.svelte,
  // docs/ONBOARDING.md 1): "What do you want to use Orbit for?" (with this PC's checks), then "Add your phone". Linux and --demo have no OS permissions to ask
  // for, so page 1 shows only the home network question there. Until the agent answers, Setup checks by itself.
  import { onMount } from 'svelte';
  import Setup from './setup/Setup.svelte';
  import { getSetup, type SetupInfo } from '../lib/setup';

  let info = $state<SetupInfo | null>(null);
  onMount(() => {
    const ctl = new AbortController();
    getSetup(ctl.signal).then((r) => { if (r) info = r; }).catch(() => {}); // no answer (yet): Setup checks again itself
    return () => ctl.abort();
  });
</script>

<Setup {info} />
