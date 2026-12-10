// SPDX-License-Identifier: GPL-3.0-or-later
// Settings categories and the search index (Settings.svelte). One category shows at a time: a sidebar on a wide
// window, a list you open on a narrow one. Every row of every category has an item here, so search finds it. Deep links (ui.sheetArg, "settings:<anchor>") name a category or a row
// inside one; catOf maps either to the category it was made in, placeOf to the page it is on now (a row of a
// feature is on that feature's page: "feature pages" below).

import { FEATURE_UI, featureIds, featuresHere } from './features';

export interface SettingsHost { mac: boolean; Here: string; login: string; hello: string; osName?: string; os?: string }

export interface SettingsCat { id: string; label: string; icon: string; group: string; words: string }

// A setting the search finds. anchor = the row's element id without "s-"; none opens the category at its top.
// feat: the feature the row belongs to (Settings → Features, lib/features.ts): the row is on that feature's page, and
// while the feature is off the row is hidden and search says it's turned off in Features.
export interface SettingsItem { cat: string; label: string; anchor?: string; words?: string; feat?: string }

// The sidebar's groups in order, by what people come to do; '' and 'end' have no heading (About sits apart at the end).
export const GROUPS: { id: string; label: string }[] = [
  { id: '', label: '' }, { id: 'privacy', label: 'Privacy & security' }, { id: 'devices', label: 'Devices' },
  { id: 'alerts', label: 'Notifications & calls' }, { id: 'features', label: 'Tools' }, { id: 'advanced', label: 'More' }, { id: 'end', label: '' },
];

// Ids are deep links too ("settings:modules"), so an old id keeps its meaning when the label changes.
export const CATS: SettingsCat[] = [
  { id: 'features', label: 'Features', icon: 'toggle', group: '', words: 'features turn on off enable disable switch use what orbit can do' }, // lib/features.ts
  { id: 'general', label: 'General', icon: 'settings', group: '', words: 'this pc this mac computer' },
  { id: 'look', label: 'Appearance', icon: 'sun', group: '', words: 'look theme colour color' },
  { id: 'privacy', label: 'Privacy mode & pause', icon: 'hide', group: 'privacy', words: 'private screen share sharing presenting meeting pause break' },
  { id: 'lock', label: 'Lock Orbit', icon: 'lock', group: 'privacy', words: 'security app lock' },
  { id: 'perms', label: 'Permissions', icon: 'shield', group: 'privacy', words: 'privacy access allow' },
  { id: 'pair', label: 'Add a phone or PC', icon: 'qr', group: 'devices', words: 'add a phone pair device new pc computer code qr' },
  { id: 'paired', label: 'Paired devices', icon: 'link', group: 'devices', words: 'trust unpair' },
  { id: 'screen', label: 'Screen sharing', icon: 'monitor', group: 'devices', words: 'screen view control remote desktop phone' },
  { id: 'modules', label: 'Calls & notifications', icon: 'bell', group: 'alerts', words: 'modules features phone' },
  { id: 'focus', label: 'Focus', icon: 'moon', group: 'alerts', words: 'do not disturb dnd quiet' },
  { id: 'island', label: 'Island', icon: 'app_window', group: 'features', words: 'media island notch' },
  { id: 'sync', label: 'Sync & automation', icon: 'swap', group: 'features', words: 'rules triggers' },
  { id: 'leave', label: 'Leaving', icon: 'map_pin', group: 'features', words: 'leave leaving trip travel checklist battery charge going out calendar' },
  { id: 'clips', label: 'Clipboard & screenshots', icon: 'clipboard', group: 'features', words: 'copy paste' },
  { id: 'notes', label: 'Notes', icon: 'note', group: 'features', words: 'vault obsidian markdown files databases' },
  { id: 'ai', label: 'AI agents', icon: 'sparkles', group: 'features', words: 'mcp claude codex ai' },
  { id: 'conn', label: 'Connections', icon: 'wifi', group: 'advanced', words: 'network' },
  { id: 'integrations', label: 'Integrations', icon: 'puzzle', group: 'advanced', words: 'developer voice speech microphone' },
  { id: 'extensions', label: 'Extensions', icon: 'puzzle', group: 'advanced', words: 'apps plugins add-ons scripts connect token island developer' }, // docs/EXTENSIONS.md
  { id: 'labs', label: 'Labs', icon: 'sparkles', group: 'advanced', words: 'experimental' },
  { id: 'about', label: 'About', icon: 'help', group: 'end', words: 'version' },
];

export const DEFAULT_CAT = 'general';

// Settings a Mac doesn't have (each section hides these rows on a Mac too), so search skips them there.
export const WIN_ONLY = new Set(['n-gaming-auto', 'i-status', 'i-batt', 'screen-admin', 'voice-claude-where', 'voice-claude-distro',
  'voice-claude-wsldir', 'voice-record-shots', 'voice-dictate', 'voice-dictate-hold', 'voice-dictate-toggle', 'voice-dictate-speech',
  'voice-dictate-language', 'voice-dictate-clean', 'voice-dictate-clean-model', 'voice-dictate-words', 'feature-dictation']);

export function settingsItems(h: SettingsHost): SettingsItem[] {
  const all = allItems(h);
  return h.mac ? all.filter((i) => !i.anchor || !WIN_ONLY.has(i.anchor)) : all;
}

