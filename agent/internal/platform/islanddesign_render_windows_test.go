// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"
)

// TestRenderIslandDesigns draws every design with the real Windows renderer, in the states the dashboard's picker
// stands for, into <design>-<state>-<theme>.png (on a desktop-like backdrop, at 1×) for contact sheets:
// ORBIT_RENDER_DESIGNS=<dir> island.test.exe -test.run RenderIslandDesigns (from WSL, as TestRenderMediaIslandFrames
// says, with WSLENV=ORBIT_RENDER_DESIGNS/w). It also draws the incoming call's island (call-ringing-<theme>.png),
// which no design restyles. Skipped otherwise.
func TestRenderIslandDesigns(t *testing.T) {
	dir := os.Getenv("ORBIT_RENDER_DESIGNS")
	if dir == "" {
		t.Skip("ORBIT_RENDER_DESIGNS not set")
	}
	noIslandWindow(t)
	defer func() {
		mw.cards, mw.item, mw.batts, mw.mons, mw.pos = nil, nil, nil, nil, nil
		mw.free()
		mw.out.free()
		mw.sideC.free()
		mw.sideOut.free()
		mw.comp.free()
		mw.final = nil
		cp.cards = nil
		cp.pillCanvas.free()
	}()
	song := &MediaIslandItem{DeviceID: "ph1", Device: "Pixel 8", App: "Spotify", Title: "Midnight City", Artist: "M83",
		Playing: true, PositionMs: 95_000, DurationMs: 243_000, At: time.Now(), CanPrev: true, CanNext: true, Start: 1}
	job := IslandCard{ID: "job", Kind: "job", Icon: "check", Title: "Build finished", Text: "orbit-agent · 2 min 14 s",
		Buttons: []IslandButton{{ID: "open", Label: "Open", Primary: true}, {ID: "logs", Label: "Logs"}}}
	type state struct {
		name  string
		phase islandPhase
		time  bool
		item  *MediaIslandItem
		cards []IslandCard
	}
	states := []state{{"idle", phaseBar, false, nil, nil}, {"idle-time", phaseBar, true, nil, nil},
		{"media", phaseExpanded, false, song, nil}, {"card", phaseExpanded, false, nil, []IslandCard{job}},
		{"answer", phaseExpanded, false, nil, []IslandCard{answerCard(answerShort, false, "", "")}}}
	for _, dark := range []bool{true, false} {
		theme := map[bool]string{true: "dark", false: "light"}[dark]
		for _, d := range islandDesigns {
			for _, st := range states {
				p := DefaultIslandPrefs
				p.Design, p.Layout, p.ShowTime = d.ID, d.Layout, st.time
				mw.dpi, mw.sysDark, mw.anim, mw.fontDPI, mw.prefs = 96, dark, true, 0, p
				mediaApplyTheme()
				mw.item, mw.hover, mw.busy, mw.err, mw.cards, mw.mini, mw.batts = st.item, -1, "", "", st.cards, nil, nil
				mw.shortcuts, mw.row, mw.more, mw.sc, mw.inside = nil, nil, nil, shortcutUI{}, false
				mediaSetArt("")
				ensureMediaFonts()
				w, h := mediaSizes(st.phase)
				mw.curW, mw.curH, mw.alpha, mw.prog = w, h, 1, 1
				mw.fromPh, mw.toPh, mw.phase, mw.animating = st.phase, st.phase, st.phase, false
				mediaRender()
				o := mediaFinal()
				if o == nil || o.bits == nil {
					t.Fatalf("%s %s: no frame", d.ID, st.name)
				}
				writeOver(t, filepath.Join(dir, d.ID+"-"+st.name+"-"+theme+".png"), o, dark)
			}
		}
		// the incoming call: the call island (callpopup_windows.go), the same in every design
		cp.dpi, cp.dark, cp.foldAmt, cp.fontDPI = 96, dark, 0, 0
		cp.cards = []islCard{{IslandCall: IslandCall{PhoneID: "ph1", Phone: "Pixel 8", Caller: "Alex Morgan", Incoming: true,
			State: "ringing", Since: time.Now()}, key: "c|ph1", kind: kRinging}}
		pw, ph := pillSize(&cp.cards[0])
		cp.curW, cp.curH = pw, ph
		islandRender()
		writeOver(t, filepath.Join(dir, "call-ringing-"+theme+".png"), &cp.pillCanvas, dark)
	}
}

// writeOver writes frame c over the backdrop (20 px around it) to path.
func writeOver(t *testing.T, path string, c *pillCanvas, dark bool) {
	img := backdrop(int(c.bw)+40, int(c.bh)+40, dark)
	px := unsafe.Slice((*uint32)(c.bits), int(c.bw)*int(c.bh))
	for y := range int(c.bh) {
		for x := range int(c.bw) {
			p := px[y*int(c.bw)+x]
			a := p >> 24
			if a == 0 {
				continue
			}
			u := img.RGBAAt(x+20, y+20)
			ch := func(sh uint, under uint8) uint8 { // premultiplied over
				return uint8(min((p>>sh&0xFF)+uint32(under)*(255-a)/255, 255))
			}
			img.SetRGBA(x+20, y+20, color.RGBA{ch(16, u.R), ch(8, u.G), ch(0, u.B), 255})
		}
	}
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if err := png.Encode(out, image.Image(img)); err != nil {
		t.Fatal(err)
	}
}
