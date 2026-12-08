// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Phone app windows (PROTOCOL 20.6): a phone app shown on its own display of the phone, in a native window of its
// own (appwin_windows.go, appwin_darwin.go; none elsewhere). Any number of them next to the single pop-out window;
// the server (server/window_app.go) keeps which ones are open, their cap, and one per device and app. This file has
// what every platform shares: the request shapes, the shape lock's maths (in px, so it is tested on any OS) and the
// remembered size and place.

// AppWindow is a phone app window to open.
type AppWindow struct {
	Win    string // its id (the server makes it)
	Device string // the phone, and
	Pkg    string // the app on it: its size and place are remembered per device and app
	URL    string // the launch URL the page boots from
	Title  string
	W, H   int    // client area, CSS px (0 = appDefW×appDefH)
	Icon   []byte // the app's icon as PNG, nil = Orbit's
}

// AppShape locks a window's shape: (clientW − PadW) : (clientH − PadH) = W : H, pads in CSS px (the page's toolbar).
type AppShape struct{ W, H, PadW, PadH int }

// AppWindowOp is a change to an open app window, applied in this order: title, on top, shape, size, front, close.
type AppWindowOp struct {
	Title *string
	Top   *bool
	Lock  bool      // set the shape lock to Shape (nil Shape = unlocked)
	Shape *AppShape // with Lock
	Size  [2]int    // client area, CSS px (0×0 = unchanged)
	Raise bool      // bring it to the front, restored if minimised
	Close bool
}

const (
	appDefW, appDefH = 412, 915 // a phone's screen, CSS px, when the caller gives no size
	appMinW, appMinH = 240, 320 // client area, CSS px: room for the page's toolbar
)

// appGone is told when an app window went (the user closed it, or it couldn't be created).
var appGone atomic.Pointer[func(win string)]

// OnAppWindowGone sets what is told, on a goroutine of its own, when an app window went.
func OnAppWindowGone(f func(win string)) { appGone.Store(&f) }

func appWindowGone(win string) {
	if f := appGone.Load(); f != nil {
		go (*f)(win) // never on a window's thread under its locks
	}
}

// ---- the shape lock --------------------------------------------------------------------------------------------

// appRect is a rectangle in px (screen coordinates on Windows).
type appRect struct{ L, T, R, B int32 }

// WM_SIZING's edges (WMSZ_*).
const (
	sizeLeft = 1 + iota
	sizeRight
	sizeTop
	sizeTopLeft
	sizeTopRight
	sizeBottom
	sizeBottomLeft
	sizeBottomRight
)

// appPx is v CSS px in px at dpi (96 = 100 %).
func appPx(v int, dpi uint32) int32 { return int32((int64(v)*int64(dpi) + 48) / 96) }

// appCSS is v px in CSS px at dpi.
func appCSS(v int32, dpi uint32) int {
	if dpi == 0 {
		dpi = 96
	}
	return int((int64(v)*96 + int64(dpi)/2) / int64(dpi))
}

// mulDiv is round(a·b/c) for c > 0.
func mulDiv(a, b, c int32) int32 {
	p := int64(a) * int64(b)
	if p < 0 {
		return int32((p - int64(c)/2) / int64(c))
	}
	return int32((p + int64(c)/2) / int64(c))
}

// minPicture is the narrowest picture area (px) whose client is still at least minCW×minCH.
func (s AppShape) minPicture(pw, ph, minCW, minCH int32) int32 {
	byH := (int64(max(minCH-ph, 1))*int64(s.W) + int64(s.H) - 1) / int64(s.H) // rounded up
	return max(minCW-pw, int32(byH), 1)
}