function allItems(h: SettingsHost): SettingsItem[] {
  const os = h.osName || (h.mac ? 'macOS' : 'Windows');
  return [
    { cat: 'features', label: 'Turn features on or off', words: 'features enable disable switch' },
    // each feature's row on the page (FeaturesSettings.svelte, id "s-feature-<id>"): never hidden, it's how a feature comes back
    ...featuresHere(h.os || (h.mac ? 'darwin' : 'windows')).map((f) => ({ cat: 'features', label: f.name, anchor: `feature-${f.id}`, words: 'turn on off feature' })),
    { cat: 'general', label: 'Name', anchor: 'name', words: 'rename' },
    { cat: 'general', label: 'Type', anchor: 'type', words: 'pc laptop kind' },
    { cat: 'general', label: h.login, anchor: 'login', words: 'autostart startup boot login' },
    { cat: 'general', label: 'Quick search', anchor: 'quick', words: 'hotkey shortcut launcher global keyboard', feat: 'quick-search' },
    { cat: 'general', label: 'What the quick search shortcut opens', anchor: 'quick-opens', words: 'voice listen speak microphone mic sentence launcher shortcut search box', feat: 'quick-search' },
    { cat: 'look', label: 'Theme', anchor: 'theme', words: 'dark light system mode' },
    { cat: 'look', label: 'Colour', anchor: 'colour', words: 'color accent palette' },
    { cat: 'privacy', label: 'Privacy mode', anchor: 'privacy-mode', words: 'private hide notifications texts sms codes clipboard previews island presenting' },
    { cat: 'privacy', label: 'Turn on while I share my screen', anchor: 'privacy-auto', words: 'automatic auto screen share sharing zoom teams meet presenting' },
    { cat: 'privacy', label: 'Pause Orbit', anchor: 'pause', words: 'pause break off stop resume hours' },
    { cat: 'privacy', label: 'Show the island in screen shares', anchor: 'i-share', words: 'hide island screen share sharing screenshots', feat: 'island' },
    { cat: 'lock', label: 'Lock Orbit', anchor: 'lock', words: `pin password ${h.hello}` },
    { cat: 'perms', label: 'Permissions', words: 'allow ask deny accessibility screen recording microphone notifications' },
    { cat: 'perms', label: `${os} permissions`, anchor: 'perms-os', words: 'system os' },
    { cat: 'perms', label: 'What each device may do', anchor: 'perms-devices', words: 'device phone trust level' },
    { cat: 'pair', label: 'Pairing code', anchor: 'pair', words: 'qr code phone tablet scan' },
    { cat: 'pair', label: 'Other PCs you can reach from anywhere', anchor: 'agents', words: 'pc mac computer tailscale tailnet away' },
    { cat: 'pair', label: 'Pair with a PC on your home network', anchor: 'agents-lan', words: 'pc mac computer lan wifi local code' },
    { cat: 'paired', label: 'Paired devices', anchor: 'paired', words: 'unpair remove rename label' },
    { cat: 'paired', label: 'Trust level', anchor: 'paired', words: 'trust full control ask' },
    { cat: 'paired', label: 'Hidden devices', anchor: 'hidden', words: 'hidden unhide show' },
    { cat: 'screen', label: 'Screen view and control', anchor: 'screen-view', words: 'screen share remote desktop labs', feat: 'screen' },
    { cat: 'screen', label: 'Admin mode', anchor: 'screen-admin', words: 'administrator admin uac elevated prompts', feat: 'screen' },
    // how this PC controls each phone (components/PhoneControlSettings.svelte, CTRL-CONTRACT): the Orbit app or Wireless debugging
    { cat: 'screen', label: 'Control your phones', anchor: 'phone-control', words: 'control phone phones android adb wireless debugging without adb orbit app accessibility control from your pc pair pairing usb mouse keyboard sound way how', feat: 'phone-screen' },
    { cat: 'screen', label: 'Phone apps open', anchor: 'phone-apps', words: 'phone screen android app apps window own separate mirror shortcut quick search', feat: 'phone-screen' },
    // Shared mouse and keyboard (components/ShareMouse.svelte, SHARE-CONTRACT): where the devices are around this PC's screens
    // what to allow first (SHAREX-CONTRACT 3 "needs"): its words are this system's
    { cat: 'screen', label: 'Allow Orbit to share the mouse', anchor: 'share-needs', feat: 'sharemouse',
      words: `shared mouse keyboard permission permissions allow ${h.mac ? 'accessibility input monitoring privacy security system settings' : h.os === 'linux' ? 'input devices udev rule terminal command wayland x11 desktop' : ''}` },
    { cat: 'screen', label: 'How the mouse goes to a device', anchor: 'share-how', words: 'shared mouse cursor pointer move side edge arrow keys ctrl alt jump wayland', feat: 'sharemouse' },
    { cat: 'screen', label: 'Bring the mouse back', anchor: 'share-back', words: `shared mouse cursor pointer keyboard back return ctrl alt esc escape stuck shortcut${h.mac ? ' control option' : ''}`, feat: 'sharemouse' },
    { cat: 'screen', label: 'Where your devices are', anchor: 'share-arrange', words: 'shared mouse cursor pointer keyboard arrange arrangement place position side drag screen monitor display phone pc move layout desk', feat: 'sharemouse' },
    { cat: 'screen', label: 'Copy and paste across devices', anchor: 'share-clip', words: 'shared mouse cursor keyboard copy paste clipboard', feat: 'sharemouse' },
    { cat: 'screen', label: 'Let my other PCs use their mouse and keyboard here', anchor: 'share-accept', words: 'shared mouse cursor pointer keyboard allow accept other pc pcs control use', feat: 'sharemouse' },
    { cat: 'modules', label: 'Calls', anchor: 'm-calls', words: 'phone call answer sms text reply', feat: 'calls' },
    { cat: 'modules', label: 'Notifications', anchor: 'm-notifs', words: 'mirror sms', feat: 'notifications' },
    { cat: 'modules', label: 'Remote', anchor: 'm-remote', words: 'trackpad keyboard mouse', feat: 'remote' },
    { cat: 'modules', label: 'Notifications from other devices', anchor: 'popups-inorbit', words: 'in orbit only popup toast banner island hide keep inside phone', feat: 'notifications' },
    { cat: 'modules', label: `Pop up in ${os}`, anchor: 'popups', words: 'popup toast banner important', feat: 'notifications' },
    { cat: 'modules', label: 'Apps allowed to pop up', anchor: 'popups-apps', words: 'allow allowlist approved always popup toast', feat: 'notifications' },
    { cat: 'modules', label: 'Quiet hours for phone notifications', anchor: 'popups-quiet', words: 'do not disturb dnd night sleep schedule silence popup toast', feat: 'notifications' },
    { cat: 'modules', label: 'Pause phone notifications', anchor: 'popups-pause', words: 'snooze quiet mute silence hour tomorrow popup toast', feat: 'notifications' },
    { cat: 'focus', label: 'Calls during focus', anchor: 'f-calls', words: 'starred contacts repeat callers', feat: 'focus' },
    { cat: 'focus', label: 'Apps allowed during focus', anchor: 'f-apps', words: 'allow quiet', feat: 'focus' },
    { cat: 'island', label: 'Show the island', anchor: 'i-media', words: 'media island now playing music song off', feat: 'island' },
    { cat: 'island', label: 'Hide after', anchor: 'i-hide', words: 'tuck timeout', feat: 'island' },
    { cat: 'island', label: 'Snooze', anchor: 'i-snooze', words: 'pause hide', feat: 'island' },
    { cat: 'island', label: 'Island look', anchor: 'i-look', words: 'look style design preview try', feat: 'island' },
    { cat: 'island', label: 'At rest', anchor: 'i-rest', words: 'shape notch pill line hidden bar tucked time clock date opening swell', feat: 'island' },
    { cat: 'island', label: 'Player', anchor: 'i-player', words: 'layout compact card wide cover music', feat: 'island' },
    { cat: 'island', label: 'Status on the right', anchor: 'i-status', words: 'dots bar icons beside', feat: 'island' },
    { cat: 'island', label: 'Answers stay', anchor: 'i-answers', words: 'claude answer seconds keep', feat: 'island' },
    { cat: 'island', label: 'Width', anchor: 'i-width', words: 'wide narrow size', feat: 'island' },
    { cat: 'island', label: 'Shortcuts on the island', anchor: 'i-shortcuts', words: 'buttons floating beside tiles icons', feat: 'island' },
    { cat: 'island', label: 'Battery ring', anchor: 'i-batt', words: 'battery level taskbar tray', feat: 'island' },
    { cat: 'island', label: 'Island colour', anchor: 'i-colour', words: 'accent color background see-through glass outline ring glow corners round soft square', feat: 'island' },
    { cat: 'island', label: 'Position', anchor: 'i-place', words: 'placement edge top notch centre center drag reset', feat: 'island' },
    { cat: 'island', label: 'Call island', anchor: 'i-calls', words: 'calls fold', feat: 'island' },
    { cat: 'island', label: 'Order tracking', anchor: 'i-orders', words: 'delivery food grocery parcel zomato swiggy blinkit zepto amazon', feat: 'island' },
    { cat: 'island', label: 'Timer pill', anchor: 'i-timer', words: 'pomodoro countdown', feat: 'island' },
    { cat: 'island', label: 'Meeting reminders', anchor: 'i-meet', words: 'calendar meeting join', feat: 'calendar' },
    { cat: 'island', label: 'Wake me before meetings', anchor: 'i-wake', words: 'calendar meeting call ready idle work', feat: 'calendar' },
    { cat: 'sync', label: 'Sync media across devices', anchor: 'y-media', words: 'pause play music', feat: 'sync' },
    { cat: 'sync', label: 'Sync Do Not Disturb', anchor: 'y-dnd', words: 'dnd quiet', feat: 'sync' },
    { cat: 'sync', label: 'Smart triggers', anchor: 'triggers', words: 'rules automation automate bedtime leave home battery', feat: 'automation' },
    { cat: 'leave', label: 'Try leaving now', anchor: 'leave-try', words: 'test start', feat: 'leave' },
    { cat: 'leave', label: 'Leaving checklist', anchor: 'leave-list', words: 'charge battery items list', feat: 'leave' },
    { cat: 'leave', label: 'Plan from calendar events', anchor: 'leave-cal', words: 'calendar words early', feat: 'leave' },
    { cat: 'clips', label: 'Clipboard history', anchor: 'clip-history', words: 'clips copy paste', feat: 'clip-history' },
    { cat: 'clips', label: 'Copied images', anchor: 'clip-images', words: 'image picture screenshot', feat: 'clipboard' },
    { cat: 'clips', label: 'Show codes on the island', anchor: 'clip-codes', words: 'otp one-time code sms 2fa', feat: 'notifications' },
    { cat: 'clips', label: `Screenshots from ${h.Here}`, anchor: 'pcshots', words: 'screenshot send', feat: 'pc-shots' },
    { cat: 'clips', label: 'Screenshots from phones', anchor: 'shots', words: 'screenshot folder', feat: 'screenshots' },
    { cat: 'notes', label: 'Vault folder', anchor: 'n-dir', words: 'notes folder location obsidian documents', feat: 'notes' },
    { cat: 'notes', label: 'Google Drive', anchor: 'n-drive', words: 'notes drive backup cloud', feat: 'notes' },
    { cat: 'notes', label: 'Sync notes with my PCs', anchor: 'n-sync', words: 'notes vault sync files share', feat: 'notes' },
    { cat: 'ai', label: 'Connect an agent', anchor: 'n-ai', words: 'mcp claude codex agents notes databases setup', feat: 'agents' },
    { cat: 'ai', label: 'Orbit MCP connection', anchor: 'n-link', words: 'mcp agents allow revoke token connect claude codex', feat: 'agents' },
    { cat: 'ai', label: 'Agents on other machines', anchor: 'n-remote', words: 'remote server vm cloud laptop raspberry pi ssh tailscale agent-pair mcp claude codex agents', feat: 'agents' },
    { cat: 'ai', label: 'At my PC or away', anchor: 'n-presence', words: 'presence desk benchmark wifi bluetooth idle here', feat: 'agents' },
    { cat: 'ai', label: 'Questions from AI agents', anchor: 'n-questions', words: 'ask questions agents mcp claude codex forge', feat: 'agents' },
    { cat: 'ai', label: 'Agents can call me', anchor: 'n-calls', words: 'call ring phone agents', feat: 'agents' },
    { cat: 'ai', label: 'Ring through Silent', anchor: 'n-priority', words: 'priority break through silent do not disturb dnd', feat: 'agents' },
    { cat: 'ai', label: 'Alarm mode', anchor: 'n-bypass', words: 'alarm bypass repeat', feat: 'agents' },
    { cat: 'ai', label: 'Open alerts and calls over everything', anchor: 'n-fullpage', words: 'full page alert call window interrupt agents mcp', feat: 'agents' },
    { cat: 'ai', label: 'Quiet hours for AI agents', anchor: 'n-quiet', words: 'do not disturb dnd night sleep schedule silence agents mcp claude codex', feat: 'agents' },
    { cat: 'ai', label: 'Pause AI agents', anchor: 'n-pause', words: 'snooze quiet mute silence hour tomorrow agents mcp claude codex', feat: 'agents' },
    { cat: 'ai', label: 'Priority calls get through quiet time', anchor: 'n-quiet-priority', words: 'priority emergency sleep night quiet gaming calls agents', feat: 'agents' },
    { cat: 'ai', label: 'Gaming mode', anchor: 'n-gaming', words: 'game gaming play steam full screen silent quiet agents calls mcp meetings voice memory ram', feat: 'agents' },
    { cat: 'ai', label: 'Gaming mode during full-screen games', anchor: 'n-gaming-auto', words: 'game gaming automatic full screen agents', feat: 'agents' },
    { cat: 'ai', label: 'Muted agents', anchor: 'n-muted', words: 'mute silence block quiet agents mcp claude codex', feat: 'agents' },
    { cat: 'conn', label: 'Home network', anchor: 'c-lan', words: 'lan wifi local trusted home networks rename label remove forget several' },
    { cat: 'conn', label: 'Away from home', anchor: 'c-ts', words: 'tailscale vpn tailnet anywhere remote outside' },
    { cat: 'conn', label: 'Bluetooth', anchor: 'c-bt', words: 'bluetooth rfcomm nearby offline' },
    { cat: 'conn', label: 'Full access on the home network', anchor: 'c-full', words: 'lan wifi trusted permissions everything' },
    { cat: 'conn', label: 'Is this your home network?', anchor: 'c-trust', words: 'lan wifi trusted home trust this network' },
    { cat: 'conn', label: 'Tell me when a device leaves home', anchor: 'c-left', words: 'left behind wifi away notice', feat: 'alerts' },
    { cat: 'extensions', label: 'Add an extension manually', anchor: 'extensions', words: 'apps plugins add-ons manifest token paste connect', feat: 'extensions' },
    { cat: 'integrations', label: 'Voice commands', anchor: 'voice', words: 'voice speech orbit say talk microphone mic wake word hey assistant offline', feat: 'voice' },
    { cat: 'integrations', label: 'Microphone for voice commands', anchor: 'voice-mic', words: 'mic microphone headset earbuds voice', feat: 'voice' },
    { cat: 'integrations', label: 'Teach Orbit your voice', anchor: 'voice-train', words: 'train learn voice pronunciation accent', feat: 'voice' },
    { cat: 'integrations', label: 'Speech model', anchor: 'voice-model', words: 'speech model light heavy parakeet whisper accurate accuracy download transcription recognition memory', feat: 'voice' },
    { cat: 'integrations', label: 'Languages you speak to Claude', anchor: 'voice-language', words: 'language languages hindi english hinglish mixed devanagari multilingual speech whisper claude question', feat: 'claude' },
    { cat: 'integrations', label: 'Commands in the middle of speech', anchor: 'voice-mid', words: 'voice middle speech dictating dictation talking call wake word anywhere', feat: 'voice' },
    { cat: 'integrations', label: 'Your voice commands', anchor: 'voice-own', words: 'own phrase phrases custom add remember', feat: 'voice' },
    { cat: 'integrations', label: 'Dictation', anchor: 'voice-dictate', words: 'dictation dictate type typing speech to text', feat: 'dictation' },
    { cat: 'integrations', label: 'Hold to dictate', anchor: 'voice-dictate-hold', words: 'dictation dictate shortcut hotkey key hold', feat: 'dictation' },
    { cat: 'integrations', label: 'Hands-free dictation', anchor: 'voice-dictate-toggle', words: 'dictation dictate shortcut hotkey key toggle start stop', feat: 'dictation' },
    { cat: 'integrations', label: 'Speech model for dictation', anchor: 'voice-dictate-speech', words: 'dictation dictate speech model whisper parakeet', feat: 'dictation' },
    { cat: 'integrations', label: 'Dictation language', anchor: 'voice-dictate-language', words: 'dictation dictate language hindi english hinglish', feat: 'dictation' },
    { cat: 'integrations', label: 'Cleanup model', anchor: 'voice-dictate-clean-model', words: 'dictation dictate cleanup claude model', feat: 'dictation' },
    { cat: 'integrations', label: 'Your words', anchor: 'voice-dictate-words', words: 'dictation dictate words names spelling correction vocabulary', feat: 'dictation' },
    { cat: 'integrations', label: 'Ask Claude', anchor: 'voice-claude', words: 'claude code ai assistant question ask answer voice anthropic', feat: 'claude' },
    { cat: 'integrations', label: 'Ask Claude chat', anchor: 'voice-claude-chat', words: 'claude chat conversation type reply continue resume terminal history', feat: 'claude' },
    { cat: 'integrations', label: 'Ask Claude shortcuts', anchor: 'voice-claude-key-claude', words: 'claude shortcut shortcuts hotkey keyboard keys chat new conversation terminal language hindi english', feat: 'claude' },
    { cat: 'integrations', label: 'Chat shortcut', anchor: 'voice-claude-key-claudeChat', words: 'claude chat shortcut hotkey keyboard', feat: 'claude' },
    { cat: 'integrations', label: 'New conversation shortcut', anchor: 'voice-claude-key-claudeNew', words: 'claude new conversation shortcut hotkey keyboard', feat: 'claude' },
    { cat: 'integrations', label: 'Terminal shortcut', anchor: 'voice-claude-key-claudeTerminal', words: 'claude terminal shortcut hotkey keyboard', feat: 'claude' },
    { cat: 'integrations', label: 'Language shortcut', anchor: 'voice-claude-key-claudeLang', words: 'claude language hindi english shortcut hotkey keyboard', feat: 'claude' },
    { cat: 'integrations', label: 'Where Claude Code runs', anchor: 'voice-claude-where', words: 'claude code wsl linux ubuntu windows subsystem runs place', feat: 'claude' },
    { cat: 'integrations', label: 'WSL distribution for Claude Code', anchor: 'voice-claude-distro', words: 'claude code wsl linux ubuntu debian distribution distro', feat: 'claude' },
    { cat: 'integrations', label: 'Folder Claude works in, in WSL', anchor: 'voice-claude-wsldir', words: 'claude code wsl linux folder directory files working home path', feat: 'claude' },
    { cat: 'integrations', label: 'Folder Claude works in', anchor: 'voice-claude-dir', words: 'claude code folder directory files working', feat: 'claude' },
    { cat: 'integrations', label: 'Agent that answers', anchor: 'voice-claude-agent', words: 'claude code codex agent ai answer meeting notes', feat: 'claude' },
    { cat: 'integrations', label: 'Model Claude answers with', anchor: 'voice-claude-model', words: 'claude model opus fable sonnet haiku ai answer meeting notes', feat: 'claude' },
    { cat: 'integrations', label: 'When Orbit isn’t sure', anchor: 'voice-fallback', words: 'claude fallback unsure', feat: 'voice' },
    { cat: 'integrations', label: 'Model for what Orbit doesn’t know', anchor: 'voice-fallback-model', words: 'claude fallback model', feat: 'voice' },
    { cat: 'integrations', label: 'Let Claude take what Orbit doesn’t know', anchor: 'voice-fallback-on', words: 'claude fallback did you mean unknown command understand sentence voice ai', feat: 'voice' },
    { cat: 'integrations', label: 'Clean up dictation with Claude', anchor: 'voice-dictate-clean', words: 'dictation dictate cleanup clean punctuation scratch that correction claude typing', feat: 'dictation' },
    { cat: 'integrations', label: 'Keep listening for a follow-up', anchor: 'voice-claude-follow', words: 'claude follow up question conversation listening', feat: 'claude' },
    { cat: 'integrations', label: 'Read answers aloud', anchor: 'voice-claude-speak', words: 'claude read aloud speak speech voice text to speech tts narrator speed rate test', feat: 'claude' },
    { cat: 'integrations', label: 'Voice that reads answers', anchor: 'voice-claude-engine', words: 'claude natural voice windows mac voice neural female male woman man download tts text to speech supertonic', feat: 'claude' },
    { cat: 'integrations', label: 'Natural voice', anchor: 'voice-claude-natural', words: 'claude natural voice female male supertonic', feat: 'claude' },
    { cat: 'integrations', label: 'System voice', anchor: 'voice-claude-voice', words: 'claude system voice windows mac narrator', feat: 'claude' },
    { cat: 'integrations', label: 'Reading speed', anchor: 'voice-claude-rate', words: 'claude read aloud speed rate fast slow', feat: 'claude' },
    { cat: 'integrations', label: 'Meetings', anchor: 'voice-meeting', words: 'meeting meetings call teams transcript transcription suggest answer reply what should i say claude', feat: 'meetings' },
    { cat: 'integrations', label: 'When a call starts', anchor: 'voice-meeting-auto', words: 'meeting call automatic automatically detect detected teams meet slack discord start listening cancel ask hotkey alt space record', feat: 'meetings' },
    { cat: 'integrations', label: 'The Orbit hotkey answers during a meeting', anchor: 'voice-meeting-hotkey', words: 'meeting hotkey shortcut alt space answer that launcher quick search key', feat: 'meetings' },
    { cat: 'integrations', label: 'Listen to this meeting', anchor: 'voice-meeting-listen', words: 'meeting listen start stop answer that transcript pc sound microphone', feat: 'meetings' },
    { cat: 'integrations', label: 'Meeting shortcut', anchor: 'voice-meeting-key-meeting', words: 'meeting shortcut hotkey keyboard key start stop listen global', feat: 'meetings' },
    { cat: 'integrations', label: 'Recording shortcut', anchor: 'voice-meeting-key-record', words: 'meeting record recording shortcut hotkey keyboard key start stop global', feat: 'meetings' },
    { cat: 'integrations', label: 'Instructions for Claude in meetings', anchor: 'voice-meeting-instructions', words: 'meeting instructions claude prompt role context about me notes', feat: 'meetings' },
    { cat: 'integrations', label: 'Claude model in meetings', anchor: 'voice-meeting-model', words: 'meeting claude model opus fable sonnet haiku answers notes', feat: 'meetings' },
    { cat: 'integrations', label: 'Speech model in meetings', anchor: 'voice-meeting-speech', words: 'meeting speech model whisper parakeet heavy light transcription memory', feat: 'meetings' },
    { cat: 'integrations', label: 'Claude Code’s MCP servers in meetings', anchor: 'voice-meeting-mcp', words: 'mcp servers tools claude code meeting allow github linear jira notion', feat: 'meetings' },
    { cat: 'integrations', label: 'MCP servers outside meetings', anchor: 'voice-claude-mcp', words: 'mcp servers tools claude code ask chat all ticked none allow', feat: 'claude' },
    { cat: 'integrations', label: 'Recording', anchor: 'voice-record', words: 'record recording meeting saved folder', feat: 'meetings' },
    { cat: 'integrations', label: 'Record meetings', anchor: 'voice-record-on', words: 'record recording meeting audio images notes notetaker minutes summary action items', feat: 'meetings' },
    { cat: 'integrations', label: 'Ask before recording', anchor: 'voice-record-ask', words: 'record recording ask before consent permission start skip', feat: 'meetings' },
    { cat: 'integrations', label: 'Consent message', anchor: 'voice-record-consent', words: 'consent message recording notetaker copy chat permission', feat: 'meetings' },
    { cat: 'integrations', label: 'Delete recordings after', anchor: 'voice-record-keep', words: 'delete recordings retention keep days audio images storage', feat: 'meetings' },
    { cat: 'integrations', label: 'Meeting screenshots', anchor: 'voice-record-shots', words: 'meeting recording screenshots screen window capture images shots whole screen off', feat: 'meetings' },
    { cat: 'integrations', label: 'Read what was skipped after the meeting', anchor: 'voice-record-catch', words: 'meeting recording skipped behind catch up transcript', feat: 'meetings' },
    { cat: 'integrations', label: 'Read side by side', anchor: 'voice-record-readers', words: 'meeting recording read again side by side parallel at once speed stretches processor', feat: 'meetings' },
    { cat: 'integrations', label: 'What you can say', anchor: 'voice-cmds', words: 'voice commands list phrases say', feat: 'voice' },
    { cat: 'integrations', label: 'Tell my phones when a download finishes', anchor: 'dev-downloads', words: 'developer downloads watch finished', feat: 'downloads' },
    { cat: 'labs', label: 'iPhone push', anchor: 'labs-iospush', words: 'ios iphone apns push relay notifications', feat: 'agents' },
    { cat: 'about', label: 'Version', anchor: 'version', words: 'update updates version which' },
    { cat: 'about', label: 'Tour and what’s new', anchor: 'guide', words: 'tour quick start changelog help' },
    { cat: 'about', label: 'Run setup again', anchor: 'setup', words: 'onboarding firewall check' },
    { cat: 'about', label: 'Keyboard shortcuts', anchor: 'keys', words: 'keys hotkeys' },
    { cat: 'about', label: 'Log', anchor: 'log', words: 'log file port' },
    { cat: 'about', label: 'Open-source licences', anchor: 'licences', words: 'license licence gpl source code notices third party' },
    { cat: 'about', label: 'Privacy', anchor: 'privacy-page', words: 'privacy policy data what leaves tracking analytics' },
  ];
}

