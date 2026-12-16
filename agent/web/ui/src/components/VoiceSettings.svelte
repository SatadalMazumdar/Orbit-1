<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // Settings → Voice commands (docs/PROTOCOL.md 49): "Orbit, pause" and friends, heard offline on this PC from the
  // one microphone picked here. The switch downloads the model the first time; "Teach Orbit your voice" asks for a
  // few sentences and learns how this user's "Orbit" is heard. Windows and macOS only: hidden elsewhere.
  import { onDestroy, onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { master, onPage } from '../lib/features.svelte'; // on its feature's page, the page's top switch is this row's
  import { answerMeeting, claudeLine, CONSENT_MAX, COST, getMics, getVoice, hotkeyHint, installModel, installNatural,
    installVoice, INSTRUCTIONS_MAX, KEEP_DAYS, learnVoice, LISTEN, listenHint, listenOf, mb, meetLine, NATURAL_RAM, naturalLine, promptIntent, putVoice, quoted, rateLabel,
    pauseMeeting, recordHint, recordLine, recordMeeting, sampleVoice, sayVoice, setMeeting, SHOTS, shotsHint, SPEAK_RATE, SYNC_WARNING, systemVoice,
    modelCost, modelState, statusLine, uninstallModel, uninstallNatural, uninstallVoice, type Mic, type Sample, type SpeakEngine, type SpeechModel,
    type SpeechModelView, type VoiceLanguage, type VoiceListen, type MeetShots, type VoicePatch, type VoiceSettings } from '../lib/voice';
  import HoldButton from './HoldButton.svelte';
  import VoiceSetup from './VoiceSetup.svelte';
  import { removeVoice } from '../lib/voicesetup';
  import { MEET_AUTO, meetAuto, meetAutoHint, type MeetAuto } from '../lib/meetauto';
  import { LANGUAGES, languageLines } from '../lib/voicelang';
  import { CLAUDE_MODELS, getClaudeMCP, MODEL_OTHER, modelChoice, modelToSave, putClaudeMCP, toggled, type ClaudeMCP } from '../lib/claudeagent';
  import { MCP_ASK, MCP_ASK_WARN, mcpAskBody, mcpAskHint, mcpAskOf, mcpAskSaved } from '../lib/claudeagent';
  import { api } from '../lib/api';
  import { MEET_KEY_LABEL, meetKeyHint, meetKeysOf, setMeetKey, type MeetKeyAction } from '../lib/meetkeys';
  import ClaudeKeys from './ClaudeKeys.svelte'; // the Ask Claude shortcuts (PROTOCOL 49.16)
  import { claudeKeysOf } from '../lib/claudekeys';
  import DictationSettings from './DictationSettings.svelte'; // Dictation (PROTOCOL 49.18)
  import FallbackSettings from './FallbackSettings.svelte'; // what Orbit doesn't know, to Claude (PROTOCOL 49.20)
  import MeetModels from './MeetModels.svelte'; // meetings' own models (PROTOCOL 49.20)
  import { host } from '../lib/session.svelte';
  import { openUrl } from '../lib/store.svelte';
  import { openSheet, toast } from '../lib/ui.svelte';
  import { distroBody, distroChoice, placeAt, whereBody, whereRows, whereSaved, wslDirBody, type ClaudeWhere } from '../lib/claudewhere';
  import MeetingNotes from './MeetingNotes.svelte';

  let v = $state<VoiceSettings | null>(null), mics = $state<Mic[]>([]);
  let busy = $state(false), wantOn = $state(false);
  let timer: ReturnType<typeof setInterval> | undefined;

  // training
  let training = $state(false), step = $state(0), samples = $state<Sample[]>([]), listening = $state(false);
  let learned = $state<string[] | null>(null), stopTraining = false;

  const load = () => getVoice().then((x) => { v = x; maybeEnable(); maybeNatural(); maybeModel(); }).catch(() => {});
  const loadMics = () => getMics().then((m) => (mics = m)).catch(() => {});
  onMount(() => {
    load();
    loadMics();
    api('/api/app/shell').then((r) => (shell = r)).catch(() => {}); // the meeting shortcuts (PROTOCOL 49.10)
    getClaudeMCP().then((m) => (mcp = m)).catch(() => {}); // Claude Code's MCP servers for meetings (PROTOCOL 49.8)
    timer = setInterval(() => { if (!document.hidden && v && (v.enabled || v.status.installing || v.claude.natural.installing || v.models.some((m) => m.installing))) load(); }, 1500);
  });
  onDestroy(() => { clearInterval(timer); stopTraining = true; });

  const line = $derived(statusLine(v));
  master('voice', () => v && { on: v.enabled || wantOn, disabled: busy || v.status.installing, flip: toggle, line: voiceStatus });
  master('claude', () => v && { on: v.claude.enabled, disabled: busy || (!v.claude.found && !v.claude.enabled), flip: toggleClaude, line: claudeStatusLine });
  const micKnown = $derived(!!v?.mic && mics.some((m) => m.id === v!.mic));
  const heardRight = $derived(samples.filter((s) => s.intent && s.intent === promptIntent(s.prompt, v?.commands ?? [])).length);

  async function save(p: VoicePatch, msg?: string) {
    busy = true;
    try { v = await putVoice(p); if (msg) toast(msg); } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; }
  }

  // maybeEnable turns voice on once the download asked for by the switch is done.
  function maybeEnable() {
    if (wantOn && v && v.status.installed && !v.status.installing) {
      wantOn = false;
      if (v.status.error) return;
      save({ enabled: true }, 'Voice commands on. Say “Orbit, pause”.');
    }
  }

  // Turning on asks first: the model keeps memory and some CPU busy for as long as voice is on.
  let warn = $state(false);

  function toggle() {
    if (!v) return;
    if (v.enabled) return save({ enabled: false }, 'Voice commands off');
    if (!v.mic) return toast('Choose the microphone Orbit should listen to first', { error: true });
    warn = !warn;
  }

  async function turnOn() {
    if (!v) return;
    warn = false;
    if (v.status.installed) return save({ enabled: true }, 'Voice commands on. Say “Orbit, pause”.');
    busy = true;
    try { v = await installVoice(); wantOn = true; } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; }
  }

  async function download() {
    busy = true;
    try { v = await installVoice(); } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; }
  }

  async function remove() {
    if (!confirm('Delete the speech model? Voice commands turn off; turning them on again downloads it again.')) return;
    busy = true;
    try { v = await uninstallVoice(); toast('Speech model deleted'); } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; }
  }

  // Remove voice on a Mac (PROTOCOL 49.1): the speech runtime and every model and voice go, and voice turns off.
  async function removeAll() {
    if (!confirm('Remove voice? Voice commands turn off, and the speech runtime and every speech model and voice are deleted from this Mac. Set up voice downloads them again.')) return;
    busy = true;
    try { v = await removeVoice(); toast('Voice removed'); } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; }
  }

  function pickMic(id: string) {
    const m = mics.find((x) => x.id === id);
    if (m) save({ mic: m.id, micName: m.name }, `Listening only to ${m.name}`);
  }

  function commandOn(intent: string) {
    if (!v) return false;
    if (intent === 'sleep') return !!v.allowSleep && !v.off.includes(intent);
    return !v.off.includes(intent);
  }
  function setCommand(intent: string, on: boolean) {
    if (!v) return;
    const off = on ? v.off.filter((x) => x !== intent) : [...v.off, intent];
    save(intent === 'sleep' ? { off, allowSleep: on } : { off });
  }

  async function train() {
    if (!v) return;
    training = true; step = 0; samples = []; learned = null; stopTraining = false;
    for (const prompt of v.prompts) {
      if (stopTraining) break;
      listening = true;
      try {
        const r = await sampleVoice(prompt, v.mic);
        samples = [...samples, { prompt, heard: r.heard, intent: r.intent }];
      } catch (e) {
        toast((e as Error).message, { error: true });
        stopTraining = true;
      } finally { listening = false; }
      step++;
    }
    if (samples.length >= 2 && !stopTraining) {
      try { learned = (await learnVoice(samples)).aliases; await load(); } catch (e) { toast((e as Error).message, { error: true }); }
    }
    training = false;
  }

  let newPhrase = $state(''), newTarget = $state('');
  const customBody = (list: { phrase: string; target: string }[]) => list.map(({ phrase, target }) => ({ phrase, target }));
  async function addCustom(e: SubmitEvent) {
    e.preventDefault();
    if (!v || !newPhrase.trim() || !newTarget) return;
    await save({ custom: [...customBody(v.custom), { phrase: newPhrase.trim(), target: newTarget }] }, `Say “Orbit, ${newPhrase.trim()}”`);
    newPhrase = ''; newTarget = '';
  }
  const removeCustom = (i: number) => v && save({ custom: customBody(v.custom.filter((_, j) => j !== i)) }, 'Voice command removed');

  // Ask Claude (PROTOCOL 49.7): its folder is saved when the field is left; a folder that isn't there is refused and
  // the field goes back.
  const claudeStatus = $derived(v ? claudeLine(v.claude) : { text: '', tone: '' as const });
  function toggleClaude() {
    if (!v) return;
    const on = !v.claude.enabled;
    save({ claude: { enabled: on } }, on ? 'Say “Orbit, ask Claude” and your question' : 'Asking Claude off');
  }
  async function saveDir(e: Event) {
    if (!v) return;
    const el = e.currentTarget as HTMLInputElement, dir = el.value.trim();
    if (dir === v.claude.dir) return;
    busy = true;
    try { v = await putVoice({ claude: { dir } }); toast(dir ? `Claude works in ${dir}` : 'Claude works in your home folder'); }
    catch (err) { el.value = v.claude.dir; toast((err as Error).message, { error: true }); } finally { busy = false; }
  }

  // Where Claude Code runs (PROTOCOL 49.13): on this PC, or in WSL in one of its distributions and a Linux folder
  // there. A new place reloads the MCP servers below (they are that Claude Code's). A value the agent refuses shows
  // under its field and the field goes back.
  const place = $derived(v ? whereRows(v.claude) : null);
  let whereErr = $state(''), wslDirErr = $state('');
  async function savePlace(e: Event, body: VoicePatch, back: string) {
    if (!v) return;
    const el = e.currentTarget as HTMLSelectElement;
    busy = true; whereErr = '';
    try { v = await putVoice(body); toast(whereSaved(v.claude, host.here)); mcp = null; getClaudeMCP().then((m) => (mcp = m)).catch(() => {}); }
    catch (err) { el.value = back; whereErr = (err as Error).message; } finally { busy = false; }
  }
  const pickWhere = (e: Event) => v && savePlace(e, whereBody((e.currentTarget as HTMLSelectElement).value as ClaudeWhere), v.claude.where ?? '');
  const pickDistro = (e: Event) => v && savePlace(e, distroBody((e.currentTarget as HTMLSelectElement).value), distroChoice(v.claude));
  async function saveWslDir(e: Event) {
    if (!v) return;
    const el = e.currentTarget as HTMLInputElement, dir = el.value.trim();
    if (dir === (v.claude.wslDir ?? '')) return;
    busy = true; wslDirErr = '';
    try { v = await putVoice(wslDirBody(dir)); toast(dir ? `Claude works in ${dir}` : 'Claude works in your WSL home folder'); }
    catch (err) { el.value = v.claude.wslDir ?? ''; wslDirErr = (err as Error).message; } finally { busy = false; }
  }

  // The model Claude answers with (questions, meeting answers and notes): an alias, or a name typed in (saved when the
  // field is left; the agent refuses what isn't a model name). Opus is saved as '' (the default).
  let modelOther = $state(false);
  const modelSel = $derived(modelOther ? MODEL_OTHER : modelChoice(v?.claude.model ?? ''));
  function pickModel(e: Event) {
    const c = (e.currentTarget as HTMLSelectElement).value;
    modelOther = c === MODEL_OTHER;
    if (!modelOther) save({ claude: { model: modelToSave(c) } }, `Claude answers with ${CLAUDE_MODELS.find((x) => x.id === c)?.label ?? c}`);
  }
  async function saveModel(e: Event) {
    if (!v) return;
    const el = e.currentTarget as HTMLInputElement, m = el.value.trim();
    if (!m || m === v.claude.model) return;
    busy = true;
    try { v = await putVoice({ claude: { model: m } }); modelOther = false; toast(`Claude answers with ${m}`); }
    catch (err) { el.value = v.claude.model; toast((err as Error).message, { error: true }); } finally { busy = false; }
  }

  // Claude Code's own MCP servers a meeting's Claude may use: none until ticked.
  let mcp = $state<ClaudeMCP | null>(null);
  async function tickMCP(name: string, on: boolean) {
    if (!mcp) return;
    busy = true;
    try { mcp = await putClaudeMCP(toggled(mcp, name, on)); toast(on ? `Claude can use ${name} in meetings` : `Claude won’t use ${name} in meetings`); }
    catch (err) { toast((err as Error).message, { error: true }); } finally { busy = false; }
  }

  // Reading answers aloud: the speed's label follows the slider; it's saved when let go. Test reads a sentence with
  // what's saved.
  let rateDraft = $state<number | null>(null), testing = $state(false);
  const rateNow = $derived(rateDraft ?? v?.claude.speakRate ?? 0);
  const voiceKnown = $derived(!v?.claude.speakVoice || v.claude.voices.some((x) => x.id === v!.claude.speakVoice));
  async function saveRate(e: Event) {
    await save({ claude: { speakRate: Number((e.currentTarget as HTMLInputElement).value) } });
    rateDraft = null;
  }
  async function testVoice() {
    testing = true;
    try { await sayVoice(); } catch (e) { toast((e as Error).message, { error: true }); } finally { setTimeout(() => (testing = false), 1500); }
  }

  // The voice that reads answers: the system's own (Windows', the Mac's) or the natural voice. Choosing the natural
  // voice before it's downloaded only shows what it costs and its Install button (the agent refuses it until then);
  // once the download is done it's saved as the choice.
  let engineDraft = $state<SpeakEngine | null>(null), wantNatural = $state(false);
  const sysVoices = host.mac ? 'The Mac’s' : 'Windows’';
  const engine = $derived<SpeakEngine>(engineDraft ?? v?.claude.speakEngine ?? 'windows');
  const natStatus = $derived(v ? naturalLine(v.claude.natural) : { text: '', tone: '' as const });
  function pickEngine(e: SpeakEngine) {
    if (!v) return;
    if (e === 'natural' && !v.claude.natural.installed) { engineDraft = e; return; }
    engineDraft = null;
    if (e !== v.claude.speakEngine) save({ claude: { speakEngine: e } }, e === 'natural' ? 'The natural voice reads answers' : `${sysVoices} voice reads answers`);
  }
  async function downloadNatural() {
    busy = true;
    try { v = await installNatural(); wantNatural = true; } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; }
  }
  function maybeNatural() {
    if (!wantNatural || !v || v.claude.natural.installing) return;
    wantNatural = false;
    if (v.claude.natural.installed) { engineDraft = null; save({ claude: { speakEngine: 'natural' } }, 'The natural voice reads answers. Try Test.'); }
  }
  async function removeNatural() {
    if (!confirm(`Delete the natural voice? ${sysVoices} voice reads answers again; choosing the natural voice later downloads it again.`)) return;
    busy = true;
    try { v = await uninstallNatural(); engineDraft = null; toast('Natural voice deleted'); } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; }
  }

  // The speech models (PROTOCOL 49.1): one list from the agent's catalogue. Each one but Light (listening's own) is a
  // download of its own, one at a time; a download never deletes another, and one downloaded from here is used once
  // it's done. Use switches between downloaded ones; Delete (held) removes one, and Light reads again if it was in use.
  let wantModel = $state<SpeechModel | null>(null);
  const downloading = $derived(v?.models.some((m) => m.installing) ?? false);
  const usedMsg = (m: SpeechModelView) => m.id === 'light' ? 'The light model reads everything' : `${m.name} reads your commands, questions and meetings`;
  function useModel(m: SpeechModelView) {
    if (v && m.id !== v.model) save({ model: m.id }, usedMsg(m));
  }
  async function downloadModel(m: SpeechModelView) {
    busy = true;
    try { v = await installModel(m.id); wantModel = m.id; } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; }
  }
  function maybeModel() {
    const m = v?.models.find((x) => x.id === wantModel);
    if (!m || m.installing) return;
    wantModel = null;
    if (m.installed) useModel(m);
  }
  async function removeModel(m: SpeechModelView) {
    busy = true;
    try { v = await uninstallModel(m.id); toast(`${m.name} deleted`); } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; }
  }

  // Meetings (PROTOCOL 49.8): started here, by voice, or by itself when a call starts; never on after a restart.
  const meetStatus = $derived(v ? meetLine(v.meeting) : { text: '', tone: '' as const });
  async function toggleMeeting() {
    if (!v) return;
    busy = true;
    try { v = await setMeeting(!v.meeting.on); } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; }
  }
  async function answer() {
    try { await answerMeeting(); } catch (e) { toast((e as Error).message, { error: true }); }
  }
  async function hold(on: boolean) {
    busy = true;
    try { v = await pauseMeeting(on); } catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; }
  }

  // The meeting shortcuts (PROTOCOL 49.10): global shortcuts, off until one is picked.
  let shell = $state<any>(null);
  // Listening (PROTOCOL 49.22): Live, or On demand, which needs a shortcut that listens
  const listen = $derived(listenOf(v));
  const listenLine = $derived(v ? listenHint(v, !!claudeKeysOf(shell).claude?.key) : { text: '', tone: '' as const });
  const meetKeys = $derived(meetKeysOf(shell));
  async function pickMeetKey(a: MeetKeyAction, key: string) {
    try {
      shell = await setMeetKey(a, key);
      const k = meetKeysOf(shell)[a];
      if (k?.error) toast(k.error, { error: true });
      else toast(key ? `${MEET_KEY_LABEL[a]}: ${k?.name || key}` : `${MEET_KEY_LABEL[a]} off`);
    } catch (e) { toast((e as Error).message, { error: true }); }
  }

  // Recording (PROTOCOL 49.9): off by default; this meeting's can be started or skipped here as on the island.
  const recStatus = $derived(v ? recordLine(v.meeting) : { text: '', tone: '' as const });
  async function record(on: boolean) {
    busy = true;
    try { v = await recordMeeting(on); toast(on ? 'Recording this meeting' : 'Not recording this meeting'); }
    catch (e) { toast((e as Error).message, { error: true }); } finally { busy = false; }
  }
  const saveConsent = (e: Event) => save({ meeting: { consent: (e.currentTarget as HTMLTextAreaElement).value } }, 'Consent message saved');
  const saveInstructions = (e: Event) =>
    save({ meeting: { instructions: (e.currentTarget as HTMLTextAreaElement).value } }, 'Instructions saved');

  const forget = (a: string) => v && save({ aliases: v.aliases.filter((x) => x !== a) }, `Forgot “${a}”`);
  const ago = (iso: string) => {
    const s = Math.max(0, (Date.now() - Date.parse(iso)) / 1000);
    return s < 60 ? 'just now' : s < 3600 ? `${Math.round(s / 60)} min ago` : `${Math.round(s / 3600)} h ago`;
  };
