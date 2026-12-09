// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// shapeOK: the client's picture area (client minus pads) has the shape's proportions, to a rounding px.
func shapeOK(cw, ch int32, s AppShape, dpi uint32) bool {
	aw, ah := cw-appPx(s.PadW, dpi), ch-appPx(s.PadH, dpi)
	d := int64(aw)*int64(s.H) - int64(ah)*int64(s.W)
	return d >= -int64(max(s.W, s.H)) && d <= int64(max(s.W, s.H))
}

func TestLockSizing(t *testing.T) {
	s := AppShape{W: 9, H: 16, PadH: 40}
	for _, dpi := range []uint32{96, 144, 192} {
		fw, fh := appPx(16, dpi), appPx(39, dpi) // a frame and title bar
		ph := appPx(40, dpi)
		minW, minH := appPx(appMinW, dpi), appPx(appMinH, dpi)
		// 450×800 picture px under the toolbar, at 100,100
		r0 := appRect{100, 100, 100 + fw + 450, 100 + fh + ph + 800}
		for edge := sizeLeft; edge <= sizeBottomRight; edge++ {
			for _, d := range []int32{90, -90, 400, -2000} { // grow, shrink, a lot, past the minimum
				r := r0
				switch edge {
				case sizeLeft:
					r.L -= d
				case sizeRight:
					r.R += d
				case sizeTop:
					r.T -= d
				case sizeBottom:
					r.B += d
				case sizeTopLeft:
					r.L, r.T = r.L-d, r.T-d/3
				case sizeTopRight:
					r.R, r.T = r.R+d/3, r.T-d
				case sizeBottomLeft:
					r.L, r.B = r.L-d, r.B+d/3
				case sizeBottomRight:
					r.R, r.B = r.R+d/3, r.B+d
				}
				got := lockSizing(r, edge, fw, fh, s, dpi, minW, minH)
				name := fmt.Sprintf("dpi %d edge %d by %d: %+v", dpi, edge, d, got)
				cw, ch := got.R-got.L-fw, got.B-got.T-fh
				if !shapeOK(cw, ch, s, dpi) {
					t.Errorf("%s: client %d×%d off the shape", name, cw, ch)
				}
				if cw < minW || ch < minH {
					t.Errorf("%s: client %d×%d under the minimum", name, cw, ch)
				}
				// the opposite corner stays where it was
				left := edge == sizeLeft || edge == sizeTopLeft || edge == sizeBottomLeft
				top := edge == sizeTop || edge == sizeTopLeft || edge == sizeTopRight
				if left && got.R != r0.R || !left && got.L != r0.L || top && got.B != r0.B || !top && got.T != r0.T {
					t.Errorf("%s: moved the fixed corner of %+v", name, r0)
				}
				// the dragged side is where the mouse put it, unless the other side leads or the minimum holds
				if d > 0 && d < 1000 {
					switch edge {
					case sizeLeft:
						if got.L != r.L {
							t.Errorf("%s: left %d, dragged to %d", name, got.L, r.L)
						}
					case sizeRight:
						if got.R != r.R {
							t.Errorf("%s: right %d, dragged to %d", name, got.R, r.R)
						}
					case sizeTop:
						if got.T != r.T {
							t.Errorf("%s: top %d, dragged to %d", name, got.T, r.T)
						}
					case sizeBottom:
						if got.B != r.B {
							t.Errorf("%s: bottom %d, dragged to %d", name, got.B, r.B)
						}
					case sizeTopRight, sizeBottomRight: // the height grew more: it leads
						if top && got.T != r.T || !top && got.B != r.B {
							t.Errorf("%s: the height didn't lead (dragged %+v)", name, r)
						}
					case sizeTopLeft, sizeBottomLeft: // the width grew more: it leads
						if got.L != r.L {
							t.Errorf("%s: the width didn't lead (dragged %+v)", name, r)
						}
					}
				}
			}
		}
	}
	// worked through at 150 %: toolbar 60 px; the bottom edge 160 px lower → 960 picture px high → 540 wide
	r := lockSizing(appRect{0, 0, 16 + 450, 39 + 60 + 960}, sizeBottom, 16, 39, s, 144, 360, 480)
	if r != (appRect{0, 0, 16 + 540, 39 + 60 + 960}) {
		t.Errorf("150 %%, bottom: %+v", r)
	}
	// the right edge dragged to 10 px: the minimum (360 px at 150 %) and its height
	r = lockSizing(appRect{0, 0, 16 + 10, 1000}, sizeRight, 16, 39, s, 144, 360, 480)
	if r != (appRect{0, 0, 16 + 360, 39 + 60 + 640}) {
		t.Errorf("150 %%, minimum: %+v", r)
	}
	// side pads (a toolbar on the left) at 200 %
	side := AppShape{W: 16, H: 9, PadW: 48}
	r = lockSizing(appRect{0, 0, 10 + 96 + 1600, 1000}, sizeRight, 10, 30, side, 192, 480, 640)
	if r != (appRect{0, 0, 10 + 96 + 1600, 30 + 900}) {
		t.Errorf("200 %%, side pads: %+v", r)
	}
	// no shape: untouched
	if r := lockSizing(appRect{1, 2, 3, 4}, sizeRight, 0, 0, AppShape{}, 96, 0, 0); r != (appRect{1, 2, 3, 4}) {
		t.Errorf("no shape: %+v", r)
	}
}

