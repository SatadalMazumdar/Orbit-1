// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"
)

// The dictation panel on Windows (islanddict_windows.go), off screen: in each layout, the island tucked away and
// open, light and dark, with a short text, a long one (the newest lines in view), texts waiting above, and
// hands-free with Stop, Cancel and the language chip — under the pill, never over the island or the shortcuts, held
// by the frame on screen, its buttons where they answer the mouse; the sign opens and closes it; a button goes to the
// agent; at the screen's right edge it goes where the pill's rule puts it; the pill off closes it. With
// ORBIT_RENDER_STATUS=<dir> it writes every frame there as a PNG.
func TestIslandDictPanel(t *testing.T) {
	noIslandWindow(t)
	defer statusCleanup()
	old := dictRefresh
	dictRefresh = func() {}
	defer func() { dictRefresh = old }()
	dir := os.Getenv("ORBIT_RENDER_STATUS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sign := IslandStatus{ID: "dictate", Icon: "mic", Accent: "live", Live: true, Words: "Dictating", Panel: true, Sign: SignHear}
	rec := IslandStatus{ID: "meeting", Icon: "record", Accent: "bad", Since: testLongAt.Add(-754e9), Words: "Recording the meeting", Sign: SignRec}
	long := strings.Repeat("and then we went down to the river and talked about the plans for the summer ", 8) + "until it got dark"
	panels := map[string]IslandDictPanel{
		"short":   {Text: "Hello world, this is a test of dictation", Listening: true},
		"long":    {Text: long, Listening: true},
		"waiting": {Waiting: []string{"Hello world.", "And send it on friday."}, Text: "See you soon", Listening: true},
		"free":    {Waiting: []string{"Hello world."}, Text: "And send it on friday", Listening: true, Buttons: true, Lang: "English"},
	}
	var acts []string
	for _, layout := range []string{LayoutMinimal, LayoutCompact, LayoutClassic} {
		for _, ph := range []islandPhase{phaseBar, phaseExpanded} {
			for _, kind := range []string{"short", "long", "waiting", "free"} {
				for _, dark := range []bool{true, false} {
					p := panels[kind]
					dp.p, dp.on, dp.open = &p, func(a string) { acts = append(acts, a) }, true
					statusSet([]IslandStatus{rec, sign})
					f := lookRender(lookShot{look: lookOf(layout), dpi: 96, dark: dark, phase: ph, song: true, sc: "beside"})
					name := fmt.Sprintf("dict-%s-%s-%s-%s", layout, map[islandPhase]string{phaseBar: "tucked", phaseExpanded: "open"}[ph],
						kind, map[bool]string{true: "dark", false: "light"}[dark])
					dictCheck(t, name, p)
					if dir != "" {
						writeOver(t, filepath.Join(dir, name+".png"), f, dark)
					}
				}
			}
		}
	}
	// the newest words of a long text are in view
	p := panels["long"]
	dp.p = &p
	lookRender(lookShot{look: lookOf(LayoutMinimal), dpi: 96, dark: true, phase: phaseBar, sc: "beside"})
	if l := dp.lines; len(l) != dictPanelMax || !strings.HasSuffix(l[len(l)-1].text, "dark") {
		t.Fatalf("long: %d lines, the last %+v", len(l), l[len(l)-1])
	}

	// a button goes to the agent; the sign closes it, and opens it again
	p = panels["free"]
	dp.p, dp.open = &p, true
	lookRender(lookShot{look: lookOf(LayoutMinimal), dpi: 96, dark: true, phase: phaseBar, sc: "beside"})
	done := make(chan string, 1)
	dp.on = func(a string) { done <- a }
	for _, tg := range mw.targets {
		if tg.act == actDict+DictActStop {
			mediaClick(tg)
		}
	}
	if a := <-done; a != DictActStop {
		t.Fatalf("Stop gave %q", a)
	}
	for _, tg := range statusTargets() {
		if tg.act == actStatus+"dictate" {
			if !dictClick(tg) || dp.open {
				t.Fatal("a second click on the sign didn't close it")
			}
			if !dictClick(tg) || !dp.open {
				t.Fatal("a click on the sign didn't open it")
			}
		}
	}
	if !dictClick(miTarget{act: actStatus + "meeting", kind: tkStatus}) && dp.open {
		t.Fatal("a click on another icon left it open")
	}

	// at the screen's right edge: where the pill's rule puts it, never over the island
	mon := islandMonitor{Name: `\\.\DISPLAY1`, Bounds: iRect{0, 0, 1920, 1080}, Work: iRect{0, 0, 1920, 1040}, DPI: 96, Primary: true}
	mw.mons, mw.pos = []islandMonitor{mon}, &IslandPos{Monitor: mon.Name, X: 0.86, Y: 0}
	dp.open = true
	f := lookRender(lookShot{look: lookOf(LayoutMinimal), dpi: 96, dark: true, phase: phaseExpanded, song: true, sc: "beside"})
	dictCheck(t, "right-edge", p)
	r, _ := mediaRect()
	if r.L+dp.r.Right > mon.Work.R+pxAt(mShadow, mw.dpi) && dp.r.Left >= 0 {
		t.Fatalf("at the right edge: off the screen %v (card at %d)", dp.r, r.L)
	}
	if dir != "" {
		writeOver(t, filepath.Join(dir, "dict-minimal-open-free-right-edge-dark.png"), f, true)
	}
	mw.mons, mw.pos = nil, nil

	// the status pill off: no panel
	SetIslandDictPanel(&p, func(string) {})
	defer SetIslandDictPanel(nil, nil)
	pr := DefaultIslandPrefs
	pr.FloatSt = false
	mw.prefs = pr
	dictFeed()
	if dp.open {
		t.Fatal("open with the status pill off")
	}
	// no dictation: it closes by itself
	mw.prefs = DefaultIslandPrefs
	dp.open = true
	SetIslandDictPanel(nil, nil)
	dictFeed()
	if dp.open || dp.p != nil {
		t.Fatal("open with no dictation")
	}
}

// dictCheck checks the frame just drawn: the panel under the pill (over it when the island sits at the bottom), off
// the island and the shortcuts, its buttons and chip where they answer the mouse, drawn into the frame on screen.
func dictCheck(t *testing.T, name string, p IslandDictPanel) {
	t.Helper()
	r, W, H := dp.r, mw.curW, mw.curH
	if r.Right <= r.Left || r.Bottom <= r.Top {
		t.Fatalf("%s: no panel", name)
	}
	if mediaTop() && r.Top < stp.r.Bottom || !mediaTop() && r.Bottom > stp.r.Top {
		t.Fatalf("%s: the panel %v isn't beyond the pill %v", name, r, stp.r)
	}
	over := func(a, b rect) bool {
		return a.Left < b.Right && b.Left < a.Right && a.Top < b.Bottom && b.Top < a.Bottom
	}
	if over(r, rect{0, 0, W, H}) {
		t.Fatalf("%s: the panel %v covers the island %dx%d", name, r, W, H)
	}
	if mw.sideR.Right > mw.sideR.Left && over(r, mw.sideR) {
		t.Fatalf("%s: the panel %v covers the shortcuts %v", name, r, mw.sideR)
	}
	want := 0
	if p.Buttons && p.Listening {
		want += 2
	}
	if p.Lang != "" {
		want++
	}
	n := 0
	for i, tg := range mw.targets {
		if !strings.HasPrefix(tg.act, actDict) {
			continue
		}
		n++
		if !inRect(r, tg.r.Left, tg.r.Top) || !inRect(r, tg.r.Right-1, tg.r.Bottom-1) {
			t.Fatalf("%s: %s at %v outside the panel %v", name, tg.act, tg.r, r)
		}
		if got := mediaHit((tg.r.Left+tg.r.Right)/2, (tg.r.Top+tg.r.Bottom)/2); got != i {
			t.Fatalf("%s: a click on %s hits %d, want %d", name, tg.act, got, i)
		}
	}
	if n != want {
		t.Fatalf("%s: %d buttons, want %d", name, n, want)
	}
	cx, cy := (r.Left+r.Right)/2, r.Top+pxAt(mDictPad, mw.dpi)
	if !mediaOnStatus(cx, cy) {
		t.Fatalf("%s: the mouse on the panel isn't on the pill", name)
	}
	f := mediaFinal()
	px := unsafe.Slice((*uint32)(f.bits), int(f.bw)*int(f.bh))
	x, y := mw.shM+mw.offX+cx, mw.shM+mw.offY+cy
	if x < 0 || y < 0 || x >= f.bw || y >= f.bh || px[int(y)*int(f.bw)+int(x)]>>24 != 0xFF {
		t.Fatalf("%s: the panel isn't drawn in the frame on screen (%d,%d in %dx%d)", name, x, y, f.bw, f.bh)
	}
}