// lockSizing is the window rect r (WM_SIZING's proposal for a drag on edge) changed so the client keeps the shape:
// a side edge sets the width (the bottom follows), the top or bottom edge the height (the right side follows), a
// corner whichever of the two grew more, and the opposite corner stays put. fw, fh: the frame (window minus client,
// px); pads and minimums scale with dpi.
func lockSizing(r appRect, edge int, fw, fh int32, s AppShape, dpi uint32, minCW, minCH int32) appRect {
	if s.W <= 0 || s.H <= 0 {
		return r
	}
	pw, ph := appPx(s.PadW, dpi), appPx(s.PadH, dpi)
	W, H := int32(s.W), int32(s.H)
	aw, ah := r.R-r.L-fw-pw, r.B-r.T-fh-ph // the picture area proposed
	byWidth := edge == sizeLeft || edge == sizeRight
	if edge != sizeTop && edge != sizeBottom && !byWidth { // a corner
		byWidth = int64(aw)*int64(H) >= int64(ah)*int64(W)
	}
	if byWidth {
		ah = mulDiv(aw, H, W)
	} else {
		aw = mulDiv(ah, W, H)
	}
	if m := s.minPicture(pw, ph, minCW, minCH); aw < m {
		aw, ah = m, mulDiv(m, H, W)
	}
	nw, nh := aw+pw+fw, ah+ph+fh
	switch edge {
	case sizeLeft, sizeTopLeft, sizeBottomLeft:
		r.L = r.R - nw
	default:
		r.R = r.L + nw
	}
	switch edge {
	case sizeTop, sizeTopLeft, sizeTopRight:
		r.T = r.B - nh
	default:
		r.B = r.T + nh
	}
	return r
}

// shapeClient is the client size (px) for the shape keeping the client height ch where it can: made smaller (same
// shape) to fit maxCW×maxCH, and at least minCW×minCH.
func shapeClient(ch int32, s AppShape, dpi uint32, minCW, minCH, maxCW, maxCH int32) (int32, int32) {
	pw, ph := appPx(s.PadW, dpi), appPx(s.PadH, dpi)
	W, H := int32(max(s.W, 1)), int32(max(s.H, 1))
	ah := ch - ph
	aw := mulDiv(ah, W, H)
	if aw+pw > maxCW {
		aw = maxCW - pw
		ah = mulDiv(aw, H, W)
	}
	if ah+ph > maxCH {
		ah = maxCH - ph
		aw = mulDiv(ah, W, H)
	}
	if m := s.minPicture(pw, ph, minCW, minCH); aw < m {
		aw, ah = m, mulDiv(m, H, W)
	}
	return aw + pw, ah + ph
}

// fitClient is cw×ch (px) made smaller, keeping its proportions, to fit maxCW×maxCH; then at least minCW×minCH
// where that fits.
func fitClient(cw, ch, minCW, minCH, maxCW, maxCH int32) (int32, int32) {
	cw, ch = max(cw, 1), max(ch, 1)
	if cw > maxCW {
		cw, ch = maxCW, mulDiv(ch, maxCW, cw)
	}
	if ch > maxCH {
		cw, ch = mulDiv(cw, maxCH, ch), maxCH
	}
	return min(max(cw, minCW), max(maxCW, 1)), min(max(ch, minCH), max(maxCH, 1))
}

// placeVisible: a remembered window rect is used again only if a grab-high strip at its top (the title bar) shows at
// least grab px wide and grab/2 high on the work area: else it would open where nobody can reach it.
func placeVisible(r, work appRect, grab int32) bool {
	if r.R <= r.L || r.B <= r.T {
		return false
	}
	l, t := max(r.L, work.L), max(r.T, work.T)
	rr, b := min(r.R, work.R), min(r.T+grab, r.B, work.B)
	return rr-l >= grab && b-t >= grab/2
}

// ---- remembered size and place ---------------------------------------------------------------------------------

// appPlace is where an app window was: X, Y its top-left (px, screen coordinates), W, H its client area (CSS px).
type appPlace struct {
	X  int32 `json:"x"`
	Y  int32 `json:"y"`
	W  int   `json:"w"`
	H  int   `json:"h"`
	At int64 `json:"at"` // unix seconds: the oldest go when there are too many
}

const appPlacesMax = 64

var (
	appPlacesMu   sync.Mutex
	appPlacesPath = func() string { return filepath.Join(DataDir(), "app-windows.json") }
)

