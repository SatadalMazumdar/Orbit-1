// SPDX-License-Identifier: GPL-3.0-or-later

// Package intent reads a plain sentence as one of the things Orbit can already do: "set a timer for 25 minutes",
// "put the desk to sleep in half an hour", "lock my laptop", "next song", "I'm leaving in 20 minutes", "call mom".
// Quick search (GET /api/intent) and voice commands (for what their fixed phrases don't match) share it. It runs on
// this PC only, instantly: no model, no network.
//
// It never guesses. Every word of a sentence must be understood (polite words aside), a device must be named or
// referred to so that exactly one fits, and what can't be undone (shut down, restart, sign out, hibernate, sleep)
// comes only from its own verb. Anything else is no command (nil), and the caller does what it did before.
package intent

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Kinds of command.
const (
	KindTimer         = "timer"          // Minutes, Label
	KindFocusTimer    = "focus_timer"    // a 25 min focus timer with breaks, 4 rounds
	KindTimerStop     = "timer_stop"     // Label: which one ("" = the one that's running)
	KindFocusOn       = "focus_on"       // focus: a 25 min focus timer, Do Not Disturb on every device
	KindFocusOff      = "focus_off"      //
	KindAction        = "action"         // Action on Device ("" = every phone, for ring / ring_stop), DelaySec later
	KindMedia         = "media"          // Action (MediaPause…) on Device
	KindLeave         = "leave"          // Minutes (0 = now)
	KindLeaveCancel   = "leave_cancel"   //
	KindCall          = "call"           // Contact: a name or a number, as typed
	KindMeetingOn     = "meeting_on"     // start listening to a meeting
	KindMeetingOff    = "meeting_off"    // stop listening to it (a recording is saved)
	KindMeetingAnswer = "meeting_answer" // suggest an answer in the meeting
	KindRecordOn      = "record_on"      // start a recorded meeting
	KindRecordOff     = "record_off"     // end the meeting, so its recording is saved
	KindScene         = "scene"          // Scene: a shortcut's id
)

// Media actions (KindMedia): the caller maps them to the device's own (pause → pause_media or play_pause…).
const (
	MediaPause      = "pause"
	MediaPlay       = "play"
	MediaNext       = "next"
	MediaPrevious   = "previous"
	MediaVolumeUp   = "volume_up"
	MediaVolumeDown = "volume_down"
	MediaMute       = "mute"
	MediaUnmute     = "unmute"
)

// Limits, as the rest of Orbit has them.
const (
	MaxDelay   = 3600 // a delayed action: at most an hour (PROTOCOL 4.1)
	TimerMax   = 600  // minutes (PROTOCOL 25)
	LeaveMax   = 1440 // minutes ahead a leave plan may start
	maxText    = 200  // runes: longer text is no command
	labelMax   = 48   // a timer's name, as the dashboard keeps it
	pomoMinute = 25
)

// Command is what a sentence asks for.
type Command struct {
	Kind     string `json:"kind"`
	Action   string `json:"action,omitempty"`   // KindAction: a device action (lock, sleep, …); KindMedia: Media*
	Device   string `json:"device,omitempty"`   // KindAction, KindMedia: the device's id
	DelaySec int    `json:"delaySec,omitempty"` // KindAction: run it this many seconds from now (1..MaxDelay)
	Minutes  int    `json:"minutes,omitempty"`  // KindTimer 1..TimerMax, KindLeave 0..LeaveMax
	Label    string `json:"label,omitempty"`    // KindTimer, KindTimerStop: the timer's name
	Contact  string `json:"contact,omitempty"`  // KindCall
	Scene    string `json:"scene,omitempty"`    // KindScene
	Text     string `json:"text"`               // for people: "Timer 25 min · tea", "Sleep Desk in 30 min"
}

// Parse reads text as a command; nil when it isn't one (or not clearly).
func Parse(text string, c Ctx) *Command {
	if len([]rune(text)) > maxText {
		return nil
	}
	w0 := polite(words(text))
	if len(w0) == 0 {
		return nil
	}
	if cmd := call(text, w0); cmd != nil {
		return cmd
	}
	s := strings.Join(polite(durations(numbers(w0))), " ")
	for _, f := range []func(string, string, Ctx) *Command{timer, leave, focus, meeting, scene, device} {
		if cmd := f(s, text, c); cmd != nil {
			return cmd
		}
	}
	return nil
}

