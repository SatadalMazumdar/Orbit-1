// SPDX-License-Identifier: GPL-3.0-or-later

package home

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"time"

	"orbit/internal/home/tuya"
)

// Event is something routines can start on (server/rules.go): a camera saw motion, a sensor changed, a device was
// switched.
type Event struct {
	Type   string    `json:"type"`            // camera_motion | sensor | device_state | inverter | inverter_level
	ID     string    `json:"id"`              // camera or device id
	Name   string    `json:"name"`            // its name
	State  string    `json:"state"`           // motion | still | open | closed | on | off
	Clip   string    `json:"clip"`            // camera_motion: the clip being recorded, if any
	At     time.Time `json:"at"`              // when
	Detail string    `json:"detail"`          // a line for the log
	Level  int       `json:"level,omitempty"` // inverter_level: the battery % now
	Prev   int       `json:"prev,omitempty"`  // and before
}

// Hooks are what the manager tells the rest of Orbit.
type Hooks struct {
	Event   func(Event)          // a routine trigger (called on its own goroutine)
	Changed func()               // device or camera state changed: dashboards refresh
	Log     func(string, ...any) // never given a secret
}

// Manager runs Home: device polling, cameras (live view, motion, recording), clip upkeep and Drive uploads. One
// per Orbit; Start when the feature turns on, Stop when it turns off.
type Manager struct {
	store *Store
	hooks Hooks
	now   func() time.Time

	mu        sync.Mutex
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	running   bool
	states    map[string]DeviceState // by device id
	devMu     map[string]*sync.Mutex // one exchange per device at a time
	cams      map[string]*camRun
	wants     map[string]map[string]bool // camera id → who wants its motion events (rules, screen-off)
	sensors   map[string]bool            // who wants sensors polled ("rules")
	inverters map[string]bool            // who wants inverters read often ("rules")
	cloud     *tuya.Cloud
	cloudID   string // the access id + region the client was made for
	drive     *driveRun

	hueCache hueCache
	ha       haRun
	// Where devices may be: LANHost and LANAddr (tests let loopback in with SetNetCheck).
	lanHost func(string) (string, error)
	lanAddr func(netip.Addr) bool
}

// SetNetCheck replaces the home-network checks for Hue bridges (tests only: their fakes listen on loopback).
func (m *Manager) SetNetCheck(host func(string) (string, error), addr func(netip.Addr) bool) {
	m.lanHost, m.lanAddr = host, addr
}

// NewManager makes a manager on store. Nothing runs before Start.
func NewManager(store *Store, hooks Hooks) *Manager {
	if hooks.Log == nil {
		hooks.Log = func(string, ...any) {}
	}
	if hooks.Event == nil {
		hooks.Event = func(Event) {}
	}
	if hooks.Changed == nil {
		hooks.Changed = func() {}
	}
	return &Manager{store: store, hooks: hooks, now: time.Now, states: map[string]DeviceState{}, devMu: map[string]*sync.Mutex{},
		cams: map[string]*camRun{}, wants: map[string]map[string]bool{}, sensors: map[string]bool{}, inverters: map[string]bool{}, lanHost: LANHost, lanAddr: LANAddr}
}

// Store is the manager's store.
func (m *Manager) Store() *Store { return m.store }

// ErrOff: Home isn't running.
var ErrOff = errors.New("Home is off: turn it on in Settings → Features")

// Start starts the background work.
func (m *Manager) Start() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		return
	}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	m.running = true
	m.goLoop(m.pollDevices)
	m.goLoop(m.upkeep)
	m.goLoop(m.driveLoop)
	m.goLoop(m.hueLoop)
	m.goLoop(m.haLoop)
	m.syncCamerasLocked()
	m.hooks.Log("home: started")
}

// Stop ends everything (live views end, recordings are closed).
func (m *Manager) Stop() {
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return
	}
	m.running = false
	m.cancel()
	cams := m.cams
	m.cams = map[string]*camRun{}
	m.mu.Unlock()
	for _, c := range cams {
		c.stop()
	}
	m.wg.Wait()
	m.hooks.Log("home: stopped")
}

// Running reports whether Home runs.
func (m *Manager) Running() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

func (m *Manager) goLoop(f func(ctx context.Context)) {
	ctx := m.ctx
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		f(ctx)
	}()
}

// Reload applies a changed config (cameras added, removed, armed).
func (m *Manager) Reload() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		m.syncCamerasLocked()
	}
}

// WantMotion says that who (a routine, the screen-off option) needs camera id's motion events, or no longer does.
func (m *Manager) WantMotion(id, who string, on bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.wants[id]
	if w == nil {
		w = map[string]bool{}
		m.wants[id] = w
	}
	if w[who] == on {
		return
	}
	if on {
		w[who] = true
	} else {
		delete(w, who)
	}
	if m.running {
		m.syncCamerasLocked()
	}
}

// SetWatchers replaces the set of cameras who wants motion from (the routines, recomputed when they change).
func (m *Manager) SetWatchers(who string, ids []string) {
	m.mu.Lock()
	keep := map[string]bool{}
	for _, id := range ids {
		keep[id] = true
	}
	changed := false
	for id, w := range m.wants {
		if w[who] && !keep[id] {
			delete(w, who)
			changed = true
		}
	}
	for id := range keep {
		w := m.wants[id]
		if w == nil {
			w = map[string]bool{}
			m.wants[id] = w
		}
		if !w[who] {
			w[who] = true
			changed = true
		}
	}
	if changed && m.running {
		m.syncCamerasLocked()
	}
	m.mu.Unlock()
}

// WantSensors says whether routines need the cloud sensors polled.
func (m *Manager) WantSensors(who string, on bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if on {
		m.sensors[who] = true
	} else {
		delete(m.sensors, who)
	}
}

func (m *Manager) event(e Event) {
	if e.At.IsZero() {
		e.At = m.now()
	}
	go m.hooks.Event(e)
}

// cloudClient is the Tuya cloud client for the saved project, nil when there is none.
func (m *Manager) cloudClient() *tuya.Cloud {
	cfg := m.store.Get()
	sec := m.store.Secret(SecretTuya())
	if cfg.Tuya.AccessID == "" || sec == "" {
		return nil
	}
	key := cfg.Tuya.Region + "|" + cfg.Tuya.AccessID + "|" + sec
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cloud != nil && m.cloudID == key {
		return m.cloud
	}
	c, err := tuya.NewCloud(cfg.Tuya.AccessID, sec, cfg.Tuya.Region)
	if err != nil {
		return nil
	}
	m.cloud, m.cloudID = c, key
	return c
}
