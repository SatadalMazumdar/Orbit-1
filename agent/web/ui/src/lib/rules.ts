// SPDX-License-Identifier: GPL-3.0-or-later
// Smart triggers (PROTOCOL 26): the rules this PC runs by itself, their ready-made templates and how they read.
// Home (PROTOCOL 54) adds camera, sensor and device triggers, home-or-away and after-dark conditions, and steps that
// switch Home devices, run Home scenes, arm cameras and sensors, wait and tell the phones.
// Pure: covered by test/rules.test.ts.
import { commandText, type Command } from './home';
import { DELAYABLE, actLabel, isAcc, isPC, isPhone, isSelf, nameOf, unpaired } from './devices';
import { codingMinutes } from './scenes';
import { durLabel } from './coding';
import type { Device, Scene, Upcoming } from './types';
import { countdown } from './core';

export type TriggerType = 'leave_home' | 'arrive_home' | 'active_on' | 'battery_below' | 'battery_full'
  | 'accessory_connected' | 'accessory_disconnected' | 'time' | 'camera_motion' | 'sensor' | 'device_state' | 'inverter';
export interface RuleTrigger {
  type: TriggerType; device?: string; kind?: string; percent?: number; idleMin?: number; at?: string; days?: number[]; windowMin?: number;
}
export type ConditionType = 'pc_idle' | 'between' | 'after_dark' | 'nobody_home' | 'someone_home' | 'coding_on';
export interface RuleCondition { type: ConditionType; min?: number; from?: string; to?: string }
export type ActionType = 'device' | 'scene' | 'island_alert' | 'pause_media' | 'notifications_here' | 'left_behind_alerts'
  | 'home_device' | 'home_scene' | 'camera_arm' | 'sensor_arm' | 'wait' | 'notify_phone';
export interface RuleAction {
  type: ActionType; deviceId?: string; action?: string; delaySec?: number; value?: number; sceneId?: string; text?: string;
  target?: 'this' | 'all'; on?: boolean; set?: Command;
}
// The names of Home's things (GET /api/home) for the words: a rule keeps only their ids.
export interface HomeNames { devices: { id: string; name: string; kind?: string }[]; cameras: { id: string; name: string }[]; scenes: { id?: string; name: string }[] }
const noHome: HomeNames = { devices: [], cameras: [], scenes: [] };
export interface Rule { id: string; name: string; enabled: boolean; trigger: RuleTrigger; conditions: RuleCondition[]; actions: RuleAction[] }
export interface RuleRun { time: string; ruleId: string; name: string; trigger: string; ok: boolean; message: string }

// comingUp: the routines of Status.upcoming still ahead at now, as rows for the routines page: what, how long until
// ("4:12", "1:02:03"), and a note for an idle countdown or a device timer (PROTOCOL 26.6).
export function comingUp(list: Upcoming[] | undefined, now: number): { rule: string; name: string; what: string; left: string; note: string }[] {
  return (list || [])
    .map((u) => ({ u, sec: (Date.parse(u.at) - now) / 1000 }))
    .filter(({ sec }) => sec > 0)
    .sort((a, b) => a.sec - b.sec)
    .map(({ u, sec }) => ({
      rule: u.rule, name: u.name, what: u.what,
      left: sec >= 3600 ? `${Math.floor(sec / 3600)}:${countdown(sec % 3600).padStart(5, '0')}` : countdown(sec),
      note: u.pending ? 'Waiting on its timer' : u.idle ? 'If nobody uses this PC until then' : '',
    }));
}

export const MAX_RULES = 32;
export const ALL_PCS = '*pc';

