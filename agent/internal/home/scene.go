// SPDX-License-Identifier: GPL-3.0-or-later

package home

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// MaxScenes and MaxSceneSteps bound what a scene list can hold.
const (
	MaxScenes     = 50
	MaxSceneSteps = 30
)

// Scene is a named list of device commands run together ("Movie": lamp at 20 %, fan off), from the Home page, a phone
// or a routine.
type Scene struct {
	ID    string      `json:"id"`
	Name  string      `json:"name"`
	Steps []SceneStep `json:"steps"`
}

// SceneStep is one device and what to set on it.
type SceneStep struct {
	Device string  `json:"device"`
	Set    Command `json:"set"`
}

// CleanScenes checks a scene list against the config: names, known devices, something to set. Scenes without an id
// get one.
func CleanScenes(in []Scene, c Config) ([]Scene, error) {
	if len(in) > MaxScenes {
		return nil, fmt.Errorf("at most %d scenes", MaxScenes)
	}
	seen := map[string]bool{}
	out := make([]Scene, 0, len(in))
	for _, sc := range in {
		name, err := CleanName(sc.Name)
		if err != nil {
			return nil, fmt.Errorf("scene: %v", err)
		}
		sc.Name = name
		sc.ID = strings.TrimSpace(sc.ID)
		if sc.ID == "" {
			sc.ID = NewID("s")
		}
		if len(sc.ID) > 24 || seen[sc.ID] {
			return nil, errors.New("scene ids must be short and different")
		}
		seen[sc.ID] = true
		if len(sc.Steps) == 0 || len(sc.Steps) > MaxSceneSteps {
			return nil, fmt.Errorf("scene %q: 1–%d devices", name, MaxSceneSteps)
		}
		for _, st := range sc.Steps {
			d, ok := c.Device(st.Device)
			if !ok {
				return nil, fmt.Errorf("scene %q: no such device", name)
			}
			if st.Set.Empty() {
				return nil, fmt.Errorf("scene %q: nothing to set on %s", name, d.Name)
			}
			if err := CheckCommand(st.Set); err != nil {
				return nil, fmt.Errorf("scene %q, %s: %v", name, d.Name, err)
			}
		}
		out = append(out, sc)
	}
	return out, nil
}

// CheckCommand checks a command's numbers are in range.
func CheckCommand(c Command) error {
	if c.Brightness != nil && (*c.Brightness < 0 || *c.Brightness > 100) {
		return errors.New("brightness is 0–100")
	}
	if c.Temp != nil && (*c.Temp < 0 || *c.Temp > 100) {
		return errors.New("colour temperature is 0–100")
	}
	if c.Color != nil && (c.Color.H < 0 || c.Color.H > 360 || c.Color.S < 0 || c.Color.S > 100 || c.Color.V < 0 || c.Color.V > 100) {
		return errors.New("colour: hue 0–360, saturation and value 0–100")
	}
	if c.Position != nil && (*c.Position < 0 || *c.Position > 100) {
		return errors.New("position is 0–100")
	}
	if c.Target != nil && (*c.Target < -50 || *c.Target > 150 || *c.Target != *c.Target) {
		return errors.New("the target temperature isn't valid")
	}
	if len(c.Mode) > 32 || len(c.Values) > 20 {
		return errors.New("too much to set")
	}
	return nil
}

// RunScene runs a scene's steps in turn (each at most 10 s) and says how many worked; msg names the failures.
func (m *Manager) RunScene(ctx context.Context, id string) (done, total int, msg string) {
	var sc Scene
	found := false
	for _, x := range m.store.Get().Scenes {
		if x.ID == id {
			sc, found = x, true
		}
	}
	if !found {
		return 0, 0, "no such scene"
	}
	var fails []string
	for _, st := range sc.Steps {
		total++
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		_, err := m.Control(cctx, st.Device, st.Set)
		cancel()
		if err != nil {
			name := st.Device
			if d, ok := m.store.Get().Device(st.Device); ok {
				name = d.Name
			}
			fails = append(fails, name+": "+err.Error())
			continue
		}
		done++
	}
	return done, total, strings.Join(fails, "; ")
}