// appPlaceKey names a device's app in the file without writing either down.
func appPlaceKey(device, pkg string) string {
	h := sha256.Sum256([]byte(device + "\n" + pkg))
	return hex.EncodeToString(h[:12])
}

func readAppPlaces() map[string]appPlace {
	m := map[string]appPlace{}
	if b, err := os.ReadFile(appPlacesPath()); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

// loadAppPlace is the size and place remembered for a device's app.
func loadAppPlace(device, pkg string) (appPlace, bool) {
	appPlacesMu.Lock()
	defer appPlacesMu.Unlock()
	p, ok := readAppPlaces()[appPlaceKey(device, pkg)]
	return p, ok && p.W > 0 && p.H > 0
}

// saveAppPlace remembers p for a device's app (the oldest entries go past appPlacesMax).
func saveAppPlace(device, pkg string, p appPlace) {
	appPlacesMu.Lock()
	defer appPlacesMu.Unlock()
	m := readAppPlaces()
	p.At = time.Now().Unix()
	m[appPlaceKey(device, pkg)] = p
	if len(m) > appPlacesMax {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return m[keys[i]].At < m[keys[j]].At })
		for _, k := range keys[:len(m)-appPlacesMax] {
			delete(m, k)
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	path := appPlacesPath()
	tmp := path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		if os.Rename(tmp, path) != nil {
			os.Remove(tmp)
		}
	}
}

// ---- the app's icon --------------------------------------------------------------------------------------------

// iconPixels is a PNG scaled to size×size (area average, centred, aspect kept) as straight-alpha ARGB rows; nil if it
// isn't a PNG of sensible size.
func iconPixels(b []byte, size int) []uint32 {
	if size <= 0 || len(b) == 0 {
		return nil
	}
	c, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || c.Width <= 0 || c.Height <= 0 || c.Width > 1024 || c.Height > 1024 {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	bd := img.Bounds()
	sw, sh := bd.Dx(), bd.Dy()
	scale := float64(max(sw, sh)) / float64(size) // source px per icon px
	ox, oy := (float64(size)-float64(sw)/scale)/2, (float64(size)-float64(sh)/scale)/2
	out := make([]uint32, size*size)
	for y := range size {
		for x := range size {
			// the source area under this icon pixel
			x0, x1 := (float64(x)-ox)*scale, (float64(x)+1-ox)*scale
			y0, y1 := (float64(y)-oy)*scale, (float64(y)+1-oy)*scale
			out[y*size+x] = areaAverage(img, bd, x0, y0, x1, y1)
		}
	}
	return out
}

// areaAverage is the straight-alpha ARGB average of img over [x0,x1)×[y0,y1) (source px, may be fractional or
// outside: outside is transparent).
func areaAverage(img image.Image, bd image.Rectangle, x0, y0, x1, y1 float64) uint32 {
	var r, g, b, a, n float64
	for sy := int(math.Floor(y0)); float64(sy) < y1; sy++ {
		wy := min(y1, float64(sy+1)) - max(y0, float64(sy))
		for sx := int(math.Floor(x0)); float64(sx) < x1; sx++ {
			wx := min(x1, float64(sx+1)) - max(x0, float64(sx))
			w := wx * wy
			if w <= 0 {
				continue
			}
			n += w
			if sx < 0 || sy < 0 || sx >= bd.Dx() || sy >= bd.Dy() {
				continue
			}
			pr, pg, pb, pa := img.At(bd.Min.X+sx, bd.Min.Y+sy).RGBA() // premultiplied, 16 bit
			r, g, b, a = r+float64(pr)*w, g+float64(pg)*w, b+float64(pb)*w, a+float64(pa)*w
		}
	}
	if n == 0 || a == 0 {
		return 0
	}
	ch := func(v float64) uint32 { return uint32(min(255, v/a*255+0.5)) } // back to straight alpha
	return uint32(a/n/257+0.5)<<24 | ch(r)<<16 | ch(g)<<8 | ch(b)
}