export const TRIGGERS: [TriggerType, string, string][] = [
  ['leave_home', 'I leave home', 'home'],
  ['arrive_home', 'I come home', 'home'],
  ['active_on', 'I sit down at this PC', 'pointer'],
  ['battery_below', 'A battery drops below', 'battery_low'],
  ['battery_full', 'A battery is full', 'battery_full'],
  ['accessory_connected', 'An accessory connects', 'bluetooth'],
  ['accessory_disconnected', 'An accessory disconnects', 'bluetooth'],
  ['time', 'At a time', 'timer'],
  ['camera_motion', 'A camera sees motion', 'camera'],
  ['sensor', 'A sensor goes off', 'radar'],
  ['device_state', 'A Home device turns on or off', 'plug'],
  ['inverter', 'The inverter: a power cut or low battery', 'battery'],
];
// The Home feature's triggers and steps: offered only while Home is on.
export const HOME_TRIGGERS = new Set<TriggerType>(['camera_motion', 'sensor', 'device_state', 'inverter']);
// An inverter trigger's kinds (PROTOCOL 54.10).
export const INVERTER_KINDS: [string, string][] = [['on_battery', 'Goes on battery (power cut)'], ['on_mains', 'Is back on mains'], ['battery_below', 'Battery drops below']];
export const HOME_ACTIONS = new Set<ActionType>(['home_device', 'home_scene', 'camera_arm', 'sensor_arm']);
export const CONDITIONS: [ConditionType, string][] = [
  ['pc_idle', 'This PC is idle'], ['between', 'Time of day'], ['after_dark', 'After dark'], ['nobody_home', 'Nobody is home'],
  ['someone_home', 'Someone is home'], ['coding_on', 'Coding mode is on'],
];
export const SENSOR_KINDS: [string, string][] = [['', 'Anything'], ['motion', 'Motion'], ['open', 'Opens'], ['closed', 'Closes'], ['alarm', 'Alarm'], ['clear', 'All clear']];
export const MAX_WAIT = 3600;
export const ACTIONS: [ActionType, string][] = [
  ['device', 'Device action'], ['scene', 'Run a shortcut'], ['island_alert', 'Alert on the island'], ['pause_media', 'Pause media'],
  ['notifications_here', 'Show phone notifications on this PC'],
  ['left_behind_alerts', 'Left-behind alerts'],
  ['home_device', 'Switch a Home device'], ['home_scene', 'Run a Home scene'], ['camera_arm', 'Arm or disarm cameras'], ['sensor_arm', 'Arm or disarm sensors'],
  ['wait', 'Wait'], ['notify_phone', 'Tell my phones'],
];
export const ACC_KINDS: [string, string][] = [['', 'Any accessory'], ['earbuds', 'Earbuds'], ['headphones', 'Headphones'], ['speaker', 'Speaker'], ['watch', 'Watch']];
export const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
// device actions a rule may run (no client-side or confirm-only ones)
// power_saver_on/off: Orbit power saver's old ids, offered as orbit_saver_on/off (PROTOCOL 18; one row, not two)
const SKIP = new Set(['screen', 'call', 'sms', 'cancel', 'ring_stop', 'power_saver_on', 'power_saver_off', 'wake']);
const PC_ACTS = ['lock', 'sleep', 'screen_off', 'shutdown', 'restart', 'hibernate', 'logoff', 'pause_media', 'mute_on', 'mute_off', 'keep_awake_on', 'keep_awake_off'];

export const trigLabel = (t: TriggerType) => TRIGGERS.find(([k]) => k === t)?.[1] || t;
export const trigIcon = (t: TriggerType) => TRIGGERS.find(([k]) => k === t)?.[2] || 'sparkles';

/** What a rule's device step may target: "*pc" (every PC) plus the PCs and phones it can act on. */
export function ruleDevices(devs: Device[], selfId: string): Device[] {
  return devs.filter((d) => !isAcc(d) && !unpaired(d) && (isPC(d, selfId) || isPhone(d)));
}
/** Actions a device step may run on id ("*pc": what PCs usually do). */
export function ruleActs(id: string, devs: Device[]): string[] {
  if (id === ALL_PCS) return PC_ACTS;
  const d = devs.find((x) => x.id === id);
  return (Array.isArray(d?.actions) ? d!.actions! : []).filter((a) => typeof a === 'string' && !SKIP.has(a) && !a.startsWith('custom:'));
}

const pad = (n: number) => String(n).padStart(2, '0');
export const validHHMM = (v: unknown) => /^([01]\d|2[0-3]):[0-5]\d$/.test(String(v || ''));
const delayText = (s = 0) => (s >= 3600 ? `${Math.round(s / 360) / 10} h` : s >= 60 ? `${Math.round(s / 60)} min` : `${s} s`);

