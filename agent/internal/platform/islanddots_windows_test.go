// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"
)

// The closed island's sign and the open island's pill on Windows (islanddots_windows.go, islandpop_windows.go), off
// screen. Each closed shape — the slim bar with what plays and the ring (Minimal), the rest pill and the line with
// nothing else (Minimal, Classic), the ring's round (Compact), the time's bar, the compact pill, the timer pill — with
// every sign, several frames of each side by side, dark and light, at 100 % and 150 %: no pill beside it, the sign
// inside the bar at its right end, the bar's width steady while a sign lasts (a meeting's as wide whatever takes
// over), voice commands waiting showing nothing, still frames without animations. Open: the pill with voice waiting,
// paused, a meeting, Claude, a dictation; voice commands' panel and its buttons; a click on the sign; the switch off.
// With ORBIT_RENDER_DOTS=<dir> it writes a sheet per shape (rows: signs, columns: frames) and the open renders there.
func TestIslandDots(t *testing.T) {
	noIslandWindow(t)
	defer dotsCleanup()
	dir := os.Getenv("ORBIT_RENDER_DOTS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	at := testLongAt
	waiting := IslandStatus{ID: "voice", Icon: "mic", Accent: "live", Words: "Listening for “Orbit”", Card: "voice-controls", Pop: true}
	vheld := IslandStatus{ID: "voice", Icon: "mic_off", Accent: "warn", Words: "Voice commands are paused", Card: "voice-controls", Pop: true, Sign: SignHeld}
	rec := IslandStatus{ID: "meeting", Icon: "record", Accent: "bad", Since: at.Add(-(12*time.Minute + 4*time.Second)),
		Words: "Recording the meeting", Card: "voice-meeting-controls", Sign: SignRec}
	listen := rec
	listen.Icon, listen.Accent, listen.Words, listen.Sign = "mic", "live", "Listening to the meeting", SignListen
	mheld := IslandStatus{ID: "meeting", Icon: "pause", Accent: "warn", Words: "Meeting paused", Card: "voice-meeting-controls", Sign: SignHeld}
	dictating := IslandStatus{ID: "dictate", Icon: "mic", Accent: "live", Live: true, Words: "Dictating", Panel: true, Sign: SignHear}
	writing := IslandStatus{ID: "dictate", Icon: "edit", Accent: "live", Words: "Writing what you said", Panel: true, Sign: SignWrite}
	typed := IslandStatus{ID: "dictate", Icon: "check", Accent: "live", Words: "Typed: click to fix", Panel: true, Sign: SignDone}
	claude := IslandStatus{ID: "claude", Icon: "message", Accent: "live", Live: true, Words: "Claude is thinking…", Card: "voice-claude", Sign: SignThink}

	steps := func(n int, d float64) []float64 {
		out := make([]float64, n)
		for i := range out {
			out[i] = float64(i) * d
		}
		return out
	}
	speech := []float64{0.15, 0.55, 0.95, 0.6, 0.8, 0.3, 0.7}
	type row struct {
		name   string
		list   []IslandStatus
		times  []float64
		levels []float64 // the voice's level per frame (SignHear)
		arrive bool      // the frames are its fade in
	}
	rows := []row{
		{"hear-silent", []IslandStatus{waiting, dictating}, steps(7, 0.1), []float64{0}, false},
		{"hear", []IslandStatus{waiting, dictating}, steps(7, 0.09), speech, false},
		{"write", []IslandStatus{waiting, writing}, steps(7, 0.18), nil, false},
		{"claude", []IslandStatus{waiting, claude}, steps(7, 0.18), nil, false},
		{"rec", []IslandStatus{rec}, steps(5, 0.65), nil, false},
		{"listen", []IslandStatus{listen}, steps(5, 0.65), nil, false},
		{"voice-paused", []IslandStatus{vheld}, steps(2, 1), nil, false},
		{"meeting-paused", []IslandStatus{mheld}, steps(2, 1), nil, false},
		{"typed", []IslandStatus{waiting, typed}, []float64{0, 0.08, 0.16, 0.24, 0.32, 0.42, 0.55, 2}, nil, false},
		{"rec-hear", []IslandStatus{rec, dictating}, steps(7, 0.09), speech, false},
		{"rec-write", []IslandStatus{rec, writing}, steps(7, 0.18), nil, false},
		{"rec-typed", []IslandStatus{rec, typed}, []float64{0, 0.16, 0.32, 0.55}, nil, false},
		{"listen-claude", []IslandStatus{listen, claude}, steps(7, 0.18), nil, false},
		{"paused-write", []IslandStatus{mheld, writing}, steps(4, 0.3), nil, false},
		{"arrives", []IslandStatus{waiting, writing}, steps(5, 0.07), nil, true},
		{"waiting", []IslandStatus{waiting}, []float64{0}, nil, false},
	}
	type shape struct {
		name string
		shot lookShot
		rows []string // nil: every row
	}
	shapes := []shape{
		{"minimal-song", lookShot{look: lookOf(LayoutMinimal), phase: phaseBar, song: true, ring: true}, nil},
		{"compact-ring", lookShot{look: lookOf(LayoutCompact), phase: phaseBar, ring: true}, nil},
		{"classic-plain", lookShot{look: lookOf(LayoutClassic), phase: phaseBar}, nil},
		{"minimal-plain", lookShot{look: lookOf(LayoutMinimal), phase: phaseBar}, []string{"hear", "write", "rec", "rec-hear", "typed", "voice-paused", "waiting"}},
		{"classic-time", lookShot{look: lookOf(LayoutClassic), phase: phaseBar, date: true, ring: true}, []string{"hear", "claude", "rec", "rec-write", "waiting"}},
		{"minimal-compactpill", lookShot{look: lookOf(LayoutMinimal), phase: phaseCompact, song: true}, []string{"hear", "write", "rec", "rec-hear", "typed", "waiting"}},
		{"classic-compactpill", lookShot{look: lookOf(LayoutClassic), phase: phaseCompact, song: true}, []string{"write", "rec-write"}},
		{"minimal-timer", lookShot{look: lookOf(LayoutMinimal), phase: phaseMini,
			mini: &IslandMini{Icon: "timer", Title: "Tea", Ends: at.Add(4 * time.Minute), Text: "0:00"}}, []string{"hear", "claude", "rec", "rec-hear", "waiting"}},
	}
	sheets := 0
	for _, sh := range shapes {
		for _, dpi := range []uint32{96, 144} {
			for _, dark := range []bool{true, false} {
				if dpi == 144 && !dark && sh.rows != nil {
					continue // the smaller shapes: 150 % in the dark is enough
				}
				var sheet [][]*image.RGBA
				var plainW int32
				for _, r := range rows {
					if sh.rows != nil && !dotsHas(sh.rows, r.name) {
						continue
					}
					shot := sh.shot
					shot.dpi, shot.dark, shot.sc = dpi, dark, "off"
					if plainW == 0 { // the shape with nothing on
						dotsRender(shot, nil, 0, 0, false, true)
						plainW = mw.curW
					}
					var line []*image.RGBA
					widths := map[int32]bool{}
					for i, ft := range r.times {
						lv := 0.0
						if len(r.levels) > 0 {
							lv = r.levels[i%len(r.levels)]
						}
						f := dotsRender(shot, r.list, ft, lv, r.arrive, true)
						name := fmt.Sprintf("%s %s %d %v t=%.2f", sh.name, r.name, dpi, dark, ft)
						dotsClosedCheck(t, name, r.list, plainW)
						widths[mw.curW] = true
						line = append(line, dotsImage(f, dark))
					}
					if len(widths) != 1 {
						t.Fatalf("%s %s: the bar's width moves with the frames: %v", sh.name, r.name, widths)
					}
					sheet = append(sheet, line)
				}
				if dir != "" {
					dotsSheet(t, filepath.Join(dir, fmt.Sprintf("closed-%s-%d-%s.png", sh.name, dpi*100/96, map[bool]string{true: "dark", false: "light"}[dark])), sheet, dark)
				}
				sheets++
			}
		}
	}
	if sheets < 20 {
		t.Fatalf("%d sheets", sheets)
	}

	// a meeting's width is kept whatever takes over (its dot stays the first)
	for _, sh := range shapes[:3] {
		shot := sh.shot
		shot.dpi, shot.dark, shot.sc = 96, true, "off"
		dotsRender(shot, []IslandStatus{rec}, 0, 0, false, true)
		alone := mw.curW
		for _, over := range []IslandStatus{dictating, writing, claude, typed} {
			dotsRender(shot, []IslandStatus{rec, over}, 0.3, 0.5, false, true)
			if mw.curW != alone {
				t.Fatalf("%s: a recording is %d wide alone, %d with %s over it", sh.name, alone, mw.curW, over.Sign)
			}
		}
	}

	// without animations: the same frame whatever the time or the level
	for _, r := range []row{rows[1], rows[2], rows[3], rows[4], rows[8], rows[9]} {
		shot := lookShot{look: lookOf(LayoutMinimal), phase: phaseBar, song: true, ring: true, dpi: 96, dark: true, sc: "off"}
		a := dotsPixels(dotsRender(shot, r.list, 0.13, 0.2, false, false))
		b := dotsPixels(dotsRender(shot, r.list, 1.71, 0.9, false, false))
		if len(a) != len(b) {
			t.Fatalf("%s without animations: the frame changes size", r.name)
		}
		for i := range a {
			if a[i] != b[i] {
				t.Fatalf("%s without animations: the frame moves (pixel %d)", r.name, i)
			}
		}
		if dir != "" && r.name == "typed" {
			writeOver(t, filepath.Join(dir, "closed-minimal-song-typed-noanim-dark.png"), dotsRender(shot, r.list, 0, 0, false, false), true)
		}
	}
	// with them, the dots move
	{
		shot := lookShot{look: lookOf(LayoutMinimal), phase: phaseBar, song: true, ring: true, dpi: 96, dark: true, sc: "off"}
		a := dotsPixels(dotsRender(shot, rows[2].list, 0.13, 0, false, true))
		b := dotsPixels(dotsRender(shot, rows[2].list, 0.71, 0, false, true))
		same := len(a) == len(b)
		for i := 0; same && i < len(a); i++ {
			same = a[i] == b[i]
		}
		if same {
			t.Fatal("the wave doesn't move")
		}
	}

	dotsClicks(t, dictating, rec, waiting)
	dotsOpen(t, dir, waiting, vheld, listen, rec, claude, dictating)
}

// dotsClosedCheck checks the closed frame just drawn: no pill beside the island; the sign inside the bar at its right
// end with its target, or (voice waiting) nothing at all and the bar as it is with nothing on.
func dotsClosedCheck(t *testing.T, name string, list []IslandStatus, plainW int32) {
	t.Helper()
	if stp.r.Right > stp.r.Left || len(statusTargets()) > 1 {
		t.Fatalf("%s: a pill beside the closed island %v", name, stp.r)
	}
	if !barSignOf(list).on() {
		if sg.zone.Right > sg.zone.Left || sg.target >= 0 || mw.curW != plainW {
			t.Fatalf("%s: nothing on, but a sign %v (the bar %d wide, %d with nothing)", name, sg.zone, mw.curW, plainW)
		}
		return
	}
	W, H := mw.curW, mw.curH
	z := sg.zone
	if z.Right != W || z.Left < 0 || z.Top != 0 || z.Bottom != H {
		t.Fatalf("%s: the sign at %v in a %dx%d bar", name, z, W, H)
	}
	if sg.target < 0 || sg.target >= len(mw.targets) || mw.targets[sg.target].kind != tkStatus {
		t.Fatalf("%s: the sign has no target", name)
	}
	cx, cy := (z.Left+z.Right)/2, H/2
	if !signOnZone(cx, cy) || mediaOnCard(cx, cy) || !mediaOnStatus(cx, cy) {
		t.Fatalf("%s: pointing at the sign opens the island", name)
	}
	if z.Left > pxAt(20, mw.dpi) && !mediaOnCard(pxAt(8, mw.dpi), cy) {
		t.Fatalf("%s: the rest of the bar doesn't open the island", name)
	}
	if W < plainW || W == plainW && plainW > pxAt(70, mw.dpi) {
		t.Fatalf("%s: the bar is %d wide with its sign, %d without", name, W, plainW)
	}
}

// dotsRender draws shot with list on at ft seconds into its sign (arrive: since it came), the voice at level; anim
// false: Windows' animations off. It returns the frame on screen.
func dotsRender(s lookShot, list []IslandStatus, ft, level float64, arrive, anim bool) *pillCanvas {
	now := testLongAt
	mw.prefs.FloatSt, mw.prefs.Bar = true, true
	mw.anim = anim
	stp.list, stp.open = list, ""
	sg.cur, sg.key, sg.gone = barSign{}, "", time.Time{}
	signFeed(list, true, now)
	d := time.Duration(ft * float64(time.Second))
	sg.since, sg.inAt = now.Add(-d), now.Add(-d-time.Second)
	if arrive {
		sg.inAt = sg.since
	}
	islandLevel.v.Store(int32(level * 1000))
	islandLevel.at.Store(now.UnixMilli())
	sg.level, sg.lvlAt = level, now
	f := lookRender(s)
	if !anim {
		mw.anim = false
		mediaRender()
		f = mediaFinal()
	}
	return f
}

// dotsClicks: a click on the sign during a dictation opens its panel under the bar's right end (the island stays
// tucked away); on a meeting's sign it opens the island with the meeting's controls; elsewhere on the bar the island
// opens as before (the mouse on it).
func dotsClicks(t *testing.T, dictating, rec, waiting IslandStatus) {
	old := dictRefresh
	dictRefresh = func() {}
	defer func() { dictRefresh = old }()
	shot := lookShot{look: lookOf(LayoutMinimal), phase: phaseBar, song: true, ring: true, dpi: 96, dark: true, sc: "off"}
	list := []IslandStatus{waiting, dictating}
	islandDict.Lock()
	islandDict.p = &IslandDictPanel{Text: "Hello world and then", Listening: true, Buttons: true}
	islandDict.Unlock()
	defer func() { islandDict.Lock(); islandDict.p = nil; islandDict.Unlock() }()
	dictFeed()
	// pointed at: its words in a tip under the bar's right end; the island stays tucked away
	for _, c := range []struct {
		list  []IslandStatus
		words string
	}{{list, "Dictating"}, {[]IslandStatus{rec, dictating}, "Dictating · Recording the meeting, 12:04"}} {
		for _, dark := range []bool{true, false} {
			sh := shot
			sh.dark = dark
			dotsRender(sh, c.list, 0.2, 0.5, false, true)
			var words string
			labelSpy = func(cv *pillCanvas, px []uint32, labels []label) {
				if cv == &sg.tipC && len(labels) == 1 {
					words = labels[0].text
				}
			}
			mw.hover = sg.target
			mediaRender()
			labelSpy = nil
			if words != c.words || sg.tip.Right != mw.curW || sg.tip.Top <= mw.curH || mw.phase != phaseBar {
				t.Fatalf("pointed at: %q at %v (the bar %dx%d), want %q", words, sg.tip, mw.curW, mw.curH, c.words)
			}
			if dir := os.Getenv("ORBIT_RENDER_DOTS"); dir != "" {
				writeOver(t, filepath.Join(dir, fmt.Sprintf("closed-minimal-song-pointed%d-%s.png", len(c.list),
					map[bool]string{true: "dark", false: "light"}[dark])), mediaFinal(), dark)
			}
			mw.hover = -1
		}
	}
	dotsRender(shot, list, 0.2, 0.5, false, true)
	tg := mw.targets[sg.target]
	if !mediaStatusClick(tg) || !dp.open {
		t.Fatal("a click on the dictation's sign: no panel")
	}
	dotsRender(shot, list, 0.2, 0.5, false, true)
	W, H := mw.curW, mw.curH
	if dp.r.Right != W || dp.r.Top <= H || stp.r.Right > stp.r.Left {
		t.Fatalf("the panel at %v, the bar %dx%d (it hangs under its right end)", dp.r, W, H)
	}
	if !mediaOnStatus((dp.r.Left+dp.r.Right)/2, (dp.r.Top+dp.r.Bottom)/2) {
		t.Fatal("the panel doesn't take the mouse")
	}
	if dir := os.Getenv("ORBIT_RENDER_DOTS"); dir != "" {
		writeOver(t, filepath.Join(dir, "closed-minimal-song-dictation-panel-dark.png"), mediaFinal(), true)
	}
	mediaStatusClick(mw.targets[sg.target]) // a second click closes it
	if dp.open {
		t.Fatal("a second click on the sign leaves the panel open")
	}

	// the meeting's sign: the island opens for a moment with its controls on top
	dotsRender(shot, []IslandStatus{rec}, 0.2, 0, false, true)
	if !mediaStatusClick(mw.targets[sg.target]) || stp.open != "voice-meeting-controls" || dp.open {
		t.Fatalf("a click on the meeting's sign: %q open", stp.open)
	}
	mi.Lock()
	peek := stillAhead(time.Now(), mi.m.statusPeek)
	mi.m.statusPeek = time.Time{}
	mi.Unlock()
	if !peek {
		t.Fatal("a click on the meeting's sign doesn't open the island")
	}
	stp.open = ""
}

// dotsOpen: the open island's pill in each layout with voice waiting, voice paused, a meeting, Claude, a dictation;
// voice commands' panel with Pause / Resume and Turn off answering their card; the island's list without their row
// (with it, the switch off); the switch off: no sign, no pill.
func dotsOpen(t *testing.T, dir string, waiting, vheld, listen, rec, claude, dictating IslandStatus) {
	sets := map[string][]IslandStatus{"waiting": {waiting}, "paused": {vheld}, "meeting": {rec}, "claude": {waiting, claude},
		"dictation": {waiting, dictating}, "all": {listen, dictating, claude}}
	for _, layout := range []string{LayoutMinimal, LayoutCompact, LayoutClassic} {
		for _, k := range []string{"waiting", "paused", "meeting", "claude", "dictation", "all"} {
			for _, dark := range []bool{true, false} {
				shot := lookShot{look: lookOf(layout), dpi: 96, dark: dark, phase: phaseExpanded, song: true, ring: true, sc: "beside"}
				f := dotsRender(shot, sets[k], 0.4, 0.5, false, true)
				name := fmt.Sprintf("open-%s-%s-%s", layout, k, map[bool]string{true: "dark", false: "light"}[dark])
				statusCheck(t, name, phaseExpanded, len(sets[k]), true)
				if sg.zone.Right > sg.zone.Left {
					t.Fatalf("%s: the closed sign in the open island", name)
				}
				if dir != "" && (dark || k == "waiting" || k == "all") {
					writeOver(t, filepath.Join(dir, name+".png"), f, dark)
				}
			}
		}
	}
	// 150 %
	for _, k := range []string{"waiting", "all"} {
		f := dotsRender(lookShot{look: lookOf(LayoutMinimal), dpi: 144, dark: true, phase: phaseExpanded, song: true, ring: true, sc: "beside"}, sets[k], 0.4, 0.5, false, true)
		statusCheck(t, "open-150-"+k, phaseExpanded, len(sets[k]), true)
		if dir != "" {
			writeOver(t, filepath.Join(dir, "open-minimal-"+k+"-150-dark.png"), f, true)
		}
	}

	// the island's list: no voice row with the pill; the row with the switch off
	row := IslandCard{ID: "voice-controls", Kind: "info", Icon: "mic", Title: "Voice commands", Text: "Listening for “Orbit”",
		Accent: "live", Quiet: true, Buttons: []IslandButton{{ID: "pause", Label: "Pause"}, {ID: "off", Label: "Turn off"}}}
	islandStatus.Lock()
	islandStatus.list = []IslandStatus{waiting}
	islandStatus.Unlock()
	if got := mediaStatusFeed([]IslandCard{row}, IslandCard{}, false, phaseExpanded, DefaultIslandPrefs); len(got) != 0 {
		t.Fatalf("the pill on: the island lists %+v", got)
	}
	off := DefaultIslandPrefs
	off.FloatSt = false
	if got := mediaStatusFeed([]IslandCard{row}, IslandCard{}, false, phaseExpanded, off); len(got) != 1 || sg.cur.on() {
		t.Fatalf("the switch off: the island lists %+v, sign %+v", got, sg.cur)
	}

	// voice commands' panel: a click on the mic opens it under the pill with their card's buttons
	for _, paused := range []bool{false, true} {
		st, card := waiting, row
		if paused {
			st = vheld
			card.Icon, card.Text, card.Accent = "pause", "Paused: the microphone is off", "warn"
			card.Buttons = []IslandButton{{ID: "resume", Label: "Resume", Primary: true}, {ID: "off", Label: "Turn off"}}
		}
		for _, dark := range []bool{true, false} {
			shot := lookShot{look: lookOf(LayoutMinimal), dpi: 96, dark: dark, phase: phaseExpanded, song: true, ring: true, sc: "beside"}
			dotsRender(shot, []IslandStatus{st}, 0, 0, false, true)
			icon := statusTargets()[0]
			if popClick(icon) != true || pp.open != "voice-controls" {
				t.Fatal("a click on voice commands' mic: no panel")
			}
			islandStatus.Lock()
			islandStatus.list = []IslandStatus{st}
			islandStatus.Unlock()
			if got := mediaStatusFeed([]IslandCard{card}, IslandCard{}, false, phaseExpanded, DefaultIslandPrefs); len(got) != 0 || pp.card == nil {
				t.Fatalf("the panel's card: %+v, listed %+v", pp.card, got)
			}
			f := dotsRender(shot, []IslandStatus{st}, 0, 0, false, true)
			if pp.r.Right <= pp.r.Left || pp.r.Top < stp.r.Bottom || pp.r.Left != stp.r.Left {
				t.Fatalf("the panel at %v, the pill %v", pp.r, stp.r)
			}
			var btns []miTarget
			for _, tg := range mw.targets[pp.base:] {
				if tg.kind == tkCardBtn && tg.card == "voice-controls" {
					btns = append(btns, tg)
				}
			}
			if len(btns) != 2 || btns[0].act != actCardBtn+card.Buttons[0].ID || btns[1].act != actCardBtn+"off" {
				t.Fatalf("the panel's buttons %+v", btns)
			}
			for _, b := range btns {
				if !inRect(pp.r, b.r.Left, b.r.Top) || !inRect(pp.r, b.r.Right-1, b.r.Bottom-1) || mediaHit((b.r.Left+b.r.Right)/2, (b.r.Top+b.r.Bottom)/2) < pp.base {
					t.Fatalf("a button %v outside its panel %v", b.r, pp.r)
				}
			}
			if dir != "" {
				writeOver(t, filepath.Join(dir, fmt.Sprintf("open-minimal-voice-panel-%s-%s.png",
					map[bool]string{true: "paused", false: "waiting"}[paused], map[bool]string{true: "dark", false: "light"}[dark])), f, dark)
			}
			// a button answers the card, as the row's did; the panel stays for what follows (Resume after Pause)
			got := make(chan string, 1)
			mi.Lock()
			mi.host = &MediaIslandHost{Card: func(id, btn string) { got <- id + " " + btn }}
			mi.Unlock()
			mediaClick(btns[0])
			select {
			case g := <-got:
				if g != "voice-controls "+card.Buttons[0].ID {
					t.Fatalf("the panel's %s: %q", card.Buttons[0].Label, g)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("the panel's button reached nobody")
			}
			mi.Lock()
			mi.host = nil
			mi.Unlock()
			if pp.open != "voice-controls" {
				t.Fatal("the panel closed on its own button")
			}
			popClick(icon) // a second click on the mic closes it
			if pp.open != "" {
				t.Fatal("a second click leaves the panel open")
			}
		}
	}
	// the island closing closes it
	pp.open = "voice-controls"
	mediaStatusFeed([]IslandCard{row}, IslandCard{}, false, phaseBar, DefaultIslandPrefs)
	if pp.open != "" {
		t.Fatal("the island closed and the panel stayed")
	}

	// the switch off: neither the sign nor the pill
	islandStatus.Lock()
	islandStatus.list = []IslandStatus{rec, dictating}
	islandStatus.Unlock()
	mediaStatusFeed(nil, IslandCard{}, false, phaseBar, off)
	shot := lookShot{look: lookOf(LayoutMinimal), dpi: 96, dark: true, phase: phaseBar, song: true, ring: true, sc: "off"}
	stp.list = nil
	lookRender(shot)
	if sg.zone.Right > sg.zone.Left || stp.r.Right > stp.r.Left {
		t.Fatal("the switch off: a sign or a pill")
	}
	if dir != "" {
		writeOver(t, filepath.Join(dir, "switch-off-minimal-tucked-dark.png"), mediaFinal(), true)
	}
}

// statusSet puts list on for the next frame: the pill's icons and, tucked away, the bar's sign (well in by then).
func statusSet(list []IslandStatus) {
	stp.list = list
	mw.prefs.FloatSt, mw.prefs.Bar = true, true
	sg.cur, sg.key, sg.gone = barSign{}, "", time.Time{}
	signFeed(list, true, testLongAt)
	sg.since, sg.inAt = testLongAt.Add(-time.Second), testLongAt.Add(-time.Second)
}

func dotsHas(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// dotsPixels copies the frame's pixels.
func dotsPixels(c *pillCanvas) []uint32 {
	return append([]uint32(nil), unsafe.Slice((*uint32)(c.bits), int(c.bw)*int(c.bh))...)
}

// dotsImage is frame c over the backdrop (8 px around it).
func dotsImage(c *pillCanvas, dark bool) *image.RGBA {
	img := backdrop(int(c.bw)+16, int(c.bh)+16, dark)
	px := unsafe.Slice((*uint32)(c.bits), int(c.bw)*int(c.bh))
	for y := range int(c.bh) {
		for x := range int(c.bw) {
			p := px[y*int(c.bw)+x]
			a := p >> 24
			if a == 0 {
				continue
			}
			u := img.RGBAAt(x+8, y+8)
			ch := func(sh uint, under uint8) uint8 { return uint8(min((p>>sh&0xFF)+uint32(under)*(255-a)/255, 255)) }
			img.SetRGBA(x+8, y+8, color.RGBA{ch(16, u.R), ch(8, u.G), ch(0, u.B), 255})
		}
	}
	return img
}

// dotsSheet writes rows of frames as one image: a row per sign, its frames side by side.
func dotsSheet(t *testing.T, path string, rows [][]*image.RGBA, dark bool) {
	colW, rowH, cols := 0, 0, 0
	for _, r := range rows {
		cols = max(cols, len(r))
		for _, im := range r {
			colW, rowH = max(colW, im.Bounds().Dx()), max(rowH, im.Bounds().Dy())
		}
	}
	out := backdrop(cols*colW, len(rows)*rowH, dark)
	for i, r := range rows {
		for j, im := range r {
			draw.Draw(out, image.Rect(j*colW, i*rowH, j*colW+im.Bounds().Dx(), i*rowH+im.Bounds().Dy()), im, image.Point{}, draw.Src)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, out); err != nil {
		t.Fatal(err)
	}
}

func dotsCleanup() {
	statusCleanup()
	sg.cur, sg.key, sg.gone, sg.level = barSign{}, "", time.Time{}, 0
	signFree()
	popFree()
	islandLevel.v.Store(0)
	islandLevel.at.Store(0)
}