// ---- features turned off (lib/features.ts): the rows they hide, by the index ----

// offAnchors: the anchors of the rows whose feature is off.
export const offAnchors = (items: SettingsItem[], off: Set<string>) =>
  new Set(items.filter((i) => i.anchor && i.feat && off.has(i.feat)).map((i) => i.anchor!));
// itemOff: a search result whose feature is off ("Turned off in Features").
export const itemOff = (i: SettingsItem, off: Set<string>) => !!i.feat && off.has(i.feat);
// catOff: every row of the section belongs to a feature that is off, so the section isn't listed.
export function catOff(cat: string, items: SettingsItem[], off: Set<string>): boolean {
  const its = items.filter((i) => i.cat === cat);
  return its.length > 0 && its.every((i) => itemOff(i, off));
}

// Deep-link anchors that name no category and no search item (the old one-page sections). Rows that moved keep
// their anchors in the items above (s-i-share was in Privacy, the n-* agent rows in AI agents), so catOf follows;
// placeOf opens them where they are now.
export const ANCHOR_CAT: Record<string, string> = { pc: 'general', dev: 'integrations' };

// catOf: the category a deep link opens; '' when it names nothing.
export function catOf(anchor: string, items: SettingsItem[] = []): string {
  if (!anchor) return '';
  if (CATS.some((c) => c.id === anchor)) return anchor;
  return ANCHOR_CAT[anchor] || items.find((i) => i.anchor === anchor)?.cat || '';
}