/** One line for a trigger: "Pixel 8 leaves home", "At 23:30 (Mon–Fri) · until 01:30". */
export function describeTrigger(t: RuleTrigger, devs: Device[] = [], home: HomeNames = noHome): string {
  const hn = (list: { id?: string; name: string }[], id: string | undefined, any: string) => (id ? list.find((x) => x.id === id)?.name || 'A removed one' : any);
  const dn = (id?: string, any = 'any device') => (id ? nameOf(devs.find((d) => d.id === id || d.id === `acc:${id}`)) || id : any);
  switch (t.type) {
    case 'leave_home': return `${dn(t.device, 'A phone')} leaves home`;
    case 'arrive_home': return `${dn(t.device, 'A phone')} comes home`;
    case 'active_on': return `You sit down here after ${t.idleMin || 5} min away`;
    case 'battery_below': return `${t.device ? dn(t.device) : 'Any battery'} drops below ${t.percent || 20}%`;
    case 'battery_full': return `${t.device ? dn(t.device) : 'Any battery'} reaches ${t.percent || 100}% while charging`;
    case 'accessory_connected':
    case 'accessory_disconnected': {
      const what = t.device ? dn(t.device) : t.kind ? `${t.kind[0].toUpperCase()}${t.kind.slice(1)}` : 'An accessory';
      return `${what} ${t.type === 'accessory_connected' ? 'connect' : 'disconnect'}${t.device || !t.kind ? 's' : ''}`;
    }
    case 'time': {
      const days = !t.days?.length || t.days.length === 7 ? '' : ` (${daysText(t.days)})`;
      const win = t.windowMin ? ` · until ${addMin(t.at || '00:00', t.windowMin)}` : '';
      return `At ${t.at || '--:--'}${days}${win}`;
    }
    case 'camera_motion': return `${hn(home.cameras, t.device, 'A camera')} sees motion`;
    case 'sensor': {
      const what = hn(home.devices, t.device, 'A sensor');
      const k: Record<string, string> = { motion: 'senses motion', open: 'opens', closed: 'closes', alarm: 'raises an alarm', clear: 'goes back to normal' };
      return `${what} ${k[t.kind || ''] || 'goes off'}`;
    }
    case 'device_state': return `${hn(home.devices, t.device, 'A Home device')} ${t.kind === 'on' ? 'turns on' : t.kind === 'off' ? 'turns off' : 'turns on or off'}`;
    case 'inverter': {
      const what = hn(home.devices, t.device, 'The inverter');
      if (t.kind === 'battery_below') return `${what}'s battery drops below ${t.percent || 30}%`;
      return `${what} ${t.kind === 'on_mains' ? 'is back on mains' : 'goes on battery (power cut)'}`;
    }
  }
  return t.type;
}

export function daysText(days: number[]): string {
  const s = [...new Set(days)].sort((a, b) => a - b).join(',');
  if (s === '1,2,3,4,5') return 'Mon–Fri';
  if (s === '0,6') return 'weekends';
  return [...new Set(days)].sort((a, b) => a - b).map((d) => DAYS[d]).join(', ');
}

/** "23:30" + 120 → "01:30" (wraps at midnight). */
export function addMin(hhmm: string, min: number): string {
  const [h, m] = hhmm.split(':').map(Number);
  const t = (((h * 60 + m + min) % 1440) + 1440) % 1440;
  return `${pad(Math.floor(t / 60))}:${pad(t % 60)}`;
}

export function describeCondition(c: RuleCondition): string {
  switch (c.type) {
    case 'pc_idle': return `this PC idle for ${c.min || 0} min`;
    case 'after_dark': return `after dark (${c.from || '18:30'}–${c.to || '06:30'})`;
    case 'nobody_home': return 'nobody is home';
    case 'someone_home': return 'someone is home';
    case 'coding_on': return 'Coding mode is on';
  }
  return `between ${c.from || '--:--'} and ${c.to || '--:--'}`;
}

