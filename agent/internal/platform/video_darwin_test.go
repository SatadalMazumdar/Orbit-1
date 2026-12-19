// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"image"
	"os"
	"strings"
	"testing"
	"time"
)

// VideoToolbox encodes NV12 frames into Annex B access units: SPS and PPS before the first (an IDR), one access unit
// per frame, a forced IDR when asked, bitrate changes taken. Needs no permission, so it runs on CI's Macs (the
// software encoder when the machine has no hardware one).
func TestOpenH264Darwin(t *testing.T) {
	const w, h = 320, 240
	for _, sw := range []bool{false, true} {
		enc, err := OpenH264(EncoderOptions{W: w, H: h, FPS: 30, Kbps: 1000, Software: sw})
		if err != nil {
			if sw {
				t.Fatalf("software encoder: %v", err)
			}
			t.Logf("no hardware encoder here: %v", err)
			continue
		}
		info := enc.Info()
		if !strings.HasPrefix(info.Name, "VideoToolbox") {
			t.Errorf("Info().Name = %q", info.Name)
		}
		if sw && info.Hardware {
			t.Errorf("software encoder reports hardware: %+v", info)
		}
		frame := make([]byte, w*h*3/2)
		var keys, aus int
		for i := range 12 {
			for p := range frame[:w*h] { // a moving gradient
				frame[p] = byte(p%w + i*8)
			}
			for p := w * h; p < len(frame); p++ {
				frame[p] = 128
			}
			if i == 6 {
				if err := enc.SetBitrate(500); err != nil {
					t.Errorf("SetBitrate: %v", err)
				}
			}
			au, err := enc.Encode(frame, time.Duration(i)*time.Second/30, i == 0 || i == 8)
			if err != nil {
				t.Fatalf("Encode %d: %v", i, err)
			}
			if au == nil {
				continue
			}
			aus++
			if !isAnnexB(au) {
				t.Fatalf("access unit %d isn't Annex B: % x", i, au[:min(len(au), 8)])
			}
			if i == 0 {
				if !IsKeyAU(au) || AVCCodec(au) == "" {
					t.Fatalf("first access unit: key %v, codec %q", IsKeyAU(au), AVCCodec(au))
				}
			}
			if IsKeyAU(au) {
				keys++
				if !hasNAL(au, 7) || !hasNAL(au, 8) {
					t.Errorf("IDR %d without SPS and PPS", i)
				}
			}
		}
		if aus < 10 || keys < 2 {
			t.Errorf("software=%v: %d access units, %d key: want one per frame and the forced IDR", sw, aus, keys)
		}
		enc.Close()
		enc.Close() // twice is harmless
		t.Logf("%s (hardware %v): %d access units, %d key", info.Name, info.Hardware, aus, keys)
	}
}

// The window server's list and the pointer read without any permission (titles stay empty without Screen
// Recording access).
func TestWindowsDarwin(t *testing.T) {
	list, err := ListWindows()
	if err != nil {
		t.Fatalf("ListWindows: %v", err)
	}
	for _, w := range list {
		if w.ID == 0 || w.Rect.Empty() {
			t.Errorf("window %+v", w)
		}
		if _, _, ok := WindowState(w.ID); !ok {
			t.Logf("window %x went while listing", w.ID)
		}
	}
	if _, _, ok := WindowState(0xfffffff0); ok {
		t.Error("WindowState of a window that doesn't exist: ok")
	}
	if c := CursorNow(0); !c.Visible {
		t.Logf("no pointer: %+v", c)
	}
}

// ScreenCaptureKit needs Screen Recording access, which CI's Macs don't give: ORBIT_SCREEN_TESTS=1 on a Mac that
// allowed it runs a screenshot, a running capture and the duplicator.
func TestCaptureDarwin(t *testing.T) {
	if os.Getenv("ORBIT_SCREEN_TESTS") == "" {
		t.Skip("set ORBIT_SCREEN_TESTS=1 on a Mac with Screen Recording access")
	}
	img, err := CaptureScreen(0)
	if err != nil {
		t.Fatalf("CaptureScreen: %v", err)
	}
	t.Logf("screenshot %v", img.Bounds())
	mons, err := Monitors()
	if err != nil || len(mons) == 0 {
		t.Fatalf("Monitors: %v", err)
	}
	g, err := OpenScreen(mons[0], 0.5)
	if err != nil {
		t.Fatalf("OpenScreen: %v", err)
	}
	if _, err := g.Grab(); err != nil {
		t.Errorf("Grab: %v", err)
	}
	g.Close()
	d, err := OpenDuplicator(mons[0])
	if err != nil {
		t.Fatalf("OpenDuplicator: %v", err)
	}
	defer d.Close()
	f, _, err := d.Next(image.Rect(0, 0, mons[0].Width, mons[0].Height), 100*time.Millisecond)
	if err != nil || f.W != mons[0].Width || f.H != mons[0].Height {
		t.Fatalf("Next: %dx%d, %v", f.W, f.H, err)
	}
	if list, err := ListWindows(); err == nil && len(list) > 0 {
		if img, err := CaptureWindow(list[0].ID); err != nil {
			t.Errorf("CaptureWindow(%q): %v", list[0].Title, err)
		} else {
			t.Logf("window %q: %v", list[0].Title, img.Bounds())
		}
	}
}
