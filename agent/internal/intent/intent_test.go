// SPDX-License-Identifier: GPL-3.0-or-later

package intent

import (
	"fmt"
	"strconv"
	"testing"
)

var pcActs = []string{"shutdown", "restart", "sleep", "hibernate", "lock", "logoff", "screen_off", "mute", "volume_down",
	"volume_up", "play_pause", "next", "previous", "pause_media", "ring", "ring_stop", "keep_awake_on", "keep_awake_off",
	"mute_on", "mute_off", "wake"}

// home: this PC "Desk", a laptop, another PC, one phone, a tablet; two shortcuts.
var home = Ctx{
	Devices: []Device{
		{ID: "desk", Name: "Desk", Kind: "pc", Self: true, Actions: pcActs},
		{ID: "lap", Name: "Sam’s Laptop", Kind: "laptop", Actions: pcActs},
		{ID: "living", Name: "Living Room PC", Kind: "pc", Actions: pcActs},
		{ID: "pix", Name: "Pixel 8", Kind: "phone", Actions: []string{"ring", "play_pause", "next", "previous"}},
		{ID: "tab", Name: "Kitchen tablet", Kind: "tablet", Actions: []string{"ring"}},
	},
	Scenes: []Scene{{ID: "s1", Name: "Movie night"}, {ID: "s2", Name: "Work 2"}},
}

// two phones, this PC a laptop.
var twoPhones = Ctx{
	Devices: []Device{
		{ID: "me", Name: "Studio", Kind: "laptop", Self: true, Actions: pcActs},
		{ID: "p1", Name: "Pixel", Kind: "phone", Actions: []string{"ring"}},
		{ID: "p2", Name: "Work phone", Kind: "phone", Actions: []string{"ring"}},
		{ID: "pc2", Name: "Office PC", Kind: "pc", Actions: pcActs},
		{ID: "pc3", Name: "Office laptop", Kind: "laptop", Actions: pcActs},
	},
}

// show is a command in the tests' short form.
func show(c *Command) string {
	if c == nil {
		return "-"
	}
	switch c.Kind {
	case KindTimer:
		return "timer|" + strconv.Itoa(c.Minutes) + "|" + c.Label
	case KindTimerStop:
		return "timer_stop|" + c.Label
	case KindAction:
		return fmt.Sprintf("action|%s|%s|%d", c.Action, c.Device, c.DelaySec)
	case KindMedia:
		return "media|" + c.Action + "|" + c.Device
	case KindLeave:
		return "leave|" + strconv.Itoa(c.Minutes)
	case KindCall:
		return "call|" + c.Contact
	case KindScene:
		return "scene|" + c.Scene
	}
	return c.Kind
}