export function describeAction(a: RuleAction, devs: Device[] = [], scenes: Scene[] = [], home: HomeNames = noHome): string {
  const hn = (list: { id?: string; name: string }[], id?: string) => list.find((x) => x.id === id)?.name || 'a removed one';
  const dev = (id?: string) => (id === ALL_PCS ? 'every PC' : nameOf(devs.find((d) => d.id === id)) || id || '?');
  switch (a.type) {
    case 'device': {
      const d = devs.find((x) => x.id === a.deviceId);
      const verb = actLabel(d || { id: '' }, a.action || '');
      const later = a.delaySec && DELAYABLE.has(a.action || '') ? ` after ${delayText(a.delaySec)}` : '';
      const long = a.action === 'coding_on' && codingMinutes(a.value) ? ` for ${durLabel(codingMinutes(a.value))}` : '';
      return `${verb} ${dev(a.deviceId)}${a.action === 'volume_set' ? ` to ${a.value ?? 0}%` : ''}${long}${later}`;
    }
    case 'scene': return `Run ${scenes.find((s) => s.id === a.sceneId)?.name || 'a shortcut'}`;
    case 'island_alert': return `Alert: “${a.text || ''}”`;
    case 'pause_media': return a.target === 'all' ? 'Pause media on every PC' : 'Pause media here';
    case 'notifications_here': return 'Show phone notifications on this PC';
    case 'left_behind_alerts': return `${a.on ? 'Turn on' : 'Turn off'} left-behind alerts${a.deviceId ? ` on ${dev(a.deviceId)}` : ''}`;
    case 'home_device': return `Switch ${a.deviceId ? hn(home.devices, a.deviceId) : 'a Home device'} ${commandText(a.set || {})}`;
    case 'home_scene': return `Run ${a.sceneId ? hn(home.scenes, a.sceneId) : 'a Home scene'}`;
    case 'camera_arm': return `${a.on ? 'Arm' : 'Disarm'} ${a.deviceId ? hn(home.cameras, a.deviceId) : 'every camera'}`;
    case 'sensor_arm': return `${a.on ? 'Arm' : 'Disarm'} ${a.deviceId ? hn(home.devices, a.deviceId) : 'every sensor'}`;
    case 'wait': return `Wait ${delayText(a.delaySec || 0)}`;
    case 'notify_phone': return `Tell my phones: “${a.text || ''}”${a.deviceId ? ` with ${hn(home.cameras, a.deviceId)}` : ''}`;
  }
  return a.type;
}

export const summary = (r: Rule, devs: Device[] = [], scenes: Scene[] = [], home: HomeNames = noHome) =>
  [describeTrigger(r.trigger, devs, home), ...r.conditions.map((c) => `if ${describeCondition(c)}`)].join(', ') + ' → ' +
  (r.actions.map((a) => describeAction(a, devs, scenes, home)).join(', ') || 'nothing');

/** What PUT /api/rules gets: only the fields each type uses. */
export function cleanRule(r: Rule): Rule {
  const t = r.trigger, tr: RuleTrigger = { type: t.type };
  if (['leave_home', 'arrive_home', 'battery_below', 'battery_full', 'accessory_connected', 'accessory_disconnected', 'camera_motion', 'sensor', 'device_state', 'inverter'].includes(t.type) && t.device) tr.device = t.device;
  if ((t.type.startsWith('accessory_') || t.type === 'sensor' || t.type === 'device_state') && t.kind) tr.kind = t.kind;
  if (t.type === 'inverter') {
    tr.kind = INVERTER_KINDS.some(([k]) => k === t.kind) ? t.kind : 'on_battery';
    if (tr.kind === 'battery_below') tr.percent = Math.max(5, Math.min(95, Math.round(Number(t.percent)) || 30));
  }
  if (t.type === 'battery_below' || t.type === 'battery_full') tr.percent = Math.round(Number(t.percent)) || (t.type === 'battery_full' ? 100 : 20);
  if (t.type === 'active_on') tr.idleMin = Math.round(Number(t.idleMin)) || 5;
  if (t.type === 'time') { tr.at = t.at || ''; tr.days = [...new Set(t.days || [])].sort((a, b) => a - b); tr.windowMin = Math.max(0, Math.round(Number(t.windowMin)) || 0); }
  const conditions = r.conditions.map((c): RuleCondition => {
    switch (c.type) {
      case 'pc_idle': return { type: 'pc_idle', min: Math.round(Number(c.min)) || 0 };
      case 'between': return { type: 'between', from: c.from || '', to: c.to || '' };
      case 'after_dark': return { type: 'after_dark', ...(c.from ? { from: c.from } : {}), ...(c.to ? { to: c.to } : {}) };
      default: return { type: c.type };
    }
  });
  const actions = r.actions.map((a): RuleAction => {
    switch (a.type) {
      case 'device': return {
        type: 'device', deviceId: a.deviceId || '', action: a.action || '',
        ...(DELAYABLE.has(a.action || '') && (a.delaySec || 0) > 0 ? { delaySec: Math.round(Number(a.delaySec)) } : {}),
        ...(a.action === 'volume_set' ? { value: Math.max(0, Math.min(100, Math.round(Number(a.value ?? 50)) || 0)) } : {}),
        ...(a.action === 'coding_on' && codingMinutes(a.value) ? { value: codingMinutes(a.value) } : {}),
      };
      case 'scene': return { type: 'scene', sceneId: a.sceneId || '' };
      case 'island_alert': return { type: 'island_alert', text: (a.text || '').trim() };
      case 'pause_media': return { type: 'pause_media', target: a.target === 'all' ? 'all' : 'this' };
      case 'left_behind_alerts': return { type: 'left_behind_alerts', on: !!a.on, ...(a.deviceId ? { deviceId: a.deviceId } : {}) };
      case 'home_device': return { type: 'home_device', deviceId: a.deviceId || '', set: homeSet(a.set) };
      case 'home_scene': return { type: 'home_scene', sceneId: a.sceneId || '' };
      case 'camera_arm': case 'sensor_arm': return { type: a.type, deviceId: a.deviceId || '', on: !!a.on };
      case 'wait': return { type: 'wait', delaySec: Math.max(1, Math.min(MAX_WAIT, Math.round(Number(a.delaySec)) || 1)) };
      case 'notify_phone': return { type: 'notify_phone', text: (a.text || '').trim(), ...(a.deviceId ? { deviceId: a.deviceId } : {}) };
      default: return { type: a.type };
    }
  });
  return { id: r.id || '', name: r.name.trim(), enabled: !!r.enabled, trigger: tr, conditions, actions };
}