// ---- feature pages (Settings → Features → a feature) ----
// Every setting whose index item names a feature (feat) lives on that feature's own page, and nowhere else; the rest
// stay in their sections. A section left with nothing isn't listed, and its id still opens where its rows went.
// Pages are ids too: a section's id, or "feature:<id>" for a feature's page. A feature this computer doesn't have
// (featuresHere: Linux has no island, voice…) has no page here, so its rows stay where they were.

export const FEATURE_PAGE = 'feature:';
export const featurePage = (id: string) => `${FEATURE_PAGE}${id}`;
// pageFeature: the feature a page id is the page of ('' for a section).
export const pageFeature = (page: string) => (page.startsWith(FEATURE_PAGE) ? page.slice(FEATURE_PAGE.length) : '');
// hereOf: the features this computer has (lib/features.ts), for the host the index was made for.
export const hereOf = (h: SettingsHost) => featureIds(h.os || (h.mac ? 'darwin' : 'windows'));

// homeOf: the page a setting is on.
export const homeOf = (i: SettingsItem, here: Set<string>) => (i.feat && here.has(i.feat) ? featurePage(i.feat) : i.cat);
// featureAnchors: the anchors on a feature's page. movedAnchors: the anchors that left their section for a page.
export const featureAnchors = (items: SettingsItem[], feat: string) => new Set(items.filter((i) => i.anchor && i.feat === feat).map((i) => i.anchor!));
export const movedAnchors = (items: SettingsItem[], here: Set<string>) =>
  new Set(items.filter((i) => i.anchor && i.feat && here.has(i.feat)).map((i) => i.anchor!));