// corpus is sentence → what it means, in the home context.
var corpus = []struct{ in, want string }{
	// timers
	{"set a timer for 25 minutes", "timer|25|"},
	{"Set a timer for 25 minutes.", "timer|25|"},
	{"set timer 25 min", "timer|25|"},
	{"timer 25 tea", "timer|25|tea"},
	{"timer 25", "timer|25|"},
	{"timer 1.5h", "timer|90|"},
	{"timer 2h", "timer|120|"},
	{"timer 90 seconds", "timer|2|"},
	{"timer for an hour and a half called tea", "timer|90|tea"},
	{"timer for an hour and a half called Tea", "timer|90|Tea"},
	{"set a timer for twenty five minutes", "timer|25|"},
	{"set a timer for twenty-five minutes", "timer|25|"},
	{"set a timer for a minute", "timer|1|"},
	{"set a timer for an hour", "timer|60|"},
	{"set a timer for half an hour", "timer|30|"},
	{"set a timer for a quarter of an hour", "timer|15|"},
	{"set a timer for quarter of an hour", "timer|15|"},
	{"set a timer for three quarters of an hour", "timer|45|"},
	{"set a timer for 1 hour and 30 minutes", "timer|90|"},
	{"set a timer for 1 hour 15 minutes", "timer|75|"},
	{"set a timer for two and a half hours", "timer|150|"},
	{"set a timer for 2 and a half minutes", "timer|3|"},
	{"set a timer for a couple of minutes", "timer|2|"},
	{"set a timer for 1h30", "timer|90|"},
	{"set a timer for 1h30m", "timer|90|"},
	{"set a timer for 90 minutes", "timer|90|"},
	{"set a timer for 600 minutes", "timer|600|"},
	{"set a timer for 10 hours", "timer|600|"},
	{"set a timer for five", "timer|5|"},
	{"set me a timer for 5 minutes", "timer|5|"},
	{"start a 25 minute timer", "timer|25|"},
	{"25 minute timer", "timer|25|"},
	{"a 5 minute tea timer", "timer|5|tea"},
	{"tea timer for 5 minutes", "timer|5|tea"},
	{"set a 10 minute timer for the pasta", "timer|10|pasta"},
	{"set a timer for 10 minutes for the pasta", "timer|10|pasta"},
	{"set a timer for 10 minutes called pasta", "timer|10|pasta"},
	{"set a timer for 10 minutes named laundry", "timer|10|laundry"},
	{"set a timer for 10 minutes labelled laundry", "timer|10|laundry"},
	{"timer for 3 minutes eggs", "timer|3|eggs"},
	{"countdown 5 minutes", "timer|5|"},
	{"start a countdown for 10 minutes", "timer|10|"},
	{"Hey Orbit, set a timer for 25 minutes please", "timer|25|"},
	{"Orbit, could you please set a timer for 25 minutes for me", "timer|25|"},
	{"can you set a timer for 25 minutes", "timer|25|"},
	{"can you set a timer for 25 minutes thanks", "timer|25|"},
	{"i need a timer for 15 minutes", "timer|15|"},
	{"give me a timer for 15 minutes", "timer|15|"},
	{"timer 25m", "timer|25|"},
	{"timer 25mins", "timer|25|"},
	{"set a timer for 25 mins", "timer|25|"},
	{"set a timer for 2 hrs", "timer|120|"},
	{"remind me in 10 minutes", "timer|10|"},
	{"remind me in 10", "timer|10|"},
	{"remind me in ten minutes to check the oven", "timer|10|check the oven"},
	{"remind me to check the oven in 10 minutes", "timer|10|check the oven"},
	{"remind me to call mom in an hour", "timer|60|call mom"},
	{"remind me after half an hour", "timer|30|"},
	{"wake me up in 20 minutes", "timer|20|Wake up"},
	{"wake me in 20 minutes", "timer|20|Wake up"},
	{"set an alarm for 10 minutes", "timer|10|"},
	{"alarm in 45 minutes", "timer|45|"},
	{"start a focus timer", "focus_timer"},
	{"focus timer", "focus_timer"},
	{"start a pomodoro", "focus_timer"},
	{"pomodoro", "focus_timer"},
	{"stop the timer", "timer_stop|"},
	{"cancel the timer", "timer_stop|"},
	{"cancel the tea timer", "timer_stop|tea"},
	{"stop the focus timer", "timer_stop|focus"},
	{"stop all timers", "timer_stop|"},
	{"turn off the alarm", "timer_stop|"},
	// focus
	{"focus", "focus_on"},
	{"start focus", "focus_on"},
	{"focus mode", "focus_on"},
	{"focus on", "focus_on"},
	{"turn on focus mode", "focus_on"},
	{"turn on do not disturb", "focus_on"},
	{"do not disturb", "focus_on"},
	{"start a focus session", "focus_on"},
	{"I need to focus", "focus_on"},
	{"let me focus", "focus_on"},
	{"stop focus", "focus_off"},
	{"end focus", "focus_off"},
	{"focus off", "focus_off"},
	{"turn off focus", "focus_off"},
	{"turn focus off", "focus_off"},
	{"turn off do not disturb", "focus_off"},
	{"exit focus mode", "focus_off"},
	{"end the focus session", "focus_off"},
	// leaving
	{"I'm leaving in 20 minutes", "leave|20"},
	{"I’m leaving in 20 minutes", "leave|20"},
	{"im leaving in 20", "leave|20"},
	{"i am leaving", "leave|0"},
	{"I'm leaving now", "leave|0"},
	{"leaving", "leave|0"},
	{"leaving in 30", "leave|30"},
	{"leave in 1h", "leave|60"},
	{"heading out in an hour", "leave|60"},
	{"heading out 15", "leave|15"},
	{"I'm heading out", "leave|0"},
	{"i am off", "leave|0"},
	{"i am leaving the house in half an hour", "leave|30"},
	{"we are leaving in 2 hours", "leave|120"},
	{"i will be leaving in 10 minutes", "leave|10"},
	{"i am about to leave", "leave|0"},
	{"cancel leaving", "leave_cancel"},
	{"I'm not leaving", "leave_cancel"},
	{"i am not leaving after all", "leave_cancel"},
	{"stop the leave checklist", "leave_cancel"},
	// calls
	{"call mom", "call|mom"},
	{"Call Mom", "call|Mom"},
	{"call my mom", "call|mom"},
	{"can you call mom please", "call|mom"},
	{"dial +44 20 7946 0958", "call|+44 20 7946 0958"},
	{"call 555 0100", "call|555 0100"},
	{"phone dad", "call|dad"},
	{"give Sam a call", "call|Sam"},
	{"call Sam on my phone", "call|Sam"},
	{"video call Priya", "call|Priya"},
	// meetings
	{"start listening to this meeting", "meeting_on"},
	{"listen to this meeting", "meeting_on"},
	{"listen to the call", "meeting_on"},
	{"start the meeting", "meeting_on"},
	{"start meeting", "meeting_on"},
	{"meeting mode on", "meeting_on"},
	{"follow this meeting", "meeting_on"},
	{"stop listening", "meeting_off"},
	{"stop listening to the meeting", "meeting_off"},
	{"end the meeting", "meeting_off"},
	{"stop meeting", "meeting_off"},
	{"meeting mode off", "meeting_off"},
	{"answer that", "meeting_answer"},
	{"what should I say", "meeting_answer"},
	{"help me answer", "meeting_answer"},
	{"start recording", "record_on"},
	{"record this meeting", "record_on"},
	{"record the call", "record_on"},
	{"stop recording", "record_off"},
	{"stop recording the meeting", "record_off"},
	{"end the recording", "record_off"},
	// shortcuts
	{"movie night", "scene|s1"},
	{"run movie night", "scene|s1"},
	{"start the movie night shortcut", "scene|s1"},
	{"run work two", "scene|s2"},
	// locking, sleeping, power
	{"lock", "action|lock|desk|0"},
	{"lock my laptop", "action|lock|lap|0"},
	{"lock the laptop", "action|lock|lap|0"},
	{"lock laptop", "action|lock|lap|0"},
	{"lock Sam's laptop", "action|lock|lap|0"},
	{"lock sam laptop", "action|lock|lap|0"},
	{"lock the PC", "action|lock|desk|0"},
	{"lock the computer", "action|lock|desk|0"},
	{"lock this computer", "action|lock|desk|0"},
	{"lock my screen", "action|lock|desk|0"},
	{"lock the screen", "action|lock|desk|0"},
	{"lock the desk", "action|lock|desk|0"},
	{"lock desk", "action|lock|desk|0"},
	{"lock up the desk", "action|lock|desk|0"},
	{"lock the living room pc", "action|lock|living|0"},
	{"lock living room", "action|lock|living|0"},
	{"lock the living room computer", "action|lock|living|0"},
	{"lock the laptop in 10 minutes", "action|lock|lap|600"},
	{"lock in 5", "action|lock|desk|300"},
	{"in 10 minutes lock the laptop", "action|lock|lap|600"},
	{"lock the laptop 10 minutes from now", "action|lock|lap|600"},
	{"put the desk to sleep in half an hour", "action|sleep|desk|1800"},
	{"put the laptop to sleep", "action|sleep|lap|0"},
	{"put my laptop to sleep in 15 minutes", "action|sleep|lap|900"},
	{"send the living room pc to sleep", "action|sleep|living|0"},
	{"sleep desk in 30", "action|sleep|desk|1800"},
	{"sleep desk in 30 min", "action|sleep|desk|1800"},
	{"sleep the laptop", "action|sleep|lap|0"},
	{"sleep", "action|sleep|desk|0"},
	{"go to sleep", "action|sleep|desk|0"},
	{"sleep in an hour", "action|sleep|desk|3600"},
	{"sleep in 1.5", "action|sleep|desk|90"},
	{"suspend the laptop", "action|sleep|lap|0"},
	{"hibernate the laptop", "action|hibernate|lap|0"},
	{"put the laptop into hibernation", "action|hibernate|lap|0"},
	{"shut down in 1h", "action|shutdown|desk|3600"},
	{"shutdown in 1 hour", "action|shutdown|desk|3600"},
	{"shut down", "action|shutdown|desk|0"},
	{"shut down the laptop", "action|shutdown|lap|0"},
	{"shut the laptop down", "action|shutdown|lap|0"},
	{"shutdown pc in 30", "action|shutdown|desk|1800"},
	{"turn off the laptop", "action|shutdown|lap|0"},
	{"turn the living room pc off", "action|shutdown|living|0"},
	{"power off the laptop in 20 minutes", "action|shutdown|lap|1200"},
	{"restart", "action|restart|desk|0"},
	{"restart the laptop", "action|restart|lap|0"},
	{"reboot the living room pc in 5 minutes", "action|restart|living|300"},
	{"log off", "action|logoff|desk|0"},
	{"sign out of the laptop", "action|logoff|lap|0"},
	{"log the laptop out", "action|logoff|lap|0"},
	{"turn the screen off", "action|screen_off|desk|0"},
	{"turn off the screen", "action|screen_off|desk|0"},
	{"turn off the display", "action|screen_off|desk|0"},
	{"screen off", "action|screen_off|desk|0"},
	{"turn off the screen on the laptop", "action|screen_off|lap|0"},
	{"turn off the laptop screen", "action|screen_off|lap|0"},
	{"turn off the laptop's screen", "action|screen_off|lap|0"},
	{"wake the living room pc", "action|wake|living|0"},
	{"wake up the laptop", "action|wake|lap|0"},
	{"wake the laptop up", "action|wake|lap|0"},
	{"turn on the living room pc", "action|wake|living|0"},
	{"keep the laptop awake", "action|keep_awake_on|lap|0"},
	{"keep awake", "action|keep_awake_on|desk|0"},
	{"stay awake", "action|keep_awake_on|desk|0"},
	{"don't let the laptop sleep", "action|keep_awake_on|lap|0"},
	{"let the laptop sleep", "action|keep_awake_off|lap|0"},
	{"allow sleep", "action|keep_awake_off|desk|0"},
	{"stop keeping the laptop awake", "action|keep_awake_off|lap|0"},
	// phones
	{"ring my phone", "action|ring|pix|0"},
	{"find my phone", "action|ring|pix|0"},
	{"where's my phone", "action|ring|pix|0"},
	{"where is my phone", "action|ring|pix|0"},
	{"ring the pixel", "action|ring|pix|0"},
	{"ring pixel 8", "action|ring|pix|0"},
	{"find my pixel", "action|ring|pix|0"},
	{"find the tablet", "action|ring|tab|0"},
	{"ring the kitchen tablet", "action|ring|tab|0"},
	{"I can't find my phone", "action|ring|pix|0"},
	{"make my phone ring", "action|ring|pix|0"},
	{"stop ringing", "action|ring_stop||0"},
	{"stop ringing my phone", "action|ring_stop|pix|0"},
	{"stop the ringing", "action|ring_stop||0"},
	{"stop my phone ringing", "action|ring_stop|pix|0"},
	{"take a screenshot of the laptop", "action|screenshot|lap|0"},
	{"screenshot the living room pc", "action|screenshot|living|0"},
	{"send my clipboard to my phone", "action|send_clip|pix|0"},
	{"send clipboard to the laptop", "action|send_clip|lap|0"},
	// media, volume
	{"pause the music", "media|pause|desk"},
	{"pause", "media|pause|desk"},
	{"stop", "media|pause|desk"},
	{"stop the music", "media|pause|desk"},
	{"pause music on the laptop", "media|pause|lap"},
	{"pause the laptop", "media|pause|lap"},
	{"play", "media|play|desk"},
	{"resume", "media|play|desk"},
	{"play music", "media|play|desk"},
	{"continue", "media|play|desk"},
	{"play music on my phone", "media|play|pix"},
	{"resume the video", "media|play|desk"},
	{"next song", "media|next|desk"},
	{"next", "media|next|desk"},
	{"skip", "media|next|desk"},
	{"skip this song", "media|next|desk"},
	{"play the next track", "media|next|desk"},
	{"next song on my phone", "media|next|pix"},
	{"previous song", "media|previous|desk"},
	{"previous track", "media|previous|desk"},
	{"go back", "media|previous|desk"},
	{"last song", "media|previous|desk"},
	{"play the previous song", "media|previous|desk"},
	{"turn it up", "media|volume_up|desk"},
	{"turn up the volume", "media|volume_up|desk"},
	{"turn the volume up", "media|volume_up|desk"},
	{"louder", "media|volume_up|desk"},
	{"volume up", "media|volume_up|desk"},
	{"volume up on the laptop", "media|volume_up|lap"},
	{"make it louder", "media|volume_up|desk"},
	{"turn it down", "media|volume_down|desk"},
	{"quieter", "media|volume_down|desk"},
	{"lower the volume", "media|volume_down|desk"},
	{"volume down", "media|volume_down|desk"},
	{"mute", "media|mute|desk"},
	{"mute the laptop", "media|mute|lap"},
	{"mute the sound", "media|mute|desk"},
	{"turn off the sound", "media|mute|desk"},
	{"sound off", "media|mute|desk"},
	{"unmute", "media|unmute|desk"},
	{"unmute the laptop", "media|unmute|lap"},
	{"sound on", "media|unmute|desk"},
	{"turn the sound back on", "media|unmute|desk"},
	{"turn on the sound", "media|unmute|desk"},
	// politeness and wake words
	{"hey orbit lock my laptop", "action|lock|lap|0"},
	{"Orbit, lock the PC, please.", "action|lock|desk|0"},
	{"okay orbit next song", "media|next|desk"},
	{"could you lock the laptop", "action|lock|lap|0"},
	{"would you mind locking", "-"},
	{"please mute", "media|mute|desk"},
	{"just lock it", "-"},
	{"go ahead and lock the laptop", "action|lock|lap|0"},
	{"lock the laptop now", "action|lock|lap|0"},
}