// homeSet: a home_device step's change: on or off, and a brightness (1–100) only when it turns on.
function homeSet(c: Command | undefined): Command {
  if (c?.on === false) return { on: false };
  const b = Math.round(Number(c?.brightness));
  return { on: true, ...(Number.isFinite(b) && b >= 1 && b <= 100 ? { brightness: b } : {}) };
}

/** A problem the user can fix before saving, or ''. */
export function ruleProblem(r: Rule): string {
  if (!r.name.trim()) return 'Give the trigger a name';
  if (r.trigger.type === 'time' && !validHHMM(r.trigger.at)) return 'Pick a time';
  if (r.conditions.some((c) => c.type === 'between' && (!validHHMM(c.from) || !validHHMM(c.to)))) return 'Pick both times';
  if (r.conditions.some((c) => c.type === 'pc_idle' && !(Number(c.min) >= 1))) return 'Idle needs at least 1 min';
  if (!r.actions.length) return 'Add at least one action';
  if (r.actions.some((a) => a.type === 'device' && (!a.deviceId || !a.action))) return 'Pick a device and an action for every step';
  if (r.actions.some((a) => a.type === 'scene' && !a.sceneId)) return 'Pick a shortcut';
  if (r.actions.some((a) => a.type === 'island_alert' && !(a.text || '').trim())) return 'Write the alert text';
  if (r.actions.some((a) => a.type === 'home_device' && !a.deviceId)) return 'Pick a Home device';
  if (r.actions.some((a) => a.type === 'home_scene' && !a.sceneId)) return 'Pick a Home scene';
  if (r.actions.some((a) => a.type === 'wait' && !(Number(a.delaySec) >= 1 && Number(a.delaySec) <= MAX_WAIT))) return `Wait between 1 and ${MAX_WAIT} seconds`;
  if (r.actions.some((a) => a.type === 'notify_phone' && !(a.text || '').trim())) return 'Write what to tell your phones';
  if (r.conditions.some((c) => c.type === 'after_dark' && ((c.from && !validHHMM(c.from)) || (c.to && !validHHMM(c.to))))) return 'Pick both times';
  return '';
}

export const newRule = (): Rule => ({ id: '', name: '', enabled: true, trigger: { type: 'leave_home' }, conditions: [], actions: [] });

// ---- ready-made templates (the user's five examples) ----
export interface Template { id: string; label: string; icon: string; hint: string; make: () => Rule[] }

