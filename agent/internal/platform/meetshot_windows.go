// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"errors"
	"image"
	"path/filepath"
	"unsafe"
)

// Screenshots of a meeting's window (PROTOCOL 49.9). PrintWindow with PW_RENDERFULLCONTENT has the window draw
// itself into a bitmap of Orbit's, so a window in front of it is never in the picture (window sharing's desktop
// duplication copies whatever is on screen there), nothing is shown, moved or focused, and a minimised window is
// never captured.

var (
	procPrintWindow = user32.NewProc("PrintWindow")
	procIsWindow    = user32.NewProc("IsWindow")
)

const (
	pwRenderFullContent = 2
	maxWindowShot       = 8192 // px of a side: a bigger window isn't captured
)

// ErrWindowMinimized: the window is minimised (nothing is captured).
var ErrWindowMinimized = errors.New("the window is minimised")

// WindowProcess is the process that owns a top-level window: its id and its program's file name ("Zoom.exe").
func WindowProcess(id uint64) (pid uint32, exe string) {
	pid = windowPID(uintptr(id))
	if p := processPath(pid); p != "" {
		exe = filepath.Base(p)
	}
	return pid, exe
}

// CaptureWindow draws the window into an image, cut to its visible frame (without the invisible resize borders).
func CaptureWindow(id uint64) (*image.RGBA, error) {
	h := uintptr(id)
	if ok, _, _ := procIsWindow.Call(h); ok == 0 {
		return nil, errors.New("the window is gone")
	}
	if ic, _, _ := procIsIconic.Call(h); ic != 0 {
		return nil, ErrWindowMinimized
	}
	var wr rect
	if ok, _, _ := procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&wr))); ok == 0 {
		return nil, errors.New("GetWindowRect failed")
	}
	w, ht := int(wr.Right-wr.Left), int(wr.Bottom-wr.Top)
	if w <= 0 || ht <= 0 || w > maxWindowShot || ht > maxWindowShot {
		return nil, errors.New("the window has no size to capture")
	}
	dc, _, _ := procCreateCompatibleDC.Call(0)
	if dc == 0 {
		return nil, errors.New("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(dc)
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(ht), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return nil, errors.New("CreateDIBSection failed")
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(dc, bmp)
	defer procSelectObject.Call(dc, old)
	if r, _, e := procPrintWindow.Call(h, dc, pwRenderFullContent); r == 0 {
		return nil, errors.New("PrintWindow: " + e.Error())
	}
	procGdiFlush.Call()
	frame := image.Rect(0, 0, w, ht)
	if fr, ok := extendedFrame(h); ok { // the visible frame inside the window rect
		frame = fr.image().Sub(image.Pt(int(wr.Left), int(wr.Top))).Intersect(frame)
		if frame.Empty() {
			frame = image.Rect(0, 0, w, ht)
		}
	}
	px := unsafe.Slice((*byte)(bits), w*ht*4)
	img := image.NewRGBA(image.Rect(0, 0, frame.Dx(), frame.Dy()))
	for y := 0; y < frame.Dy(); y++ {
		src := px[((frame.Min.Y+y)*w+frame.Min.X)*4:]
		dst := img.Pix[y*img.Stride:]
		for x := 0; x < frame.Dx(); x++ {
			b, g, r := src[x*4], src[x*4+1], src[x*4+2]
			dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = r, g, b, 0xff
		}
	}
	return img, nil
}

// CaptureScreen grabs the whole monitor window id is on (0, or one that is gone: the main monitor), without the
// pointer, for a recorded meeting's screenshots when Settings asks for the whole screen. Windows hidden from
// captures (Orbit's islands) aren't in it.
func CaptureScreen(id uint64) (*image.RGBA, error) {
	mons, err := Monitors()
	if err != nil || len(mons) == 0 {
		return nil, errors.New("no screen to capture")
	}
	mon := mons[0]
	for _, m := range mons {
		if m.Primary {
			mon = m
		}
	}
	var wr rect
	if ok, _, _ := procIsWindow.Call(uintptr(id)); id != 0 && ok != 0 {
		if ok, _, _ := procGetWindowRect.Call(uintptr(id), uintptr(unsafe.Pointer(&wr))); ok != 0 {
			c := image.Pt(int(wr.Left+wr.Right)/2, int(wr.Top+wr.Bottom)/2)
			for _, m := range mons {
				if c.In(image.Rect(m.X, m.Y, m.X+m.Width, m.Y+m.Height)) {
					mon = m
				}
			}
		}
	}
	g, err := OpenScreen(mon, 1)
	if err != nil {
		return nil, err
	}
	defer g.Close()
	if h, ok := g.(interface{ HideCursor(bool) }); ok {
		h.HideCursor(true)
	}
	return g.Grab()
}
