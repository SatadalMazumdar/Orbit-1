// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"os"
	"slices"
	"strings"
	"time"

	"orbit/internal/audio"
	"orbit/internal/platform"
)

// Meetings that start by themselves (PROTOCOL 49.8, Windows; config voice.meeting.autoOff unset, the default, and
// voice on). Every callTick Orbit lists who holds a microphone open (audio.MicUsers: the active capture sessions of
// the default microphones and the voice microphone, with their programs; listing opens no stream, so nothing is
// recorded and no device is kept awake). A call app (callApps) holding it for callHold without a break longer than
// callBreak is a call: Orbit starts listening to the meeting and shows "Meeting detected" with a Cancel button on the
// island. Cancel stops it and drops the transcript, and that call never starts one again; nor does a call whose
// meeting was stopped any other way, or that was already being listened to when it was noticed. The call ends when its
// app let go of the microphone for callEnd: a meeting it started stops then ("Meeting ended"); one started by hand
// never does. Dictation tools hold the microphone in bursts and are never call apps (callIgnore).

// callApps are the programs whose holding a microphone is a call, by file name (lowercase, without ".exe"), with the
// name shown for them: meeting and chat apps, and browsers (Google Meet, or Teams and Zoom on the web). Chromium-based
// apps record in a helper process of their own program, so that name is the one seen; apps built on WebView2 (the new
// Teams) record in msedgewebview2.
var callApps = map[string]string{
	"zoom": "Zoom", "teams": "Teams", "ms-teams": "Teams", "msteams": "Teams", "msedgewebview2": "Teams",
	"slack": "Slack", "discord": "Discord", "discordptb": "Discord", "discordcanary": "Discord",
	"webex": "Webex", "ciscocollabhost": "Webex", "webexmta": "Webex", "atmgr": "Webex",
	"whatsapp": "WhatsApp", "whatsapp.root": "WhatsApp", "skype": "Skype", "telegram": "Telegram", "signal": "Signal",
	"chrome": "Chrome", "msedge": "Edge", "firefox": "Firefox", "brave": "Brave", "arc": "Arc", "opera": "Opera",
	"vivaldi": "Vivaldi",
}

// callIgnore are programs that never make a call, whatever else is said here: dictation and voice typing (they hold
// the microphone while you dictate, or all the time as Wispr Flow does), Orbit itself, and recorders.
var callIgnore = []string{"wispr flow", "wisprflow", "superwhisper", "textinputhost", "voiceaccess", "natspeak",
	"orbit", "obs64", "audiodg"}

// callApp is a call app's name for a program's file name ("": not a call app).
func callApp(exe string) string {
	k := strings.TrimSuffix(strings.ToLower(exe), ".exe")
	if slices.Contains(callIgnore, k) {
		return ""
	}
	return callApps[k]
}

const (
	callHold   = 15 * time.Second // a call app holding a microphone this long is a call …
	callBreak  = 3 * time.Second  // … with no break longer than this (a burst of dictation isn't one)
	callEnd    = 30 * time.Second // a call is over when its app let go of the microphone this long
	callCardID = "voice-meeting"  // "Meeting detected" with Cancel
	callCardOn = 20 * time.Second
	// meetCallStop is meetStop's reason when the call that started a meeting ended
	meetCallStop = "call ended"
)

// The watch's parts that tests replace.
var (
	callTick = 2 * time.Second
	micUsers = audio.MicUsers
)

// callWatch is what's known about the call apps holding a microphone. Not safe for concurrent use (meetState.mu).
type callWatch struct {
	apps map[string]*callHeld // by call app name
}

type callHeld struct {
	since, seen time.Time // its hold began; it was last seen holding
	call        bool      // it's a call (held callHold)
	handled     bool      // … a meeting was on, started or refused for it: nothing starts by itself again
}

