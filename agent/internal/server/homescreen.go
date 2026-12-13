// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"time"

	"orbit/internal/home"
	"orbit/internal/model"
	"orbit/internal/platform"
)

// The screen-off option (PROTOCOL 54.5, off by default): while Coding mode is on, when the chosen camera has seen no
// motion for N minutes and nobody has touched this PC for a minute, the monitors go off; the camera's next motion
// turns them back on. Only screens this option turned off are woken.

const (
	screenWatchID  = "screen"
	screenMinIdle  = time.Minute // the PC must also be idle this long
	screenWakeHold = 2 * time.Minute
)

// homeScreenActive is the screen-off camera when the option applies now ("" = not now).
func (s *Server) homeScreenActive(cfg home.Config) string {
	so := cfg.ScreenOff
	if !so.On || so.Camera == "" || !s.featureOn("coding") || !s.coding().eng.State().On {
		return ""
	}
	if _, ok := cfg.Camera(so.Camera); !ok {
		return ""
	}
	return so.Camera
}

// homeScreenStep runs every few seconds (watchHome).
func (s *Server) homeScreenStep() {
	h := s.homeSt()
	h.mu.Lock()
	mgr := h.mgr
	h.mu.Unlock()
	if mgr == nil || !mgr.Running() {
		return
	}
	cfg := mgr.Store().Get()
	cam := s.homeScreenActive(cfg)
	if cam == "" {
		mgr.SetWatchers(screenWatchID, nil)
		h.mu.Lock()
		h.offByUs = false
		h.mu.Unlock()
		return
	}
	mgr.SetWatchers(screenWatchID, []string{cam})
	ms, ok := mgr.Motion(cam)
	if !ok || !ms.Watching || ms.Error != "" || ms.Motion {
		return
	}
	now := s.opt.Now()
	last := ms.Last
	if last.Before(ms.Since) {
		last = ms.Since // no motion since watching began: count from then
	}
	if last.IsZero() || now.Sub(last) < time.Duration(cfg.ScreenOff.Minutes)*time.Minute || s.opt.UserIdle() < screenMinIdle {
		return
	}
	h.mu.Lock()
	if h.offByUs || now.Sub(h.offAt) < screenWakeHold {
		h.mu.Unlock()
		return
	}
	h.offByUs, h.offAt = true, now
	h.mu.Unlock()
	logf("home: no motion for %d min while coding: monitors off", cfg.ScreenOff.Minutes)
	if err := platform.Do(model.ActScreenOff, 0); err != nil {
		logf("home: monitors off: %v", err)
	}
}

// homeScreenMotion: a camera saw motion; if it is the screen-off camera and the monitors are off because of it, wake
// them.
func (s *Server) homeScreenMotion(id string) {
	h := s.homeSt()
	h.mu.Lock()
	mgr := h.mgr
	wake := h.offByUs
	h.mu.Unlock()
	if !wake || mgr == nil || mgr.Store().Get().ScreenOff.Camera != id {
		return
	}
	h.mu.Lock()
	h.offByUs = false
	h.mu.Unlock()
	logf("home: motion: monitors on")
	if err := platform.WakeDisplay(); err != nil {
		logf("home: monitors on: %v", err)
	}
}