func re(s string) *regexp.Regexp { return regexp.MustCompile(s) }

// orig is part of the sentence as typed (its casing), found by its lowercase words; part itself when it isn't there
// as such.
func orig(text, part string) string {
	if i := strings.Index(strings.ToLower(text), part); i >= 0 && len(text) == len(strings.ToLower(text)) {
		return text[i : i+len(part)]
	}
	return part
}

// ---- calls -----------------------------------------------------------------------------------------------

var (
	reCall = []*regexp.Regexp{
		re(`^(?:call|dial|phone|ring up|video call|facetime) (.+?)(?: (?:on|from|with|using) (?:my |the )?(?:phone|mobile|cell))?$`),
		re(`^give (.+?) a (?:call|ring)$`),
	}
	reNumber    = re(`^\+?\d[\d ]{2,}$`)
	notContacts = []string{"me", "it", "back", "him", "her", "them", "someone", "somebody", "anyone", "my phone", "the phone", "phone"}
)

func call(text string, w []string) *Command {
	s := strings.Join(w, " ")
	for _, r := range reCall {
		m := r.FindStringSubmatch(s)
		if m == nil {
			continue
		}
		who := strings.TrimPrefix(strings.TrimPrefix(m[1], "my "), "the ")
		ww := strings.Fields(who)
		if who == "" || slices.Contains(notContacts, who) || slices.ContainsFunc(durations(numbers(ww)), func(x string) bool { return strings.HasPrefix(x, "#d") }) {
			return nil
		}
		if !reNumber.MatchString(who) {
			who = orig(text, who)
		}
		return &Command{Kind: KindCall, Contact: who, Text: "Call " + who}
	}
	return nil
}

// ---- timers and focus ------------------------------------------------------------------------------------

var (
	reFocusTimer = []*regexp.Regexp{
		re(`^(?:start |begin |run |set |do |set up )?(?:a |an |the |my |1 )?(?:focus|pomodoro|tomato) (?:timer|round|countdown)$`),
		re(`^(?:start |begin |do )?(?:a |an |1 )?pomodoro$`),
	}
	reTimerStop = re(`^(?:stop|cancel|end|clear|delete|dismiss|kill|turn off|remove) (?:the |my |all |all the |all my )?(?:(.+?) )?(?:timer|timers|countdown|alarm)$`)
	reRemind    = re(`^remind me(?: to (.+?))? (?:in|after) (?:#d(\d+)|(\d+))(?: to (.+))?$`)
	reWakeMe    = re(`^wake me(?: up)? (?:in|after) #d(\d+)$`)
	reAlarm     = re(`^(?:set |start )?(?:an |the |a |1 )?alarm (?:for|in) #d(\d+)(?: (.+))?$`)
	reTimerLead = re(`^(?:set up|start up|put on|give me|can i have|i would like|i want|i need|set|start|make|create|begin|run|get|add)(?: me)? `)
	reTimerArt  = re(`^(?:a|an|the|my|1) `)
	reTimer     = []*regexp.Regexp{
		re(`^(?:(.+?) )?(?:timer|countdown)(?: (?:for|of|in|at|lasting|that lasts))? #d(\d+)(?: (.+))?$`),
		re(`^(?:for )?#d(\d+)(?: long)? (?:(.+?) )?(?:timer|countdown)(?: (.+))?$`),
		re(`^(?:(.+?) )?(?:timer|countdown)(?: (?:for|of))? (\d+(?:\.\d+)?)(?: (.+))?$`),
	}
	// a name never starts with what's done to a timer ("stop the timer in 5 minutes" is no new timer)
	timerVerbs  = []string{"stop", "cancel", "end", "clear", "delete", "dismiss", "kill", "turn", "remove", "pause", "resume", "reset"}
	reLabelLead = re(`^(?:called|named|labelled|labeled|titled|label it|label|with the label|for|to|about|that says) `)
)

