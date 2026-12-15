// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"orbit/internal/config"
	"orbit/internal/home"
	"orbit/internal/model"
	"orbit/internal/platform"
)

// Routines with Home (PROTOCOL 26 + 54): Home's events start rules (a camera saw motion, a sensor opened, a lamp was
// switched), rules check who is home and Coding mode, and switch Home devices, run Home scenes, arm cameras and
// sensors, wait and tell the phones.

const (
	darkFrom    = "18:30"
	darkTo      = "06:30"
	maxRuleWait = 3600 // s, one wait action
	homeWatchID = "rules"
)

// validHomeState reports whether a sensor or device_state trigger's state is one Home raises ("" = any).
func validHomeState(trig, kind string) bool {
	if kind == "" {
		return true
	}
	switch trig {
	case config.TrigSensor:
		return slices.Contains([]string{"motion", "open", "closed", "alarm", "clear"}, kind)
	case config.TrigDeviceState:
		return kind == "on" || kind == "off"
	}
	return false
}

// normalizeHomeAction checks a Home action and copies what it uses into n; it returns the problem, if any.
func normalizeHomeAction(a config.RuleAction, n *config.RuleAction) string {
	if len(a.DeviceID) > 64 {
		return "device id is too long"
	}
	switch a.Type {
	case config.ActHomeDevice:
		if a.DeviceID == "" {
			return "pick a device"
		}
		if a.Set == nil {
			return "say what to set on the device"
		}
		set := *a.Set
		set.Mode = strings.TrimSpace(set.Mode)
		c := homeCommand(&set)
		if c.Empty() {
			return "say what to set on the device"
		}
		if err := home.CheckCommand(c); err != nil {
			return err.Error()
		}
		n.DeviceID, n.Set = a.DeviceID, &set
	case config.ActHomeScene:
		if a.SceneID == "" || len(a.SceneID) > 64 {
			return "pick a scene"
		}
		n.SceneID = a.SceneID
	case config.ActCameraArm, config.ActSensorArm:
		if a.On == nil {
			return a.Type + " needs on: true or false"
		}
		n.On, n.DeviceID = a.On, a.DeviceID
	case config.ActWait:
		if a.DelaySec < 1 || a.DelaySec > maxRuleWait {
			return fmt.Sprintf("wait between 1 and %d seconds", maxRuleWait)
		}
		n.DelaySec = a.DelaySec
	case config.ActNotifyPhone:
		t := platform.CleanDisplay(a.Text, 4*maxAlertText)
		if t == "" || utf8.RuneCountInString(t) > maxAlertText {
			return fmt.Sprintf("the message must be 1–%d characters", maxAlertText)
		}
		n.Text, n.DeviceID = t, a.DeviceID
	}
	return ""
}

// ruleWaits is how long a rule's wait actions take together (its run may take that much longer).
func ruleWaits(r config.Rule) time.Duration {
	var d time.Duration
	for _, a := range r.Actions {
		if a.Type == config.ActWait {
			d += time.Duration(a.DelaySec) * time.Second
		}
	}
	return d
}

func homeCommand(h *config.HomeSet) home.Command {
	if h == nil {
		return home.Command{}
	}
	c := home.Command{On: h.On, Toggle: h.Toggle, Brightness: h.Brightness, Temp: h.Temp, Mode: h.Mode, Position: h.Position,
		Locked: h.Locked, Target: h.Target}
	if h.Color != nil {
		c.Color = &home.HSV{H: h.Color.H, S: h.Color.S, V: h.Color.V}
	}
	return c
}

// homeCondition checks nobody_home, someone_home and coding_on. Who is home comes from the phones' home/away
// reports; with no phone reporting, nobody counts as neither home nor away (both conditions fail).
func (s *Server) homeCondition(typ string) bool {
	switch typ {
	case config.CondCodingOn:
		return s.featureOn("coding") && s.coding().eng.State().On
	case config.CondNobodyHome, config.CondSomeoneHome:
		st := s.rulesSt()
		st.mu.Lock()
		defer st.mu.Unlock()
		if len(st.home) == 0 {
			return false
		}
		someone := false
		for _, h := range st.home {
			someone = someone || h.Home
		}
		return someone == (typ == config.CondSomeoneHome)
	}
	return false
}

