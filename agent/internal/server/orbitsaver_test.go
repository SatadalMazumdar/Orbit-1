// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"orbit/internal/model"
	"orbit/internal/orbitsaver"
	"orbit/internal/registry"
)

// Orbit power saver (PROTOCOL 18): the voice rests with its state, the battery rule, the API, the deferral queue.
func TestOrbitSaverVoiceRests(t *testing.T) {
	e := newEnv(t, nil)
	v := e.srv.voice()
	if v.saverRest() || v.status().Saver {
		t.Fatal("rests while off")
	}
	if _, err := e.srv.setOrbitSaver(true, orbitsaver.WhyHand); err != nil {
		t.Fatal(err)
	}
	if !v.saverRest() || !v.rests() || !v.status().Saver {
		t.Fatal("voice doesn't rest while on")
	}
	if got := v.dictWhyNot(); got != "Dictation is off" && got != saverVoiceText {
		t.Fatalf("dictation: %q", got)
	}
	if st := e.reg.SelfStatus(); !st.OrbitSaver || !st.PowerSaver {
		t.Fatalf("status %+v", st)
	}
	// a meeting from before the mode keeps its models; a lean one needs none
	v.meet.mu.Lock()
	v.meet.run = &meetRun{}
	v.meet.mu.Unlock()
	if v.saverRest() {
		t.Fatal("a meeting from before lost its models")
	}
	v.meet.mu.Lock()
	v.meet.run = &meetRun{lean: true}
	v.meet.mu.Unlock()
	if !v.saverRest() {
		t.Fatal("a lean meeting kept the listener")
	}
	v.meet.mu.Lock()
	v.meet.run = nil
	v.meet.mu.Unlock()
	e.srv.setOrbitSaver(false, orbitsaver.WhyHand)
	if v.saverRest() || e.reg.SelfStatus().OrbitSaver {
		t.Fatal("still on")
	}
}

func TestOrbitSaverBatteryRule(t *testing.T) {
	batt := &model.Battery{Level: 40}
	e := newEnv(t, func(o *Options, _ *registry.Options) { o.Battery = func() *model.Battery { b := *batt; return &b } })
	e.srv.opt.Saver.SetAutoBelow(20)
	e.srv.checkCharge()
	if e.srv.saverOn() {
		t.Fatal("on at 40 %")
	}
	batt.Level = 19
	e.srv.checkCharge()
	if st := e.srv.opt.Saver.Get(); !st.On || st.Why != orbitsaver.WhyBattery {
		t.Fatalf("not on below the level: %+v", st)
	}
	batt.Plugged = true
	e.srv.checkCharge()
	if e.srv.saverOn() {
		t.Fatal("the charger didn't turn it off")
	}
	// by hand: the charger leaves it alone
	e.srv.setOrbitSaver(true, orbitsaver.WhyHand)
	e.srv.checkCharge()
	if !e.srv.saverOn() {
		t.Fatal("the charger turned a hand switch-on off")
	}
}

func TestOrbitSaverAPI(t *testing.T) {
	e := newEnv(t, nil)
	if w := e.req("GET", "/api/saver", tsPeer, testKey, ""); w.Code != 403 {
		t.Fatalf("remote: %d", w.Code)
	}
	w := e.req("PUT", "/api/saver", local, testKey, `{"on":true,"autoBelow":25}`)
	var v saverView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil || !v.On || v.AutoBelow != 25 || v.Why != "hand" || v.Since == nil {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	if len(v.Scans) != len(orbitsaver.Scans()) || v.Scans[0].Saver <= v.Scans[0].Every {
		t.Fatalf("scans %+v", v.Scans)
	}
	if w := e.req("PUT", "/api/saver", local, testKey, `{"autoBelow":99}`); w.Code != 400 {
		t.Fatalf("99 %%: %d", w.Code)
	}
	if out, _ := e.srv.SaverCommand("toggle"); !strings.Contains(out, "off") || e.srv.saverOn() {
		t.Fatalf("toggle: %q", out)
	}
	if _, err := e.srv.SaverCommand("maybe"); err == nil {
		t.Fatal("a bad verb ran")
	}
	// Home's shortcut and the island run it by the same id
	if err := e.srv.RunHomeShortcut("saver"); err != nil || !e.srv.saverOn() {
		t.Fatalf("shortcut: %v", err)
	}
}

// The deferral queue is drained when the mode is off: a recording that's gone is dropped, one being recorded waits.
func TestOrbitSaverDrain(t *testing.T) {
	q := &orbitsaver.Queue{Path: filepath.Join(t.TempDir(), "q.json")}
	e := newEnv(t, func(o *Options, _ *registry.Options) { o.SaverQueue = q })
	gone := filepath.Join(t.TempDir(), "gone")
	silent := t.TempDir() // Orbit's recording without its sound (swept)
	os.WriteFile(filepath.Join(silent, recMarker), []byte(`{}`), 0o600)
	now := time.Now()
	q.Add(orbitsaver.Job{Kind: orbitsaver.KindMeeting, Key: gone}, now)
	q.Add(orbitsaver.Job{Kind: orbitsaver.KindMeeting, Key: silent}, now)
	q.Add(orbitsaver.Job{Kind: "later", Key: "x"}, now)
	e.srv.setOrbitSaver(true, orbitsaver.WhyHand)
	e.srv.saverDrain()
	if q.Len() != 3 {
		t.Fatal("drained while on")
	}
	e.srv.opt.Saver.Set(false, orbitsaver.WhyHand, now) // the watch drains on its own goroutine; here by hand
	for e.srv.saverSt().draining.Load() {
		time.Sleep(time.Millisecond)
	}
	e.srv.saverDrain()
	if l := (&orbitsaver.Queue{Path: q.Path}).List(); len(l) != 0 {
		t.Fatalf("left %+v", l)
	}
}

func TestLevelVAD(t *testing.T) {
	l := &levelVAD{}
	quiet := make([]float32, 1600)
	loud := make([]float32, 1600)
	for i := range loud {
		loud[i] = 0.2
	}
	l.Accept(quiet)
	if l.Speaking() {
		t.Fatal("silence is speech")
	}
	l.Accept(loud)
	if !l.Speaking() {
		t.Fatal("loud isn't speech")
	}
	for range 11 { // 1.1 s of quiet: past levelHold
		l.Accept(quiet)
	}
	if l.Speaking() {
		t.Fatal("still speaking after a second of quiet")
	}
}