// negatives: nothing clear enough to run.
var negatives = []string{
	"", "   ", "?!", "orbit", "hey orbit", "please", "thanks",
	"what's the weather", "how are you", "tell me a joke", "what time is it", "open spotify", "open notes",
	"set a timer", "timer", "timer for a few minutes", "set a timer for 30 seconds", "set a timer for 11 hours",
	"set a timer for 601 minutes", "timer 0", "alarm for 7", "set an alarm for 7am", "set a timer for tomorrow",
	"remind me", "remind me later", "remind me tomorrow to call mom",
	"turn off", "turn on", "turn it off", "turn off the lights", "turn on the lights", "turn off the tv",
	"lock the toaster", "lock it", "lock my phone", "sleep my phone", "shut down my phone",
	"shut down in 2 hours", "sleep in 90 minutes", "lock in 0 minutes", "lock the laptop in 61 minutes",
	"mute in 10 minutes", "next song in 5 minutes", "ring my phone in 5 minutes", "screen off in 10 minutes",
	"shut down the laptop and the desk", "lock everything", "sleep everything",
	"wake", "wake up", "ring", "find", "find my keys", "where is my wallet", "ring mom",
	"call", "call me", "call it", "call mom in 10 minutes", "give it a call",
	"leaving tomorrow", "i am leaving for 2 days", "leaving in 25 hours",
	"start", "stop the car", "pause orbit", "play despacito", "play the beatles on spotify", "skip lunch",
	"focus for 50 minutes", "start a focus timer for 50 minutes", "pomodoro timer for 45 minutes",
	"the satellite is in orbit now", "I lock my door every night", "my laptop is slow",
	"sleep is important", "shutdown is scheduled", "restart the router",
	"put the kids to sleep", "keep the dog awake", "lock the front door", "send my clipboard",
	"take a screenshot", "screenshot", "turn the volume to 50", "set volume to 50", "volume 50",
	"run the dishwasher", "run movie", "movie", "work",
	"pause the desk and the laptop", "lock the desk and the laptop",
	"start listening", "record", "recording", "meeting",
	"sleep well", "sleep tight", "sleep too", "stop the timer in 5 minutes", "pause the timer for 5 minutes",
	"mute and lock", "lock the laptop and mute", "turn it on", "mute it", "lock pixel", "wake my phone",
	"sign out in 2 hours", "turn off the screen in 5 minutes", "end call", "hang up",
}

