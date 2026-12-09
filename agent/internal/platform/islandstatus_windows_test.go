// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"
)

// The status pill on Windows (islandstatus_windows.go), off screen: in each layout, open, with one, two and three
// icons, with and without the floating shortcuts, light and dark — beside the island on its right, as high as the
// shortcuts' pill and level with it, its icons where they answer the mouse, the frame on screen holding it, its
// width steady as the seconds go by; tucked away (the bar, the timer pill, the voice pill) no pill at all (the bar's
// own sign says it, TestIslandDots); pointed at, it says what an icon is; at a screen's right edge it goes left; the
// switch off gives today's island. With ORBIT_RENDER_STATUS=<dir> it writes every frame there as a PNG.
func TestIslandStatusPill(t *testing.T) {
	noIslandWindow(t)
	defer statusCleanup()
	dir := os.Getenv("ORBIT_RENDER_STATUS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	at := testLongAt
	// no idle microphone any more ("Listening for “Orbit”" said nothing): a dictation's signs, a meeting, Claude
	dictating := IslandStatus{ID: "dictate", Icon: "mic", Accent: "live", Live: true, Words: "Dictating", Panel: true}
	writing := IslandStatus{ID: "dictate", Icon: "edit", Accent: "live", Words: "Writing what you said", Panel: true}
	rec := IslandStatus{ID: "meeting", Icon: "record", Accent: "bad", Since: at.Add(-(12*time.Minute + 4*time.Second)),
		Words: "Recording the meeting", Card: "voice-meeting-controls"}
	claude := IslandStatus{ID: "claude", Icon: "message", Accent: "live", Live: true, Words: "Claude is thinking…", Card: "voice-claude"}
	sets := map[string][]IslandStatus{"1": {dictating}, "2": {rec, claude}, "3": {rec, writing, claude}}

	n := 0
	for _, layout := range []string{LayoutMinimal, LayoutCompact, LayoutClassic} {
		for _, ph := range []islandPhase{phaseBar, phaseExpanded} {
			for _, k := range []string{"1", "2", "3"} {
				for _, sc := range []string{"beside", "in"} {
					for _, dark := range []bool{true, false} {
						shot := lookShot{look: lookOf(layout), dpi: 96, dark: dark, phase: ph, song: true, ring: true, sc: sc}
						stp.list = sets[k]
						f := lookRender(shot)
						name := fmt.Sprintf("%s-%s-%s-%s-%s", layout, map[islandPhase]string{phaseBar: "tucked", phaseExpanded: "open"}[ph],
							k, sc, map[bool]string{true: "dark", false: "light"}[dark])
						if ph == phaseExpanded {
							statusCheck(t, name, ph, len(sets[k]), sc == "beside")
						} else {
							statusNone(t, name)
						}
						if dir != "" {
							writeOver(t, filepath.Join(dir, name+".png"), f, dark)
						}
						n++
					}
				}
			}
		}
	}
	if n != 72 {
		t.Fatalf("%d frames", n)
	}
	// dictating with a meeting on, tucked away: the meeting's time and the lively microphone
	for _, dark := range []bool{true, false} {
		stp.list = []IslandStatus{rec, dictating}
		f := lookRender(lookShot{look: lookOf(LayoutMinimal), dpi: 96, dark: dark, phase: phaseBar, sc: "beside"})
		name := "minimal-tucked-meeting-dictating-" + map[bool]string{true: "dark", false: "light"}[dark]
		statusNone(t, name)
		if dir != "" {
			writeOver(t, filepath.Join(dir, name+".png"), f, dark)
		}
	}

	// over the timer pill and the voice pill (the island tucked away with a timer, someone talking to Orbit)
	for _, ph := range []islandPhase{phaseMini, phaseVoice} {
		shot := lookShot{look: lookOf(LayoutMinimal), dpi: 96, dark: true, phase: ph, sc: "beside",
			mini:  &IslandMini{Icon: "timer", Title: "Tea", Ends: at.Add(4 * time.Minute), Text: "0:00"},
			voice: &IslandCard{ID: "voice", Style: CardStyleVoice, Accent: "live", Text: "Orbit, ask Claude what to say"}}
		stp.list = sets["3"]
		f := lookRender(shot)
		name := map[islandPhase]string{phaseMini: "minimal-timer-3-dark", phaseVoice: "minimal-voice-3-dark"}[ph]
		statusNone(t, name)
		if dir != "" {
			writeOver(t, filepath.Join(dir, name+".png"), f, true)
		}
	}

	// pointed at: the words at the pill's far end, the icons where they were
	for i, w := range []string{"Recording the meeting, 12:04", "Claude is thinking…"} {
		for _, dark := range []bool{true, false} {
			stp.list = sets["2"]
			lookRender(lookShot{look: lookOf(LayoutMinimal), dpi: 96, dark: dark, phase: phaseExpanded, song: true, ring: true, sc: "beside"})
			before := statusTargets()
			var words string
			labelSpy = func(c *pillCanvas, px []uint32, labels []label) {
				if c == &stp.c && len(labels) > 0 && labels[len(labels)-1].font == mfSub {
					words = labels[len(labels)-1].text
				}
			}
			mw.hover = stp.base + i
			mediaRender()
			labelSpy = nil
			if words != w {
				t.Fatalf("pointed at icon %d: %q, want %q", i, words, w)
			}
			for j, tg := range statusTargets() {
				if tg.r != before[j].r {
					t.Fatalf("pointed at: icon %d moved from %v to %v", j, before[j].r, tg.r)
				}
			}
			if dir != "" {
				writeOver(t, filepath.Join(dir, fmt.Sprintf("minimal-open-2-pointed%d-%s.png", i, map[bool]string{true: "dark", false: "light"}[dark])), mediaFinal(), dark)
			}
		}
	}

	// the seconds go by: the same width
	widths := map[int32]bool{}
	for _, el := range []time.Duration{11*time.Minute + 11*time.Second, 10*time.Minute + 8*time.Second, 19*time.Minute + 59*time.Second} {
		r := rec
		r.Since = at.Add(-el)
		stp.list = []IslandStatus{r}
		lookRender(lookShot{look: lookOf(LayoutMinimal), dpi: 96, dark: true, phase: phaseExpanded, sc: "beside"})
		widths[stp.r.Right-stp.r.Left] = true
	}
	if len(widths) != 1 {
		t.Fatalf("the pill's width changes with the time: %v", widths)
	}

	// at the screen's right edge: left of the island (outside the shortcuts), as their rule would put it, mirrored
	mon := islandMonitor{Name: `\\.\DISPLAY1`, Bounds: iRect{0, 0, 1920, 1080}, Work: iRect{0, 0, 1920, 1040}, DPI: 96, Primary: true}
	stp.list = sets["2"]
	shot := lookShot{look: lookOf(LayoutMinimal), dpi: 96, dark: true, phase: phaseExpanded, song: true, sc: "beside"}
	mw.mons, mw.pos = []islandMonitor{mon}, &IslandPos{Monitor: mon.Name, X: 0.86, Y: 0}
	f := lookRender(shot) // it keeps mw.mons and mw.pos
	if stp.r.Right > mw.sideR.Left || stp.r.Right <= stp.r.Left {
		t.Fatalf("at the right edge: the status %v, the shortcuts %v", stp.r, mw.sideR)
	}
	if dir != "" {
		writeOver(t, filepath.Join(dir, "minimal-open-2-right-edge-dark.png"), f, true)
	}
	mw.mons, mw.pos = nil, nil

	// the switch off: no pill, and the controls stay in the island's list (today's layout)
	p := DefaultIslandPrefs
	p.FloatSt = false
	islandStatus.Lock()
	islandStatus.list = sets["2"]
	islandStatus.Unlock()
	quiet := []IslandCard{{ID: "voice-meeting-controls", Quiet: true, Title: "Recording this meeting"}}
	if got := mediaStatusFeed(quiet, IslandCard{}, false, phaseExpanded, p); len(got) != 1 || stp.list != nil {
		t.Fatalf("switch off: %v listed, status %v", got, stp.list)
	}
	if got := mediaStatusFeed(quiet, IslandCard{}, false, phaseExpanded, DefaultIslandPrefs); len(got) != 0 || len(stp.list) != 2 {
		t.Fatalf("switch on: %v listed, status %v", got, stp.list)
	}
	stp.list = nil
	lookRender(lookShot{look: lookOf(LayoutMinimal), dpi: 96, dark: true, phase: phaseExpanded, song: true, sc: "beside"})
	if stp.r.Right > stp.r.Left || len(statusTargets()) != 0 {
		t.Fatal("nothing on: a pill")
	}
}

// statusCheck checks the frame just drawn: the pill beside the island in its place, as high as the shortcuts' pill
// (level with it when level), its n icons inside it where they answer the mouse, the frame on screen holding it.
func statusCheck(t *testing.T, name string, ph islandPhase, n int, level bool) {
	t.Helper()
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	r, W := stp.r, mw.curW
	if r.Right <= r.Left {
		t.Fatalf("%s: no status pill", name)
	}
	want := s(mFloatBtn) + 2*s(mFloatPad) // the shortcuts' pill's height
	if r.Bottom-r.Top != want {
		t.Fatalf("%s: the pill is %d high, want %d", name, r.Bottom-r.Top, want)
	}
	scRight := mw.sideR.Right > mw.sideR.Left && mw.sideR.Left >= W
	switch {
	case scRight && r.Left != mw.sideR.Right+s(mFloatSep), !scRight && r.Left != W+s(mFloatSep):
		t.Fatalf("%s: the pill at %v, the island %d wide, the shortcuts %v", name, r, W, mw.sideR)
	}
	if level {
		if mw.sideR.Top != r.Top || -mw.sideR.Right != r.Left-W {
			t.Fatalf("%s: not the shortcuts' mirror: %v and %v (island %d wide)", name, mw.sideR, r, W)
		}
	}
	tgs := statusTargets()
	if len(tgs) != n {
		t.Fatalf("%s: %d icons, want %d", name, len(tgs), n)
	}
	for i, tg := range tgs {
		if !inRect(r, tg.r.Left, tg.r.Top) || !inRect(r, tg.r.Right-1, tg.r.Bottom-1) {
			t.Fatalf("%s: icon %s at %v outside its pill %v", name, tg.act, tg.r, r)
		}
		cx, cy := (tg.r.Left+tg.r.Right)/2, (tg.r.Top+tg.r.Bottom)/2
		if got := mediaHit(cx, cy); got != stp.base+i {
			t.Fatalf("%s: a click on %s hits %d, want %d", name, tg.act, got, stp.base+i)
		}
		if !mediaOnStatus(cx, cy) || mediaOnCard(cx, cy) != (ph == phaseExpanded) {
			t.Fatalf("%s: the mouse on %s: on the pill %v, on the island %v", name, tg.act, mediaOnStatus(cx, cy), mediaOnCard(cx, cy))
		}
	}
	f := mediaFinal()
	if f != &stp.comp || f.bw < W+(r.Right-r.Left) || mw.offX < 0 {
		t.Fatalf("%s: the frame on screen %dx%d off %d,%d doesn't hold the pill", name, f.bw, f.bh, mw.offX, mw.offY)
	}
	// the pill is drawn where it is: its middle is opaque in the frame on screen
	px := unsafe.Slice((*uint32)(f.bits), int(f.bw)*int(f.bh))
	x, y := mw.shM+mw.offX+(r.Left+r.Right)/2, mw.shM+mw.offY+(r.Top+r.Bottom)/2
	if px[int(y)*int(f.bw)+int(x)]>>24 != 0xFF {
		t.Fatalf("%s: nothing drawn at the pill's middle (%d,%d)", name, x, y)
	}
}

// statusNone: the island is tucked away: no pill beside it.
func statusNone(t *testing.T, name string) {
	t.Helper()
	if stp.r.Right > stp.r.Left {
		t.Fatalf("%s: a pill beside the closed island at %v", name, stp.r)
	}
}

// statusTargets are the status icons' targets.
func statusTargets() []miTarget {
	var out []miTarget
	for _, tg := range mw.targets {
		if tg.kind == tkStatus {
			out = append(out, tg)
		}
	}
	return out
}

func statusCleanup() {
	lookCleanup()
	dictFree()
	dp.p, dp.on = nil, nil
	stp.list, stp.open, stp.r = nil, "", rect{}
	sg.cur, sg.key, sg.gone = barSign{}, "", time.Time{}
	signFree()
	popFree()
	stp.c.free()
	stp.out.free()
	stp.comp.free()
	islandStatus.Lock()
	islandStatus.list = nil
	islandStatus.Unlock()
	mw.cards, mw.item, mw.batts, mw.shortcuts, mw.row, mw.more, mw.mini, mw.voice = nil, nil, nil, nil, nil, nil, nil, nil
	mw.mons, mw.pos, mw.hover = nil, nil, -1
	mw.free()
	mw.out.free()
	mw.sideC.free()
	mw.sideOut.free()
	mw.comp.free()
	mw.final, mw.sideR, mw.offX, mw.offY = nil, rect{}, 0, 0
}

// The island's window goes (turned off, Orbit quitting) with the mouse on it: no mouse is on the island any more, so
// an answer waiting for the pointer to leave doesn't wait for good.
func TestIslandWindowGoneDropsTheHover(t *testing.T) {
	noIslandWindow(t)
	mi.Lock()
	mi.m.setPrefs(DefaultIslandPrefs)
	mi.m.pointer(time.Now(), true)
	mi.Unlock()
	if !IslandPointerOn() {
		t.Fatal("the mouse is on it")
	}
	mediaStatusFree()
	if IslandPointerOn() {
		t.Fatal("the window is gone and the mouse still counts as on the island")
	}
}
