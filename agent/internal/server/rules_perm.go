// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"errors"
	"reflect"
	"slices"

	"orbit/internal/auth"
	"orbit/internal/config"
	"orbit/internal/model"
)

// Routines edited from a paired device (PROTOCOL 26, 54.7). PUT /api/rules needs the scenes permission, the same
// one that reads them. A routine runs later with nobody looking, so a device may only save a routine whose every
// trigger and action it could use itself right now: each needs its permission set to "allow" on this PC ("ask"
// isn't enough, because nobody will be asked when the routine runs). Routines it leaves as they were, removes or
// only turns off are not checked, so a phone can tidy up a list that holds a PC user's shut-down routine without
// holding the power permission.

// rulesDenied is a refused save (403), with the reason for the user.
type rulesDenied string

func (d rulesDenied) Error() string { return string(d) }

// errRulesChanged: the routines or scenes changed between the check and the save (409); the device loads the list
// again and retries.
var errRulesChanged = errors.New("the routines changed on the PC meanwhile: try again")

// rulesPermitted checks a paired device's new routine list against the saved one. It reads the device list, so it
// must not run inside a config update.
func (s *Server) rulesPermitted(p *auth.Peer, saved, next []config.Rule, scenes []model.Scene) error {
	old := map[string]config.Rule{}
	for _, r := range saved {
		if n, err := normalizeRule(r); err == nil {
			old[n.ID] = n
		}
	}
	for _, r := range next {
		if prev, ok := old[r.ID]; ok && ruleUnchanged(prev, r) {
			continue
		}
		for _, perm := range s.rulePerms(r, scenes) {
			if p.Can(perm) != auth.Allow {
				return rulesDenied(r.Name + ": " + permMessage(p, perm))
			}
		}
	}
	return nil
}

// ruleUnchanged reports whether next is prev as it was, or prev turned off.
func ruleUnchanged(prev, next config.Rule) bool {
	if next.Enabled && !prev.Enabled {
		return false
	}
	prev.Enabled, next.Enabled = false, false
	prev.Name, next.Name = "", "" // a new name changes nothing it does
	return reflect.DeepEqual(prev, next)
}

// rulePerms lists the permissions a routine's trigger and actions need, each once.
func (s *Server) rulePerms(r config.Rule, scenes []model.Scene) []string {
	var out []string
	add := func(perms ...string) {
		for _, p := range perms {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	add(auth.PermScenes)
	switch r.Trigger.Type {
	case config.TrigCameraMotion, config.TrigSensor, config.TrigDeviceState, config.TrigInverter:
		add(auth.PermHome)
	}
	for _, a := range r.Actions {
		switch a.Type {
		case config.ActDevice:
			add(s.stepPerms(a.DeviceID, a.Action)...)
		case config.ActScene:
			// The scene's steps as they are now; scenes are only changed on this PC.
			if i := slices.IndexFunc(scenes, func(sc model.Scene) bool { return sc.ID == a.SceneID }); i >= 0 {
				for _, st := range scenes[i].Steps {
					add(s.stepPerms(st.DeviceID, st.Action)...)
				}
			}
		case config.ActPauseMedia:
			add(auth.PermMedia)
			if a.Target == config.PauseAll {
				add(auth.PermRelay)
			}
		case config.ActIslandAlert, config.ActNotifsHere, config.ActLeftBehind, config.ActNotifyPhone:
			add(auth.PermNotify)
		case config.ActHomeDevice, config.ActHomeScene, config.ActCameraArm, config.ActSensorArm:
			add(auth.PermHome)
		case config.ActWait:
		default:
			add(auth.PermPower) // an action this list doesn't know needs the strongest permission
		}
	}
	return out
}

// stepPerms is what one device action needs from a routine: the action's own permission on this PC (power for a
// shut-down, commands for a saved command, media, ring, …) and, when another device runs it, what routing it there
// needs (relay for another PC, wake for a magic packet). Every PC ("*pc") needs both.
func (s *Server) stepPerms(id, action string) []string {
	own := actionPerm(action)
	if id == config.AllPCs {
		return []string{own, auth.PermRelay}
	}
	route := s.routePerm(id, action)
	if route == auth.PermWake || route == auth.PermRing || route == own {
		return []string{route}
	}
	return []string{route, own}
}