func TestCorpus(t *testing.T) {
	for _, c := range corpus {
		if got := show(Parse(c.in, home)); got != c.want {
			t.Errorf("%q: got %s, want %s", c.in, got, c.want)
		}
	}
	t.Logf("%d sentences, %d negatives", len(corpus), len(negatives))
}

func TestNegatives(t *testing.T) {
	for _, in := range negatives {
		if got := Parse(in, home); got != nil {
			t.Errorf("%q: got %s, want nothing", in, show(got))
		}
	}
}

// With several phones and two laptops, "my phone" rings them all, but nothing else picks one by guessing.
func TestSeveralDevices(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"ring my phone", "action|ring||0"},
		{"find my phone", "action|ring||0"},
		{"stop ringing my phone", "action|ring_stop||0"},
		{"ring the work phone", "action|ring|p2|0"},
		{"ring pixel", "action|ring|p1|0"},
		{"lock my laptop", "action|lock|me|0"},    // this PC is a laptop
		{"lock the computer", "action|lock|me|0"}, // and the computer
		{"lock the office pc", "action|lock|pc2|0"},
		{"lock the office laptop", "action|lock|pc3|0"},
		{"lock office", "-"}, // two offices
		{"pause music on my phone", "-"},
		{"next song on the work phone", "media|next|p2"},
		{"lock studio", "action|lock|me|0"},
	} {
		if got := show(Parse(c.in, twoPhones)); got != c.want {
			t.Errorf("%q: got %s, want %s", c.in, got, c.want)
		}
	}
}