func timer(s, text string, c Ctx) *Command {
	for _, r := range reFocusTimer {
		if r.MatchString(s) {
			return &Command{Kind: KindFocusTimer, Text: "Start a focus timer"}
		}
	}
	if m := reTimerStop.FindStringSubmatch(s); m != nil {
		l := label(m[1], text)
		if strings.Contains(m[1], "#d") || l == "" && m[1] != "" {
			return nil
		}
		t := "Stop the timer"
		if l != "" {
			t = "Stop the " + l + " timer"
		}
		return &Command{Kind: KindTimerStop, Label: l, Text: t}
	}
	if m := reRemind.FindStringSubmatch(s); m != nil {
		sec := atoi(m[2])
		if m[3] != "" {
			sec = atoi(m[3]) * 60
		}
		if m[1] != "" && m[4] != "" {
			return nil
		}
		return timerCmd(sec, label(m[1]+m[4], text))
	}
	if m := reWakeMe.FindStringSubmatch(s); m != nil {
		return timerCmd(atoi(m[1]), "Wake up")
	}
	if m := reAlarm.FindStringSubmatch(s); m != nil {
		return timerCmd(atoi(m[1]), label(m[2], text))
	}
	if !strings.Contains(s, "timer") && !strings.Contains(s, "countdown") {
		return nil
	}
	t := reTimerArt.ReplaceAllString(reTimerLead.ReplaceAllString(s, ""), "")
	for i, r := range reTimer {
		m := r.FindStringSubmatch(t)
		if m == nil {
			continue
		}
		var pre, post string
		sec := 0
		switch i {
		case 0:
			pre, sec, post = m[1], atoi(m[2]), m[3]
		case 1:
			sec, pre, post = atoi(m[1]), m[2], m[3]
		case 2:
			f, _ := strconv.ParseFloat(m[2], 64)
			pre, sec, post = m[1], int(f*60+0.5), m[3]
		}
		if strings.Contains(pre+" "+post, "#d") || slices.Contains([]string{"focus", "pomodoro", "tomato"}, pre) ||
			slices.Contains(timerVerbs, strings.SplitN(pre, " ", 2)[0]) {
			return nil
		}
		l := ""
		switch {
		case post != "" && (pre == "" || reLabelLead.MatchString(post)):
			l = label(post, text)
		case pre != "":
			if post != "" {
				return nil
			}
			l = label(pre, text)
		}
		if l == "" && pre+post != "" {
			return nil
		}
		return timerCmd(sec, l)
	}
	return nil
}

// label is a timer's name from its words ("called tea", "for the pasta" → "tea", "pasta"), as typed.
func label(w, text string) string {
	w = strings.TrimSpace(reLabelLead.ReplaceAllString(w, ""))
	w = strings.TrimSpace(reTimerArt.ReplaceAllString(w, ""))
	if w == "" || strings.Contains(w, "#d") {
		return ""
	}
	l := orig(text, w)
	if r := []rune(l); len(r) > labelMax {
		l = strings.TrimSpace(string(r[:labelMax]))
	}
	return l
}

