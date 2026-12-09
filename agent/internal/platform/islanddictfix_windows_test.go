// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Fix part of the dictation panel on Windows, off screen (no window, no key sent, nothing takes the focus): typed
// dictations with Fix (and Copy once fixed), one being fixed (its caret, Save and Cancel), the Learned line with
// Undo, and typed ones above a dictation being spoken. Fix starts editing it; keys edit it; Enter sends the fix; Esc
// sends that it was cancelled; Undo goes to the agent. With ORBIT_RENDER_STATUS=<dir> it writes the frames as PNGs.
func TestIslandDictFix(t *testing.T) {
	noIslandWindow(t)
	defer statusCleanup()
	defer dictFixFree()
	old := dictRefresh
	dictRefresh = func() {}
	defer func() { dictRefresh = old }()
	dir := os.Getenv("ORBIT_RENDER_STATUS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sign := IslandStatus{ID: "dictate", Icon: "check", Accent: "live", Words: "Typed: click to fix", Panel: true, Sign: SignDone}
	typed := []IslandDictTyped{{ID: 1, Text: "We moved the ignite app to cube netties last week. "},
		{ID: 2, Text: "It sits on V Senine and has about two million people, most of them in the old town by the river. "}}
	fixed := []IslandDictTyped{typed[0], {ID: 2, Text: "It sits on the Seine and has about two million people. ", Fixed: true}}
	panels := map[string]IslandDictPanel{
		"typed":   {Typed: typed},
		"learned": {Typed: fixed, Learned: "Learned: V Senine → the Seine", Undo: true},
		"fixing":  {Typed: typed},
		"talking": {Typed: typed[:1], Text: "And send it on friday", Listening: true, Buttons: true, Lang: "English"},
	}
	var acts []string
	render := func(name string, p IslandDictPanel, layout string, ph islandPhase, dark bool) {
		t.Helper()
		dp.p, dp.on, dp.open = &p, func(a string) { acts = append(acts, a) }, true
		statusSet([]IslandStatus{sign})
		f := lookRender(lookShot{look: lookOf(layout), dpi: 96, dark: dark, phase: ph, song: true, sc: "beside"})
		if dp.r.Right <= dp.r.Left {
			t.Fatalf("%s: no panel", name)
		}
		for i, tg := range mw.targets {
			if !strings.HasPrefix(tg.act, actDict) {
				continue
			}
			if !inRect(dp.r, tg.r.Left, tg.r.Top) || !inRect(dp.r, tg.r.Right-1, tg.r.Bottom-1) {
				t.Fatalf("%s: %s at %v outside the panel %v", name, tg.act, tg.r, dp.r)
			}
			if got := mediaHit((tg.r.Left+tg.r.Right)/2, (tg.r.Top+tg.r.Bottom)/2); got != i {
				t.Fatalf("%s: a click on %s hits %d, want %d", name, tg.act, got, i)
			}
		}
		if dir != "" {
			writeOver(t, filepath.Join(dir, name+".png"), f, dark)
		}
	}
	targets := func() []string {
		var out []string
		for _, tg := range mw.targets {
			if strings.HasPrefix(tg.act, actDict) {
				out = append(out, tg.text)
			}
		}
		return out
	}
	for _, layout := range []string{LayoutMinimal, LayoutClassic} {
		for _, ph := range []islandPhase{phaseBar, phaseExpanded} {
			for _, kind := range []string{"typed", "learned", "fixing", "talking"} {
				for _, dark := range []bool{true, false} {
					dfx.ed = nil
					if kind == "fixing" {
						dfx.ed = newDictEditor(typed[1])
						dfx.ed.text = []rune("It sits on the Seine and has about two million people, most of them in the old town by the river.")
						dfx.ed.at = 18
					}
					name := fmt.Sprintf("fix-%s-%s-%s-%s", layout, map[islandPhase]string{phaseBar: "tucked", phaseExpanded: "open"}[ph],
						kind, map[bool]string{true: "dark", false: "light"}[dark])
					render(name, panels[kind], layout, ph, dark)
				}
			}
		}
	}
	dfx.ed = nil

	// the buttons: Fix on each typed one; Copy once fixed; Undo with what was learned; Save and Cancel while fixing
	render("check-typed", panels["typed"], LayoutMinimal, phaseBar, true)
	if got := strings.Join(targets(), ","); got != "Fix,Fix" {
		t.Fatalf("typed: %s", got)
	}
	render("check-learned", panels["learned"], LayoutMinimal, phaseBar, true)
	if got := strings.Join(targets(), ","); got != "Fix,Fix,Copy,Undo" {
		t.Fatalf("learned: %s", got)
	}

	// Fix: editing starts (no window here: nothing comes to the front), keys edit, Enter sends the fix
	p := panels["typed"]
	dp.p, dp.open = &p, true
	render("check-typed", p, LayoutMinimal, phaseBar, true)
	for _, tg := range mw.targets {
		if tg.act == actDict+dictActWith(DictActFix, 1, "") {
			mediaClick(tg)
		}
	}
	if dfx.ed == nil || dfx.ed.id != 1 {
		t.Fatal("Fix didn't start editing")
	}
	render("check-fixing", p, LayoutMinimal, phaseBar, true)
	if got := strings.Join(targets(), ","); got != "Save,Cancel" {
		t.Fatalf("fixing: %s", got)
	}
	dictFixKey(wmKeyDown, dfxHome)
	for range len("We moved the ") {
		dictFixKey(wmKeyDown, dfxRight)
	}
	for range len("ignite") {
		dictFixKey(wmKeyDown, dfxDelete)
	}
	for _, r := range "Ignyte" {
		dictFixKey(dfxChar, uintptr(r))
	}
	got := make(chan string, 4)
	dp.on = func(a string) { got <- a }
	dictFixKey(wmKeyDown, dfxEnter)
	if a := <-got; a != dictActWith(DictActFixed, 1, "We moved the Ignyte app to cube netties last week.") {
		t.Fatalf("sent %q", a)
	}
	if dfx.ed != nil || dictFixKey(wmKeyDown, dfxLeft) {
		t.Fatal("still editing after Enter")
	}
	// Esc cancels; the panel closing ends it too; another window coming to the front too
	dictFixBegin(2)
	<-got
	dictFixKey(wmKeyDown, dfxEsc)
	if a := <-got; a != dictActWith(DictActFixOff, 2, "") || dfx.ed != nil {
		t.Fatalf("Esc sent %q", a)
	}
	dictFixBegin(2)
	<-got
	dictFixActive(false)
	if a := <-got; a != dictActWith(DictActFixOff, 2, "") || dfx.ed != nil {
		t.Fatalf("deactivated: %q", a)
	}
	dictFixBegin(2)
	<-got
	dp.open = false
	dictFixGone()
	if a := <-got; a != dictActWith(DictActFixOff, 2, "") || dfx.ed != nil {
		t.Fatalf("closed: %q", a)
	}
	// Undo goes to the agent
	lp := panels["learned"]
	dp.p, dp.open = &lp, true
	render("check-learned", lp, LayoutMinimal, phaseBar, true)
	dp.on = func(a string) { got <- a }
	for _, tg := range mw.targets {
		if tg.text == "Undo" {
			mediaClick(tg)
		}
	}
	if a := <-got; a != dictActWith(DictActUndo, 0, "") {
		t.Fatalf("Undo sent %q", a)
	}
}
