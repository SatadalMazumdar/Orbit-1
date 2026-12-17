// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"errors"
	"image"
	"math"
	"path/filepath"

	"orbit/internal/cocoa"
)

// Screenshots of a meeting's window on macOS (PROTOCOL 49.9), through ScreenCaptureKit's SCScreenshotManager
// (capture_darwin.go). A window is captured desktop independent: drawn on its own, so a window in front of it is
// never in the picture, nothing is shown, moved or focused; a minimised window (not on screen) is never captured.
// Needs Screen Recording access, like every capture.

const maxWindowShot = 8192 // px of a side: a bigger window isn't captured

// ErrWindowMinimized: the window is minimised (nothing is captured).
var ErrWindowMinimized = errors.New("the window is minimised")

// WindowProcess is the process that owns a window: its id and its program's file name ("zoom.us", "Google Chrome").
func WindowProcess(id uint64) (pid uint32, exe string) {
	w, ok := macWindow(id)
	if !ok || w.pid <= 0 {
		return 0, ""
	}
	cocoa.Pool(func() {
		app := cocoa.Send(cocoa.Class("NSRunningApplication"), "runningApplicationWithProcessIdentifier:", w.pid)
		if u := cocoa.Send(app, "executableURL"); u != 0 {
			exe = filepath.Base(cocoa.GoString(cocoa.Send(u, "path")))
		}
	})
	if exe == "" || exe == "." {
		exe = w.owner
	}
	return uint32(w.pid), exe
}

// CaptureWindow draws the window on its own (its frame, at its display's pixel scale).
func CaptureWindow(id uint64) (*image.RGBA, error) {
	w, ok := macWindow(id)
	switch {
	case !ok:
		return nil, errors.New("the window is gone")
	case !w.onScreen:
		return nil, ErrWindowMinimized
	}
	content, err := sckContent()
	if err != nil {
		return nil, err
	}
	defer cocoa.Release(content)
	var img *image.RGBA
	cocoa.Pool(func() {
		win := sckWindow(content, w.id)
		if win == 0 {
			err = ErrWindowMinimized // not on screen any more
			return
		}
		filter := cocoa.Send(cocoa.Send(cocoa.Send(cocoa.Class("SCContentFilter"), "alloc"), "initWithDesktopIndependentWindow:", win), "autorelease")
		scale := float64(cocoa.Get[float32](filter, "pointPixelScale"))
		if scale <= 0 {
			scale = 1
		}
		frame := cocoa.Get[cocoa.Rect](filter, "contentRect")
		if frame.W <= 0 || frame.H <= 0 {
			frame = cocoa.Get[cocoa.Rect](win, "frame")
		}
		pw, ph := int(math.Round(frame.W*scale)), int(math.Round(frame.H*scale))
		if pw <= 0 || ph <= 0 || pw > maxWindowShot || ph > maxWindowShot {
			err = errors.New("the window has no size to capture")
			return
		}
		img, err = sckScreenshot(filter, pw, ph, false)
	})
	return img, err
}

// CaptureScreen grabs the whole display window id is on (0, or one that is gone: the main display), without the
// pointer, for a recorded meeting's screenshots when Settings asks for the whole screen.
func CaptureScreen(id uint64) (*image.RGBA, error) {
	if err := loadCG(); err != nil {
		return nil, err
	}
	ds, err := displays()
	if err != nil {
		return nil, err
	}
	d := ds[0] // the main display comes first
	if w, ok := macWindow(id); id != 0 && ok {
		c := macPoint{X: w.b.X + w.b.W/2, Y: w.b.Y + w.b.H/2}
		for _, dd := range ds {
			if dd.bounds.contains(c.X, c.Y) {
				d = dd
			}
		}
	}
	content, err := sckContent()
	if err != nil {
		return nil, err
	}
	defer cocoa.Release(content)
	var img *image.RGBA
	cocoa.Pool(func() {
		display := sckDisplay(content, d.id)
		if display == 0 {
			err = errDisplayGone
			return
		}
		img, err = sckScreenshot(sckDisplayFilter(display), d.pixW, d.pixH, false)
	})
	return img, err
}
