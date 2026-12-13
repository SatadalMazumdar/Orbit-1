// SPDX-License-Identifier: GPL-3.0-or-later
// Smart triggers (PROTOCOL 26): templates, descriptions and what PUT /api/rules gets.
import { describe, expect, test } from 'vitest';
import { ALL_PCS, addMin, comingUp, cleanRule, daysText, describeAction, describeCondition, describeTrigger, newRule, ruleActs, ruleProblem, summary, templates, type Rule } from '../src/lib/rules';
import type { Device } from '../src/lib/types';

const SELF = 'self';
const desk: Device = { id: SELF, name: 'Desk', kind: 'pc', source: 'self', agent: true, online: true, actions: ['lock', 'sleep', 'shutdown', 'pause_media', 'screen', 'cancel'] };
const lap: Device = { id: 'lap', name: 'Laptop', kind: 'laptop', source: 'agent', agent: true, online: true, actions: ['lock', 'sleep'] };
const phone: Device = { id: 'px', name: 'Pixel 8', kind: 'phone', source: 'report', online: true, actions: ['ring'], battery: { level: 50, charging: false } as Device['battery'] };
const buds: Device = { id: 'acc:bt:AA', name: 'Buds', kind: 'earbuds', source: 'accessory', parentId: 'px' };
const devs = [desk, lap, phone, buds];

describe('rules', () => {
  test('the five templates match the examples', () => {
    const t = templates(devs, SELF, [{ id: 's:n', name: 'Goodnight', steps: [] }]);
    expect(t.map((x) => x.id)).toEqual(['leave', 'desk', 'battery', 'buds', 'night']);
    const [leave] = t[0].make();
    expect(leave.trigger).toEqual({ type: 'leave_home' });
    expect(leave.actions).toEqual([
      { type: 'device', deviceId: ALL_PCS, action: 'lock' }, { type: 'left_behind_alerts', on: true },
      { type: 'device', deviceId: SELF, action: 'sleep', delaySec: 600 }, // this PC is the desktop
    ]);
    expect(t[1].make()[0]).toMatchObject({ name: 'When I sit at Desk', trigger: { type: 'active_on', idleMin: 5 }, actions: [{ type: 'notifications_here' }] });
    expect(t[2].make().map((r) => r.trigger.type)).toEqual(['battery_below', 'battery_full']);
    expect(t[3].make()[0]).toMatchObject({ trigger: { type: 'accessory_connected', kind: 'earbuds' }, actions: [{ type: 'pause_media', target: 'all' }] });
    expect(t[4].make()[0]).toMatchObject({ trigger: { type: 'time', at: '23:30', windowMin: 120 }, conditions: [{ type: 'pc_idle', min: 15 }], actions: [{ type: 'scene', sceneId: 's:n' }] });
    // on the laptop the desktop is the other PC; without a Goodnight shortcut the night template sleeps this PC
    const onLap = templates([{ ...desk, source: 'agent' }, { ...lap, source: 'self' }, phone], 'lap', []);
    expect(onLap[0].make()[0].actions[2]).toEqual({ type: 'device', deviceId: SELF, action: 'sleep', delaySec: 600 });
    expect(onLap[4].make()[0].actions).toEqual([{ type: 'device', deviceId: 'lap', action: 'sleep' }]);
  });

  test('descriptions read like the examples', () => {
    expect(describeTrigger({ type: 'leave_home' })).toBe('A phone leaves home');
    expect(describeTrigger({ type: 'arrive_home', device: 'px' }, devs)).toBe('Pixel 8 comes home');
    expect(describeTrigger({ type: 'battery_below', percent: 20 })).toBe('Any battery drops below 20%');
    expect(describeTrigger({ type: 'accessory_connected', kind: 'earbuds' })).toBe('Earbuds connect');
    expect(describeTrigger({ type: 'accessory_connected', device: 'bt:AA' }, devs)).toBe('Buds connects');
    expect(describeTrigger({ type: 'time', at: '23:30', days: [1, 2, 3, 4, 5], windowMin: 120 })).toBe('At 23:30 (Mon–Fri) · until 01:30');
    expect(addMin('23:30', 120)).toBe('01:30');
    expect(daysText([6, 0])).toBe('weekends');
    const r = templates(devs, SELF, [])[0].make()[0];
    expect(summary(r, devs)).toBe('A phone leaves home → Lock every PC, Turn on left-behind alerts, Sleep Desk after 10 min');
  });

  test('cleanRule keeps only what each type uses', () => {
    const r: Rule = {
      id: 'r:1', name: ' Night ', enabled: true, trigger: { type: 'time', at: '23:30', days: [5, 1, 1], windowMin: 60, percent: 20, device: 'px' },
      conditions: [{ type: 'pc_idle', min: 15, from: 'x' }],
      actions: [{ type: 'device', deviceId: SELF, action: 'lock', delaySec: 60, value: 3, text: 'x' }, { type: 'device', deviceId: SELF, action: 'pause_media', delaySec: 60 },
        { type: 'island_alert', text: ' hi ', target: 'all' }, { type: 'pause_media' }, { type: 'notifications_here', on: true }],
    };
    expect(cleanRule(r)).toEqual({
      id: 'r:1', name: 'Night', enabled: true, trigger: { type: 'time', at: '23:30', days: [1, 5], windowMin: 60 },
      conditions: [{ type: 'pc_idle', min: 15 }],
      actions: [{ type: 'device', deviceId: SELF, action: 'lock', delaySec: 60 }, { type: 'device', deviceId: SELF, action: 'pause_media' },
        { type: 'island_alert', text: 'hi' }, { type: 'pause_media', target: 'this' }, { type: 'notifications_here' }],
    });
  });

  test('problems are caught before saving; device steps skip client-side actions', () => {
    expect(ruleProblem(newRule())).toBe('Give the trigger a name');
    expect(ruleProblem({ ...newRule(), name: 'A' })).toBe('Add at least one action');
    expect(ruleProblem({ ...newRule(), name: 'A', trigger: { type: 'time', at: '' }, actions: [{ type: 'pause_media' }] })).toBe('Pick a time');
    expect(ruleProblem({ ...newRule(), name: 'A', actions: [{ type: 'island_alert', text: ' ' }] })).toBe('Write the alert text');
    expect(ruleProblem({ ...newRule(), name: 'A', actions: [{ type: 'pause_media' }] })).toBe('');
    expect(ruleActs(SELF, devs)).toEqual(['lock', 'sleep', 'shutdown', 'pause_media']);
    expect(ruleActs(ALL_PCS, devs)).toContain('lock');
  });
});