// sectionGone: every setting of the section moved to a feature page, so it isn't listed (Features never goes).
export function sectionGone(cat: string, items: SettingsItem[], here: Set<string>): boolean {
  const its = items.filter((i) => i.cat === cat);
  return cat !== 'features' && its.length > 0 && its.every((i) => homeOf(i, here) !== cat);
}
// heirs: the feature pages a section's settings went to, in index order.
export const heirs = (cat: string, items: SettingsItem[], here: Set<string>) =>
  [...new Set(items.filter((i) => i.cat === cat && i.feat && here.has(i.feat)).map((i) => i.feat!))];
// sectionPage: where an old section id opens. A section that keeps rows opens itself. One that's gone opens the
// feature page that took its rows: the feature of the same name ("island", "focus", "extensions"…) when there is
// one, else the only one; when its rows went to several features, the Features list.
export function sectionPage(cat: string, items: SettingsItem[], here: Set<string>): string {
  if (!sectionGone(cat, items, here)) return cat;
  const hs = heirs(cat, items, here);
  return hs.includes(cat) ? featurePage(cat) : hs.length === 1 ? featurePage(hs[0]) : 'features';
}

// Aliases that live on a feature's page: "dev" is the Developer heading above the downloads watcher. On its page that
// row is the page's own switch (FEATURE_UI.master), so the alias lands there.
export const ANCHOR_FEAT: Record<string, string> = { dev: 'downloads' };

