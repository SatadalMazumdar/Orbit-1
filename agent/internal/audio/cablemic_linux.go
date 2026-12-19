// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package audio

import (
	"encoding/json"
	"log"
	"os"
	"strconv"
	"sync"
	"time"
)

// While a remote mic or a phone's mic plays into Orbit's virtual mic (VirtualMic), its source is made the default
// microphone, so apps that follow the default pick it up without changing a setting. When the last such stream ends
// (after cableLinger, so a reconnect doesn't make call apps switch devices twice) the previous default comes back,
// unless the user picked another microphone meanwhile. The switch is written to a file first, so a crash or power
// loss is undone by the next start (InitCableMic). The same as a Mac (cablemic_darwin.go), with source names for
// device UIDs.

const cableLinger = 5 * time.Second

var cableMic struct {
	mu    sync.Mutex
	n     int         // streams playing into the cable
	uid   string      // the cable made the default input ("" = nothing changed)
	prev  string      // the default input's UID before
	file  string      // where the switch is saved ("" = not saved)
	timer *time.Timer // the pending restore after the last release
}

type cableState struct {
	UID  string `json:"uid"`
	Prev string `json:"prev"`
}

// InitCableMic sets where the switch is saved and undoes one left by a crash.
func InitCableMic(file string) {
	cableMic.mu.Lock()
	defer cableMic.mu.Unlock()
	cableMic.file = file
	b, err := os.ReadFile(file)
	if err != nil {
		return
	}
	var st cableState
	if json.Unmarshal(b, &st) == nil && st.UID != "" {
		log.Printf("audio: putting the default microphone back after an unclean exit")
		restoreCable(st.UID, st.Prev)
	}
	os.Remove(file)
}

// FlushCableMic restores a pending switch now (Orbit is quitting).
func FlushCableMic() {
	cableMic.mu.Lock()
	defer cableMic.mu.Unlock()
	if cableMic.timer != nil && cableMic.timer.Stop() {
		cableMic.timer = nil
		restoreLocked()
	}
}

// UseCableMic makes the input of virtual cable renderID (VirtualMic's id) the default microphone while the
// returned func hasn't been called. Nested calls share one switch; the last release restores.
func UseCableMic(renderID string) (release func()) {
	cableMic.mu.Lock()
	defer cableMic.mu.Unlock()
	cableMic.n++
	if cableMic.timer != nil {
		cableMic.timer.Stop() // a reconnect within cableLinger: still switched
		cableMic.timer = nil
	}
	if cableMic.uid == "" {
		if err := cableDefault(renderID); err != nil {
			log.Printf("audio: cable as default mic: %v", err)
		}
	}
	var once sync.Once
	return func() { once.Do(releaseCableMic) }
}

func releaseCableMic() {
	cableMic.mu.Lock()
	defer cableMic.mu.Unlock()
	if cableMic.n--; cableMic.n > 0 || cableMic.uid == "" {
		return
	}
	var t *time.Timer
	t = time.AfterFunc(cableLinger, func() {
		cableMic.mu.Lock()
		defer cableMic.mu.Unlock()
		if cableMic.timer == t && cableMic.n == 0 {
			cableMic.timer = nil
			restoreLocked()
		}
	})
	cableMic.timer = t
}

// restoreLocked puts the saved default back and forgets the switch. Caller holds cableMic.mu.
func restoreLocked() {
	uid, prev := cableMic.uid, cableMic.prev
	cableMic.uid = ""
	if uid == "" {
		return
	}
	restoreCable(uid, prev)
	if cableMic.file != "" {
		os.Remove(cableMic.file)
	}
}

// defaultInputUID is the default source's name ("" = none).
func defaultInputUID() string {
	ns, err := nodes()
	if err != nil {
		return ""
	}
	for _, n := range ns {
		if !n.Out && n.Default {
			return n.Name
		}
	}
	return ""
}

// setDefaultSource makes source name the default microphone.
func setDefaultSource(name string) error {
	if have("pactl") {
		_, err := run("pactl", "set-default-source", name)
		return err
	}
	ns, err := nodes()
	if err != nil {
		return err
	}
	for _, n := range ns {
		if !n.Out && n.Name == name && n.ID > 0 {
			_, err := run("wpctl", "set-default", strconv.Itoa(n.ID))
			return err
		}
	}
	return ErrUnknownEndpoint
}

// restoreCable sets the default input back to prev while it is still the cable uid.
func restoreCable(uid, prev string) {
	if prev == "" || prev == uid || defaultInputUID() != uid {
		return // nothing to go back to, or the user already chose another microphone
	}
	if err := setDefaultSource(prev); err != nil {
		log.Printf("audio: restore default mic: %v", err)
	}
}

// cableDefault makes Orbit's virtual mic (renderID is its sink, VirtualMic) the default microphone, saving the
// switch first. Caller holds cableMic.mu.
func cableDefault(renderID string) error {
	flow, sink, ok := macEndpoint(renderID)
	if !ok || flow != "render" || sink != orbitMicSink {
		return ErrUnknownEndpoint
	}
	uid := orbitMicSource
	prev := defaultInputUID()
	if prev == uid {
		return nil // already the default: nothing to undo later
	}
	if cableMic.file != "" {
		if b, err := json.Marshal(cableState{UID: uid, Prev: prev}); err == nil {
			os.WriteFile(cableMic.file, b, 0o600)
		}
	}
	if err := setDefaultSource(uid); err != nil {
		if cableMic.file != "" {
			os.Remove(cableMic.file)
		}
		return err
	}
	cableMic.uid, cableMic.prev = uid, prev
	return nil
}
