<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → AI agents (docs/NOTES.md 6, PRESENCE.md, PROTOCOL.md 40 and 46): connect an agent to Orbit's MCP
  // server, agents on other machines, how agents reach you (here or away, questions, calls), when they stay quiet
  // (quiet hours, pause, gaming mode) and muted agents. The n-* ids are deep links and search anchors (lib/settings.ts).
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import QuietRows from './QuietRows.svelte';
  import RemoteAgents from './RemoteAgents.svelte'; // agents on other machines, PROTOCOL 46
  import { STEPS, URGENCIES, type Ladder, type Step } from '../lib/agentmsg.svelte';
  import { api, post } from '../lib/api';
  import { PACES, agentLink, agentSettings, answerAgentLink, calibratePresence, loadAgentLink, paceLine, presence, putAgentSettings, revokeAgentLink, type AgentSettings, type AgentSettingsPatch, type DeskPrint, type Pace, type Presence } from '../lib/agentmsg.svelte';
  import { isMuted, muteList, toggleMute } from '../lib/quiet';
  import { featureOn } from '../lib/features.svelte';
  import { loadUsage, nothingCounted, usageCells, type UsagePeriod } from '../lib/usage';
  import { host } from '../lib/session.svelte';
  import { toast } from '../lib/ui.svelte';

  // what agents may do (docs/NOTES.md 6): shown at once, put back if the save fails
  let ag = $state<AgentSettings | null>(null), agBusy = $state(false);
  onMount(() => { agentSettings().then((a) => (ag = a)).catch(() => { /* an older Orbit: no calls */ }); });
  async function setAgent(patch: AgentSettingsPatch, msg: string) {
    if (!ag || agBusy) return;
    const before = ag;
    const { gaming, ...rest } = patch;
    ag = { ...ag, ...rest, gaming: gaming ? { ...ag.gaming, ...(gaming.auto !== undefined ? { auto: gaming.auto } : {}), ...(gaming.on !== undefined ? { on: gaming.on } : {}) } : ag.gaming }; agBusy = true;
    try { ag = await putAgentSettings(patch); toast(msg); } catch (e) { ag = before; toast((e as Error).message, { error: true }); }
    finally { agBusy = false; }
  }
  // muted agents: the ones that wrote, and muted ones that never did (so they can be unmuted)
  const muteNames = $derived(ag ? muteList(ag.known, ag.muted) : []);
  function mute(name: string) {
    if (!ag) return;
    const on = isMuted(ag.muted, name);
    setAgent({ muted: toggleMute(ag.muted, name) }, on ? `${name} can reach you again` : `${name} muted`);
  }
  // Orbit's MCP server (docs/PROTOCOL.md 40): allowed once, revocable; a request waiting for Allow shows here too
  let linkBusy = $state(false);
  onMount(loadAgentLink);
  async function linkDo(f: () => Promise<void>, msg: string) {
    if (linkBusy) return;
    linkBusy = true;
    try { await f(); toast(msg); } catch (e) { toast((e as Error).message, { error: true }); } finally { linkBusy = false; }
  }
  // At my PC? (docs/PRESENCE.md): agents put things on this screen while you're here and call your phone when you're away.
  let pres = $state<Presence | null>(null), desk = $state<DeskPrint | null>(null), calBusy = $state(false);
  const loadPresence = () => presence().then((r) => { pres = r.presence; desk = Object.values(r.desk)[0] || null; }).catch(() => { /* an older Orbit */ });
  onMount(loadPresence);
  async function calibrate() {
    calBusy = true;
    try {
      const r = await calibratePresence();
      const d = Object.values(r.saved)[0];
      toast(d ? `Benchmark saved: ${Math.round(d.dbm)} dBm ±${Math.round(d.band)}` : 'Benchmark saved');
      await loadPresence();
    } catch (e) { toast((e as Error).message, { error: true }); }
    finally { calBusy = false; }
  }
  const hm = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
  // phone notifications for agents (docs/PROTOCOL.md 40): only while Phone notifications is on
  const notifsOn = $derived(featureOn('notifications'));
  // the escalation ladder (docs/NOTES.md 6): every agent's steps, and one agent's that win over them
  let ladderAgent = $state('');
  const ladderOf = (k: string): Ladder => ag?.ladder[k] || {};
  function setStep(agent: string, u: keyof Ladder, v: string) {
    if (!ag) return;
    const next = { ...ag.ladder, [agent]: { ...ladderOf(agent), [u]: v || undefined } };
    setAgent({ ladder: next }, `${agent || 'Every agent'}: ${URGENCIES.find((x) => x.id === u)?.label.toLowerCase()} ${v ? `goes ${STEPS.find((x) => x.id === v)?.label.toLowerCase()}` : 'follows every agent'}`);
  }
  const ladderNames = $derived(ag ? [...new Set([...Object.keys(ag.ladder).filter((k) => k), ...ag.known])] : []);
  // the agents' own hooks (docs/NOTES.md 5.1): the ones found here, connected only on Connect
  type Hooked = { id: string; name: string; connected: boolean };
  let hooks = $state<Hooked[]>([]), hookBusy = $state('');
  const loadHooks = () => api<{ agents: Hooked[] }>('/api/setup/agents').then((r) => (hooks = r.agents || [])).catch(() => {});
  onMount(loadHooks);
  async function connectHook(a: Hooked) {
    hookBusy = a.id;
    try {
      const r = (await post<{ results: { ok: boolean; message: string }[] }>('/api/setup/agents', { agents: [a.id] })).results[0];
      toast(r?.ok ? `${a.name} connected` : r?.message || 'Not connected', r?.ok ? {} : { error: true });
      await loadHooks();
    } catch (e) { toast((e as Error).message, { error: true }); } finally { hookBusy = ''; }
  }
  // the daily digest (docs/NOTES.md 6.1): its time, or off
  const digestOn = $derived(!!ag && ag.digestAt !== 'off');
  // what Claude cost Orbit here (PROTOCOL 49.21): today, 7 and 30 days; null while loading or on an older Orbit
  let usage = $state<UsagePeriod[] | null>(null), usageFailed = $state(false);
  onMount(() => { loadUsage().then((u) => (usage = u)).catch(() => (usageFailed = true)); });
