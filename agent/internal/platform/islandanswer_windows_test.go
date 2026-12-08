// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"
)

// The answer card on Windows: its height follows its lines (six at most), and (ORBIT_RENDER_OUT=<dir>) how it
// looks: platform.test.exe -test.run AnswerCardRender writes PNGs of it there.

const (
	answerShort = "Paris is the capital of France."
	answerLong  = "The Moon is about 384,400 kilometres from Earth on average. Its orbit is an ellipse, so the distance " +
		"changes from about 363,300 kilometres at its closest to about 405,500 at its farthest. Light takes a little over " +
		"a second to cross it, and the Apollo astronauts took about three days. The Moon is also slowly drifting away, by " +
		"about 3.8 centimetres a year, as tides move energy from Earth's spin into its orbit. That is why eclipses will " +
		"look different in a few hundred million years, when the Moon will be too far away to cover the whole Sun."
	// an answer in Hindi and English (PROTOCOL 49.15): Devanagari comes from GDI's fallback font, Segoe UI has none
	answerHindi = "कल पेरिस में बारिश हो सकती है, तापमान लगभग 12°C रहेगा। Weather app में hourly forecast देख लीजिए, " +
		"और बाहर जाते समय छाता साथ रखें।"
)

var answerBtns = []IslandButton{{ID: "copy", Label: "Copy"}, {ID: "close", Label: "Close"}}

func answerCard(text string, tail bool, accent, note string) IslandCard {
	return IslandCard{ID: "voice-claude", Kind: "info", Icon: "message", Title: "Claude", Style: CardStyleAnswer, Text: text,
		Tail: tail, Accent: accent, Note: note, Buttons: answerBtns}
}

func TestAnswerCardSize(t *testing.T) {
	noIslandWindow(t)
	defer func() { mw.cards, mw.fontDPI, mw.ansLines, mw.ansKey = nil, 0, nil, answerKey{} }()
	mw.dpi, mw.fontDPI, mw.prefs, mw.item = 96, 0, DefaultIslandPrefs, nil
	ensureMediaFonts()
	mw.cards = []IslandCard{answerCard(answerShort, false, "", "")}
	w, h1 := mediaSizes(phaseExpanded)
	if w != mAnswerW || h1 != mAnswerTop+mAnswerLine+mAnswerBtnY+mCardBtn+mAnswerBot {
		t.Fatalf("short: %d×%d", w, h1)
	}
	mw.cards = []IslandCard{answerCard(answerLong, false, "", "")}
	_, h6 := mediaSizes(phaseExpanded)
	if h6 != h1+5*mAnswerLine {
		t.Fatalf("long: height %d, want six lines (%d)", h6, h1+5*mAnswerLine)
	}
	lines := answerLayout(mw.cards[0], pxAt(w, 96))
	if !strings.HasSuffix(lines[5], "…") || !strings.HasPrefix(lines[0], "The Moon") {
		t.Fatalf("done: %q", lines)
	}
	mw.cards[0].Tail = true // streaming: the newest lines
	lines = answerLayout(mw.cards[0], pxAt(w, 96))
	if !strings.HasSuffix(lines[5], "whole Sun.") || strings.HasPrefix(lines[0], "The Moon") {
		t.Fatalf("streaming: %q", lines)
	}
	for _, dpi := range []uint32{120, 144, 168} { // every line fits at any scale
		mw.dpi, mw.fontDPI = dpi, 0
		ensureMediaFonts()
		W := pxAt(mediaOpenW(), dpi)
		for _, l := range answerLayout(mw.cards[0], W) {
			if mediaTextWidth(mfBody, l) > W-2*pxAt(mAnswerPad, dpi) {
				t.Errorf("%d dpi: %q is too wide", dpi, l)
			}
		}
	}
}

func TestAnswerCardRender(t *testing.T) {
	dir := os.Getenv("ORBIT_RENDER_OUT")
	if dir == "" {
		t.Skip("ORBIT_RENDER_OUT not set")
	}
	noIslandWindow(t)
	cards := []struct {
		name string
		card IslandCard
	}{
		{"short", answerCard(answerShort, false, "", "")},
		{"long", answerCard(answerLong, false, "", "")},
		{"hindi", answerCard(answerHindi, false, "", "")},
		{"streaming", answerCard(answerLong[:330], true, "", "")},
		{"streaming-tool", answerCard("Let me check the forecast for Paris.", true, "", "Searching the web…")},
		{"listening", answerCard(answerShort+" It has been since the 10th century.", false, "live", "Listening…")},
	}
	for _, layout := range []string{LayoutClassic, LayoutMinimal} {
		prefs := DefaultIslandPrefs
		prefs.Look = lookOf(layout)
		for _, dark := range []bool{true, false} {
			for _, dpi := range []uint32{96, 144} {
				for _, cc := range cards {
					mw.dpi, mw.dark, mw.anim, mw.fontDPI, mw.prefs = dpi, dark, true, 0, prefs
					ensureMediaFonts()
					mw.item, mw.hover, mw.mini, mw.row, mw.more, mw.voice = nil, -1, nil, nil, nil, nil
					mediaSetArt("")
					mw.cards = []IslandCard{cc.card}
					w, h := mediaSizes(phaseExpanded)
					mw.curW, mw.curH = pxAt(w, dpi), pxAt(h, dpi)
					mw.fromPh, mw.toPh, mw.prog, mw.animating, mw.alpha = phaseExpanded, phaseExpanded, 1, false, 1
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
					name := filepath.Join(dir, "answer-"+layout+"-"+theme+"-"+map[uint32]string{96: "1x", 144: "15x"}[dpi]+"-"+cc.name+".png")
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
	mw.cards, mw.ansLines, mw.ansKey = nil, nil, answerKey{}
	mw.free()
	mw.out.free()
	mw.sideC.free()
	mw.sideOut.free()
	mw.comp.free()
	mw.final = nil
}