// placeOf: where a deep link (ui.sheetArg, "settings:<x>") opens: { page, anchor } (anchor '' = the page's top).
// It may name a page, an old section, a row's anchor or an alias; page '' when it names nothing.
export function placeOf(to: string, items: SettingsItem[], here: Set<string>): { page: string; anchor: string } {
  const none = { page: '', anchor: '' };
  if (!to) return none;
  const f = pageFeature(to);
  if (f) return { page: here.has(f) ? to : 'features', anchor: here.has(f) ? '' : `feature-${f}` };
  if (CATS.some((c) => c.id === to)) return { page: sectionPage(to, items, here), anchor: '' };
  const it = items.find((i) => i.anchor === to);
  if (it) return { page: homeOf(it, here), anchor: to };
  if (ANCHOR_FEAT[to] && here.has(ANCHOR_FEAT[to])) return { page: featurePage(ANCHOR_FEAT[to]), anchor: FEATURE_UI[ANCHOR_FEAT[to]]?.master || to };
  if (ANCHOR_CAT[to]) return { page: sectionPage(ANCHOR_CAT[to], items, here), anchor: to };
  return none;
}

// What each section renders, in order: Settings.svelte's snippets (lower case) and components (capitalised), with
// the features of the rows each one holds ('' = rows of no feature). A section page renders the parts holding rows
// that stay; a feature's page renders the parts holding its rows, and the page hides the other rows by the index
// (lib/pagerows.ts markRows, keep). test/pagerows.test.ts reads the sources to hold this table to them.
export interface SettingsPart { cat: string; key: string; feats: string[] }
export const PARTS: SettingsPart[] = [
  { cat: 'general', key: 'general', feats: [''] },
  { cat: 'general', key: 'quickSearch', feats: ['quick-search'] },
  { cat: 'look', key: 'look', feats: [''] },
  { cat: 'privacy', key: 'privacy', feats: [''] },
  { cat: 'privacy', key: 'islandShare', feats: ['island'] },
  { cat: 'lock', key: 'lock', feats: [''] },
  { cat: 'perms', key: 'PermsSettings', feats: [''] },
  { cat: 'pair', key: 'pair', feats: [''] },
  { cat: 'paired', key: 'paired', feats: [''] },
  { cat: 'screen', key: 'screenSharing', feats: ['screen'] },
  { cat: 'screen', key: 'PhoneControlSettings', feats: ['phone-screen'] },
  { cat: 'screen', key: 'PhoneAppSettings', feats: ['phone-screen'] },
  { cat: 'screen', key: 'ShareMouse', feats: ['sharemouse'] },
  { cat: 'modules', key: 'modules', feats: ['calls', 'notifications', 'remote'] },
  { cat: 'focus', key: 'focus', feats: ['focus'] },
  { cat: 'island', key: 'island', feats: ['island'] },
  { cat: 'island', key: 'meetings', feats: ['calendar'] },
  { cat: 'sync', key: 'syncing', feats: ['sync'] },
  { cat: 'sync', key: 'triggers', feats: ['automation'] },
  { cat: 'leave', key: 'LeaveSettings', feats: ['leave'] },
  { cat: 'clips', key: 'clipboard', feats: ['clip-history', 'clipboard', 'notifications'] },
  { cat: 'clips', key: 'ScreenshotSettings', feats: ['pc-shots', 'screenshots'] },
  { cat: 'notes', key: 'NotesSettings', feats: ['notes'] },
  { cat: 'ai', key: 'AgentSettings', feats: ['agents'] },
  { cat: 'conn', key: 'connections', feats: [''] },
  { cat: 'conn', key: 'leftHome', feats: ['alerts'] },
  { cat: 'integrations', key: 'VoiceSettings', feats: ['voice', 'claude', 'dictation', 'meetings'] },
  { cat: 'integrations', key: 'DevFlowSettings', feats: ['downloads'] },
  { cat: 'extensions', key: 'ExtensionsSettings', feats: ['extensions'] },
  { cat: 'labs', key: 'labs', feats: ['agents'] },
  { cat: 'about', key: 'about', feats: [''] },
];