// What a command says for people.
func TestText(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"set a timer for 25 minutes", "Timer 25 min"},
		{"timer for an hour and a half called tea", "Timer 1 h 30 min · tea"},
		{"put the desk to sleep in half an hour", "Sleep Desk in 30 min"},
		{"shut down in 1h", "Shut down Desk in 1 h"},
		{"lock my laptop", "Lock Sam’s Laptop"},
		{"ring my phone", "Ring Pixel 8"},
		{"next song on my phone", "Next track on Pixel 8"},
		{"next song", "Next track"},
		{"I'm leaving in 20 minutes", "I’m leaving in 20 min"},
		{"leaving", "I’m leaving now"},
		{"call mom", "Call mom"},
		{"run movie night", "Run Movie night"},
		{"start a focus timer", "Start a focus timer"},
		{"cancel the tea timer", "Stop the tea timer"},
		{"lock in 90 seconds", "Lock Desk in 2 min"},
		{"lock in 45 seconds", "Lock Desk in 45 s"},
	} {
		got := Parse(c.in, home)
		if got == nil || got.Text != c.want {
			t.Errorf("%q: got %+v, want %q", c.in, got, c.want)
		}
	}
}

// No device list: what needs a device is nothing; timers and the rest still work.
func TestNoDevices(t *testing.T) {
	for in, want := range map[string]string{
		"lock": "-", "pause": "-", "ring my phone": "-", "stop ringing": "action|ring_stop||0",
		"timer 5": "timer|5|", "leaving in 5": "leave|5", "focus": "focus_on",
	} {
		if got := show(Parse(in, Ctx{})); got != want {
			t.Errorf("%q: got %s, want %s", in, got, want)
		}
	}
}