</script>

<h3 class="label first">Connect</h3>
<div class="group">
  <div class="row" id="s-n-ai"><Icon name="sparkles" /><span class="grow">Connect an agent
    <small>Add Orbit’s MCP server to Claude Code, Codex or another agent. For Claude Code, run this in a terminal:</small>
    <small class="mono cmd">{agentLink.v.command || 'claude mcp add --scope user orbit -- orbit mcp'}</small>
    <small>The agent can then use your notes and databases, ask you questions, show alerts, leave reports and call you.</small>
    <small>Orbit asks you to allow it the first time.</small></span></div>
  <div class="row" id="s-n-link"><Icon name="lock" /><span class="grow">Orbit MCP connection<small>{agentLink.v.pending ? 'An agent on this computer wants to use Orbit: notifications, island cards, questions, calls and your notes.' : agentLink.v.connected ? `Connected${agentLink.v.addedAt ? ` since ${new Date(agentLink.v.addedAt).toLocaleDateString()}` : ''}. Revoking access cuts off every agent until you allow it again.` : 'Not connected. Orbit asks you when an agent first connects.'}</small></span>
    {#if agentLink.v.pending}
      {@const rq = agentLink.v.pending.request}
      <button type="button" class="btn sm press" disabled={linkBusy} onclick={() => linkDo(() => answerAgentLink(rq, false), 'Orbit MCP denied')}>Deny</button>
      <button type="button" class="btn sm primary press" disabled={linkBusy} onclick={() => linkDo(() => answerAgentLink(rq, true), 'Orbit MCP connected')}>Allow</button>
    {:else if agentLink.v.connected}
      <button type="button" class="btn sm press" disabled={linkBusy} onclick={() => linkDo(revokeAgentLink, 'Access revoked')}>Revoke access</button>
    {/if}</div>
  {#if hooks.length}
    <div class="row col" id="s-n-hooks"><Icon name="plug" /><span class="grow">Agent hooks
      <small>With Orbit’s hooks, an agent’s permission prompts and finished tasks reach the island and your phone. Orbit adds them to the agent’s settings file and keeps a copy of the old one.</small></span>
      <ul class="ml" aria-label="Agents found on this PC">
        {#each hooks as a (a.id)}
          <li><span class="grow">{a.name}</span>
            {#if a.connected}<small class="ok">Connected</small>
            {:else}<button type="button" class="btn sm press" disabled={!!hookBusy} onclick={() => connectHook(a)}>{hookBusy === a.id ? 'Connecting…' : 'Connect'}</button>{/if}</li>
        {/each}
      </ul></div>
  {/if}
  <RemoteAgents />
</div>

{#if ag}
  <h3 class="label">What agents can read</h3>
  <div class="group">
    <div class="row" id="s-n-read-notifs" class:off={!notifsOn}><Icon name="bell" /><span class="grow">Let AI agents read phone notifications
      <small>An agent on this PC can see your recent phone notifications: the app, who sent it, the text and the time. Ask it “Did Priya message me?”</small>
      <small>Orbit removes codes, phone numbers and other long numbers, email addresses and links first. Names stay.</small>
      {#if !notifsOn}<small>Turn on Phone notifications first.</small>{/if}</span>
      <button type="button" class="switch" role="switch" aria-checked={notifsOn && ag.readNotifications} aria-label="Let AI agents read phone notifications" disabled={agBusy || !notifsOn} onclick={() => ag && setAgent({ readNotifications: !ag.readNotifications }, ag.readNotifications ? 'Agents can’t read phone notifications' : 'Agents can read phone notifications')}></button></div>
  </div>
{/if}

<h3 class="label">How agents reach you</h3>
<div class="group">
  <div class="row" id="s-n-presence"><Icon name="phone" /><span class="grow">At my PC or away
    <small>Agents show things here while you’re at {host.here}, and call your phone when you’re away.</small>
    <small>When {host.here} is idle, Orbit compares your phone’s Wi-Fi signal and Bluetooth with a benchmark. Take it with the phone next to {host.here}.</small>
    <small>{desk ? `Benchmark: ${Math.round(desk.mean)} dBm${desk.bt ? ', Bluetooth reachable' : ''}.` : 'No benchmark yet.'}{pres ? ` Now: ${pres.atPC ? 'at the PC' : 'away'} (${pres.reason}).` : ''}</small></span>
    <button type="button" class="btn sm press" disabled={calBusy} onclick={calibrate}>{calBusy ? 'Measuring…' : desk ? 'Measure again' : 'Take benchmark'}</button></div>
  {#if ag}
    <div class="row" id="s-n-calls"><Icon name="call" /><span class="grow">Agents can call me<small>An agent can call your phones with a question, like an incoming call.</small><small>A question rings at most twice. News rings as a normal call.</small></span>
      <button type="button" class="switch" role="switch" aria-checked={ag.calls} aria-label="Agents can call me" disabled={agBusy} onclick={() => ag && setAgent({ calls: !ag.calls }, ag.calls ? 'Agents can’t call you' : 'Agents can call you')}></button></div>
    <div class="row" id="s-n-pace" class:off={!ag.calls}><Icon name="clock" /><span class="grow">How often agents may call<small>{paceLine(ag.pace)}</small>{#if !ag.calls}<small>Turn on “Agents can call me” first.</small>{/if}</span>
      <select class="input sel" aria-label="How often agents may call" value={ag.pace} disabled={agBusy || !ag.calls} onchange={(e) => { const p = (e.currentTarget as HTMLSelectElement).value as Pace; setAgent({ pace: p }, `Agents may call ${PACES.find((x) => x.id === p)?.label.toLowerCase()}`); }}>
        {#each PACES as p (p.id)}<option value={p.id}>{p.label}</option>{/each}
      </select></div>
    <div class="row" id="s-n-priority" class:off={!ag.calls}><Icon name="alert" /><span class="grow">Ring through Silent<small>Agent calls ring through Silent, Do Not Disturb and Focus. Agents call only when it can’t wait.</small>{#if !ag.calls}<small>Turn on “Agents can call me” first.</small>{/if}</span>
      <button type="button" class="switch" role="switch" aria-checked={ag.calls && ag.priority} aria-label="Ring through Silent" disabled={agBusy || !ag.calls} onclick={() => ag && setAgent({ priority: !ag.priority }, ag.priority ? 'Agent calls respect Silent' : 'Agent calls ring through Silent')}></button></div>
    <div class="row" id="s-n-bypass" class:off={!ag.calls}><Icon name="bell" /><span class="grow">Alarm mode<small>The agent can call again every 2 minutes until you answer, 5 times at most. With “Ring through Silent” on, it rings as an alarm.</small>{#if !ag.calls}<small>Turn on “Agents can call me” first.</small>{/if}</span>
      <button type="button" class="switch" role="switch" aria-checked={ag.calls && ag.bypass} aria-label="Alarm mode" disabled={agBusy || !ag.calls} onclick={() => ag && setAgent({ bypass: !ag.bypass }, ag.bypass ? 'Alarm mode off' : 'Alarm mode on')}></button></div>
    <div class="row col" id="s-n-ladder"><Icon name="bell" /><span class="grow">How far agents go
      <small>The island on {host.here} first, then a notification on your devices, then a ring. Pick the highest step for each urgency.</small>
      <small>Up to a ring is how Orbit works out of the box. Quiet time, gaming mode and muted agents still hold everything back.</small></span>
      <div class="lad">
        <label class="lad-who">For
          <select class="input sel" aria-label="Which agent" bind:value={ladderAgent}>
            <option value="">Every agent</option>
            {#each ladderNames as n (n)}<option value={n}>{n}</option>{/each}
          </select></label>
        {#each URGENCIES as u (u.id)}
          <label class="lad-row"><span>{u.label}<small>{u.what}</small></span>
            <select class="input sel" aria-label={`${u.label}: how far`} disabled={agBusy} value={ladderOf(ladderAgent)[u.id] || ''}
              onchange={(e) => setStep(ladderAgent, u.id, (e.currentTarget as HTMLSelectElement).value as Step | '')}>
              {#if ladderAgent}<option value="">Same as every agent</option>{:else}<option value="">Up to a ring (default)</option>{/if}
              {#each STEPS as s (s.id)}{#if ladderAgent || s.id !== 'ring'}<option value={s.id}>{s.label}</option>{/if}{/each}
            </select></label>
        {/each}
      </div></div>
    <div class="row" id="s-n-presence-push"><Icon name="users" /><span class="grow">Tell agents when I step away<small>When you leave {host.here} or come back, agents hear it, so they can save questions for one call while you’re away.</small><small>Claude Code hears it as it works; other agents with the next Orbit answer they get.</small></span>
      <button type="button" class="switch" role="switch" aria-checked={ag.presencePush} aria-label="Tell agents when I step away" disabled={agBusy} onclick={() => ag && setAgent({ presencePush: !ag.presencePush }, ag.presencePush ? 'Agents aren’t told when you step away' : 'Agents hear when you step away')}></button></div>
    <div class="row" id="s-n-fullpage"><Icon name="app_window" /><span class="grow">Open alerts and calls over everything<small>An agent’s alert or call opens Orbit on top of your work.</small><small>Off (recommended): it shows on the island and as a notification. Questions always stay on the island.</small></span>
      <button type="button" class="switch" role="switch" aria-checked={ag.fullPage} aria-label="Open alerts and calls over everything" disabled={agBusy} onclick={() => ag && setAgent({ fullPage: !ag.fullPage }, ag.fullPage ? 'Alerts and calls stay on the island' : 'Alerts and calls open over everything')}></button></div>
  {/if}
</div>

{#if ag}
  <h3 class="label">Quiet time</h3>
  <div class="group">
    <!-- when agents stay quiet (docs/NOTES.md 6): messages wait in the Agent inbox -->
    <QuietRows quiet={ag.quiet} save={(quiet, msg) => setAgent({ quiet }, msg)} what="AI agents" hoursId="s-n-quiet" pauseId="s-n-pause" disabled={agBusy}
      hoursText={`Every day in these hours, agents show nothing and normal calls don’t ring.${ag.calls && ag.priority && ag.quietPriority ? ' Priority calls still ring.' : ''} Messages wait in the Agent inbox, and Orbit tells you once when the hours end.`}
      pauseText="The same, once: for an hour or until morning." />
    <div class="row" id="s-n-quiet-priority" class:off={!ag.calls || !ag.priority}><Icon name="alert" /><span class="grow">Priority calls get through quiet time<small>During quiet hours, a pause or gaming mode, agent calls still ring. Off: nothing rings until quiet time ends.</small>{#if !(ag.calls && ag.priority)}<small>Turn on “Ring through Silent” first.</small>{/if}</span>
      <button type="button" class="switch" role="switch" aria-checked={ag.calls && ag.priority && ag.quietPriority} aria-label="Priority calls get through quiet time" disabled={agBusy || !ag.calls || !ag.priority} onclick={() => ag && setAgent({ quietPriority: !ag.quietPriority }, ag.quietPriority ? 'Nothing rings in quiet time' : 'Agent calls ring in quiet time')}></button></div>
    <!-- gaming mode (docs/NOTES.md 6): agents stay quiet, only priority calls ring; meetings and voice are off -->
    <div class="row" id="s-n-gaming"><Icon name="gamepad" /><span class="grow">Gaming mode<small>Agents show nothing and normal calls don’t ring. Messages wait in the Agent inbox. {ag.quietPriority && ag.priority ? 'Priority calls still ring.' : 'Nothing rings.'}</small><small>Meetings, voice commands and reading aloud are off, so Orbit uses as little memory as it can.</small>
      {#if ag.gaming.on && ag.gaming.until}<small>On until {hm(ag.gaming.until)}.</small>{:else if ag.gamingNow}<small>On now: a full-screen game is running.</small>{/if}</span>
      {#if ag.gaming.on}
        <button type="button" class="btn sm press" disabled={agBusy} onclick={() => setAgent({ gaming: { on: false } }, 'Gaming mode off')}>Turn off</button>
      {:else}
        <button type="button" class="btn sm press" disabled={agBusy} onclick={() => setAgent({ gaming: { on: true, hours: 3 } }, 'Gaming mode on for 3 hours')}>Turn on for 3 hours</button>
      {/if}</div>
    {#if host.win}<!-- full-screen games are noticed on Windows only (platform/gaming_other.go) -->
    <div class="row" id="s-n-gaming-auto"><Icon name="app_window" /><span class="grow">Gaming mode during full-screen games<small>Turns on while a game or another app runs full screen on {host.here}, and off when it closes. Windows only.</small></span>
      <button type="button" class="switch" role="switch" aria-checked={ag.gaming.auto} aria-label="Gaming mode during full-screen games" disabled={agBusy} onclick={() => ag && setAgent({ gaming: { auto: !ag.gaming.auto } }, ag.gaming.auto ? 'Full-screen games don’t turn on gaming mode' : 'Full-screen games turn on gaming mode')}></button></div>
    {/if}
  </div>

  <h3 class="label">Muted agents</h3>
  <div class="group">
    <div class="row col" id="s-n-muted"><Icon name="mute" /><span class="grow">Muted agents<small>A muted agent’s messages go only to the Agent inbox. Nothing shows or rings on any device.</small></span>
      {#if muteNames.length}
        <ul class="ml" aria-label="Agents">
          {#each muteNames as n (n)}
            <li><span class="grow">{n}</span>
              <button type="button" class="switch" role="switch" aria-checked={isMuted(ag.muted, n)} aria-label={`Mute ${n}`} disabled={agBusy} onclick={() => mute(n)}></button></li>
          {/each}
        </ul>
      {:else}
        <small class="none">Agents that message you show up here.</small>
      {/if}
    </div>
  </div>
{/if}

{#if ag}
  <h3 class="label">Daily digest</h3>
  <div class="group">
    <div class="row" id="s-n-digest"><Icon name="calendar" /><span class="grow">Daily digest
      <small>Once a day, Orbit reads the reports your routines and agents left in Orbit Notes (Agents/Reports) and sends you one summary: what needs you first.</small>
      <small>{digestOn ? `Every day at ${ag.digestAt}, when there is something to tell.` : 'Off.'}</small></span>
      {#if digestOn}<input class="input sel" type="time" aria-label="Digest time" value={ag.digestAt} disabled={agBusy}
        onchange={(e) => { const v = (e.currentTarget as HTMLInputElement).value; if (v) setAgent({ digestAt: v }, `Digest at ${v}`); }} />{/if}
      <button type="button" class="switch" role="switch" aria-checked={digestOn} aria-label="Daily digest" disabled={agBusy} onclick={() => ag && setAgent({ digestAt: digestOn ? 'off' : '08:00' }, digestOn ? 'Daily digest off' : 'Daily digest at 08:00')}></button></div>
  </div>
{/if}

<h3 class="label">Usage</h3>
<div class="group">
  <div class="row col" id="s-n-usage"><Icon name="gauge" /><span class="grow">Claude on this PC
    <small>What Orbit asked Claude Code for you: questions, chat, meeting notes and cleanups. The price is Claude Code’s estimate, not a bill.</small></span>
    {#if usage && !nothingCounted(usage)}
      <div class="use" role="table" aria-label="Claude usage">
        <div class="use-row head" role="row"><span role="columnheader"></span>{#each usageCells(usage[0].use) as c (c.label)}<span role="columnheader">{c.label}</span>{/each}</div>
        {#each usage as p (p.days)}
          <div class="use-row" role="row"><span class="when" role="rowheader">{p.label}</span>{#each usageCells(p.use) as c (c.label)}<span class="num" role="cell">{c.value}</span>{/each}</div>
        {/each}
      </div>
    {:else if usage}
      <small class="none">Nothing counted yet. Ask Claude something with Orbit and it shows up here.</small>
    {:else if usageFailed}
      <small class="none">Usage can’t be read right now.</small>
    {:else}
      <small class="none">Loading…</small>
    {/if}
    <small class="none">These numbers stay on this PC. They’re never synced or sent.</small>
  </div>
</div>

<style>
  .label { padding: 14px 4px 2px; scroll-margin-top: 8px; }
  .label.first { padding-top: 2px; }
  .sel { width: auto; min-height: 32px; padding: 4px 8px; font-size: 13px; }
  .row.col { flex-wrap: wrap; }
  .row.off > .grow, .row.off > :global(svg) { opacity: .55; }
  .switch:disabled { opacity: .5; cursor: default; }
  .ml { flex: 1 1 100%; list-style: none; padding: 0; margin: 0; display: grid; gap: 2px; }
  .ml li { display: flex; align-items: center; gap: 10px; padding: 6px 0 6px 32px; font-size: 13px; }
  .ml .grow { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .none { flex: 1 1 100%; padding-left: 32px; color: var(--muted); }
  .ok { color: var(--live); }
  .lad { flex: 1 1 100%; display: grid; gap: 6px; padding-left: 32px; font-size: 13px; }
  .lad-who, .lad-row { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
  .lad-row span { display: grid; }
  .lad-row small { color: var(--muted); font-size: 12px; }
  .cmd { overflow-wrap: anywhere; user-select: all; font-size: 12px; }
  .use { flex: 1 1 100%; display: grid; gap: 2px; padding-left: 32px; font-size: 13px; }
  .use-row { display: grid; grid-template-columns: minmax(90px, 1.2fr) repeat(4, minmax(64px, 1fr)); gap: 8px; padding: 4px 0; align-items: baseline; }
  .use-row.head { color: var(--muted); font-size: 12px; }
  .use-row .num { font-variant-numeric: tabular-nums; }
  .use-row .when { color: var(--muted); }
  @media (max-width: 520px) { .use { padding-left: 0; } .use-row { grid-template-columns: 1fr repeat(4, auto); gap: 6px; font-size: 12px; } }
</style>
