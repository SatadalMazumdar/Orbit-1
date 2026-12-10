<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // First-run setup (docs/ONBOARDING.md 1): two pages. "Set up this PC": "Is this your home network?", only the
  // permissions this OS is missing, only what failed (with its Fix), and "Away from home (optional)" folded.
  // "Add your phone": the QR; once a phone pairs, "✓ <phone> is connected", the connection check runs by itself and
  // speaks only about a failure; then Learn Orbit (the drill) or Open Orbit. Nothing blocks: Continue is always on,
  // Later closes setup at any time. Checks run again every 3 s while page 1 waits on something, and when the window
  // comes back (from System Settings).
  import { onMount, untrack } from 'svelte';
  import { fade, fly } from 'svelte/transition';
  import Icon from '../Icon.svelte';
  import PairCode from '../PairCode.svelte';
  import CheckRow from './CheckRow.svelte';
  import FirstPerms from './FirstPerms.svelte';
  import { isPhone } from '../../lib/devices';
  import { ASK_WHY, AWAY_HOW, askLine } from '../../lib/homefirst';
  import { loadAway } from '../../lib/away.svelte';
  import { loadPaired } from '../../lib/paired.svelte';
  import { KG, save } from '../../lib/prefs';
  import { host, session } from '../../lib/session.svelte';
  import { devices, loadDevices, openUrl } from '../../lib/store.svelte';
  import { closeSheet, openDrill, reduced, setOnboarded, ui } from '../../lib/ui.svelte';
  import {
    PAGES, PAGE_TITLE, awayRows, getSetup, homeLine, homeQuestion, mergeChecks, newPhone, pageOnePoll, pageOneRows, runFix, runTest,
    testFailures, testRow, type Check, type SetupInfo, type TestResult,
  } from '../../lib/setup';

  let { info = null }: { info?: SetupInfo | null } = $props();

  // openSheet('onboarding', 'phone') starts on "Add your phone" (Shared mouse and keyboard's "Add a phone")
  let i = $state(ui.sheetArg === 'phone' ? 1 : 0), dir = $state(1);
  let checks = $state<Check[] | null>(null), loadErr = $state(''), awayOnHere = $state<boolean | null>(null);
  let fixing = $state<Record<string, boolean>>({}), fixErr = $state<Record<string, string>>({});
  let results = $state<TestResult[] | null>(null), testing = $state(false), testErr = $state('');
  let paired = $state(''), awayOpen = $state(false), missing = $state(0);
  const page = $derived(PAGES[i]);
  const q = $derived(homeQuestion(checks));
  const home = $derived(homeLine(checks));
  const lan = $derived(checks?.find((c) => c.id === 'lan') || null);
  const rows = $derived(pageOneRows(checks));
  const ts = $derived(awayRows(checks));
  const fails = $derived(testFailures(results).filter((r) => r.name === paired)); // about the phone just paired only
  const ms = (n: number) => (reduced() ? 0 : n);

  // the agent's first answer (Onboarding fetched it)
  $effect(() => { if (info && !checks) { checks = info.checks; awayOnHere = info.away ?? null; } });

  let inflight: Promise<void> | null = null;
  function refresh(): Promise<void> {
    if (inflight) return inflight;
    inflight = (async () => {
      try {
        const r = await getSetup();
        if (r) { checks = r.checks; awayOnHere = r.away ?? null; loadErr = ''; }
      } catch (e) { loadErr = (e as Error).message; }
      inflight = null;
    })();
    return inflight;
  }

  async function fix(c: Check, f = c.fix) {
    if (!f || fixing[c.id]) return;
    fixing[c.id] = true;
    delete fixErr[c.id];
    const r = await runFix(f.id);
    if (r.ok) { if (r.checks?.length) checks = mergeChecks(checks, r.checks); if (c.id === 'lan') loadAway(); }
    else fixErr[c.id] = r.error || 'That didn’t work';
    fixing[c.id] = false;
  }

  async function test() {
    if (testing) return;
    testing = true;
    testErr = '';
    try { results = await runTest(); } catch (e) { testErr = (e as Error).message; }
    testing = false;
  }

  function go(to: number) {
    if (to < 0 || to >= PAGES.length || to === i) return;
    dir = to > i ? 1 : -1;
    i = to;
  }

  // page 1 checks again on entering and every 3 s while something on it waits
  $effect(() => { if (page === 'pc') untrack(() => refresh()); });
  $effect(() => {
    if (page !== 'pc' || !pageOnePoll(checks)) return;
    const t = setInterval(() => { if (document.visibilityState === 'visible') refresh(); }, 3000);
    return () => clearInterval(t);
  });

  // page 2: a newly paired phone (PairCode, the paired list, the devices store) → "✓ <name> is connected" and the
  // connection check, by itself
  let before: Set<string> | null = null, beforeDev: Set<string> | null = null;
  const phoneIds = () => new Set(devices().filter((d) => isPhone(d) && d.source === 'report').map((d) => d.id));
  function gotPhone(name: string) {
    if (paired) return;
    paired = name;
    loadDevices(true);
    setTimeout(test, ms(1500) || 300); // give the phone a moment to report in
  }
  $effect(() => {
    if (page !== 'phone') return;
    let stop = false;
    untrack(() => {
      beforeDev = phoneIds();
      loadPaired().then((l) => { if (!stop) before = new Set(l.map((p) => p.id)); });
    });
    const t = setInterval(async () => {
      if (!before || paired) return;
      const p = newPhone(before, await loadPaired());
      if (p && !stop) gotPhone(p.name);
    }, 3000);
    return () => { stop = true; clearInterval(t); };
  });
  $effect(() => {
    if (page !== 'phone' || !beforeDev || paired) return;
    const d = devices().find((x) => isPhone(x) && x.source === 'report' && !beforeDev!.has(x.id));
    if (d) gotPhone(d.name || 'Your phone');
  });

  onMount(() => {
    const back = () => { if (document.visibilityState === 'visible' && page === 'pc') refresh(); };
    addEventListener('focus', back);
    document.addEventListener('visibilitychange', back);
    return () => { removeEventListener('focus', back); document.removeEventListener('visibilitychange', back); };
  });

  // this version's notes count as seen: What's new is for updates, not the first run
  function done() { setOnboarded(); save(KG.seenVersion, session.boot?.version || ''); }
  function finish() { done(); closeSheet(); }
  function learn() { done(); openDrill(); }
  const DETAILS = 'https://github.com/pyANSH/Orbit/blob/main/docs/TRANSPARENCY.md';
  const failHint = (r: TestResult) => (r.via === 'lan' || !r.ip.startsWith('100.') ? 'Check that the phone is on the same Wi-Fi with Orbit open.' : 'Check that Orbit is open on the phone.');