func TestShapeClient(t *testing.T) {
	s := AppShape{W: 9, H: 16, PadH: 40}
	// keeps the height: 840 high = 800 picture → 450 wide
	if cw, ch := shapeClient(840, s, 96, 240, 320, 2000, 2000); cw != 450 || ch != 840 {
		t.Errorf("keep height: %d×%d", cw, ch)
	}
	// at 200 %: pads are 80 px
	if cw, ch := shapeClient(1680, s, 192, 480, 640, 4000, 4000); cw != 900 || ch != 1680 {
		t.Errorf("200 %%: %d×%d", cw, ch)
	}
	// a landscape shape on a narrow work area: made narrower, same shape
	l := AppShape{W: 16, H: 9, PadH: 40}
	if cw, ch := shapeClient(1000, l, 96, 240, 320, 1200, 2000); cw != 1200 || !shapeOK(cw, ch, l, 96) || ch != 40+675 {
		t.Errorf("too wide: %d×%d", cw, ch)
	}
	// too tall for the work area
	if cw, ch := shapeClient(3000, s, 96, 240, 320, 2000, 1000); ch != 1000 || !shapeOK(cw, ch, s, 96) {
		t.Errorf("too tall: %d×%d", cw, ch)
	}
	// too small: the minimum, same shape
	if cw, ch := shapeClient(100, s, 96, 240, 320, 2000, 2000); cw < 240 || ch < 320 || !shapeOK(cw, ch, s, 96) {
		t.Errorf("too small: %d×%d", cw, ch)
	}
}

func TestFitClient(t *testing.T) {
	cases := []struct{ cw, ch, maxW, maxH, w, h int32 }{
		{412, 915, 1920, 1040, 412, 915},   // fits
		{618, 1373, 1920, 1040, 468, 1040}, // a 1080p work area at 150 %: same proportions, as tall as it can
		{2000, 500, 1000, 1000, 1000, 320}, // too wide: narrower, then the minimum height
		{100, 100, 1000, 1000, 240, 320},   // the minimum
		{412, 915, 200, 300, 200, 300},     // a work area smaller than the minimum: the work area
	}
	for _, c := range cases {
		if w, h := fitClient(c.cw, c.ch, 240, 320, c.maxW, c.maxH); w != c.w || h != c.h {
			t.Errorf("%d×%d in %d×%d: %d×%d, want %d×%d", c.cw, c.ch, c.maxW, c.maxH, w, h, c.w, c.h)
		}
	}
}