</script>

{#snippet voiceStatus()}<small class:ok={line.tone === 'ok'} class:err={line.tone === 'err'}>{line.text}</small>{/snippet}
{#snippet claudeStatusLine()}<small class:ok={claudeStatus.tone === 'ok'} class:err={claudeStatus.tone === 'err'}>{claudeStatus.text}</small>{/snippet}

{#if v?.status.supported}
  <h3 class="label first" id={onPage('voice') ? undefined : 's-voice'} data-anchor={onPage('voice') ? 'voice' : undefined}>Voice commands</h3>
  <div class="group">
    <VoiceSetup onchange={load} />
    {#if !onPage('voice')}
      <div class="row"><Icon name="mic" /><span class="grow">Voice commands{@render voiceStatus()}</span>
        <button type="button" class="switch" role="switch" aria-checked={v.enabled || wantOn} aria-label="Voice commands" disabled={busy || v.status.installing}
          onclick={toggle}></button></div>
    {/if}
    {#if warn}
      <div class="warn" role="alertdialog" aria-labelledby="vw-t" aria-describedby="vw-d">
        <Icon name="alert" />
        <div class="grow">
          <b id="vw-t">Voice commands use memory and CPU all the time</b>
          <ul id="vw-d">
            <li>About <b>{COST.ram}</b> of RAM while they’re on, for the speech model.</li>
            <li>{COST.cpu}, because Orbit is always listening to the microphone.</li>
            {#if !v.status.installed}<li>A one-time <b>{mb(v.downloadBytes)}</b> download.</li>{/if}
          </ul>
          <small>Turn them off any time here; that frees the memory right away.</small>
          <div class="bt">
            <button type="button" class="btn sm ghost press" onclick={() => (warn = false)}>Cancel</button>
            <button type="button" class="btn sm primary press" disabled={busy} onclick={turnOn}>{v.status.installed ? 'Turn on' : 'Download and turn on'}</button>
          </div>
        </div>
      </div>
    {/if}
    {#if v.status.installing}
      <div class="row"><span class="grow"><span class="bar"><span style:width="{Math.round((v.status.progress ?? 0) * 100)}%"></span></span></span></div>
    {/if}
    <div class="row"><span class="grow"><small>Say “Orbit” and a command, like “Orbit, pause” or “Hey Orbit, next track”. The island shows what it hears as you speak.</small>
      <small>You can say several at once: “Orbit, mute and lock the PC”. Say “Orbit” on its own and it waits a few seconds for the command.</small>
      <small>The speech model runs on {host.here}, offline. Orbit only acts on a command said after “Orbit”, and nothing you say is saved or sent anywhere.</small>
      <small>While on, it uses about {COST.ram} of RAM and a little CPU.</small></span></div>

    <div class="row" id="s-voice-mic"><Icon name="mic" /><span class="grow">Microphone<small>Orbit listens to this microphone only. Earbuds or a headset that connect later aren’t used.</small>
      <select class="input field" aria-label="Microphone for voice commands" value={v.mic ?? ''} disabled={busy} onfocus={loadMics}
        onchange={(e) => pickMic((e.currentTarget as HTMLSelectElement).value)}>
        {#if !v.mic}<option value="" disabled>Choose…</option>{/if}
        {#if v.mic && !micKnown}<option value={v.mic}>{v.micName || 'Microphone'} (not connected)</option>{/if}
        {#each mics as m (m.id)}<option value={m.id}>{m.name}</option>{/each}
      </select></span></div>

    <div class="row" id="s-voice-model"><Icon name="sparkles" /><span class="grow">Speech model
      <small>Light always listens for “Orbit” and shows your words as you speak; the one in use reads what you say to Orbit: commands, questions, dictation and meetings. Each one is loaded while voice is on.</small></span></div>
    {#each v.models as m (m.id)}
      {@const st = modelState(m)}
      <div class="row"><span class="grow">{m.name}
        <small>{m.line}</small>
        <small>{modelCost(m)}</small>
        <small class:ok={st.tone === 'ok'} class:err={st.tone === 'err'}>{st.text}</small></span>
        {#if m.installed && !m.chosen && !m.installing}
          <button type="button" class="btn sm primary press" disabled={busy} onclick={() => useModel(m)}>Use</button>
        {/if}
        {#if m.id !== 'light' && !m.installed && !m.installing}
          <button type="button" class="btn sm press" disabled={busy || downloading} title={downloading ? 'One download at a time' : ''} onclick={() => downloadModel(m)}>Download</button>
        {:else if m.id !== 'light' && m.installed}
          <HoldButton cls="btn sm ghost press" label={`Delete ${m.name}`} disabled={busy || v.meeting.reading === m.id} onconfirm={() => removeModel(m)}>Delete</HoldButton>
        {/if}</div>
      {#if m.installing}
        <div class="row"><span class="grow"><span class="bar"><span style:width="{Math.round((m.progress ?? 0) * 100)}%"></span></span></span></div>
      {/if}
    {/each}

    <div class="row" id="s-voice-language"><Icon name="globe" /><span class="grow">Languages
      <small>What you ask Claude in. Commands stay English (“Orbit, pause”), and so do meetings.</small>
      {#each languageLines(v, host.here) as line (line)}<small>{line}</small>{/each}</span>
      <select class="input field" aria-label="Languages you speak to Claude" value={v.language} disabled={busy}
        onchange={(e) => { const l = (e.currentTarget as HTMLSelectElement).value as VoiceLanguage; save({ language: l }, `Questions are read in ${LANGUAGES.find((x) => x.id === l)?.label ?? l}`); }}>
        {#each LANGUAGES as l (l.id)}<option value={l.id}>{l.label}</option>{/each}
      </select></div>

    <div class="row" id="s-voice-listen"><Icon name="mic" /><span class="grow">Listening<small class:err={listenLine.tone === 'err'}>{listenLine.text}</small></span>
      <select class="input field" aria-label="Listening" value={listen} disabled={busy}
        onchange={(e) => { const l = (e.currentTarget as HTMLSelectElement).value as VoiceListen; save({ listen: l }, l === 'demand' ? 'Voice listens only when you press a shortcut' : 'Voice listens for “Orbit, …”'); }}>
        {#each LISTEN as l (l.id)}<option value={l.id}>{l.label}</option>{/each}
      </select></div>

    <div class="row" id="s-voice-mid"><Icon name="mic" /><span class="grow">Commands in the middle of speech<small>“Orbit, pause” also works while you’re dictating or talking. Uses a little more processor while someone is speaking.{#if listen === 'demand'}{' '}On demand, only during a meeting.{/if}</small></span>
      <button type="button" class="switch" role="switch" aria-checked={v.mid} aria-label="Commands in the middle of speech" disabled={busy}
        onclick={() => v && save({ mid: !v.mid })}></button></div>

    <div class="row" id="s-voice-train"><Icon name="sparkles" /><span class="grow">Teach Orbit your voice
      <small>Say a few short sentences so Orbit learns how it hears you say “Orbit”.{#if listen === 'demand'}{' '}On demand, “Orbit” is listened for only during a meeting.{/if}{#if v.aliases.length}{' '}It also listens for:{/if}</small>
      {#if v.aliases.length}<span class="chips">{#each v.aliases as a (a)}<button type="button" class="chip" title="Forget" onclick={() => forget(a)}>“{a}” <Icon name="close" size={12} /></button>{/each}</span>{/if}
      </span>
      {#if !training}<button type="button" class="btn sm press" disabled={busy || !v.mic || !v.status.installed} title={!v.status.installed ? 'Download the speech model first' : ''} onclick={train}>{samples.length ? 'Again' : 'Start'}</button>{/if}
    </div>
    {#if training || samples.length}
      <div class="train">
        {#if training && step < v.prompts.length}
          <div class="say" class:live={listening}><span class="dot"></span><span>Say <b>“{v.prompts[step]}”</b></span>
            <button type="button" class="btn sm ghost" onclick={() => (stopTraining = true)}>Stop</button></div>
        {/if}
        <ul>
          {#each samples as s (s.prompt)}
            {@const right = !!s.intent && s.intent === promptIntent(s.prompt, v.commands)}
            <li class:ok={right}><Icon name={right ? 'check' : 'close'} size={14} /><span>{s.prompt}</span><small>{s.heard[0] ? `heard “${s.heard[0]}”` : 'heard nothing'}</small></li>
          {/each}
        </ul>
        {#if !training && samples.length}
          <small>Orbit understood {heardRight} of {samples.length}.{#if learned?.length}{' '}Learned {learned.map((a) => `“${a}”`).join(', ')}.{:else if learned}{' '}Your “Orbit” already comes through clearly.{/if}</small>
        {/if}
      </div>
    {/if}

    {#if v.status.last}
      <div class="row"><Icon name="clock" /><span class="grow">Recently heard
        <ul class="recent">
          {#each v.status.recent ?? [v.status.last] as r, i (i)}
            <li><span>“{r.heard}”</span><small class:err={!r.ok}>{r.result} · {ago(r.at)}</small></li>
          {/each}
        </ul></span></div>
    {/if}
  </div>

  <h3 class="label" id="s-voice-own">Your voice commands</h3>
  <div class="group">
    <div class="row"><span class="grow"><small>Say “Orbit” and anything quick search can do: “Orbit, open Steam”, “Orbit, lock the laptop”, “Orbit, movie night”. When Orbit isn’t sure, the island asks “Did you mean…?” once. Say “yes”, “the second one” or “no”, or click, and it remembers your answer here. You can also add your own phrases.</small></span></div>
    {#each v.custom as c, i (c.phrase + c.target)}
      <div class="row own"><span class="grow">“{c.phrase}”<small>runs {c.label || c.target}{#if c.learned}{' '}· learned from your answer{/if}</small></span>
        <button type="button" class="btn sm ghost press" aria-label={`Remove “${c.phrase}”`} disabled={busy} onclick={() => removeCustom(i)}><Icon name="close" size={14} /></button></div>
    {/each}
    <form class="row add" onsubmit={addCustom}>
      <input class="input" bind:value={newPhrase} placeholder="Phrase, e.g. game time" maxlength="80" aria-label="Phrase" />
      <span class="pick"><select class="input" bind:value={newTarget} aria-label="What it runs">
        <option value="" disabled>Runs…</option>
        {#each v.targets as t (t.id)}<option value={t.id}>{t.label}</option>{/each}
      </select>
      <button class="btn sm primary press" disabled={busy || !newPhrase.trim() || !newTarget}>Add</button></span>
    </form>
  </div>

  <DictationSettings />

  <h3 class="label" id={onPage('claude') ? undefined : 's-voice-claude'} data-anchor={onPage('claude') ? 'voice-claude' : undefined}>Ask Claude</h3>
  <div class="group">
    {#if !onPage('claude')}
      <div class="row"><Icon name="message" /><span class="grow">Ask Claude{@render claudeStatusLine()}</span>
        <button type="button" class="switch" role="switch" aria-checked={v.claude.enabled} aria-label="Ask Claude"
          disabled={busy || (!v.claude.found && !v.claude.enabled)} onclick={toggleClaude}></button></div>
    {/if}
    <div class="row"><span class="grow"><small>Say “Orbit, ask Claude” and your question, like “Orbit, ask Claude what’s the weather in Paris tomorrow?”. Take your time: Orbit waits until you stop talking. The answer shows on the island; say “Orbit, stop” to stop it.</small>
      <small>Claude Code answers with your own Claude account. It can read files in the folder below and in your Orbit notes, and search the web, but it can’t change, run or delete anything.</small></span></div>
    <div class="row" id="s-voice-claude-chat"><Icon name="message" /><span class="grow">Chat<small>Type to Claude, see the whole conversation, and continue it later or in a terminal.</small></span>
      <button type="button" class="btn sm press" onclick={() => openSheet('claude')}>Open chat</button></div>
    <ClaudeKeys bind:shell />
    {#if place?.where}
      <div class="row" id="s-voice-claude-where"><Icon name="terminal" /><span class="grow">Claude Code runs<small>{v.claude.where === 'wsl' ? 'Claude Code inside WSL answers, with its own sign-in and settings.' : `Claude Code on ${host.here} answers. Choose WSL to use the Claude Code installed there.`}</small>
        <select class="input field" aria-label="Where Claude Code runs" value={v.claude.where ?? ''} disabled={busy} onchange={pickWhere}>
          <option value="">On {host.here}</option>
          <option value="wsl">In WSL</option>
        </select>
        {#if whereErr}<small class="err" role="alert">{whereErr}</small>{/if}
        {#if v.claude.where === 'wsl' && v.claude.wsl?.notes}<small>{v.claude.wsl.notes} Meeting notes are still written.</small>{/if}</span></div>
      {#if place.distro === 'text'}
        <div class="row" id="s-voice-claude-distro"><Icon name="server" /><span class="grow">Distribution<small>{v.claude.wsl?.distros[0]}</small></span></div>
      {:else if place.distro === 'select'}
        {@const wsl = v.claude.wsl}
        <div class="row" id="s-voice-claude-distro"><Icon name="server" /><span class="grow">Distribution<small>The WSL distribution Claude Code runs in.</small>
          <select class="input field" aria-label="WSL distribution Claude Code runs in" value={distroChoice(v.claude)} disabled={busy} onchange={pickDistro}>
            {#each wsl?.distros ?? [] as d (d)}<option value={d === wsl?.default ? '' : d}>{d}{d === wsl?.default ? ' (default)' : ''}</option>{/each}
            {#if v.claude.distro && !wsl?.distros.includes(v.claude.distro)}<option value={v.claude.distro}>{v.claude.distro} (not installed any more)</option>{/if}
          </select></span></div>
      {/if}
      {#if place.wslDir}
        <div class="row" id="s-voice-claude-wsldir"><Icon name="folder" /><span class="grow">Folder in WSL<small>Claude Code works here and can read the files in it. A Linux path, like /home/you/notes. Leave it empty for your WSL home folder.</small>
          <input class="input field" value={v.claude.wslDir ?? ''} placeholder={v.claude.wslHome || 'WSL home folder'} maxlength="1024" spellcheck="false"
            aria-label="Folder Claude works in, in WSL" disabled={busy} onchange={saveWslDir} />
          {#if wslDirErr}<small class="err" role="alert">{wslDirErr}</small>{/if}</span></div>
      {/if}
    {/if}
    {#if !place || place.pcDir}
    <div class="row" id="s-voice-claude-dir"><Icon name="folder" /><span class="grow">Folder<small>Claude Code works here and can read the files in it. Leave it empty for your home folder.</small>
      <input class="input field" value={v.claude.dir} placeholder={v.claude.home || 'Home folder'} maxlength="1024" spellcheck="false"
        aria-label="Folder Claude works in" disabled={busy} onchange={saveDir} /></span></div>
    {/if}
    <div class="row" id="s-voice-claude-agent"><Icon name="terminal" /><span class="grow">Agent<small>Answers your questions, meeting answers and meeting notes. Codex isn’t supported yet: its tools can’t be limited to reading files the way Claude Code’s can.</small>
      <select class="input field" aria-label="Agent that answers" value="claude" disabled={busy}>
        <option value="claude">Claude Code</option>
        <option value="codex" disabled>Codex (not supported yet)</option>
      </select></span></div>
    <div class="row" id="s-voice-claude-model"><Icon name="sparkles" /><span class="grow">Model<small>For your questions and the chat; meetings have their own below. Opus unless you choose another. Each choice follows the latest model of its kind.</small>
      <select class="input field" aria-label="Model Claude answers with" value={modelSel} disabled={busy} onchange={pickModel}>
        {#each CLAUDE_MODELS as m (m.id)}<option value={m.id}>{m.label}{m.id === 'opus' ? ' (default)' : ''}</option>{/each}
        <option value={MODEL_OTHER}>Another model…</option>
      </select>
      {#if modelSel === MODEL_OTHER}
        <input class="input field" value={modelChoice(v.claude.model) === MODEL_OTHER ? v.claude.model : ''} placeholder="claude-sonnet-4-5" maxlength="64"
          spellcheck="false" aria-label="Model name" disabled={busy} onchange={saveModel} />
      {/if}</span></div>
    <div class="row" id="s-voice-claude-follow"><Icon name="mic" /><span class="grow">Keep listening for a follow-up<small>For a few seconds after an answer, ask the next question without saying “Orbit”. The island shows “Listening…” while it waits.</small></span>
      <button type="button" class="switch" role="switch" aria-checked={v.claude.followUp} aria-label="Keep listening for a follow-up" disabled={busy}
        onclick={() => v && save({ claude: { followUp: !v.claude.followUp } })}></button></div>
    <div class="row" id="s-voice-claude-speak"><Icon name="speaker" /><span class="grow">Read answers aloud<small>Orbit reads each answer on {host.here} as it comes. A long answer stops after a few sentences; the rest stays on the island. Say “Orbit, stop” to stop it, even while it reads.</small></span>
      <button type="button" class="switch" role="switch" aria-checked={v.claude.speak} aria-label="Read answers aloud" disabled={busy}
        onclick={() => v && save({ claude: { speak: !v.claude.speak } })}></button></div>
    {#if v.claude.speak}
      {@const nat = v.claude.natural}
      <div class="row" id="s-voice-claude-engine"><Icon name="sparkles" /><span class="grow">Voice
        <select class="input field" aria-label="Voice that reads answers" value={engine} disabled={busy || nat.installing}
          onchange={(e) => pickEngine((e.currentTarget as HTMLSelectElement).value as SpeakEngine)}>
          <option value="windows">{systemVoice(host.mac)}</option>
          <option value="natural">Natural voice</option>
        </select></span></div>
      {#if engine === 'natural' && !nat.installed}
        <div class="row"><span class="grow"><small>The natural voice sounds like a person: five female and five male voices to choose from. It’s a one-time {mb(nat.downloadBytes)} download and uses about {NATURAL_RAM} of memory while you talk to Claude. It runs on {host.here}; nothing is sent anywhere.</small>
          <small>The voice is Supertonic 3 by Supertone Inc., under the <button type="button" class="link" onclick={() => openUrl('https://huggingface.co/Supertone/supertonic-3/blob/main/LICENSE')}>OpenRAIL-M licence</button>: installing it means you agree to its use restrictions (no impersonation, harassment, deception and the like).</small>
          {#if nat.installing || nat.error}<small class:err={natStatus.tone === 'err'}>{natStatus.text}</small>{/if}</span>
          {#if !nat.installing}<button type="button" class="btn sm primary press" disabled={busy} onclick={downloadNatural}>Install</button>{/if}</div>
        {#if nat.installing}
          <div class="row"><span class="grow"><span class="bar"><span style:width="{Math.round((nat.progress ?? 0) * 100)}%"></span></span></span></div>
        {/if}
      {:else}
        {#if engine === 'natural'}
          <div class="row" id="s-voice-claude-natural"><Icon name="users" /><span class="grow">Natural voice
            <select class="input field" aria-label="Natural voice that reads answers" value={v.claude.naturalVoice} disabled={busy}
              onchange={(e) => save({ claude: { naturalVoice: (e.currentTarget as HTMLSelectElement).value } })}>
              {#each nat.voices as x (x.id)}<option value={x.id}>{x.name}</option>{/each}
            </select></span></div>
        {:else if v.claude.voices.length > 1 || !voiceKnown}
          <div class="row" id="s-voice-claude-voice"><Icon name="users" /><span class="grow">{systemVoice(host.mac)}
            <select class="input field" aria-label={`${systemVoice(host.mac)} that reads answers`} value={v.claude.speakVoice} disabled={busy}
              onchange={(e) => save({ claude: { speakVoice: (e.currentTarget as HTMLSelectElement).value } })}>
              <option value="">{host.mac ? 'The Mac’s default voice' : 'Windows’ default voice'}</option>
              {#if !voiceKnown}<option value={v.claude.speakVoice}>A voice that isn’t installed any more</option>{/if}
              {#each v.claude.voices as x (x.id)}<option value={x.id}>{x.name}{x.lang ? ` · ${x.lang}` : ''}</option>{/each}
            </select></span></div>
        {/if}
        <div class="row" id="s-voice-claude-rate"><Icon name="gauge" /><span class="grow">Speed<small>{rateLabel(rateNow)}</small>
          <input class="rate" type="range" min={SPEAK_RATE.min} max={SPEAK_RATE.max} step="1" value={v.claude.speakRate} disabled={busy}
            aria-label="Reading speed" aria-valuetext={rateLabel(rateNow)}
            oninput={(e) => (rateDraft = Number((e.currentTarget as HTMLInputElement).value))} onchange={saveRate} /></span>
          <button type="button" class="btn sm press" disabled={busy || testing} onclick={testVoice}>Test</button></div>
        {#if engine === 'natural'}
          <div class="row" data-anchor="voice-claude-engine"><span class="grow"><small>Natural voice downloaded. It’s loaded when you say “ask Claude” and uses about {NATURAL_RAM} of memory until the conversation ends.</small></span>
            <button type="button" class="btn sm ghost press" disabled={busy} onclick={removeNatural}>Delete</button></div>
        {/if}
      {/if}
    {/if}
    <!-- data-anchor: these follow the reading speed row but aren't part of it (lib/pagerows.ts) -->
    <div class="row" data-anchor="voice-claude"><Icon name="shield" /><span class="grow"><small>Only what you say after “ask Claude” (or in a follow-up), and during a meeting what Orbit hears of it, goes to Claude, through Claude Code {placeAt(v.claude, host.here)}. Orbit keeps the questions and answers of the running conversation in memory only, for the chat and “Recently heard” above, until the conversation ends or Orbit restarts. Of earlier conversations it keeps only the id, the first question as a title, the time and the folder. Its log has one line per question.</small></span></div>
  </div>

  <FallbackSettings />

  <h3 class="label" id="s-voice-meeting">Meetings</h3>
  <div class="group">
    <div class="row"><span class="grow"><small>Orbit can follow a meeting and suggest what to say. The transcript stays in memory on {host.here} and is dropped when the meeting ends, unless you turn on Record meetings below.</small></span></div>
    <div class="row" id="s-voice-meeting-auto"><Icon name="call" /><span class="grow">When a call starts<small>{meetAutoHint(v.meeting)}</small>
      <select class="input field" aria-label="When a call starts" value={meetAuto(v.meeting)} disabled={busy}
        onchange={(e) => save({ meeting: { autoMode: (e.currentTarget as HTMLSelectElement).value as MeetAuto } })}>
        {#each MEET_AUTO as a (a.mode)}<option value={a.mode}>{a.label}</option>{/each}
      </select></span></div>
    <div class="row" id="s-voice-meeting-hotkey"><Icon name="keyboard" /><span class="grow">The Orbit hotkey answers during a meeting<small>{hotkeyHint(v.meeting)}</small></span>
      <button type="button" class="switch" role="switch" aria-checked={v.meeting.hotkey} aria-label="The Orbit hotkey answers during a meeting" disabled={busy}
        onclick={() => v && save({ meeting: { hotkey: !v.meeting.hotkey } })}></button></div>
    <div class="row" id="s-voice-meeting-listen"><Icon name="mic" /><span class="grow">Listen to this meeting<small class:ok={meetStatus.tone === 'ok'}>{meetStatus.text}</small>
      {#if v.meeting.on && v.meeting.note}<small>{v.meeting.note}.</small>{/if}
      {#if recStatus.text}<small class:ok={recStatus.tone === 'ok'} class:err={recStatus.tone === 'err'}>{recStatus.text}</small>{/if}</span>
      {#if v.meeting.recording === 'asking'}<button type="button" class="btn sm primary press" disabled={busy} onclick={() => record(true)}>Start recording</button>{/if}
      {#if v.meeting.recording === 'asking' || v.meeting.recording === 'on'}<button type="button" class="btn sm ghost press" disabled={busy} onclick={() => record(false)}>Skip</button>{/if}
      {#if v.meeting.on}<button type="button" class="btn sm ghost press" disabled={busy} onclick={() => v && hold(!v.meeting.paused)}>{v.meeting.paused ? 'Resume' : 'Pause'}</button>{/if}
      <button type="button" class="btn sm press" disabled={!v.meeting.on} onclick={answer}>Answer that</button>
      <button type="button" class="switch" role="switch" aria-checked={v.meeting.on} aria-label="Listen to this meeting" disabled={busy}
        onclick={toggleMeeting}></button></div>
    {#each (['meeting', 'record'] as const) as a (a)}
      {@const k = meetKeys[a]}
      {#if k}
        <div class="row" id="s-voice-meeting-key-{a}"><Icon name="keyboard" /><span class="grow">{MEET_KEY_LABEL[a]}<small class:err={!!k.error}>{meetKeyHint(a, k)}</small></span>
          <select class="input" aria-label={MEET_KEY_LABEL[a]} value={k.key} onchange={(e) => pickMeetKey(a, (e.currentTarget as HTMLSelectElement).value)}>
            <option value="">Off</option>
            {#each k.keys as o (o.id)}<option value={o.id}>{o.name}</option>{/each}
          </select></div>
      {/if}
    {/each}
    <div class="row"><span class="grow"><small>Say “Orbit, start meeting”, then “Orbit, answer that” when someone asks you something. The answer shows on screen and is not read aloud.</small>
      <small>With Ask Claude on, Claude follows the whole meeting in one conversation: it reads up on your notes and earlier meetings when the meeting starts, gets what was said every few minutes and with each question, and remembers what you asked. It can read the transcript so far, your earlier recorded meetings and your Orbit notes, but no web pages.</small></span></div>
    <div class="row" id="s-voice-meeting-instructions"><Icon name="edit" /><span class="grow">Instructions for Claude in meetings<small>Who you are, your role, the project, how you like to answer. Claude gets them when a meeting starts (a change reaches it with your next question) and with the notes; never logged.</small>
      <textarea class="input field" rows="4" maxlength={INSTRUCTIONS_MAX} value={v.meeting.instructions} disabled={busy}
        placeholder="I’m the product manager for Orbit. Answer briefly and never commit me to dates." aria-label="Instructions for Claude in meetings"
        onchange={saveInstructions}></textarea></span></div>
    <MeetModels models={v.models} commands={v.model} claude={v.claude.found} />
    {#if mcp && v.claude.found}
      {@const ask = v.claude.mcpAsk ?? ''}
      <div class="row" id="s-voice-claude-mcp"><Icon name="puzzle" /><span class="grow">MCP servers outside meetings
        <small>{mcpAskHint(ask, placeAt(v.claude, host.here))}</small></span>
        <select class="input" aria-label="MCP servers outside meetings" value={ask} disabled={busy}
          onchange={(e) => { const a = mcpAskOf((e.currentTarget as HTMLSelectElement).value); save(mcpAskBody(a), mcpAskSaved(a)); }}>
          {#each MCP_ASK as o (o.id)}<option value={o.id}>{o.label}</option>{/each}
        </select></div>
      {#if ask}<div class="warn" role="note"><Icon name="alert" /><small class="grow">{MCP_ASK_WARN}</small></div>{/if}
      <div class="row" id="s-voice-meeting-mcp"><Icon name="puzzle" /><span class="grow">Claude Code’s MCP servers in meetings
        <small>{mcp.servers.length ? 'Claude can use the tools of a ticked server during meetings, to look things up for you. Tick only servers you trust with what’s said in your meetings: Orbit tells Claude never to send or change anything, but can’t stop a server’s tools from doing so. Orbit copies a ticked server’s settings from Claude Code into a private file while the meeting runs.' : mcp.found ? `Claude Code has no MCP servers of its own ${placeAt(v.claude, host.here)}.` : `Orbit couldn’t read Claude Code’s MCP servers ${placeAt(v.claude, host.here)}.`}</small></span></div>
      {#each mcp.servers as m (m.name)}
        <div class="row"><Icon name="plug" /><span class="grow">{m.name}</span>
          <button type="button" class="switch" role="switch" aria-checked={m.on} aria-label={`Claude can use ${m.name} in meetings`} disabled={busy}
            onclick={() => tickMCP(m.name, !m.on)}></button></div>
      {/each}
    {/if}
  </div>

  <h3 class="label" id="s-voice-record">Recording</h3>
  <div class="group">
    <div class="row" id="s-voice-record-on"><Icon name="film" /><span class="grow">Record meetings<small>{recordHint(host.mac)}</small></span>
      <button type="button" class="switch" role="switch" aria-checked={v.meeting.record} aria-label="Record meetings" disabled={busy}
        onclick={() => v && save({ meeting: { record: !v.meeting.record } }, v.meeting.record ? 'Meetings aren’t recorded' : 'Meetings Orbit listens to are recorded')}></button></div>
    {#if v.meeting.record}
      <div class="row" id="s-voice-record-ask"><Icon name="shield" /><span class="grow">Ask before recording<small>{v.meeting.ask ? 'Nothing is recorded until you press Start recording on the island. Listening for answers starts at once.' : 'Recording starts with the meeting; the island offers Copy and Skip for 20 seconds.'}</small></span>
        <button type="button" class="switch" role="switch" aria-checked={v.meeting.ask} aria-label="Ask before recording" disabled={busy}
          onclick={() => v && save({ meeting: { ask: !v.meeting.ask } })}></button></div>
      <div class="row" id="s-voice-record-consent"><Icon name="message" /><span class="grow">Consent message<small>The island offers to copy it, to paste into the meeting’s chat. Recording other people usually needs their consent.</small>
        <textarea class="input field" rows="2" maxlength={CONSENT_MAX} value={v.meeting.consent || v.meeting.consentDefault} disabled={busy}
          aria-label="Consent message" onchange={saveConsent}></textarea></span></div>
      <div class="row" id="s-voice-record-keep"><Icon name="trash" /><span class="grow">Delete recordings after<small>{host.mac ? 'Audio older than this is deleted; the notes and transcript stay.' : 'Audio and the screenshots the notes don’t show are deleted after this; the notes, the screenshots in them and the transcript stay.'}</small>
        <select class="input field" aria-label="Delete recordings after" value={v.meeting.keepDays} disabled={busy}
          onchange={(e) => save({ meeting: { keepDays: Number((e.currentTarget as HTMLSelectElement).value) } })}>
          {#each KEEP_DAYS as k (k.days)}<option value={k.days}>{k.label}</option>{/each}
        </select></span></div>
      {#if host.win}<!-- meeting screenshots: Windows only (lib/settings.ts WIN_ONLY) -->
        <div class="row" id="s-voice-record-shots"><Icon name="image" /><span class="grow">Screenshots<small>{shotsHint(v.meeting.shots)}</small>
          <select class="input field" aria-label="Screenshots" value={v.meeting.shots ?? 'window'} disabled={busy}
            onchange={(e) => save({ meeting: { shots: (e.currentTarget as HTMLSelectElement).value as MeetShots } })}>
            {#each SHOTS as o (o.id)}<option value={o.id}>{o.label}</option>{/each}
          </select></span></div>
      {/if}
      <div class="row" id="s-voice-record-catch"><Icon name="list_checks" /><span class="grow">Read what was skipped after the meeting<small>{v.meeting.catch !== false ? 'When the speech model falls behind, what it skipped is read from the recording after the meeting, before the notes. Nothing leaves this PC for it.' : 'What the speech model skips when it falls behind isn’t in the transcript or the notes.'}</small></span>
        <button type="button" class="switch" role="switch" aria-checked={v.meeting.catch !== false} aria-label="Read what was skipped after the meeting" disabled={busy}
          onclick={() => v && save({ meeting: { catch: v.meeting.catch === false } })}></button></div>
      {#if v.meeting.readersAuto}
        <div class="row" id="s-voice-record-readers"><Icon name="gauge" /><span class="grow">Read side by side<small>How many stretches are read at once after meetings and for Read again, for all the meetings being read. On most PCs more at once is slower, not quicker. Nothing is read while a meeting or a dictation is on.</small>
          <select class="input field" aria-label="Read side by side" value={v.meeting.readers ?? 0} disabled={busy}
            onchange={(e) => save({ meeting: { readers: Number((e.currentTarget as HTMLSelectElement).value) } })}>
            <option value={0}>Decide for me ({v.meeting.readersAuto} on this PC)</option>
            {#each [1, 2, 3, 4, 6, 8] as n (n)}<option value={n}>{n}</option>{/each}
          </select></span></div>
      {/if}
      <div class="row"><Icon name="folder" /><span class="grow">Saved in<small>{v.meeting.folder}</small><small>{SYNC_WARNING}</small>
        {#if !v.claude.enabled}<small>Turn on Ask Claude above for notes after each meeting; without it the recording and transcript are saved.</small>{/if}</span></div>
    {/if}
    <MeetingNotes />
  </div>

  <h3 class="label" id="s-voice-cmds">What you can say</h3>
  <div class="group">
    {#each v.commands as c (c.intent)}
      <div class="row"><span class="grow">{c.label}<small>{quoted(c)}{#if c.phrases.length > 1}{' '}· also {c.phrases.slice(1, 3).map((p) => `“${p}”`).join(', ')}{/if}{#if c.intent === 'sleep'}{' '}· off unless you turn it on{/if}</small></span>
        <button type="button" class="switch" role="switch" aria-checked={commandOn(c.intent)} aria-label={c.label} disabled={busy}
          onclick={() => setCommand(c.intent, !commandOn(c.intent))}></button></div>
    {/each}
    {#if v.status.installed && !v.status.installing}
      <div class="row"><span class="grow"><small>Speech model downloaded ({mb(v.downloadBytes)}).</small></span>
        {#if host.mac}<button type="button" class="btn sm ghost press" disabled={busy} onclick={removeAll}>Remove voice</button>
        {:else}<button type="button" class="btn sm ghost press" disabled={busy} onclick={remove}>Delete</button>{/if}</div>
    {:else if !v.status.installing}
      <div class="row"><span class="grow"><small>The speech model isn’t downloaded yet ({mb(v.downloadBytes)}, once).</small></span>
        <button type="button" class="btn sm press" disabled={busy} onclick={download}>Download</button></div>
    {/if}
  </div>
{/if}

<style>
  .label { padding: 14px 4px 2px; scroll-margin-top: 8px; }
  .input.field { display: block; width: 100%; margin-top: 8px; }
  textarea.field { resize: vertical; font: inherit; line-height: 1.4; }
  .rate { display: block; width: 100%; margin-top: 8px; accent-color: var(--accent); }
  .recent { list-style: none; margin: 4px 0 0; padding: 0; display: grid; gap: 2px; }
  .recent li { display: flex; gap: 8px; align-items: baseline; flex-wrap: wrap; }
  .recent li span { font-size: var(--fs-meta); }
  /* one line when there's room; in a narrow window the phrase gets a line of its own, so its placeholder isn't cut */
  .add { gap: 8px; flex-wrap: wrap; }
  .add .input { flex: 1 1 14em; min-width: 0; }
  .add .pick { display: flex; gap: 8px; flex: 1 1 12em; min-width: 0; }
  .add .pick .input { flex: 1 1 0; }
  .warn { display: flex; gap: 12px; margin: 4px 14px 10px; padding: 12px 14px; border-radius: 12px;
    border: 1px solid color-mix(in srgb, var(--warn) 45%, transparent); background: color-mix(in srgb, var(--warn) 10%, transparent); }
  .warn > :global(svg) { color: var(--warn); flex: none; margin-top: 2px; }
  .warn ul { margin: 6px 0; padding-left: 18px; display: grid; gap: 2px; }
  .warn .bt { display: flex; gap: 6px; justify-content: flex-end; margin-top: 10px; }
  .label.first { padding-top: 2px; }
  small.ok { color: var(--ok); }
  small.err { color: var(--bad, var(--err)); }
  .link { all: unset; cursor: pointer; color: var(--live); text-decoration: underline; }
  .link:focus-visible { outline: 2px solid var(--live); outline-offset: 2px; border-radius: 2px; }
  .bar { display: block; height: 4px; border-radius: 2px; background: var(--line); overflow: hidden; }
  .bar > span { display: block; height: 100%; background: var(--accent); transition: width .4s ease; }
  .chips { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 4px; }
  .chip { display: inline-flex; align-items: center; gap: 4px; padding: 2px 8px; border-radius: 999px; border: 1px solid var(--line);
    background: transparent; color: inherit; font-size: var(--fs-meta); cursor: pointer; }
  .chip:hover { border-color: var(--muted); }
  .train { display: grid; gap: 8px; padding: 4px 14px 12px 44px; }
  .say { display: flex; align-items: center; gap: 10px; padding: 10px 12px; border-radius: 12px; background: var(--hover, rgba(127,127,127,.08)); }
  .say > span:nth-child(2) { flex: 1; }
  .say .dot { width: 10px; height: 10px; border-radius: 50%; background: var(--muted); flex: none; }
  .say.live .dot { background: var(--accent); animation: pulse 1.1s ease-in-out infinite; }
  @keyframes pulse { 0%, 100% { transform: scale(1); opacity: 1; } 50% { transform: scale(1.5); opacity: .5; } }
  @media (prefers-reduced-motion: reduce) { .say.live .dot { animation: none; } }
  .train ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 4px; }
  .train li { display: flex; align-items: center; gap: 8px; color: var(--muted); }
  .train li.ok { color: inherit; }
  .train li :global(svg) { flex: none; }
  .train li.ok :global(svg) { color: var(--ok); }
  .train li small { margin-left: auto; color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