// Home (PROTOCOL 54): its triggers, conditions and steps in words, what they send, the checks and the two templates.
describe('Home in rules', () => {
  const home = {
    devices: [{ id: 'l1', name: 'Lamp', kind: 'light' }, { id: 's1', name: 'Front door', kind: 'sensor' }, { id: 'p1', name: 'Kettle', kind: 'plug' }],
    cameras: [{ id: 'c1', name: 'Porch' }], scenes: [{ id: 'h1', name: 'Movie night' }],
  };
  test('triggers and conditions read plainly', () => {
    expect(describeTrigger({ type: 'camera_motion' })).toBe('A camera sees motion');
    expect(describeTrigger({ type: 'camera_motion', device: 'c1' }, [], home)).toBe('Porch sees motion');
    expect(describeTrigger({ type: 'sensor', device: 's1', kind: 'open' }, [], home)).toBe('Front door opens');
    expect(describeTrigger({ type: 'sensor' })).toBe('A sensor goes off');
    expect(describeTrigger({ type: 'device_state', device: 'l1', kind: 'off' }, [], home)).toBe('Lamp turns off');
    expect(describeTrigger({ type: 'device_state' })).toBe('A Home device turns on or off');
    expect(describeCondition({ type: 'after_dark' })).toBe('after dark (18:30–06:30)');
    expect(describeCondition({ type: 'nobody_home' })).toBe('nobody is home');
    expect(describeCondition({ type: 'coding_on' })).toBe('Coding mode is on');
  });
  test('steps read plainly', () => {
    expect(describeAction({ type: 'home_device', deviceId: 'l1', set: { on: true, brightness: 30 } }, [], [], home)).toBe('Switch Lamp on at 30%');
    expect(describeAction({ type: 'home_scene', sceneId: 'h1' }, [], [], home)).toBe('Run Movie night');
    expect(describeAction({ type: 'camera_arm', deviceId: '', on: true })).toBe('Arm every camera');
    expect(describeAction({ type: 'sensor_arm', deviceId: 's1', on: false }, [], [], home)).toBe('Disarm Front door');
    expect(describeAction({ type: 'wait', delaySec: 120 })).toBe('Wait 2 min');
    expect(describeAction({ type: 'notify_phone', text: 'Motion at {device}', deviceId: 'c1' }, [], [], home)).toBe('Tell my phones: “Motion at {device}” with Porch');
  });
  test('what PUT /api/rules gets', () => {
    const r: Rule = { ...newRule(), name: 'x', trigger: { type: 'sensor', device: 's1', kind: 'motion', percent: 3 },
      conditions: [{ type: 'after_dark', min: 4 }, { type: 'nobody_home', from: '1' }],
      actions: [
        { type: 'home_device', deviceId: 'l1', set: { on: true, brightness: 0, temp: 4 } }, { type: 'home_device', deviceId: 'l1', set: { on: false, brightness: 50 } },
        { type: 'camera_arm', on: true, text: 'no' }, { type: 'wait', delaySec: 99999 }, { type: 'notify_phone', text: '  hi  ', deviceId: 'c1' },
      ] };
    const c = cleanRule(r);
    expect(c.trigger).toEqual({ type: 'sensor', device: 's1', kind: 'motion' });
    expect(c.conditions).toEqual([{ type: 'after_dark' }, { type: 'nobody_home' }]);
    expect(c.actions).toEqual([
      { type: 'home_device', deviceId: 'l1', set: { on: true } }, { type: 'home_device', deviceId: 'l1', set: { on: false } },
      { type: 'camera_arm', deviceId: '', on: true }, { type: 'wait', delaySec: 3600 }, { type: 'notify_phone', text: 'hi', deviceId: 'c1' },
    ]);
  });
  test('checks before saving', () => {
    const r = (a: Rule['actions'][number]): Rule => ({ ...newRule(), name: 'x', actions: [a] });
    expect(ruleProblem(r({ type: 'home_device', set: { on: true } }))).toBe('Pick a Home device');
    expect(ruleProblem(r({ type: 'home_scene' }))).toBe('Pick a Home scene');
    expect(ruleProblem(r({ type: 'wait', delaySec: 0 }))).toBe('Wait between 1 and 3600 seconds');
    expect(ruleProblem(r({ type: 'notify_phone', text: ' ' }))).toBe('Write what to tell your phones');
    expect(ruleProblem(r({ type: 'camera_arm', on: true }))).toBe('');
  });
  test('the Home templates only while Home is on', () => {
    expect(templates(devs, SELF, []).map((t) => t.id)).not.toContain('home-leave');
    const t = templates(devs, SELF, [], home);
    expect(t.map((x) => x.id).slice(-2)).toEqual(['home-leave', 'home-arrive']);
    expect(t.find((x) => x.id === 'home-leave')!.make()[0]).toMatchObject({
      trigger: { type: 'leave_home' }, conditions: [{ type: 'nobody_home' }],
      actions: [{ type: 'camera_arm', deviceId: '', on: true }, { type: 'home_device', deviceId: 'l1', set: { on: true } }],
    });
    expect(t.find((x) => x.id === 'home-arrive')!.make()[0]).toMatchObject({ trigger: { type: 'arrive_home' }, actions: [{ type: 'camera_arm', deviceId: '', on: false }] });
    // without a light or plug it only arms the cameras
    const bare = templates(devs, SELF, [], { ...home, devices: [] }).find((x) => x.id === 'home-leave')!.make()[0];
    expect(bare.actions).toEqual([{ type: 'camera_arm', deviceId: '', on: true }]);
  });
});

