// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import "testing"

// The timer pill is as wide as its words need; words that can't fit at all don't show (only the icon), on Windows
// (miniPillW) and in the Mac's wings (mxMiniRoom). Never cut-off words.
func TestMiniPillRoom(t *testing.T) {
	for _, c := range []struct {
		tw, chrome, minW, maxW, w int32
		words                     bool
	}{
		{40, 43, 112, 360, 112, true},   // a time: the least width
		{72, 43, 104, 360, 115, true},   // "Recording" in the slim pill: wider
		{400, 43, 104, 360, 104, false}, // too long for island.width: the icon alone
		{60, 43, 112, 100, 112, true},   // a least width above island.width still holds what fits in it
	} {
		if w, words := miniPillW(c.tw, c.chrome, c.minW, c.maxW); w != c.w || words != c.words {
			t.Errorf("miniPillW(%d, %d, %d, %d) = %d %v, want %d %v", c.tw, c.chrome, c.minW, c.maxW, w, words, c.w, c.words)
		}
	}
	if r, words := mxMiniRoom(38); r != mxWingTimeRoom || !words { // 1:02:03
		t.Errorf("a time: %d %v", r, words)
	}
	if r, words := mxMiniRoom(56); r < 56+2+mxWingsPad || !words { // "Recording" at 11 pt semibold, about 53 pt
		t.Errorf("Recording: %d %v", r, words)
	}
	if _, words := mxMiniRoom(200); words {
		t.Error("words wider than the most a wing grows show")
	}
}