// pageParts: the parts a page renders, in order. A section: its parts with rows that stay. A feature's page: the parts
// with its rows, the section that holds most of them first (Island before the one row from Privacy), then by section.
export function pageParts(page: string, items: SettingsItem[], here: Set<string>): string[] {
  const f = pageFeature(page);
  if (!f) return PARTS.filter((p) => p.cat === page && p.feats.some((x) => !x || !here.has(x))).map((p) => p.key);
  const n = (cat: string) => items.filter((i) => i.cat === cat && i.feat === f).length;
  const order = (cat: string) => CATS.findIndex((c) => c.id === cat);
  return PARTS.map((p, i) => ({ p, i })).filter(({ p }) => p.feats.includes(f))
    .sort((a, b) => n(b.p.cat) - n(a.p.cat) || order(a.p.cat) - order(b.p.cat) || a.i - b.i).map(({ p }) => p.key);
}

// searchPages: search (searchSettings) by the page each result is on now. A section whose name matched with no
// setting opens where its id leads (sectionPage). Each page once, in the order its first result comes.
export interface PageHit { page: string; items: SettingsItem[] }
export function searchPages(query: string, items: SettingsItem[], here: Set<string>): PageHit[] {
  const out = new Map<string, PageHit>();
  const at = (page: string) => out.get(page) || out.set(page, { page, items: [] }).get(page)!;
  for (const h of searchSettings(query, items)) {
    if (!h.items.length) at(sectionPage(h.cat.id, items, here));
    for (const i of h.items) at(homeOf(i, here)).items.push(i);
  }
  return [...out.values()];
}