</script>

<div class="ob" role="dialog" aria-modal="true" aria-label="Set up Orbit">
  <div class="dots" aria-label={`Page ${i + 1} of ${PAGES.length}: ${PAGE_TITLE[page]}`}>
    {#each PAGES as p, k (p)}<i class:on={k <= i} class:cur={k === i}></i>{/each}
  </div>
  {#key i}
    <div class="pane" in:fly={{ x: 30 * dir, duration: ms(300), delay: ms(120) }} out:fade={{ duration: ms(100) }}>
      {#if page === 'pc'}
        <h1>{PAGE_TITLE.pc}</h1>
        <p class="muted">A minute here, then your phone.</p>
        <div class="card list" aria-live="polite">
          {#if checks === null}
            <CheckRow state={loadErr ? 'unknown' : 'checking'} title={loadErr ? 'Couldn’t check' : 'Checking…'} detail={loadErr} />
          {:else if q}
            <div class="ask" id="setup-home">
              <span class="ai"><Icon name="wifi" size={18} /></span>
              <span class="grow"><b>{askLine({ name: q.network || '', wired: !!q.wired })}</b><small>{ASK_WHY}</small>
                {#if fixErr.lan}<small class="err" role="alert">{fixErr.lan}</small>{/if}</span>
              <span class="yn">
                <button type="button" class="btn sm primary press" disabled={fixing.lan} onclick={() => fix(q, q.fix)}>{#if fixing.lan}<span class="spin"></span>{/if}Yes</button>
                <button type="button" class="btn sm press" disabled={fixing.lan} onclick={() => fix(q, q.no)}>Not here</button>
              </span>
            </div>
          {:else if home}
            <CheckRow state="ok" title="Home network" detail={home.network ? `${home.network} · your phone and other PCs connect here` : 'Your phone and other PCs connect here'} />
          {:else if lan && !lan.optional && !lan.fix}
            <CheckRow state="unknown" title="Home network" detail={lan.detail} />
          {/if}
          {#each rows as c (c.id)}
            <CheckRow state={c.state} title={c.title} detail={c.detail} fix={c.fix?.label} busy={fixing[c.id]} error={fixErr[c.id]} onfix={() => fix(c)} />
          {/each}
          {#if checks && !q && !home && !(lan && !lan.optional && !lan.fix) && !rows.length && !missing}
            <CheckRow state="ok" title={`${host.Here} is ready`} />
          {/if}
        </div>
        <FirstPerms missingOnly bind:missing />
        <div class="away card">
          {#if awayOnHere}
            <div class="arow" id="setup-away"><Icon name="globe" size={16} /><span class="at">Away from home: on</span></div>
          {:else}
            <button type="button" class="arow press" id="setup-away" aria-expanded={awayOpen} onclick={() => (awayOpen = !awayOpen)}>
              <Icon name="globe" size={16} /><span class="at">Away from home<span class="opt">optional</span></span>
              <Icon name={awayOpen ? 'chevron_up' : 'chevron_down'} size={15} />
            </button>
            {#if awayOpen}
              <div class="ahow">
                <p>Orbit works on your home network as it is. To reach your devices from anywhere, and to get left-behind alerts and agent machines, add Tailscale (free).</p>
                <p>{AWAY_HOW}</p>
              </div>
              {#each ts.filter((c) => c.state !== 'ok' && c.fix) as c (c.id)}
                <CheckRow state="unknown" title={c.title} detail={c.detail} fix={c.fix?.label} busy={fixing[c.id]} error={fixErr[c.id]} onfix={() => fix(c)} />
              {/each}
            {/if}
          {/if}
        </div>
        <p class="privacy">Your data stays on your own devices. Nothing is sent to us. <button type="button" class="link" onclick={() => openUrl(DETAILS)}>Details</button></p>
      {:else}
        <h1>{PAGE_TITLE.phone}</h1>
        {#if paired}
          <div class="paired" id="setup-paired">
            <span class="done"><Icon name="check" size={30} stroke={3} /></span>
            <p><b>{paired}</b> is connected</p>
            {#if fails.length}
              <div class="card list" aria-live="polite">
                {#each fails as r ((r.id || r.ip) + r.name)}
                  {@const t = testRow(r)}
                  <CheckRow state="bad" title={t.title} detail={`${t.detail}. ${failHint(r)}`} fix="Try again" busy={testing} onfix={test} />
                {/each}
              </div>
            {:else if testErr}<p class="err">{testErr}</p>{/if}
          </div>
        {:else}
          <p class="muted">No Orbit on your phone yet? Android: Google Play. iPhone: TestFlight or the Releases page.</p>
          <div class="card"><PairCode auto onpaired={gotPhone} /></div>
        {/if}
        <div class="end">
          <button type="button" class="btn primary wide press" id="setup-learn" onclick={learn}><Icon name="play" size={16} />Learn Orbit</button>
          <button type="button" class="btn wide press" onclick={finish}>Open Orbit</button>
        </div>
      {/if}
    </div>
  {/key}
  <nav class="bar">
    {#if page === 'phone'}
      <button type="button" class="btn ghost press" onclick={() => go(0)}><Icon name="chevron_left" size={16} />Back</button>
    {/if}
    <span class="sp"></span>
    <button type="button" class="btn ghost press" onclick={finish}>Later</button>
    {#if page === 'pc'}
      <button type="button" class="btn primary press" id="setup-continue" onclick={() => go(1)}>Continue<Icon name="arrow_right" size={16} /></button>
    {/if}
  </nav>
</div>

<style>
  .ob {
    position: fixed; inset: 0; z-index: 50; background: var(--bg); display: grid; grid-template-rows: 1fr auto; justify-items: center;
    padding: 40px 16px 14px; overflow-y: auto; view-transition-name: vt-sheet;
  }
  .dots { position: absolute; top: 18px; left: 0; right: 0; display: flex; justify-content: center; gap: 6px; }
  .dots i { width: 6px; height: 6px; border-radius: 3px; background: var(--line); transition: width var(--dur-smooth) var(--ease-smooth), background-color var(--dur-smooth); }
  .dots i.on { background: color-mix(in srgb, var(--live) 45%, var(--line)); }
  .dots i.cur { background: var(--live); width: 18px; }
  .pane { grid-row: 1; grid-column: 1; align-self: center; width: min(460px, 100%); display: grid; justify-items: center; gap: 12px; text-align: center; padding: 4px 0 12px; }
  h1 { font-size: 22px; font-weight: 600; letter-spacing: -.01em; }
  .muted { font-size: 14px; line-height: 1.5; max-width: 46ch; color: var(--muted); }
  .card { width: 100%; border-radius: var(--r-card); background: var(--surface); }
  .list { overflow: hidden; }
  .ask { display: flex; align-items: center; gap: 12px; padding: 12px 14px; text-align: left; flex-wrap: wrap; }
  .ask + :global(.cr) { border-top: 1px solid var(--line); }
  .ai { display: grid; place-items: center; width: 32px; height: 32px; border-radius: 10px; background: color-mix(in srgb, var(--live) 16%, var(--raised)); color: var(--live); flex: none; }
  .grow { flex: 1; min-width: 0; display: grid; gap: 2px; }
  .grow small { color: var(--muted); font-size: var(--fs-meta); line-height: 1.4; }
  .grow small.err { color: var(--bad); }
  .yn { display: flex; gap: 6px; margin-left: auto; }
  .away { text-align: left; overflow: hidden; }
  .arow { all: unset; box-sizing: border-box; width: 100%; display: flex; align-items: center; gap: 10px; padding: 11px 14px; cursor: default; color: var(--text); }
  button.arow { cursor: pointer; }
  button.arow:hover { background: var(--raised-hover); }
  button.arow:focus-visible { outline: 2px solid var(--live); outline-offset: -2px; }
  .arow > :global(.icon) { color: var(--muted); flex: none; }
  .at { flex: 1; display: flex; align-items: center; gap: 8px; }
  .opt { font-size: 11px; font-weight: 500; padding: 1px 7px; border-radius: 999px; background: var(--raised); color: var(--muted); }
  .ahow { padding: 0 14px 10px 40px; display: grid; gap: 6px; font-size: var(--fs-meta); color: var(--muted); line-height: 1.45; }
  .away :global(.cr) { border-top: 1px solid var(--line); }
  .privacy { font-size: 12.5px; line-height: 1.5; color: var(--muted); }
  .link { all: unset; cursor: pointer; color: var(--live); text-decoration: underline; }
  .link:focus-visible { outline: 2px solid var(--live); outline-offset: 2px; border-radius: 2px; }
  .paired { display: grid; justify-items: center; gap: 10px; width: 100%; }
  .done { display: grid; place-items: center; width: 64px; height: 64px; border-radius: 50%; background: var(--live); color: var(--accent-text); animation: pop var(--dur-bouncy) var(--ease-bouncy); }
  .end { width: 100%; display: grid; gap: 8px; margin-top: 4px; }
  .err { color: var(--bad); font-size: var(--fs-meta); }
  .bar { grid-row: 2; width: min(460px, 100%); display: flex; align-items: center; gap: 6px; padding-top: 8px; }
  .sp { flex: 1; }
  @keyframes pop { from { transform: scale(.3); opacity: 0; } }
</style>