// home: Home's things while the feature is on (adds the two Home templates), else undefined.
export function templates(devs: Device[], selfId: string, scenes: Scene[], home?: HomeNames): Template[] {
  const pcs = devs.filter((d) => isPC(d, selfId) && !unpaired(d));
  const self = pcs.find((d) => isSelf(d, selfId));
  // "the desktop": this PC unless it is a laptop, else the first other PC that isn't one
  const desk = self && self.kind !== 'laptop' ? self : pcs.find((d) => d.kind !== 'laptop' && d.kind !== 'server');
  const night = scenes.find((s) => /good ?night|night|sleep|bed/i.test(s.name || ''));
  const rule = (name: string, trigger: RuleTrigger, actions: RuleAction[], conditions: RuleCondition[] = []): Rule =>
    ({ id: '', name, enabled: true, trigger, conditions, actions });
  return [
    {
      id: 'leave', label: 'When I leave home', icon: 'home', hint: 'Lock all PCs, turn on left-behind alerts, sleep the desktop after 10 minutes',
      make: () => [rule('When I leave home', { type: 'leave_home' }, [
        { type: 'device', deviceId: ALL_PCS, action: 'lock' },
        { type: 'left_behind_alerts', on: true },
        ...(desk ? [{ type: 'device' as const, deviceId: desk.id, action: 'sleep', delaySec: 600 }] : []),
      ])],
    },
    {
      id: 'desk', label: 'When I sit at this PC', icon: 'pointer', hint: 'Show the phone’s notifications here',
      make: () => [rule(`When I sit at ${self ? nameOf(self) : 'this PC'}`, { type: 'active_on', idleMin: 5 }, [{ type: 'notifications_here' }])],
    },
    {
      id: 'battery', label: 'Battery low / full', icon: 'battery_low', hint: 'Below 20%: alert on the island. Full: remind you to unplug',
      make: () => [
        rule('Battery low', { type: 'battery_below', percent: 20 }, [{ type: 'island_alert', text: '{device} is at {level}% — charge it soon' }]),
        rule('Battery full', { type: 'battery_full', percent: 100 }, [{ type: 'island_alert', text: '{device} is charged — unplug it' }]),
      ],
    },
    {
      id: 'buds', label: 'Earbuds connect → pause PCs', icon: 'headphones', hint: 'When earbuds connect to your phone, pause media on your PCs',
      make: () => [rule('Earbuds on the phone', { type: 'accessory_connected', kind: 'earbuds' }, [{ type: 'pause_media', target: 'all' }])],
    },
    {
      id: 'night', label: 'Goodnight at 23:30', icon: 'moon', hint: `At 23:30, once ${self ? nameOf(self) : 'this PC'} has been idle 15 min (until 01:30): ${night ? `run ${night.name}` : 'sleep this PC'}`,
      make: () => [rule('Goodnight', { type: 'time', at: '23:30', days: [], windowMin: 120 },
        [night ? { type: 'scene', sceneId: night.id } : { type: 'device', deviceId: self?.id || selfId, action: 'sleep' }],
        [{ type: 'pc_idle', min: 15 }])],
    },
    ...(home ? homeTemplates(home, rule) : []),
  ];
}

// The Home templates: leaving arms the cameras and turns a lamp on (the first light, else the first plug); coming
// home disarms them.
function homeTemplates(home: HomeNames, rule: (name: string, trigger: RuleTrigger, actions: RuleAction[], conditions?: RuleCondition[]) => Rule): Template[] {
  const lamp = home.devices.find((d) => d.kind === 'light') || home.devices.find((d) => d.kind === 'plug');
  return [
    {
      id: 'home-leave', label: 'When I leave: arm cameras', icon: 'camera', hint: `When nobody is home, arm every camera${lamp ? ` and turn ${lamp.name} on` : ''}`,
      make: () => [rule('When I leave: arm cameras', { type: 'leave_home' }, [
        { type: 'camera_arm', deviceId: '', on: true },
        ...(lamp ? [{ type: 'home_device' as const, deviceId: lamp.id, set: { on: true } }] : []),
      ], [{ type: 'nobody_home' }])],
    },
    {
      id: 'home-arrive', label: 'When I come home: disarm cameras', icon: 'home', hint: 'Disarm every camera when a phone comes home',
      make: () => [rule('When I come home: disarm cameras', { type: 'arrive_home' }, [{ type: 'camera_arm', deviceId: '', on: false }])],
    },
  ];
}