// Inverters (PROTOCOL 54.10): a power cut, the power back, the battery falling.
describe('inverter triggers', () => {
  const home = { devices: [{ id: 'i1', name: 'Microtek', kind: 'inverter' }], cameras: [], scenes: [] };
  test('read plainly', () => {
    expect(describeTrigger({ type: 'inverter', kind: 'on_battery' })).toBe('The inverter goes on battery (power cut)');
    expect(describeTrigger({ type: 'inverter', device: 'i1', kind: 'on_mains' }, [], home)).toBe('Microtek is back on mains');
    expect(describeTrigger({ type: 'inverter', device: 'i1', kind: 'battery_below', percent: 25 }, [], home)).toBe("Microtek's battery drops below 25%");
  });
  test('what PUT /api/rules gets', () => {
    const base: Rule = { ...newRule(), name: 'Cut', actions: [{ type: 'notify_phone', text: 'Power cut' }] };
    expect(cleanRule({ ...base, trigger: { type: 'inverter', device: 'i1', kind: 'battery_below', percent: 2 } }).trigger)
      .toEqual({ type: 'inverter', device: 'i1', kind: 'battery_below', percent: 5 });
    expect(cleanRule({ ...base, trigger: { type: 'inverter', kind: 'on_battery', percent: 40 } }).trigger).toEqual({ type: 'inverter', kind: 'on_battery' });
    expect(cleanRule({ ...base, trigger: { type: 'inverter', kind: 'nonsense' } }).trigger).toEqual({ type: 'inverter', kind: 'on_battery' });
  });
});

describe('comingUp', () => {
  test('soonest first, past ones dropped, notes for idle and timers', () => {
    const now = Date.parse('2026-11-05T17:30:00Z');
    const rows = comingUp([
      { rule: 'r:3', name: 'Later', what: 'Later', at: '2026-11-05T18:32:03Z' },
      { rule: 'r:1', name: 'Old', what: 'Old', at: '2026-11-05T17:29:00Z' },
      { rule: 'r:2', name: 'Bedtime', what: 'Sleep Desk', at: '2026-11-05T17:34:12Z', idle: true },
      { rule: 'r:4', name: 'Goodnight', what: 'Shut down Laptop', at: '2026-11-05T17:35:00Z', pending: 'lap' },
    ], now);
    expect(rows.map((r) => r.rule)).toEqual(['r:2', 'r:4', 'r:3']);
    expect(rows[0]).toMatchObject({ what: 'Sleep Desk', left: '4:12', note: 'If nobody uses this PC until then' });
    expect(rows[1].note).toBe('Waiting on its timer');
    expect(rows[2].left).toBe('1:02:03');
    expect(comingUp(undefined, now)).toEqual([]);
  });
});