func TestPlaceVisible(t *testing.T) {
	work := appRect{0, 0, 1920, 1040}
	cases := []struct {
		r    appRect
		want bool
	}{
		{appRect{100, 100, 600, 1000}, true},
		{appRect{1880, 100, 2380, 1000}, true},     // 40 px of it on the right edge
		{appRect{1900, 100, 2400, 1000}, false},    // 20 px: can't be grabbed
		{appRect{100, -500, 600, 400}, false},      // the title bar above the screen
		{appRect{100, 1030, 600, 1900}, false},     // below it
		{appRect{-3000, 100, -2500, 900}, false},   // a monitor that isn't there any more
		{appRect{100, 100, 100, 100}, false},       // empty
		{appRect{-400, 0, 100, 900}, true},         // half off the left edge
		{appRect{100, 1040 - 16, 600, 1900}, true}, // 16 px of the title bar
	}
	for _, c := range cases {
		if got := placeVisible(c.r, work, 32); got != c.want {
			t.Errorf("%+v: %v", c.r, got)
		}
	}
}

func TestAppPlaces(t *testing.T) {
	dir := t.TempDir()
	old := appPlacesPath
	appPlacesPath = func() string { return filepath.Join(dir, "app-windows.json") }
	t.Cleanup(func() { appPlacesPath = old })
	if _, ok := loadAppPlace("phone1", "com.google.android.youtube"); ok {
		t.Fatal("remembered before anything was saved")
	}
	saveAppPlace("phone1", "com.google.android.youtube", appPlace{X: -1200, Y: 40, W: 412, H: 955})
	p, ok := loadAppPlace("phone1", "com.google.android.youtube")
	if !ok || p.X != -1200 || p.Y != 40 || p.W != 412 || p.H != 955 || p.At == 0 {
		t.Fatalf("loaded %+v %v", p, ok)
	}
	if _, ok := loadAppPlace("phone2", "com.google.android.youtube"); ok {
		t.Fatal("another phone's app")
	}
	b, _ := os.ReadFile(appPlacesPath())
	if strings.Contains(string(b), "phone1") || strings.Contains(string(b), "youtube") {
		t.Fatalf("the file names the phone or the app: %s", b)
	}
	// it stays small: the oldest go
	for i := range appPlacesMax + 10 {
		saveAppPlace("p", fmt.Sprintf("com.app.n%d", i), appPlace{W: 1, H: 1})
	}
	if n := len(readAppPlaces()); n != appPlacesMax {
		t.Fatalf("%d entries", n)
	}
	// a broken file is no place, and is replaced on the next save
	os.WriteFile(appPlacesPath(), []byte("{not json"), 0o600)
	if _, ok := loadAppPlace("p", "com.app.n70"); ok {
		t.Fatal("from a broken file")
	}
	saveAppPlace("p", "com.app.x", appPlace{W: 300, H: 500})
	if _, ok := loadAppPlace("p", "com.app.x"); !ok {
		t.Fatal("not saved over a broken file")
	}
}

func TestIconPixels(t *testing.T) {
	enc := func(w, h int, c color.Color) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				img.Set(x, y, c)
			}
		}
		var b bytes.Buffer
		png.Encode(&b, img)
		return b.Bytes()
	}
	px := iconPixels(enc(96, 96, color.NRGBA{255, 0, 0, 255}), 16)
	if len(px) != 256 {
		t.Fatalf("%d px", len(px))
	}
	for i, p := range px {
		if p != 0xFFFF0000 {
			t.Fatalf("px %d: %#x", i, p)
		}
	}
	// straight alpha survives the averaging: half-transparent blue stays blue
	if p := iconPixels(enc(48, 48, color.NRGBA{0, 0, 255, 128}), 20)[0]; p>>24 < 127 || p>>24 > 129 || p&0xFFFFFF != 0x0000FF {
		t.Errorf("half alpha: %#x", p)
	}
	// wide: centred, transparent above and below
	px = iconPixels(enc(96, 48, color.NRGBA{0, 255, 0, 255}), 16)
	if px[0] != 0 || px[8*16+8] != 0xFF00FF00 || px[15*16] != 0 {
		t.Errorf("wide: top %#x middle %#x bottom %#x", px[0], px[8*16+8], px[15*16])
	}
	for _, bad := range [][]byte{nil, []byte("not a png"), enc(1025, 1, color.Black)} {
		if iconPixels(bad, 16) != nil {
			t.Errorf("%.10q decoded", bad)
		}
	}
}