// see takes the call apps holding a microphone at now.
func (w *callWatch) see(now time.Time, apps []string) {
	if w.apps == nil {
		w.apps = map[string]*callHeld{}
	}
	for _, a := range apps {
		h := w.apps[a]
		switch {
		case h == nil:
			h = &callHeld{since: now}
			w.apps[a] = h
		case !h.call && now.Sub(h.seen) > callBreak: // a new hold
			h.since = now
		}
		h.seen = now
		if !h.call && now.Sub(h.since) >= callHold {
			h.call = true
		}
	}
	for a, h := range w.apps {
		if gone := now.Sub(h.seen); h.call && gone >= callEnd || !h.call && gone > callBreak {
			delete(w.apps, a)
		}
	}
}

// fresh is a call nothing was done about yet ("": none).
func (w *callWatch) fresh() string {
	var out []string
	for a, h := range w.apps {
		if h.call && !h.handled {
			out = append(out, a)
		}
	}
	slices.Sort(out)
	if len(out) == 0 {
		return ""
	}
	return out[0]
}

// handled: something was done about the calls on now.
func (w *callWatch) handled() {
	for _, h := range w.apps {
		if h.call {
			h.handled = true
		}
	}
}

// inCall: a call is on.
func (w *callWatch) inCall() bool {
	for _, h := range w.apps {
		if h.call {
			return true
		}
	}
	return false
}

// callLoop watches for calls while ctx lasts (startVoice). Nothing is listed while the setting or voice is off.
func (v *voiceState) callLoop(ctx context.Context) {
	if !meetSupported() {
		return
	}
	t := time.NewTicker(callTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		c := v.s.cfg.Get().Voice
		if !c.Enabled || !c.Meeting.AutoOn() {
			v.meet.mu.Lock()
			v.meet.call = callWatch{}
			v.meet.mu.Unlock()
			continue
		}
		users, err := micUsers(c.Mic)
		if err != nil {
			continue
		}
		v.callStep(time.Now(), callHolders(users))
	}
}

// callHolders are the call apps among who holds a microphone (Orbit itself left out).
func callHolders(users []audio.MicUser) []string {
	var apps []string
	for _, u := range users {
		if a := callApp(u.Exe); a != "" && int(u.PID) != os.Getpid() && !slices.Contains(apps, a) {
			apps = append(apps, a)
		}
	}
	return apps
}

// callStep takes the call apps holding a microphone at now, and starts or stops a meeting.
func (v *voiceState) callStep(now time.Time, apps []string) {
	m := &v.meet
	m.mu.Lock()
	m.call.see(now, apps)
	fresh, on := m.call.fresh(), m.call.inCall()
	m.mu.Unlock()
	r := v.meetNow()
	switch {
	case r != nil && r.call != "" && !on:
		v.meetStop(meetCallStop)
	case fresh == "" || v.s.paused(): // paused: it may start once Orbit isn't
	case r != nil: // already listened to (started by hand): it stays as it is
		v.callHandled()
	default:
		err := v.meetBegin(fresh)
		v.callHandled()
		if err != nil {
			logf("voice: a %s call: couldn't start listening: %v", fresh, err)
			return
		}
		if r := v.meetNow(); r != nil && r.call == fresh {
			v.callCard(r)
		}
	}
}

func (v *voiceState) callHandled() {
	v.meet.mu.Lock()
	v.meet.call.handled()
	v.meet.mu.Unlock()
}

// callCard says on the island that Orbit started listening by itself; Cancel stops that meeting.
func (v *voiceState) callCard(r *meetRun) {
	v.s.ShowCard(platform.IslandCard{ID: callCardID, Kind: "info", Icon: "mic", Title: "Meeting detected", Text: "Orbit is listening",
		Accent: "live", Sticky: true, Until: time.Now().Add(callCardOn), Buttons: []platform.IslandButton{{ID: "cancel", Label: "Cancel"}}},
		func(b string) {
			if b == "cancel" && v.meetNow() == r && v.meetStop("") {
				logf("voice: listening to the %s call cancelled", r.call)
				v.meetCard("Stopped listening", "")
			}
		})
}
