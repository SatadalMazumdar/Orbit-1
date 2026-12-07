// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"
)

// The voice pill on Windows: its size follows its words, retargeting glides, and (ORBIT_RENDER_OUT=<dir>) how it
// looks: platform.test.exe -test.run VoicePillRender writes PNGs of it there.

func TestVoicePillSize(t *testing.T) {
	noIslandWindow(t)
	defer func() { mw.voice, mw.fontDPI = nil, 0 }()
	mw.dpi, mw.fontDPI, mw.prefs = 96, 0, DefaultIslandPrefs
	ensureMediaFonts()
	mw.voice = &IslandCard{ID: "voice", Style: CardStyleVoice, Accent: "live"}
	w0, h := mediaVoicePx()
	if w0 != mVoiceMinW || h != mVoiceH {
		t.Fatalf("listening: %d×%d, want %d×%d", w0, h, mVoiceMinW, mVoiceH)
	}
	mw.voice.Text = "hey orbit turn it down a little bit please"
	w1, _ := mediaVoicePx()
	if w1 <= w0 || w1 > islandWidthPx(mw.prefs.Width) {
		t.Fatalf("words: width %d (from %d, at most %d)", w1, w0, islandWidthPx(mw.prefs.Width))
	}
	mw.voice.Text += " and then play something from my liked songs on the living room speaker"
	if w2, _ := mediaVoicePx(); w2 != islandWidthPx(mw.prefs.Width) {
		t.Fatalf("a long sentence: width %d, want the island's %d", w2, islandWidthPx(mw.prefs.Width))
	}
	for _, dpi := range []uint32{96, 120, 144, 168} { // words that fit are never cut (rounding at any scale)
		mw.dpi, mw.fontDPI = dpi, 0
		ensureMediaFonts()
		sc := func(v int32) int32 { return pxAt(v, dpi) }
		for _, text := range []string{"", "orbit pause", "orbit open the pod bay doors", "hey orbit turn it down a little bit please"} {
			mw.voice.Text = text
			W, _ := mediaVoicePx()
			l := sc(mVoicePadL) + sc(mVoiceDot) + sc(mVoiceGap)
			if _, over := voiceTextX(l, W-sc(mVoicePadR), mediaTextWidth(mfTitle, voiceText(*mw.voice))); over {
				t.Errorf("%d dpi: %q is cut in a %d px pill", dpi, text, W)
			}
		}
	}
	mw.voice.Text = "hey orbit turn it down a little bit please and then play something from my liked songs on the living room speaker"
	mw.dpi, mw.fontDPI = 144, 0
	ensureMediaFonts()
	if w3, h3 := mediaVoicePx(); w3 != pxAt(islandWidthPx(mw.prefs.Width), 144) || h3 != pxAt(mVoiceH, 144) {
		t.Fatalf("1.5×: %d×%d", w3, h3)
	}
}

// New words while the pill moves: it carries on from where it is at the speed it had, instead of stopping dead.
func TestVoiceRetargetGlides(t *testing.T) {
	noIslandWindow(t)
	defer func() { mw.animating, mw.springOn = false, false }()
	mw.anim, mw.animating, mw.springOn = true, false, false
	mw.curW, mw.curH, mw.toW, mw.toH, mw.alpha, mw.toA, mw.toPh, mw.fromPh = 150, 38, 150, 38, 1, 1, phaseVoice, phaseVoice
	mediaRetarget(300, 38) // at rest: only the size moves
	if !mw.animating || !mw.springOn || mw.fromPh != phaseVoice || contentAlpha() != 1 {
		t.Fatal("at rest: a size-only motion, no cross-fade")
	}
	time.Sleep(60 * time.Millisecond)
	mediaStep()
	w1 := mw.curW
	if w1 <= 150 || w1 >= 300 {
		t.Fatalf("60 ms in: %d", w1)
	}
	_, v := mw.springW.state(time.Now())
	mediaRetarget(340, 38)
	_, v2 := mw.springW.state(time.Now())
	if v2 < v*0.8 || v2 <= 0 {
		t.Fatalf("retargeting lost the speed: %v → %v px/s", v, v2)
	}
	mediaStep()
	if d := mw.curW - w1; d < -1 || d > 20 {
		t.Fatalf("retargeting jumped: %d → %d", w1, mw.curW)
	}
	deadline := time.Now().Add(2 * time.Second)
	for mw.animating && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		mediaStep()
	}
	if mw.animating || mw.curW != 340 || mw.springOn {
		t.Fatalf("not settled: animating %v, width %d", mw.animating, mw.curW)
	}
}

func TestVoicePillRender(t *testing.T) {
	dir := os.Getenv("ORBIT_RENDER_OUT")
	if dir == "" {
		t.Skip("ORBIT_RENDER_OUT not set")
	}
	noIslandWindow(t)
	texts := []struct{ name, text, accent string }{
		{"listening", "", "live"},
		{"short", "orbit pause", "live"},
		{"long", "hey orbit turn it down a little bit please", "live"},
		{"longer", "hey orbit turn it down a little bit please and then play my liked songs on the speaker", "live"},
		{"done", "orbit pause", ""},
		{"failed", "orbit open the pod bay doors", "bad"},
	}
	for _, layout := range []string{LayoutClassic, LayoutMinimal} {
		prefs := DefaultIslandPrefs
		prefs.Layout, prefs.Design = layout, layout
		for _, dark := range []bool{true, false} {
			for _, dpi := range []uint32{96, 144} {
				for _, tx := range texts {
					mw.dpi, mw.dark, mw.anim, mw.fontDPI, mw.prefs = dpi, dark, true, 0, prefs
					ensureMediaFonts()
					mw.item, mw.hover, mw.cards, mw.mini, mw.row, mw.more = nil, -1, nil, nil, nil, nil
					mediaSetArt("")
					mw.voice = &IslandCard{ID: "voice", Kind: "info", Icon: "mic", Style: CardStyleVoice, Text: tx.text, Accent: tx.accent}
					mw.curW, mw.curH = mediaVoicePx()
					mw.fromPh, mw.toPh, mw.prog, mw.animating, mw.alpha = phaseVoice, phaseVoice, 1, false, 1
					mediaRender()
					o := mediaFinal()
					if o.bits == nil {
						t.Fatal("no frame")
					}
					img := backdrop(int(o.bw)+40, int(o.bh)+40, dark)
					px := unsafe.Slice((*uint32)(o.bits), int(o.bw)*int(o.bh))
					for y := range int(o.bh) {
						for x := range int(o.bw) {
							p := px[y*int(o.bw)+x]
							a := p >> 24
							if a == 0 {
								continue
							}
							d := img.RGBAAt(x+20, y+20)
							ch := func(sh uint, under uint8) uint8 {
								return uint8(min((p>>sh&0xFF)+uint32(under)*(255-a)/255, 255))
							}
							img.SetRGBA(x+20, y+20, color.RGBA{ch(16, d.R), ch(8, d.G), ch(0, d.B), 255})
						}
					}
					theme := map[bool]string{true: "dark", false: "light"}[dark]
					name := filepath.Join(dir, "voice-"+layout+"-"+theme+"-"+map[uint32]string{96: "1x", 144: "15x"}[dpi]+"-"+tx.name+".png")
					out, err := os.Create(name)
					if err != nil {
						t.Fatal(err)
					}
					png.Encode(out, img)
					out.Close()
				}
			}
		}
	}
	mw.voice = nil
	mw.free()
	mw.out.free()
	mw.sideC.free()
	mw.sideOut.free()
	mw.comp.free()
	mw.final = nil
}
