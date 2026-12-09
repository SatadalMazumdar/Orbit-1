// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"math"
	"sync/atomic"
	"time"
)

// The closed island's sign (island.floatStatus, PROTOCOL 49.19): with the island tucked away nothing floats beside
// it; what Orbit is doing shows inside its bar, at the right end, as four small dots — one sign at a time, the most
// important one:
//
//	SignHear   the dots bounce with the voice (the microphone's level): a dictation spoken, a command being heard
//	SignWrite  a wave runs through them left to right: what was said being read, cleaned up, typed
//	SignThink  the same wave in the island's accent: Claude thinking or writing an answer
//	SignDone   they settle into a check: a dictation just typed, Fix on offer
//	SignRec    a red dot that breathes, then the meeting's time; SignListen the same in the live colour
//	SignHeld   four hollow dots, still: voice commands or a meeting paused
//
// While a meeting is on and something above it happens, the dots take over and the meeting's dot stays the first of
// them, so a recording is never hidden. Voice commands merely waiting for “Orbit” show nothing (an IslandStatus with
// no Sign: it is only in the pill beside the open island). The motion is pure functions of the time since the sign
// began and the level (signDots), so tests can lay frames side by side; Windows draws them (islanddots_windows.go).

// The signs (IslandStatus.Sign).
const (
	SignHear   = "hear"
	SignWrite  = "write"
	SignThink  = "think"
	SignDone   = "done"
	SignRec    = "rec"
	SignListen = "listen"
	SignHeld   = "held"
)

// signRank is how much a sign matters: the highest shows.
var signRank = map[string]int{SignHear: 7, SignWrite: 6, SignDone: 5, SignThink: 4, SignRec: 3, SignListen: 2, SignHeld: 1}

// statusMeetID is the meeting's status (server island_status.go): its dot leads the dots of a sign above it.
const statusMeetID = "meeting"

// barSign is what the closed bar shows: Top's sign, led by the meeting's dot (Lead) when a meeting is on and Top
// isn't the meeting itself. Zero Top.Sign: nothing.
type barSign struct {
	Top, Lead IslandStatus
	HasLead   bool
}

// on: something shows.
func (b barSign) on() bool { return b.Top.Sign != "" }

// meeting: a meeting is heard or recorded (alone or leading): the width of its dot and its time is reserved, so
// nothing moves when something takes over. Paused, its hollow dot fits in the four dots' width.
func (b barSign) meeting() bool {
	m := b.Top
	if b.HasLead {
		m = b.Lead
	}
	return m.ID == statusMeetID && m.Sign != SignHeld
}

// barSignOf picks the closed bar's sign from what is on.
func barSignOf(list []IslandStatus) barSign {
	var b barSign
	for _, s := range list {
		if signRank[s.Sign] > signRank[b.Top.Sign] {
			b.Top = s
		}
	}
	if !b.on() || b.Top.ID == statusMeetID {
		return b
	}
	for _, s := range list {
		if s.ID == statusMeetID && s.Sign != "" {
			b.Lead, b.HasLead = s, true
		}
	}
	return b
}

// signWords is what pointing at the sign says: its words (and time), then the meeting's when it leads.
func signWords(b barSign, now time.Time) string {
	w := statusWords(b.Top, now)
	if b.HasLead {
		if l := statusWords(b.Lead, now); l != "" {
			w += " · " + l
		}
	}
	return w
}

// dotPose is one dot of the sign at a moment: lifted Y dot diameters above the row's middle, scaled, at an opacity
// over the bar (0..1).
type dotPose struct {
	Y, Scale, Alpha float64
}

// The motion (seconds).
const (
	signFade      = 0.28 // the sign comes in and goes out over this
	signWavePer   = 1.25 // a wave runs through the four dots this often
	signWaveLag   = 0.15 // … one dot this much of it after the one on its left
	signBreathPer = 2.6  // the meeting's dot breathes this slowly
	signHearHz    = 2.2  // the dots' bounce while hearing (driven by the level)
	signCheckIn   = 0.55 // the dots settle into the check
)

