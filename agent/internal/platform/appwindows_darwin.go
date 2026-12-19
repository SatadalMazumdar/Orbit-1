// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"os"
	"sync"

	"orbit/internal/cocoa"
)

// Other apps' on-screen windows (CGWindowListCopyWindowInfo), for game detection (gaming_darwin.go) and screen
// sharing detection (sharedetect_darwin.go). Bounds, layer and owner are always there; a window's title only with
// Screen & System Audio Recording (macOS 10.15+ leaves kCGWindowName out otherwise). Orbit's own windows are left out.

type macAppWindow struct {
	pid         int
	layer       int
	w, h        float64 // size in points
	owner, name string
}

var (
	macWinListOnce  sync.Once
	macWinList      func(option, relativeTo uint32) uintptr        // CGWindowListCopyWindowInfo
	macDisplayList  func(max uint32, ids *uint32, n *uint32) int32 // CGGetActiveDisplayList
	macDisplayBound func(id uint32) cocoa.Rect                     // CGDisplayBounds (points)
)

func loadMacWindows() {
	macWinListOnce.Do(func() {
		if !cocoa.Func(&macWinList, "CoreGraphics", "CGWindowListCopyWindowInfo") {
			macWinList = nil
		}
		if !cocoa.Func(&macDisplayList, "CoreGraphics", "CGGetActiveDisplayList") ||
			!cocoa.Func(&macDisplayBound, "CoreGraphics", "CGDisplayBounds") {
			macDisplayList, macDisplayBound = nil, nil
		}
	})
}

// macDisplaySizes are the active displays' sizes in points (CoreGraphics: any thread, no AppKit).
func macDisplaySizes() [][2]float64 {
	loadMacWindows()
	if macDisplayList == nil {
		return nil
	}
	var ids [16]uint32
	var n uint32
	if macDisplayList(uint32(len(ids)), &ids[0], &n) != 0 {
		return nil
	}
	var out [][2]float64
	for _, id := range ids[:min(int(n), len(ids))] {
		r := macDisplayBound(id)
		out = append(out, [2]float64{r.W, r.H})
	}
	return out
}

// macWindows lists the on-screen windows front to back; false when the list can't be read. Call inside cocoa.Pool.
func macWindows() ([]macAppWindow, bool) {
	loadMacWindows()
	if macWinList == nil {
		return nil, false
	}
	// kCGWindowListOptionOnScreenOnly | kCGWindowListExcludeDesktopElements, kCGNullWindowID
	arr := ID(macWinList(1|1<<4, 0))
	if arr == 0 {
		return nil, false
	}
	defer cocoa.Release(arr) // a Copy function's result
	key := func(name string) ID {
		if k := cocoa.StringConst("CoreGraphics", name); k != 0 {
			return k
		}
		return cocoa.String(name) // the constants' values are their names
	}
	layerK, pidK, boundsK := key("kCGWindowLayer"), key("kCGWindowOwnerPID"), key("kCGWindowBounds")
	ownerK, nameK := key("kCGWindowOwnerName"), key("kCGWindowName")
	num := func(d, k ID) float64 { return cocoa.Get[float64](cocoa.Send(d, "objectForKey:", k), "doubleValue") }
	me := os.Getpid()
	var out []macAppWindow
	for _, d := range cocoa.Items(arr) {
		w := macAppWindow{pid: int(num(d, pidK)), layer: int(num(d, layerK)),
			owner: cocoa.GoString(cocoa.Send(d, "objectForKey:", ownerK)), name: cocoa.GoString(cocoa.Send(d, "objectForKey:", nameK))}
		if w.pid == me || w.pid == 0 {
			continue
		}
		if b := cocoa.Send(d, "objectForKey:", boundsK); b != 0 {
			w.w, w.h = num(b, cocoa.String("Width")), num(b, cocoa.String("Height"))
		}
		out = append(out, w)
	}
	return out, true
}