// awaySince is when the last of your phones left home, while every paired phone that reported is away (what the
// nobody_home condition sees); zero while one of them is home or none reported since this PC started.
func (s *Server) awaySince() time.Time {
	st := s.rulesSt()
	st.mu.Lock()
	home := maps.Clone(st.home)
	st.mu.Unlock()
	var since time.Time
	for id, h := range home {
		if !s.pairedPhone(id) {
			continue
		}
		if h.Home {
			return time.Time{}
		}
		if h.Since.After(since) {
			since = h.Since
		}
	}
	return since
}

// runHomeAction runs one Home action of a rule.
func (s *Server) runHomeAction(ctx context.Context, a config.RuleAction, ev ruleEvent, step func(bool, string)) {
	if a.Type == config.ActNotifyPhone {
		text := strings.NewReplacer("{device}", ev.name).Replace(a.Text)
		s.send(s.newMsg(model.MsgAlert, model.MsgToAll, model.AlertBody{Title: "Home", Text: text, DeviceID: s.cfg.ID(),
			Camera: a.DeviceID}))
		step(true, "")
		return
	}
	if !s.featureOn("home") {
		step(false, "Home is off")
		return
	}
	mgr, err := s.homeMgr()
	if err != nil {
		step(false, err.Error())
		return
	}
	switch a.Type {
	case config.ActHomeDevice:
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		_, err := mgr.Control(cctx, a.DeviceID, homeCommand(a.Set))
		step(err == nil, errString(err))
	case config.ActHomeScene:
		done, total, msg := mgr.RunScene(ctx, a.SceneID)
		if total == 0 {
			step(false, msg)
			return
		}
		for i := 0; i < total; i++ {
			step(i < done, msg)
		}
	case config.ActCameraArm:
		err := s.homeSetArmed(mgr, a.DeviceID, *a.On)
		step(err == nil, errString(err))
	case config.ActSensorArm:
		err := s.homeSetSensorArmed(mgr, a.DeviceID, *a.On)
		step(err == nil, errString(err))
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// homeEvent is a Home event: it starts the rules it triggers, and motion wakes the screens the screen-off option
// turned off.
func (s *Server) homeEvent(e home.Event) {
	if e.Type == config.TrigCameraMotion && e.State == "motion" {
		s.homeScreenMotion(e.ID)
	}
	var typ string
	switch e.Type {
	case "camera_motion":
		if e.State != "motion" {
			return
		}
		typ = config.TrigCameraMotion
	case "sensor":
		typ = config.TrigSensor
	case "device_state":
		typ = config.TrigDeviceState
	case "inverter":
		typ = config.TrigInverter
		e.State = "on_" + e.State // on_battery, on_mains
	case "inverter_level":
		typ = config.TrigInverter
		e.State = "battery_below"
	default:
		return
	}
	desc := e.Detail
	if desc == "" {
		desc = e.Name + " " + e.State
	}
	s.fireEvent(ruleEvent{typ: typ, device: e.ID, kind: e.State, name: e.Name, desc: desc, level: e.Level, prev: e.Prev,
		key: fmt.Sprintf("home|%s|%s|%d", e.ID, e.State, e.At.UnixNano())})
}

// homeRuleWatch tells Home which cameras' motion and whether the sensors are needed by enabled rules.
func (s *Server) homeRuleWatch() {
	h := s.homeSt()
	h.mu.Lock()
	mgr := h.mgr
	h.mu.Unlock()
	if mgr == nil {
		return
	}
	var ids []string
	sensors, inverters := false, false
	all := false
	for _, r := range s.activeRules() {
		switch r.Trigger.Type {
		case config.TrigCameraMotion:
			if r.Trigger.Device == "" {
				all = true
			} else if !slices.Contains(ids, r.Trigger.Device) {
				ids = append(ids, r.Trigger.Device)
			}
		case config.TrigSensor:
			sensors = true
		case config.TrigInverter:
			inverters = true
		}
	}
	if all {
		ids = ids[:0]
		for _, c := range mgr.Store().Get().Cameras {
			ids = append(ids, c.ID)
		}
	}
	mgr.SetWatchers(homeWatchID, ids)
	mgr.WantSensors(homeWatchID, sensors)
	mgr.WantInverters(homeWatchID, inverters)
}
