// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// No window is made here: only an icon handle and the frame maths Windows answers without one.

func TestAppWindowIconHandle(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 48, 48))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	img.Set(0, 0, color.Transparent)
	var b bytes.Buffer
	png.Encode(&b, img)
	for _, size := range []int{16, 24, 32, 48, 64} {
		h := iconFromPixels(size, iconPixels(b.Bytes(), size))
		if h == 0 {
			t.Fatalf("no icon at %d px", size)
		}
		procDestroyIcon.Call(h)
	}
}

func TestAppOuter(t *testing.T) {
	for _, dpi := range []uint32{96, 120, 144, 192} {
		work := rect{0, 0, appPx(1920, dpi), appPx(1040, dpi)} // a 1080p screen's work area, in px at that scale
		fw, fh := outerSize(0, 0, dpi)
		if fw <= 0 || fh <= 0 {
			t.Fatalf("frame at %d: %d×%d", dpi, fw, fh)
		}
		ww, wh := appOuter(412, 915, dpi, work)
		if ww > work.Right || wh > work.Bottom {
			t.Errorf("%d dpi: %d×%d outside the work area", dpi, ww, wh)
		}
		cw, ch := ww-fw, wh-fh
		if d := int64(cw)*915 - int64(ch)*412; d < -915 || d > 915 {
			t.Errorf("%d dpi: client %d×%d isn't 412:915", dpi, cw, ch)
		}
		if dpi == 96 && (cw != 412 || ch != 915) {
			t.Errorf("100 %%: client %d×%d", cw, ch)
		}
	}
}