// signDots is the four dots' poses for sign at t seconds since it began, the voice's level (0..1, smoothed) driving
// SignHear; anim false (Windows' animations off): still, every sign told by its fill and colour alone.
func signDots(sign string, t, level float64, anim bool) [4]dotPose {
	var d [4]dotPose
	for i := range d {
		d[i] = dotPose{Scale: 1, Alpha: 1}
	}
	if !anim {
		return d
	}
	switch sign {
	case SignHear: // each dot's own beat, as high as the voice is loud; silence is almost still
		weight := [4]float64{0.72, 1, 0.88, 0.66}
		lv := min(max(level, 0), 1)
		for i := range d {
			beat := 0.5 + 0.5*math.Sin(2*math.Pi*signHearHz*t-float64(i)*1.35)
			d[i].Y = (0.05 + 0.95*lv) * weight[i] * (0.3 + 0.7*beat) * 0.85
			d[i].Alpha = 0.7 + 0.3*lv
		}
	case SignWrite, SignThink: // a swell runs left to right, then the row rests a moment
		for i := range d {
			p := math.Mod(t/signWavePer-float64(i)*signWaveLag+8, 1)
			bump := 0.0
			if p < 0.5 {
				bump = math.Pow(math.Sin(math.Pi*p/0.5), 2)
			}
			d[i] = dotPose{Y: 0.5 * bump, Scale: 1 + 0.14*bump, Alpha: 0.42 + 0.58*bump}
		}
	}
	return d
}

// signBreath is the meeting's dot at t: its scale and opacity (still without animations).
func signBreath(t float64, anim bool) (scale, alpha float64) {
	if !anim {
		return 1, 1
	}
	b := 0.5 + 0.5*math.Cos(2*math.Pi*t/signBreathPer)
	return 0.9 + 0.12*b, 0.55 + 0.45*b
}

// signSettle is how far the dots have settled into the check at t: move (0..1) takes them to its points, stroke
// (0..1) draws it through them. Without animations it is a check at once.
func signSettle(t float64, anim bool) (move, stroke float64) {
	if !anim {
		return 1, 1
	}
	u := min(max(t/signCheckIn, 0), 1)
	move = 1 - math.Pow(1-min(u/0.7, 1), 3)
	stroke = min(max((u-0.45)/0.55, 0), 1)
	return move, stroke * stroke * (3 - 2*stroke)
}

// signIn is the sign's opacity t seconds after it began (in) or ended (out): eased over signFade.
func signIn(t float64, anim bool) float64 {
	if !anim {
		return 1
	}
	u := min(max(t/signFade, 0), 1)
	return u * u * (3 - 2*u)
}

// ---- the voice's level ------------------------------------------------------------------------------------------

// islandLevel is the microphone's latest level while Orbit hears someone (0..1000) and when it came (unix ms).
var islandLevel struct {
	v  atomic.Int32
	at atomic.Int64
}

// SetIslandLevel hands the island the loudness of the audio just heard (RMS of samples in -1..1). Cheap: a number
// in memory, drawn only while the sign bounces (SignHear). Nothing else uses or keeps it.
func SetIslandLevel(rms float64) {
	islandLevel.v.Store(int32(levelOf(rms)*1000 + 0.5))
	islandLevel.at.Store(time.Now().UnixMilli())
}

// levelOf maps an RMS to 0..1: -52 dBFS (a quiet room) is 0, -16 dBFS (speech close by) is 1.
func levelOf(rms float64) float64 {
	if rms <= 0 {
		return 0
	}
	return min(max((20*math.Log10(rms)+52)/36, 0), 1)
}

// islandLevelAt is the level at now: 0 once no audio came for a moment.
func islandLevelAt(now time.Time) float64 {
	if now.UnixMilli()-islandLevel.at.Load() > 300 {
		return 0
	}
	return float64(islandLevel.v.Load()) / 1000
}

// RMS is the loudness of samples (-1..1).
func RMS(samples []float32) float64 {
	if len(samples) == 0 {
		return 0
	}
	var sum float64
	for _, v := range samples {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum / float64(len(samples)))
}