const words = (s: string) => s.toLowerCase().replace(/[’']/g, '').split(/[^a-z0-9]+/).filter(Boolean);

// Every query word must start a word of the setting, its category, or their keywords: "dark" finds Theme,
// "pin" finds Lock Orbit, "scr rec" finds Permissions.
const hits = (q: string[], hay: string) => { const w = words(hay); return q.every((x) => w.some((y) => y.startsWith(x))); };

export interface SettingsHit { cat: SettingsCat; items: SettingsItem[] }

export function searchSettings(query: string, items: SettingsItem[]): SettingsHit[] {
  const q = words(query);
  if (!q.length) return [];
  const out: SettingsHit[] = [];
  for (const cat of CATS) {
    const found = items.filter((i) => i.cat === cat.id && hits(q, `${i.label} ${i.words || ''} ${cat.label}`));
    if (found.length || hits(q, `${cat.label} ${cat.words}`)) out.push({ cat, items: found });
  }
  return out;
}

// trustedWith is the trusted network list after "Trust this network" (PROTOCOL 20.1): net added once, and the
// entries macOS / Linux versions before 4.9 stored (adapter names such as en0, wlan0: GET /api/connections
// lan.legacy) dropped, since they name no network and match none.
export function trustedWith(networks: string[] | undefined, net: string, legacy: string[] | undefined): string[] {
  const old = new Set(legacy || []);
  return [...(networks || []).filter((x) => x !== net && !old.has(x)), net];
}

// reflowText: hard-wrapped text (About's third-party notices and the GPL) as whole paragraphs, so the box wraps it
// where it fits instead of at the file's line ends. A line continues the one before unless it starts a heading, a
// list item or a new paragraph; centred titles lose their indent and Markdown's ``` fences drop out. The words stay.
const BLOCK = /^\s*(#|[-*+]\s|\(?(\d{1,3}|[a-zA-Z])[.)]\s|\|)/;
export function reflowText(s: string): string {
  const out: string[] = [];
  let join = false; // the line before is prose the next line may continue
  for (const raw of s.replace(/\r\n?/g, '\n').split('\n')) {
    let line = raw.trimEnd();
    if (/^\s*```/.test(line)) { join = false; continue; }
    if (!line.trim()) { if (out.length && out[out.length - 1] !== '') out.push(''); join = false; continue; }
    if (/^\s{8}/.test(line)) line = line.trim(); // a centred title
    if (join && !BLOCK.test(line)) out[out.length - 1] += ' ' + line.trim();
    else out.push(line);
    join = !/^\s*#/.test(line);
  }
  return out.join('\n').trim();
}

// withoutNetwork is the trusted list and labels after "Remove" on a home network (PROTOCOL 20.1): the network and
// its label go together. The label map is undefined once empty, so the config keeps no empty object.
export function withoutNetwork(networks: string[] | undefined, labels: Record<string, string> | undefined, net: string) {
  const l = { ...(labels || {}) };
  delete l[net];
  return { networks: (networks || []).filter((x) => x !== net), labels: Object.keys(l).length ? l : undefined };
}

// labelled is the label map after renaming one trusted network ("" clears its label).
export function labelled(labels: Record<string, string> | undefined, net: string, label: string): Record<string, string> | undefined {
  const l = { ...(labels || {}) };
  const t = label.trim().slice(0, 40);
  if (t) l[net] = t;
  else delete l[net];
  return Object.keys(l).length ? l : undefined;
}

// lanPCCode: the 16-character code another PC shows for pairing over the home network (PROTOCOL 20.1b), as typed
// (dashes, spaces, O for 0, I or L for 1) → 16 Crockford characters, or '' if it can't be one.
export function lanPCCode(v: unknown): string {
  const c = String(v || '').toUpperCase().replace(/[\s-]/g, '').replace(/O/g, '0').replace(/[IL]/g, '1');
  return /^[0-9A-HJKMNP-TV-Z]{16}$/.test(c) ? c : '';
}