func timerCmd(sec int, l string) *Command {
	if sec < 60 {
		return nil
	}
	m := (sec + 30) / 60
	if m < 1 || m > TimerMax {
		return nil
	}
	t := "Timer " + HumanDelay(m*60)
	if l != "" {
		t += " · " + l
	}
	return &Command{Kind: KindTimer, Minutes: m, Label: l, Text: t}
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

var (
	reFocusOn = []*regexp.Regexp{
		re(`^(?:start|begin|turn on|switch on|enable|enter|go into|activate|start up)? ?(?:the |a |my )?(?:focus|do not disturb|dnd)(?: mode| session| time)?(?: on)?$`),
		re(`^turn (?:the )?(?:focus|do not disturb|dnd)(?: mode)? on$`),
		re(`^(?:i need to|i have to|let me|time to|help me) focus$`),
	}
	reFocusOff = []*regexp.Regexp{
		re(`^(?:stop|end|turn off|switch off|disable|exit|leave|cancel|quit|finish) (?:the |my )?(?:focus|do not disturb|dnd)(?: mode| session| time)?$`),
		re(`^(?:turn )?(?:the )?(?:focus|do not disturb|dnd)(?: mode)? off$`),
	}
)

func focus(s, _ string, _ Ctx) *Command {
	for _, r := range reFocusOn {
		if r.MatchString(s) {
			return &Command{Kind: KindFocusOn, Text: "Start focus"}
		}
	}
	for _, r := range reFocusOff {
		if r.MatchString(s) {
			return &Command{Kind: KindFocusOff, Text: "End focus"}
		}
	}
	return nil
}

// ---- leaving ----------------------------------------------------------------------------------------------

var (
	reLeave = re(`^(?:i am |we are |i will be |i am about to |i am going to )?(?:leaving|heading out|head out|going out|off|leave)` +
		`(?: (?:home|the house|the office|work|for work|now))?(?: (?:in|after) (?:#d(\d+)|(\d+))| #d(\d+)| (\d+))?$`)
	reLeaveCancel = []*regexp.Regexp{
		re(`^(?:cancel|stop|forget|drop|end) (?:the |my )?(?:leaving|leave|leave prep|leave checklist|leaving checklist|trip)$`),
		re(`^(?:i am |we are )?not leaving(?: anymore| after all)?$`),
	}
)

func leave(s, _ string, _ Ctx) *Command {
	for _, r := range reLeaveCancel {
		if r.MatchString(s) {
			return &Command{Kind: KindLeaveCancel, Text: "Cancel leaving"}
		}
	}
	m := reLeave.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	min := 0
	switch {
	case m[1] != "":
		min = (atoi(m[1]) + 30) / 60
	case m[2] != "":
		min = atoi(m[2])
	case m[3] != "":
		min = (atoi(m[3]) + 30) / 60
	case m[4] != "":
		min = atoi(m[4])
	}
	if min > LeaveMax {
		return nil
	}
	t := "I’m leaving now"
	if min > 0 {
		t = "I’m leaving in " + HumanDelay(min*60)
	}
	return &Command{Kind: KindLeave, Minutes: min, Text: t}
}

// ---- meetings ----------------------------------------------------------------------------------------------

var meetingPats = []struct {
	kind, text string
	re         *regexp.Regexp
}{
	{KindMeetingOn, "Start listening to this meeting", re(`^(?:start |begin )?(?:listening|listen)(?: in)? (?:to|on) (?:this|the|my|our|a) (?:meeting|call)$`)},
	{KindMeetingOn, "Start listening to this meeting", re(`^(?:start|begin|follow) (?:listening to )?(?:this |the |a |my |our )?meeting(?: mode)?$`)},
	{KindMeetingOn, "Start listening to this meeting", re(`^(?:(?:turn|switch) on meeting mode|meeting mode on)$`)},
	{KindMeetingOff, "Stop listening to the meeting", re(`^(?:stop|end|quit|finish) (?:listening|following)(?: (?:to|on) (?:this|the|my|our) (?:meeting|call))?$`)},
	{KindMeetingOff, "Stop listening to the meeting", re(`^(?:stop|end|finish|leave) (?:the |this |my )?meeting(?: mode)?$`)},
	{KindMeetingOff, "Stop listening to the meeting", re(`^(?:(?:turn|switch) off meeting mode|meeting mode off)$`)},
	{KindMeetingAnswer, "Answer that", re(`^(?:answer (?:that|this)|what should i say|what do i say|help me answer(?: that| this)?|suggest an answer)$`)},
	{KindRecordOn, "Start recording a meeting", re(`^(?:start recording|record)(?: (?:this|the|my|our|a) (?:meeting|call))$|^start recording$`)},
	{KindRecordOff, "End the meeting and save the recording", re(`^(?:stop|end|finish) (?:the )?recording(?: (?:of )?(?:this|the|my|our) (?:meeting|call))?$`)},
}

func meeting(s, _ string, _ Ctx) *Command {
	for _, p := range meetingPats {
		if p.re.MatchString(s) {
			return &Command{Kind: p.kind, Text: p.text}
		}
	}
	return nil
}

// ---- shortcuts ---------------------------------------------------------------------------------------------

var reScene = re(`^(?:(?:run|start|play|do|activate|launch|trigger|begin|turn on|switch on) )?(?:the |my )?(.+?)(?: (?:shortcut|scene|routine))?$`)

func scene(s, _ string, c Ctx) *Command {
	m := reScene.FindStringSubmatch(s)
	var hit []Scene
	for _, sc := range c.Scenes {
		n := strings.Join(durations(numbers(words(sc.Name))), " ")
		if n != "" && (n == s || m != nil && n == m[1]) {
			hit = append(hit, sc)
		}
	}
	if len(hit) != 1 {
		return nil
	}
	return &Command{Kind: KindScene, Scene: hit[0].ID, Text: "Run " + hit[0].Name}
}

// ---- devices -----------------------------------------------------------------------------------------------

// actionPat is a way of saying a device action; d is the device's words in it, need: the device must be said.
type actionPat struct {
	act  string
	need bool
	re   *regexp.Regexp
}

// Device actions, in the order they're tried (the screen before shutting down: "turn off the screen").
var actionPats = []actionPat{
	{"screen_off", false, re(`^(?:turn|switch|shut) off (?:the )?(?:screen|display|monitor)s?(?: (?:on|of) (?P<d>.+))?$`)},
	{"screen_off", false, re(`^(?:turn|switch) (?:the )?(?:screen|display|monitor)s? off(?: (?:on|of) (?P<d>.+))?$`)},
	{"screen_off", false, re(`^(?:screen|display|monitor)s? off(?: (?:on )?(?P<d>.+))?$`)},
	{"screen_off", true, re(`^(?:turn|switch) off (?P<d>.+?) (?:screen|display|monitor)$`)},
	{"screen_off", true, re(`^(?:turn|switch) (?P<d>.+?) (?:screen|display|monitor) off$`)},
	{"lock", false, re(`^lock (?:the |my )?screen$`)},
	{"lock", false, re(`^lock(?: up)?(?: (?P<d>.+?))?(?: up)?$`)},
	{"sleep", true, re(`^(?:put|send|make) (?P<d>.+?) (?:to|into|in) (?:sleep|standby)(?: mode)?$`)},
	{"sleep", true, re(`^(?:put|send) to sleep (?P<d>.+)$`)},
	{"sleep", false, re(`^(?:sleep|suspend|standby)(?: (?P<d>.+))?$`)},
	{"sleep", false, re(`^go to sleep$`)},
	{"hibernate", false, re(`^hibernate(?: (?P<d>.+))?$`)},
	{"hibernate", true, re(`^put (?P<d>.+?) (?:in|into|to) hibernation$`)},
	{"shutdown", false, re(`^(?:shut down|shutdown|power off|power down)(?: (?P<d>.+))?$`)},
	{"shutdown", true, re(`^(?:shut|power) (?P<d>.+?) (?:down|off)$`)},
	{"shutdown", true, re(`^(?:turn|switch) off (?P<d>.+)$`)},
	{"shutdown", true, re(`^(?:turn|switch) (?P<d>.+?) off$`)},
	{"restart", false, re(`^(?:restart|reboot)(?: (?P<d>.+))?$`)},
	{"logoff", false, re(`^(?:log off|logoff|log out|logout|sign out|signout|sign off)(?: (?:of |from )?(?P<d>.+))?$`)},
	{"logoff", true, re(`^(?:log|sign) (?P<d>.+?) (?:off|out)$`)},
	{"keep_awake_on", true, re(`^keep (?P<d>.+?) awake$`)},
	{"keep_awake_on", false, re(`^(?:keep|stay) awake(?: (?:on )?(?P<d>.+))?$`)},
	{"keep_awake_on", true, re(`^(?:do not|never) let (?P<d>.+?) (?:go to )?sleep$`)},
	{"keep_awake_on", false, re(`^(?:turn on|start) keep awake(?: on (?P<d>.+))?$`)},
	{"keep_awake_off", true, re(`^(?:let|allow) (?P<d>.+?) (?:to )?(?:go to )?sleep$`)},
	{"keep_awake_off", false, re(`^allow sleep(?: (?:on )?(?P<d>.+))?$`)},
	{"keep_awake_off", true, re(`^stop keeping (?P<d>.+?) awake$`)},
	{"keep_awake_off", false, re(`^(?:turn off|stop) keep awake(?: on (?P<d>.+))?$`)},
	{"wake", true, re(`^(?:wake up|wake|boot up|boot|turn on|switch on|power on|power up|start up)(?: (?P<d>.+?))?(?: up)?$`)},
	{"ring_stop", false, re(`^stop (?:the )?ringing(?: (?:on )?(?P<d>.+))?$`)},
	{"ring_stop", true, re(`^stop ring (?P<d>.+)$`)},
	{"ring_stop", true, re(`^(?:stop|silence) (?P<d>.+?) (?:from )?ringing$`)},
	{"ring_stop", true, re(`^make (?P<d>.+?) stop ringing$`)},
	{"ring", true, re(`^(?:ring|find|locate|beep|ping)(?: (?P<d>.+))?$`)},
	{"ring", true, re(`^where is (?P<d>.+)$`)},
	{"ring", true, re(`^make (?P<d>.+?) (?:ring|beep)$`)},
	{"ring", true, re(`^(?:i can not|i cannot|i cant|can not|cannot) find (?P<d>.+)$`)},
	{"ring", true, re(`^help me find (?P<d>.+)$`)},
	{"screenshot", true, re(`^(?:take |grab |get |capture )?(?:a )?(?:screenshot|screen shot|screen capture)(?: (?:of|on|from) (?P<d>.+))?$`)},
	{"screenshot", true, re(`^screenshot (?P<d>.+)$`)},
	{"send_clip", true, re(`^(?:send|share|copy|push) (?:my |the )?(?:clipboard|clip)(?: to| with) (?P<d>.+)$`)},
}

// Delayable actions take a delay (PROTOCOL 4.1).
var delayable = map[string]bool{"shutdown": true, "restart": true, "logoff": true, "hibernate": true, "sleep": true, "lock": true}

// actText is how an action reads before the device's name.
var actText = map[string]string{"lock": "Lock", "sleep": "Sleep", "shutdown": "Shut down", "restart": "Restart",
	"logoff": "Sign out", "hibernate": "Hibernate", "screen_off": "Screen off", "wake": "Wake",
	"keep_awake_on": "Keep awake", "keep_awake_off": "Allow sleep", "ring": "Ring", "ring_stop": "Stop ringing",
	"screenshot": "Screenshot", "send_clip": "Send clipboard to"}

var mediaPats = []actionPat{
	{MediaVolumeUp, false, re(`^(?:volume up|louder|(?:a bit |a little )?louder|turn (?:it |the volume |the sound |the music |that )?up|turn up(?: the)?(?: volume| sound| music)?|(?:raise|increase|boost) (?:the )?(?:volume|sound)|make it louder)(?: (?:on|of) (?P<d>.+))?$`)},
	{MediaVolumeDown, false, re(`^(?:volume down|quieter|softer|(?:a bit |a little )?quieter|turn (?:it |the volume |the sound |the music |that )?down|turn down(?: the)?(?: volume| sound| music)?|(?:lower|decrease|reduce) (?:the )?(?:volume|sound)|make it quieter)(?: (?:on|of) (?P<d>.+))?$`)},
	{MediaUnmute, false, re(`^unmute(?: (?:the )?(?:sound|audio|volume))?(?: (?:on )?(?P<d>.+?))?$`)},
	{MediaUnmute, false, re(`^(?:sound on|turn (?:the )?sound (?:back )?on|turn on (?:the )?sound)(?: on (?P<d>.+))?$`)},
	{MediaMute, false, re(`^mute(?: (?:the )?(?:sound|audio|volume))?(?: (?:on )?(?P<d>.+?))?$`)},
	{MediaMute, false, re(`^(?:sound off|turn (?:the )?sound off|turn off (?:the )?sound)(?: on (?P<d>.+))?$`)},
	{MediaNext, false, re(`^(?:next|skip)(?: (?:the |this )?(?:song|track|video|one|it|this))?(?: on (?P<d>.+))?$`)},
	{MediaNext, false, re(`^(?:play |go to )?(?:the )?next (?:song|track|video)(?: on (?P<d>.+))?$`)},
	{MediaPrevious, false, re(`^(?:previous|go back|back)(?: (?:song|track|video))?(?: on (?P<d>.+))?$`)},
	{MediaPrevious, false, re(`^(?:play |go to )?(?:the )?(?:previous|last) (?:song|track|video)(?: again)?(?: on (?P<d>.+))?$`)},
	{MediaPause, false, re(`^(?:pause|stop|halt)(?: (?:the |my |this )?(?:music|song|track|video|media|playback|audio|it|podcast|movie))?(?: on (?P<d>.+))?$`)},
	{MediaPause, true, re(`^pause (?P<d>.+)$`)},
	{MediaPlay, false, re(`^(?:play|resume|continue|unpause)(?: (?:the |my )?(?:music|song|track|video|media|playback|audio|it|podcast|movie))?(?: on (?P<d>.+))?$`)},
	{MediaPlay, false, re(`^start (?:the |my )?(?:music|playback)(?: on (?P<d>.+))?$`)},
	{MediaPlay, true, re(`^resume (?P<d>.+)$`)},
}

var mediaText = map[string]string{MediaPause: "Pause music", MediaPlay: "Play music", MediaNext: "Next track",
	MediaPrevious: "Previous track", MediaVolumeUp: "Volume up", MediaVolumeDown: "Volume down", MediaMute: "Mute",
	MediaUnmute: "Unmute"}

var (
	reDelayEnd   = re(`^(.+?) (?:in|after) (?:#d(\d+)|(\d+(?:\.\d+)?))(?: from now| time)?$`)
	reDelayNow   = re(`^(.+?) #d(\d+) from now$`)
	reDelayStart = re(`^(?:in|after) #d(\d+) (?:then |and )?(.+)$`)
)

// splitDelay takes a delay off a sentence: "sleep desk in 30" → "sleep desk", 1800 (a bare number is minutes).
func splitDelay(s string) (string, int, bool) {
	if m := reDelayEnd.FindStringSubmatch(s); m != nil {
		if m[2] != "" {
			return m[1], atoi(m[2]), true
		}
		f, err := strconv.ParseFloat(m[3], 64)
		if err != nil {
			return s, 0, false
		}
		return m[1], int(f*60 + 0.5), true
	}
	if m := reDelayNow.FindStringSubmatch(s); m != nil {
		return m[1], atoi(m[2]), true
	}
	if m := reDelayStart.FindStringSubmatch(s); m != nil {
		return m[2], atoi(m[1]), true
	}
	return s, 0, false
}

func device(s, _ string, c Ctx) *Command {
	core, delay, delayed := splitDelay(s)
	if delayed && (delay < 1 || delay > MaxDelay) {
		return nil
	}
	for _, p := range actionPats {
		m := p.re.FindStringSubmatch(core)
		if m == nil {
			continue
		}
		if cmd := c.action(p, devWords(p.re, m), delay); cmd != nil {
			return cmd
		}
	}
	if delayed {
		return nil
	}
	for _, p := range mediaPats {
		m := p.re.FindStringSubmatch(core)
		if m == nil {
			continue
		}
		if cmd := c.media(p, devWords(p.re, m)); cmd != nil {
			return cmd
		}
	}
	return nil
}

func devWords(r *regexp.Regexp, m []string) []string {
	if i := r.SubexpIndex("d"); i > 0 && i < len(m) {
		return strings.Fields(m[i])
	}
	return nil
}

// action is a device action for the device dw says (none said: this PC, unless the action needs one).
func (c Ctx) action(p actionPat, dw []string, delay int) *Command {
	if delay > 0 && !delayable[p.act] {
		return nil
	}
	devs, said := c.pick(dw)
	if !said {
		if p.need {
			return nil
		}
		if p.act == "ring_stop" { // "stop ringing": every phone that rings
			return &Command{Kind: KindAction, Action: p.act, Text: "Stop ringing"}
		}
		self, ok := c.self()
		if !ok {
			return nil
		}
		devs = []Device{self}
	}
	if len(devs) > 1 && (p.act == "ring" || p.act == "ring_stop") {
		devs = slices.DeleteFunc(devs, func(d Device) bool { return !d.can(p.act) })
		if len(devs) > 1 {
			t := "Ring your phones"
			if p.act == "ring_stop" {
				t = "Stop ringing"
			}
			return &Command{Kind: KindAction, Action: p.act, Text: t}
		}
	}
	if len(devs) != 1 || !devs[0].can(p.act) {
		return nil
	}
	d := devs[0]
	t := actText[p.act] + " " + nameOf(d)
	if delay > 0 {
		t += " in " + HumanDelay(delay)
	}
	return &Command{Kind: KindAction, Action: p.act, Device: d.ID, DelaySec: delay, Text: t}
}

// media is a media action for the device dw says (none said: this PC).
func (c Ctx) media(p actionPat, dw []string) *Command {
	devs, said := c.pick(dw)
	if !said {
		if p.need {
			return nil
		}
		self, ok := c.self()
		if !ok {
			return nil
		}
		devs = []Device{self}
	}
	if len(devs) != 1 {
		return nil
	}
	d := devs[0]
	t := mediaText[p.act]
	if !d.Self {
		t += " on " + nameOf(d)
	}
	return &Command{Kind: KindMedia, Action: p.act, Device: d.ID, Text: t}
}

func nameOf(d Device) string {
	if d.Name == "" {
		return "this PC"
	}
	return d.Name
}