// A device that can't do the action is no answer.
func TestCan(t *testing.T) {
	c := Ctx{Devices: []Device{{ID: "a", Name: "Desk", Kind: "pc", Self: true, Actions: []string{"lock"}}}}
	if got := show(Parse("put the desk to sleep", c)); got != "-" {
		t.Errorf("sleep without the action: %s", got)
	}
	if got := show(Parse("lock the desk", c)); got != "action|lock|a|0" {
		t.Errorf("lock: %s", got)
	}
}

func TestDurations(t *testing.T) {
	for in, want := range map[string]int{
		"25 minutes": 1500, "an hour and a half": 5400, "1 and a half hours": 5400, "half an hour": 1800,
		"a quarter of an hour": 900, "90 seconds": 90, "1h30": 5400, "1h 30m": 5400, "2 minutes 30 seconds": 150,
		"twenty five minutes": 1500, "a hundred and twenty minutes": 7200, "one hundred minutes": 6000,
		"1.5 hours": 5400, "an hour": 3600, "a couple of hours": 7200, "half a minute": 30, "45s": 45,
	} {
		w := durations(numbers(words(in)))
		if len(w) != 1 || w[0] != "#d"+strconv.Itoa(want) {
			t.Errorf("%q: got %v, want #d%d", in, w, want)
		}
	}
}

func TestNumbers(t *testing.T) {
	for in, want := range map[string]string{
		"twenty five": "25", "ninety nine": "99", "a hundred": "100", "one hundred and five": "105",
		"three hundred": "300", "zero": "0", "thirteen": "13", "seventy": "70",
	} {
		if got := numbers(words(in)); len(got) != 1 || got[0] != want {
			t.Errorf("%q: got %v, want %s", in, got, want)
		}
	}
}

func TestHumanDelay(t *testing.T) {
	for sec, want := range map[int]string{45: "45 s", 60: "1 min", 1800: "30 min", 3600: "1 h", 5400: "1 h 30 min", 90: "2 min"} {
		if got := HumanDelay(sec); got != want {
			t.Errorf("%d: got %q, want %q", sec, got, want)
		}
	}
}

// Text longer than a sentence is no command.
func TestLong(t *testing.T) {
	long := "lock the laptop"
	for len(long) < 250 {
		long += " please"
	}
	if Parse(long, home) != nil {
		t.Error("a long text read as a command")
	}
}
