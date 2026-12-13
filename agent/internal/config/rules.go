// SPDX-License-Identifier: GPL-3.0-or-later

package config

import "slices"

// Smart triggers (PROTOCOL 26): rules this PC runs by itself. The server package validates them (PUT /api/rules)
// and runs them; this file only holds their shape.

// MaxRules caps config "rules".
const MaxRules = 32

// Rule: when Trigger happens and every Condition holds, run Actions in order.
type Rule struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Enabled    bool            `json:"enabled"`
	Trigger    RuleTrigger     `json:"trigger"`
	Conditions []RuleCondition `json:"conditions"`
	Actions    []RuleAction    `json:"actions"`
}

// RuleTrigger types (PROTOCOL 26.1).
const (
	TrigLeaveHome    = "leave_home"
	TrigArriveHome   = "arrive_home"
	TrigActiveOn     = "active_on"
	TrigBatteryBelow = "battery_below"
	TrigBatteryFull  = "battery_full"
	TrigAccConnect   = "accessory_connected"
	TrigAccDrop      = "accessory_disconnected"
	TrigTime         = "time"
	// Home (PROTOCOL 54): Device is a camera or device id ("" = any), Kind the state ("" = any).
	TrigCameraMotion = "camera_motion" // a camera saw motion
	TrigSensor       = "sensor"        // a sensor changed: Kind "motion" | "open" | "closed" | "alarm"
	TrigDeviceState  = "device_state"  // a device was switched: Kind "on" | "off"
	// TrigInverter: an inverter or UPS: Kind "on_battery" (a power cut), "on_mains" (power back) or "battery_below"
	// (its battery fell below Percent).
	TrigInverter = "inverter"
)

// RuleTrigger is what starts a rule. Fields not used by Type stay empty.
type RuleTrigger struct {
	Type      string `json:"type"`
	Device    string `json:"device,omitempty"`    // a phone (home), a device or accessory id (battery, accessory); "" = any
	Kind      string `json:"kind,omitempty"`      // accessory kind (earbuds, headphones, …); "" = any
	Percent   int    `json:"percent,omitempty"`   // battery threshold
	IdleMin   int    `json:"idleMin,omitempty"`   // active_on: minutes without input before it (default 5)
	At        string `json:"at,omitempty"`        // time: "HH:MM", this PC's local time
	Days      []int  `json:"days,omitempty"`      // time: 0 = Sunday … 6; empty = every day
	WindowMin int    `json:"windowMin,omitempty"` // time: keep waiting this long for the conditions (0 = that minute only)
}

// RuleCondition types.
const (
	CondPCIdle      = "pc_idle"      // this PC has had no input for Min minutes
	CondBetween     = "between"      // this PC's local time is in [From, To) (may cross midnight)
	CondAfterDark   = "after_dark"   // like between, From/To defaulting to 18:30–06:30
	CondNobodyHome  = "nobody_home"  // every phone that reports home/away is away
	CondSomeoneHome = "someone_home" // at least one phone is home
	CondCodingOn    = "coding_on"    // Coding mode is on on this PC
)

type RuleCondition struct {
	Type string `json:"type"`
	Min  int    `json:"min,omitempty"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// RuleAction types.
const (
	ActDevice      = "device"             // a scene step: DeviceID ("*pc" = every PC) + Action (+ DelaySec, Value)
	ActScene       = "scene"              // SceneID
	ActIslandAlert = "island_alert"       // Text on this PC's island
	ActPauseMedia  = "pause_media"        // Target "this" | "all" (every PC)
	ActNotifsHere  = "notifications_here" // only this PC toasts mirrored notifications
	ActLeftBehind  = "left_behind_alerts" // On, to DeviceID (a phone) or "" = every phone
	AllPCs         = "*pc"
	PauseThis      = "this"
	PauseAll       = "all"
	// Home (PROTOCOL 54)
	ActHomeDevice  = "home_device"  // DeviceID (a Home device) + Set
	ActHomeScene   = "home_scene"   // SceneID (a Home scene)
	ActCameraArm   = "camera_arm"   // On, DeviceID (a camera) or "" = every camera
	ActSensorArm   = "sensor_arm"   // On, DeviceID (a sensor) or "" = every sensor
	ActWait        = "wait"         // DelaySec
	ActNotifyPhone = "notify_phone" // Text ({device} = the trigger's) to every phone; DeviceID: a camera the alert opens
)

type RuleAction struct {
	Type     string   `json:"type"`
	DeviceID string   `json:"deviceId,omitempty"`
	Action   string   `json:"action,omitempty"`
	DelaySec int      `json:"delaySec,omitempty"`
	Value    *int     `json:"value,omitempty"`
	SceneID  string   `json:"sceneId,omitempty"`
	Text     string   `json:"text,omitempty"`
	Target   string   `json:"target,omitempty"`
	On       *bool    `json:"on,omitempty"`
	Set      *HomeSet `json:"set,omitempty"` // home_device
}

// HomeSet is what a home_device action changes (home.Command's shape; nil fields stay).
type HomeSet struct {
	On         *bool      `json:"on,omitempty"`
	Toggle     bool       `json:"toggle,omitempty"`
	Brightness *int       `json:"brightness,omitempty"` // %
	Temp       *int       `json:"temp,omitempty"`       // 0 warm … 100 cold
	Color      *HomeColor `json:"color,omitempty"`
	Mode       string     `json:"mode,omitempty"`
	Position   *int       `json:"position,omitempty"` // a cover: 0 closed … 100 open
	Locked     *bool      `json:"locked,omitempty"`   // a lock
	Target     *float64   `json:"target,omitempty"`   // a thermostat's temperature
}

// HomeColor is a colour as hue 0–360, saturation and value 0–100.
type HomeColor struct {
	H int `json:"h"`
	S int `json:"s"`
	V int `json:"v"`
}

func (h *HomeSet) clone() *HomeSet {
	if h == nil {
		return nil
	}
	c := *h
	if h.On != nil {
		v := *h.On
		c.On = &v
	}
	if h.Brightness != nil {
		v := *h.Brightness
		c.Brightness = &v
	}
	if h.Temp != nil {
		v := *h.Temp
		c.Temp = &v
	}
	if h.Color != nil {
		v := *h.Color
		c.Color = &v
	}
	if h.Position != nil {
		v := *h.Position
		c.Position = &v
	}
	if h.Locked != nil {
		v := *h.Locked
		c.Locked = &v
	}
	if h.Target != nil {
		v := *h.Target
		c.Target = &v
	}
	return &c
}

// CloneRules deep-copies a rule list.
func CloneRules(in []Rule) []Rule {
	if in == nil {
		return nil
	}
	out := make([]Rule, len(in))
	for i, r := range in {
		r.Trigger.Days = slices.Clone(r.Trigger.Days)
		r.Conditions = slices.Clone(r.Conditions)
		r.Actions = slices.Clone(r.Actions)
		for j, a := range r.Actions {
			if a.Value != nil {
				v := *a.Value
				r.Actions[j].Value = &v
			}
			if a.On != nil {
				v := *a.On
				r.Actions[j].On = &v
			}
			r.Actions[j].Set = a.Set.clone()
		}
		out[i] = r
	}
	return out
}
