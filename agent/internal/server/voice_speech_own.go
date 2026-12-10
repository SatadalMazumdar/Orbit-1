// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"sync"
	"time"
)

// The speech models loaded for a use of their own (PROTOCOL 49.20): a meeting's and Dictation's, when they differ from
// the one commands use (voice_heavy.go, which holds that one). One instance a model, whichever uses read with it: a
// meeting and dictations with the same model of their own share it, and it's freed after the last lets go. The
// commands' slot borrows one that is loaded here rather than load it again (heavyAcquire), and a use here takes the
// commands' instance when that is its model (speechOpen). So the same model is never in memory twice. Readings of all
// of them take turns all the same (heavyGate): the processor is shared.

// ownModels are the models loaded here.
type ownModels struct {
	load sync.Mutex // one load or free at a time
	mu   sync.Mutex
	m    map[string]*ownModel
}

type ownModel struct {
	eng   heavyReader
	users int
}

// speechOpen loads model id for a use other than commands (a meeting's, a dictation's) and gives how to let go of it:
// the commands' instance when it is id (loaded now, or the model commands use), else one of its own, shared.
func (v *voiceState) speechOpen(id string) (heavyReader, func(), string) {
	v.heavy.mu.Lock()
	slot := v.heavy.eng != nil && v.heavy.id == id
	v.heavy.mu.Unlock()
	if slot || id == v.s.cfg.Get().Voice.Speech() {
		eng, why := v.heavyAcquire(id)
		if eng == nil {
			return nil, nil, why
		}
		return eng, sync.OnceFunc(v.heavyRelease), ""
	}
	eng, why := v.ownAcquire(id)
	if eng == nil {
		return nil, nil, why
	}
	return eng, sync.OnceFunc(func() { v.ownRelease(id) }), ""
}

// ownAcquire loads model id here (once) for a user, or says why it can't (modelMissing, modelFailed).
func (v *voiceState) ownAcquire(id string) (heavyReader, string) {
	o := &v.own
	o.load.Lock()
	defer o.load.Unlock()
	if eng := v.ownBorrow(id); eng != nil {
		return eng, ""
	}
	if !heavyInstalled(id) {
		return nil, modelMissing(id)
	}
	t0 := time.Now()
	eng, err := heavyLoad(id)
	if err != nil {
		logf("voice: the speech model %s: %v", id, err)
		return nil, modelFailed(id)
	}
	logf("voice: the speech model %s loaded on its own in %s", id, time.Since(t0).Round(100*time.Millisecond))
	usageNow.Load().Loaded(id, time.Since(t0))
	o.mu.Lock()
	if o.m == nil {
		o.m = map[string]*ownModel{}
	}
	o.m[id] = &ownModel{eng: eng, users: 1}
	o.mu.Unlock()
	return eng, ""
}

// ownBorrow is model id when it's loaded here, with one more user (nil: it isn't).
func (v *voiceState) ownBorrow(id string) heavyReader {
	o := &v.own
	o.mu.Lock()
	defer o.mu.Unlock()
	e := o.m[id]
	if e == nil {
		return nil
	}
	e.users++
	return e.eng
}

// ownRelease lets go of model id: freed after its last user (once a reading still going on is done).
func (v *voiceState) ownRelease(id string) {
	o := &v.own
	o.load.Lock()
	defer o.load.Unlock()
	o.mu.Lock()
	e := o.m[id]
	if e != nil {
		e.users--
		if e.users > 0 {
			e = nil
		} else {
			delete(o.m, id)
		}
	}
	o.mu.Unlock()
	if e != nil {
		e.eng.Close()
		logf("voice: the speech model %s freed", id)
	}
}

// ownLoaded: model id is loaded here now.
func (v *voiceState) ownLoaded(id string) bool {
	v.own.mu.Lock()
	defer v.own.mu.Unlock()
	return v.own.m[id] != nil
}
