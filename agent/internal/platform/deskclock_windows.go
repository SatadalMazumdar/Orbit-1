// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"orbit/internal/music"
)

// The desktop clock's windows (deskclock.go, PROTOCOL 58.6). One thread owns a hidden top-level host window (it
// hears Explorer restart: "TaskbarCreated", and display changes) and one child window per display, parented into the
// desktop layer pickDeskLayer finds. Each child is drawn region by region (clock, now playing, captions, bars), each
// region into its own small DIB (pillCanvas) blitted onto the window: the background is a plain GDI fill, so a
// 4K desktop doesn't need a 4K back buffer. Clock only, a region is drawn once a minute; the music mode runs a 33 ms
// timer, only while music plays and the window can be seen.

const (
	dkClass     = "OrbitDeskClock"
	dkHostClass = "OrbitDeskClockHost"

	dkWmUpdate   = 0x8000 + 71 // WM_APP+71: options or the music's state changed
	dkWmClose    = 0x0010
	dkWmDestroy  = 0x0002
	dkWmPaint    = 0x000F
	dkWmErase    = 0x0014
	dkWmTimer    = 0x0113
	dkWmHit      = 0x0084
	dkWmDisplay  = 0x007E
	dkWmDpi      = 0x02E0
	dkWmMouseAct = 0x0021
	dkHtTransp   = ^uintptr(0) // HTTRANSPARENT (-1)

	dkWsPopup     = 0x80000000
	dkWsChild     = 0x40000000
	dkWsVisible   = 0x10000000
	dkWsClipSibs  = 0x04000000
	dkWsExTool    = 0x00000080
	dkWsExNoAct   = 0x08000000
	dkWsExLayered = 0x00080000
	dkWsExTransp  = 0x00000020
	dkGwlStyle    = ^uintptr(15) // -16
	dkLwaAlpha    = 0x2

	dkSwpNoActivate = 0x0010
	dkSwpShow       = 0x0040
	dkSwpNoSize     = 0x0001
	dkSwpNoMove     = 0x0002
	dkSmtoNormal    = 0

	dkTimerClock   = 1
	dkTimerAnim    = 2
	dkTimerCheck   = 3
	dkTimerRebuild = 4

	dkFrame      = 33 * time.Millisecond
	dkThemeFade  = 1500 * time.Millisecond
	dkCheckAnim  = 2 * time.Second        // coverage, battery saver and the desktop's health while animating
	dkCheckIdle  = 5 * time.Second        // the desktop's health otherwise
	dkSpawnEvery = time.Minute            // 0x052C at most this often
	dkSpawnMsg   = 0x052C                 // Progman: split a WorkerW off behind the icons
	dkFadeFor    = 320 * time.Millisecond // a caption word fades and rises in
	dkGlideFor   = 450 * time.Millisecond // a new caption line glides up
	dkMaxSeenIDs = 400
)

var (
	dkSetParent          = user32.NewProc("SetParent")
	dkGetParent          = user32.NewProc("GetParent")
	dkFindWindowEx       = user32.NewProc("FindWindowExW")
	dkMapWindowPoints    = user32.NewProc("MapWindowPoints")
	dkGetForeground      = user32.NewProc("GetForegroundWindow")
	dkSetWindowRgn       = user32.NewProc("SetWindowRgn")
	dkCreateRoundRectRgn = gdi32.NewProc("CreateRoundRectRgn")
	dkKillTimer          = user32.NewProc("KillTimer")
	dkIsWindow           = user32.NewProc("IsWindow")
	dkIsIconic           = user32.NewProc("IsIconic")
)

// dkRegion is one part of a window, drawn into its own buffer.
type dkRegion struct {
	kind string // clock, nowplaying, captions, bars
	r    deskBox
	c    pillCanvas
}

type dkWin struct {
	hwnd    uintptr
	mon     ControlDisplay
	x, y    int // screen position
	w, h    int
	corner  bool
	regions []*dkRegion
	layout  string // the layout the regions were made for
	fonts   map[[2]int]uintptr
	bgShown uint32 // the background last filled (0x01000000: none yet)
}

var dk struct {
	sync.Mutex
	running bool
	host    uintptr
	opts    DeskClockOptions
	music   *DeskMusic
	stat    DeskClockStat
	// window thread only
	wins      []*dkWin
	target    deskTarget
	tbCreated uintptr
	spawned   time.Time // 0x052C last sent to Progman
	animating bool
	paused    string
	mood      string
	themeFrom deskTheme
	themeTo   deskTheme
	themeAt   time.Time
	seen      map[int]time.Time
	capLine   int       // the current caption line's id
	capAt     time.Time // when it became the current one
	hour12    bool
	hour12At  time.Time
}

// DeskClockSupported: this PC can show the desktop clock.
func DeskClockSupported() bool { return true }

// ShowDeskClock shows the desktop clock with o, or changes how the one showing looks.
func ShowDeskClock(o DeskClockOptions) {
	dk.Lock()
	defer dk.Unlock()
	dk.opts = o
	if !dk.running {
		dk.running = true
		dk.stat = DeskClockStat{}
		go dkThread()
		return
	}
	if dk.host != 0 {
		procPostMessageW.Call(dk.host, dkWmUpdate, 1, 0)
	}
}

// HideDeskClock takes it off the desktop.
func HideDeskClock() {
	dk.Lock()
	defer dk.Unlock()
	if dk.host != 0 {
		procPostMessageW.Call(dk.host, dkWmClose, 0, 0)
	}
}

// DeskClockShown: it is on the desktop (or finding it).
func DeskClockShown() bool {
	dk.Lock()
	defer dk.Unlock()
	return dk.running
}

// DeskClockStatus is how it's doing.
func DeskClockStatus() DeskClockStat {
	dk.Lock()
	defer dk.Unlock()
	s := dk.stat
	s.Shown = dk.running
	s.Monitors = append([]string{}, s.Monitors...)
	return s
}

// SetDeskMusic gives the music mode what to draw (nil: nothing plays). Cheap: the window reads it on its next frame.
func SetDeskMusic(m *DeskMusic) {
	dk.Lock()
	defer dk.Unlock()
	was := dk.music != nil
	if m != nil {
		cp := *m
		cp.Lines = append([]music.Line(nil), m.Lines...)
		dk.music = &cp
	} else {
		dk.music = nil
	}
	if was != (m != nil) && dk.host != 0 {
		procPostMessageW.Call(dk.host, dkWmUpdate, 0, 0)
	}
}

var registerDkClasses = sync.OnceValue(func() error {
	for _, c := range []struct {
		name string
		proc func(hwnd, msg, wp, lp uintptr) uintptr
	}{{dkClass, dkProc}, {dkHostClass, dkHostProc}} {
		wc := wndClassEx{WndProc: windows.NewCallback(c.proc), Instance: moduleHandle(), ClassName: wstr(c.name)}
		wc.Size = uint32(unsafe.Sizeof(wc))
		if r, _, e := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 && e != windows.ERROR_CLASS_ALREADY_EXISTS {
			return fmt.Errorf("RegisterClassEx %s: %w", c.name, e)
		}
	}
	return nil
})

func dkThread() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer func() {
		dk.Lock()
		dk.running, dk.host = false, 0
		dk.Unlock()
	}()
	if err := registerDkClasses(); err != nil {
		dkFail(err.Error())
		return
	}
	host, _, e := procCreateWindowExW.Call(dkWsExTool, uintptr(unsafe.Pointer(wstr(dkHostClass))), 0, dkWsPopup,
		0, 0, 0, 0, 0, 0, uintptr(moduleHandle()), 0)
	if host == 0 {
		dkFail(fmt.Sprintf("CreateWindowEx: %v", e))
		return
	}
	dk.tbCreated, _, _ = procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(wstr("TaskbarCreated"))))
	dk.Lock()
	dk.host = host
	dk.Unlock()
	dk.seen = map[int]time.Time{}
	dk.themeFrom, dk.themeTo = themeFor(""), themeFor("")
	dkBuild(host)
	messageLoop()
	dkDestroyWins()
}

func dkFail(why string) {
	dk.Lock()
	dk.stat.Error = why
	dk.Unlock()
}

// dkDesktop lists the top-level windows with the children of Progman and WorkerW, for pickDeskLayer.
func dkDesktop() []deskWindow {
	tops, _ := topWindows()
	out := make([]deskWindow, 0, len(tops))
	for _, h := range tops {
		w := deskWindow{hwnd: h, class: windowClass(h)}
		if w.class == "Progman" || w.class == "WorkerW" {
			var c uintptr
			for i := 0; i < 64; i++ {
				c, _, _ = dkFindWindowEx.Call(h, c, 0, 0)
				if c == 0 {
					break
				}
				w.children = append(w.children, deskWindow{hwnd: c, class: windowClass(c)})
			}
		}
		out = append(out, w)
	}
	return out
}

// dkBuild finds the desktop layer and makes a window on each display the options name.
func dkBuild(host uintptr) {
	dkDestroyWins()
	progman, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(wstr("Progman"))), 0)
	if progman == 0 {
		dkFail("The desktop isn't there (Explorer isn't running)")
		dkSchedule(host, dkTimerCheck, dkCheckIdle)
		return
	}
	// 0x052C makes Explorer redraw the wallpaper (a stutter, and Windows picks the accent colour again when it
	// follows the wallpaper): sent only when the layer isn't there yet, and at most once a minute
	t, ok := pickDeskLayer(dkDesktop())
	if !ok && time.Since(dk.spawned) >= dkSpawnEvery {
		dk.spawned = time.Now()
		var res uintptr
		procSendMessageTimeoutW.Call(progman, dkSpawnMsg, 0xD, 0x1, dkSmtoNormal, 1000, uintptr(unsafe.Pointer(&res)))
		procSendMessageTimeoutW.Call(progman, dkSpawnMsg, 0, 0, dkSmtoNormal, 1000, uintptr(unsafe.Pointer(&res)))
		t, ok = pickDeskLayer(dkDesktop())
	}
	if !ok {
		dkFail("Couldn't find the desktop's wallpaper layer")
		dkSchedule(host, dkTimerCheck, dkCheckIdle)
		return
	}
	dk.target = t
	dk.Lock()
	o := dk.opts
	dk.stat.Error, dk.stat.Layer = "", t.layer
	dk.stat.Rebuilds++
	dk.Unlock()
	mons := deskMonitors(ControlDisplays(), o.Monitor)
	var ids []string
	for _, m := range mons {
		if w := dkCreate(m, o, t); w != nil {
			dk.wins = append(dk.wins, w)
			ids = append(ids, m.ID)
		}
	}
	dk.Lock()
	dk.stat.Windows, dk.stat.Monitors = len(dk.wins), ids
	if len(mons) == 0 {
		dk.stat.Error = "Its display isn't connected"
	}
	dk.Unlock()
	dkPlan(host)
	for _, w := range dk.wins {
		dkPaint(w, true)
	}
}

func dkCreate(m ControlDisplay, o DeskClockOptions, t deskTarget) *dkWin {
	x, y, w, h := deskRect(m, o.Place, o.Size)
	ex := uintptr(dkWsExTool | dkWsExNoAct | dkWsExTransp)
	if t.layer == "progman" {
		ex |= dkWsExLayered // children of Progman are drawn only when layered (24H2's desktop)
	}
	hwnd, _, _ := procCreateWindowExW.Call(ex, uintptr(unsafe.Pointer(wstr(dkClass))), 0, dkWsPopup,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, uintptr(moduleHandle()), 0)
	if hwnd == 0 {
		return nil
	}
	if t.layer == "progman" {
		procSetLayeredWindowAttributes.Call(hwnd, 0, 255, dkLwaAlpha)
	}
	procSetWindowLongPtrW.Call(hwnd, dkGwlStyle, dkWsChild|dkWsVisible|dkWsClipSibs)
	dkSetParent.Call(hwnd, t.parent)
	pts := [2]point{{int32(x), int32(y)}, {int32(x + w), int32(y + h)}}
	dkMapWindowPoints.Call(0, t.parent, uintptr(unsafe.Pointer(&pts[0])), 2)
	after := t.below // just below the icons; 0 (HWND_TOP) in an empty WorkerW
	procSetWindowPos.Call(hwnd, after, uintptr(pts[0].X), uintptr(pts[0].Y), uintptr(w), uintptr(h), dkSwpNoActivate|dkSwpShow)
	win := &dkWin{hwnd: hwnd, mon: m, x: x, y: y, w: w, h: h, corner: o.Place != "full" && o.Place != "",
		fonts: map[[2]int]uintptr{}, bgShown: 0x01000000}
	if win.corner {
		r := int32(max(h/10, 12))
		rgn, _, _ := dkCreateRoundRectRgn.Call(0, 0, uintptr(w+1), uintptr(h+1), uintptr(r*2), uintptr(r*2))
		dkSetWindowRgn.Call(hwnd, rgn, 1) // the window owns rgn now
	}
	return win
}

func dkDestroyWins() {
	for _, w := range dk.wins {
		for _, r := range w.regions {
			r.c.free()
		}
		for _, f := range w.fonts {
			procDeleteObject.Call(f)
		}
		procDestroyWindow.Call(w.hwnd)
	}
	dk.wins = nil
}

func dkSchedule(host uintptr, id uintptr, d time.Duration) {
	procSetTimer.Call(host, id, uintptr(max(d.Milliseconds(), 1)), 0)
}

// dkPlan starts or stops the animation and sets the clock's next tick.
func dkPlan(host uintptr) {
	dk.Lock()
	o, m := dk.opts, dk.music
	dk.Unlock()
	anim := o.Music && m != nil && len(dk.wins) > 0 && dk.paused == ""
	if anim != dk.animating {
		dk.animating = anim
		if anim {
			dkSchedule(host, dkTimerAnim, dkFrame)
		} else {
			dkKillTimer.Call(host, dkTimerAnim)
		}
	}
	check := dkCheckIdle
	if o.Music && m != nil || dk.paused != "" {
		check = dkCheckAnim
	}
	dkSchedule(host, dkTimerCheck, check)
	now := time.Now()
	next := now.Truncate(time.Minute).Add(time.Minute)
	if o.Seconds {
		next = now.Truncate(time.Second).Add(time.Second)
	}
	dkSchedule(host, dkTimerClock, next.Sub(now)+5*time.Millisecond)
	dk.Lock()
	dk.stat.Animated, dk.stat.Paused = anim, dk.paused
	dk.Unlock()
}

// dkHealthy: the windows are still in the desktop layer (Explorer restarts take it away).
func dkHealthy() bool {
	if dk.target.parent == 0 {
		return false
	}
	if r, _, _ := dkIsWindow.Call(dk.target.parent); r == 0 {
		return false
	}
	for _, w := range dk.wins {
		if p, _, _ := dkGetParent.Call(w.hwnd); p != dk.target.parent {
			return false
		}
	}
	dkRestack()
	return true
}

// dkRestack puts the clock's windows back just below the icons when the wallpaper's WorkerW came in front of them
// (Progman's layer only: in a WorkerW of its own nothing else is in front).
func dkRestack() {
	if dk.target.layer != "progman" || dk.target.below == 0 || len(dk.wins) == 0 {
		return
	}
	var kids []deskWindow
	for _, w := range dkDesktop() {
		if w.hwnd == dk.target.parent {
			kids = w.children
		}
	}
	mine := make([]uintptr, 0, len(dk.wins))
	for _, w := range dk.wins {
		mine = append(mine, w.hwnd)
	}
	if deskAboveWallpaper(kids, mine) {
		return
	}
	for _, w := range dk.wins {
		procSetWindowPos.Call(w.hwnd, dk.target.below, 0, 0, 0, 0, dkSwpNoActivate|dkSwpNoMove|dkSwpNoSize)
	}
	dk.Lock()
	dk.stat.Restacks++
	dk.Unlock()
}

// dkSnap runs on the window thread when asked (the probe's snapshots).
var dkSnap func()

// dkNoPause keeps the animation running whatever covers it (the probe's measurements).
var dkNoPause bool

// dkPausedWhy is why the animation should rest: battery saver, a full-screen app, or every window covered.
func dkPausedWhy() string {
	if dkNoPause {
		return ""
	}
	var ps systemPowerStatus
	if r, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&ps))); r != 0 && ps.SystemStatusFlag == 1 {
		return "saver"
	}
	tops, _ := topWindows()
	fg, _, _ := dkGetForeground.Call()
	covered := 0
	for _, w := range dk.wins {
		why := dkCoveredBy(tops, fg, w)
		if why == "fullscreen" {
			return why
		}
		if why != "" {
			covered++
		}
	}
	if covered > 0 && covered == len(dk.wins) {
		return "covered"
	}
	return ""
}

// dkCoveredBy: a window in front covers all of w ("covered"), or the foreground window fills w's display
// ("fullscreen").
func dkCoveredBy(tops []uintptr, fg uintptr, w *dkWin) string {
	mine := rect{int32(w.x), int32(w.y), int32(w.x + w.w), int32(w.y + w.h)}
	mon := rect{int32(w.mon.X), int32(w.mon.Y), int32(w.mon.X + w.mon.W), int32(w.mon.Y + w.mon.H)}
	for _, h := range tops {
		c := windowClass(h)
		if c == "Progman" || c == "WorkerW" {
			break // the desktop: nothing behind it covers us
		}
		if v, _, _ := procIsWindowVisible.Call(h); v == 0 {
			continue
		}
		if ic, _, _ := dkIsIconic.Call(h); ic != 0 || cloaked(h) {
			continue
		}
		var r rect
		if ok, _, _ := procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r))); ok == 0 {
			continue
		}
		if h == fg && r.Left <= mon.Left && r.Top <= mon.Top && r.Right >= mon.Right && r.Bottom >= mon.Bottom {
			return "fullscreen"
		}
		if r.Left <= mine.Left && r.Top <= mine.Top && r.Right >= mine.Right && r.Bottom >= mine.Bottom {
			return "covered"
		}
	}
	return ""
}

func dkHostProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch {
	case msg == dkWmUpdate:
		if wp == 2 && dkSnap != nil { // the probe's snapshot, on this thread
			dkSnap()
			return 0
		}
		if wp == 1 { // the options changed: the windows may go elsewhere
			dkBuild(hwnd)
			return 0
		}
		dkPlan(hwnd)
		for _, w := range dk.wins {
			dkPaint(w, false)
		}
		return 0
	case msg == dkWmTimer:
		switch wp {
		case dkTimerAnim:
			for _, w := range dk.wins {
				dkPaint(w, false)
			}
		case dkTimerClock:
			if dk.paused != "covered" && dk.paused != "fullscreen" {
				for _, w := range dk.wins {
					dkPaint(w, false)
				}
			}
			dkPlan(hwnd)
		case dkTimerCheck:
			if !dkHealthy() {
				dkBuild(hwnd)
				return 0
			}
			why := dkPausedWhy()
			if why != dk.paused {
				dk.paused = why
				if why == "" {
					for _, w := range dk.wins {
						dkPaint(w, true)
					}
				}
			}
			dkPlan(hwnd)
		case dkTimerRebuild:
			dkKillTimer.Call(hwnd, dkTimerRebuild)
			dkBuild(hwnd)
		}
		return 0
	case msg == dkWmDisplay || msg == dkWmDpi || (dk.tbCreated != 0 && msg == dk.tbCreated):
		// Explorer came back or the displays changed: find the desktop again once it settled
		dkSchedule(hwnd, dkTimerRebuild, 1500*time.Millisecond)
		return 0
	case msg == dkWmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case msg == dkWmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func dkProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case dkWmHit:
		return dkHtTransp
	case dkWmMouseAct:
		return 3 // MA_NOACTIVATE
	case dkWmErase:
		return 1
	case dkWmPaint:
		var ps paintStruct
		procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		for _, w := range dk.wins {
			if w.hwnd == hwnd {
				dkPaint(w, true)
			}
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

// ---- drawing -----------------------------------------------------------------------------------------------------

func (w *dkWin) font(px, weight int) uintptr {
	k := [2]int{px, weight}
	if f, ok := w.fonts[k]; ok {
		return f
	}
	if len(w.fonts) > 24 { // sizes follow the text: don't keep every one
		for kk, f := range w.fonts {
			procDeleteObject.Call(f)
			delete(w.fonts, kk)
		}
	}
	f, _, _ := procCreateFontW.Call(uintptr(-int32(px)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(wstr("Segoe UI Variable Display"))))
	w.fonts[k] = f
	return f
}

func dkTextWidth(dc, font uintptr, s string) int {
	if s == "" {
		return 0
	}
	procSelectObject.Call(dc, font)
	u := windows.StringToUTF16(s)
	var sz struct{ CX, CY int32 }
	procGetTextExtentPoint32W.Call(dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&sz)))
	return int(sz.CX)
}

// dkTheme is the theme now, with the mood's cross-fade.
func dkTheme(mood string, now time.Time) deskTheme {
	if mood != dk.mood {
		cur := lerpTheme(dk.themeFrom, dk.themeTo, float64(now.Sub(dk.themeAt))/float64(dkThemeFade))
		dk.themeFrom, dk.themeTo, dk.themeAt, dk.mood = cur, themeFor(mood), now, mood
	}
	return lerpTheme(dk.themeFrom, dk.themeTo, float64(now.Sub(dk.themeAt))/float64(dkThemeFade))
}

func dkHour12(o DeskClockOptions, now time.Time) bool {
	if o.Hour12 != nil {
		return *o.Hour12
	}
	if now.Sub(dk.hour12At) > 10*time.Minute || now.Before(dk.hour12At) {
		dk.hour12At = now
		dk.hour12 = false
		if k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\International`, registry.QUERY_VALUE); err == nil {
			f, _, _ := k.GetStringValue("sShortTime")
			k.Close()
			dk.hour12 = strings.Contains(f, "h")
		}
	}
	return dk.hour12
}

// dkPaint draws w's regions; full also refills the background.
func dkPaint(w *dkWin, full bool) {
	dk.Lock()
	o := dk.opts
	var m *DeskMusic
	if o.Music && dk.music != nil {
		mm := *dk.music
		m = &mm
	}
	dk.stat.Paints++
	dk.Unlock()
	now := time.Now()
	mood := ""
	var roles []string
	if m != nil {
		mood = m.Mood
		if r, ok := m.Roles[w.mon.ID]; ok {
			roles = r
		}
	}
	th := dkTheme(mood, now)
	playing := m != nil
	key := fmt.Sprintf("%v %v %v %dx%d", w.corner, playing, roles, w.w, w.h)
	if key != w.layout {
		for _, r := range w.regions {
			r.c.free()
		}
		w.regions = w.regions[:0]
		for _, b := range deskLayout(w.w, w.h, w.corner, playing, roles) {
			w.regions = append(w.regions, &dkRegion{kind: b.kind, r: b})
		}
		w.layout = key
		full = true
	}
	dc, _, _ := procGetDC.Call(w.hwnd)
	if dc == 0 {
		return
	}
	defer procReleaseDC.Call(w.hwnd, dc)
	if full || th.bg != w.bgShown {
		br, _, _ := procCreateSolidBrush.Call(colorRef(th.bg))
		r := rect{0, 0, int32(w.w), int32(w.h)}
		procFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), br)
		procDeleteObject.Call(br)
		w.bgShown = th.bg
	}
	if m != nil {
		dkSeen(m, now)
	}
	for _, rg := range w.regions {
		if !rg.c.ensure(int32(rg.r.W), int32(rg.r.H)) {
			continue
		}
		px := rg.c.begin()
		for i := range px {
			px[i] = th.bg
		}
		switch rg.kind {
		case "clock":
			dkDrawClock(w, rg, th, o, now)
		case "nowplaying":
			dkDrawNowPlaying(w, rg, th, m)
		case "captions":
			dkDrawCaptions(w, rg, px, th, m, now)
		case "bars":
			dkDrawBars(rg, px, th, m)
		}
		procGdiFlush.Call()
		procBitBlt.Call(dc, uintptr(rg.r.X), uintptr(rg.r.Y), uintptr(rg.r.W), uintptr(rg.r.H), rg.c.mem, 0, 0, 0x00CC0020) // SRCCOPY
	}
}

// dkSeen notes when each caption word first came, for the reveal.
func dkSeen(m *DeskMusic, now time.Time) {
	live := map[int]bool{}
	for _, l := range m.Lines {
		for _, wd := range l.Words {
			live[wd.ID] = true
			if _, ok := dk.seen[wd.ID]; !ok {
				dk.seen[wd.ID] = now
			}
		}
	}
	if len(dk.seen) > dkMaxSeenIDs {
		for id := range dk.seen {
			if !live[id] {
				delete(dk.seen, id)
			}
		}
	}
}

func dkText(rg *dkRegion, font uintptr, col uint32, s string, x, y, wd, ht int, flags uintptr) {
	procSetBkMode.Call(rg.c.mem, 1)
	drawText(rg.c.mem, font, col, s, rect{int32(x), int32(y), int32(x + wd), int32(y + ht)}, flags)
}

const (
	dkDtCenter   = 0x1
	dkDtRight    = 0x2
	dkDtVCenter  = 0x4
	dkDtSingle   = 0x20
	dkDtNoPrefix = 0x800
	dkDtEllipsis = 0x8000
	dkDtLine     = dkDtSingle | dkDtVCenter | dkDtNoPrefix | dkDtEllipsis
)

func dkDrawClock(w *dkWin, rg *dkRegion, th deskTheme, o DeskClockOptions, now time.Time) {
	h12 := dkHour12(o, now)
	layout := "15:04"
	if h12 {
		layout = "3:04"
	}
	if o.Seconds {
		layout += ":05"
	}
	t := now.Format(layout)
	date := winDateFormat(now, "dddd, d MMMM")
	if date == "" {
		date = now.Format("Monday, 2 January")
	}
	W, H := rg.r.W, rg.r.H
	small := H < 140 || rg.r.compact
	timeH := int(float64(H) * 0.62)
	if small {
		timeH = int(float64(H) * 0.7)
	}
	// fit the width: digits are about 0.55 em wide in this face
	timeH = min(timeH, int(float64(W)*0.92/(0.56*float64(len(t)))))
	weight := 200
	if small {
		weight = 300
	}
	f := w.font(timeH, weight)
	if small && rg.r.align == "left" {
		dkText(rg, f, th.text, t, 0, 0, W, H, dkDtLine)
		if h12 {
			x := dkTextWidth(rg.c.mem, f, t) + timeH/8
			dkText(rg, w.font(timeH/3, 500), th.muted, now.Format("PM"), x, 0, W-x, H, dkDtLine)
		}
		return
	}
	dateH := max(timeH/6, 12)
	top := (H - timeH - dateH - dateH/2) / 2
	dkText(rg, f, th.text, t, 0, top, W, timeH, dkDtLine|dkDtCenter)
	dkText(rg, w.font(dateH, 400), th.muted, date, 0, top+timeH+dateH/3, W, dateH+dateH/2, dkDtLine|dkDtCenter)
}

func dkDrawNowPlaying(w *dkWin, rg *dkRegion, th deskTheme, m *DeskMusic) {
	if m == nil {
		return
	}
	W, H := rg.r.W, rg.r.H
	flags := uintptr(dkDtLine)
	if rg.r.align != "left" {
		flags |= dkDtCenter
	}
	if m.Artist == "" {
		dkText(rg, w.font(int(float64(H)*0.55), 650), th.text, m.Title, 0, 0, W, H, flags)
		return
	}
	tH := int(float64(H) * 0.46)
	dkText(rg, w.font(tH, 650), th.text, m.Title, 0, 0, W, tH+tH/3, flags)
	dkText(rg, w.font(int(float64(H)*0.3), 400), th.accent, m.Artist, 0, tH+tH/3, W, H-tH-tH/3, flags)
}

// dkDrawCaptions lays the captions out like a lyrics view: the current line big and bold (wrapped onto at most two
// rows, centered), the line before it smaller and dimmed above. A new line glides in from below while the one before
// it slides up and dims; each word fades and rises in as it comes (a featured line's by its delay, a plain line's as
// it arrives). A featured line is bigger, runs from the text colour into the accent across its words, has a soft
// halo and a glow bar under what is revealed, and lifts on the beat. The corner panel's region shows one line.
func dkDrawCaptions(w *dkWin, rg *dkRegion, px []uint32, th deskTheme, m *DeskMusic, now time.Time) {
	if m == nil {
		return
	}
	cur, prev := captionPair(m.Lines)
	if cur == nil {
		return
	}
	if cur.ID != dk.capLine {
		dk.capLine, dk.capAt = cur.ID, now
	}
	glide := capEase(float64(now.Sub(dk.capAt)) / float64(dkGlideFor)) // 0 as the line comes, 1 settled
	W, H := rg.r.W, rg.r.H
	compact := rg.r.compact
	if compact {
		prev = nil
	}
	// sizes: the current line's row, the previous line's (smaller), at most two rows of the current one
	rowH := max(int(float64(H)*0.2), 12)
	if cur.Featured {
		rowH = max(int(float64(H)*0.25), 12)
	}
	if compact {
		rowH = max(int(float64(H)*0.42), 11)
	}
	weight := 700
	if cur.Featured {
		weight = max(th.weight, 760)
	}
	maxRows := 2
	var f uintptr
	var widths []int
	var gap int
	var rows [][2]int
	for {
		f = w.font(rowH, weight)
		gap = dkTextWidth(rg.c.mem, f, " ")
		widths = widths[:0]
		for _, wd := range cur.Words {
			widths = append(widths, dkTextWidth(rg.c.mem, f, wd.Text))
		}
		rows = wrapWords(widths, gap, W*92/100)
		if len(rows) <= maxRows || rowH <= 12 {
			break
		}
		rowH = max(rowH*88/100, 12) // too long: a size down until it fits
	}
	lineH := rowH * 6 / 5
	blockH := lineH * len(rows)
	// the current block sits with its bottom at 78% of the region (centered in the corner panel's), rising as it comes
	bottom := H * 78 / 100
	if compact {
		bottom = (H + blockH) / 2
	}
	rise := int((1 - glide) * float64(lineH) * 0.6)
	bounce := 0
	if cur.Featured {
		bounce = int(m.Pulse * th.bounce * float64(rowH) * 0.08)
	}
	top := bottom - blockH + rise - bounce
	if prev != nil {
		ph := max(rowH*11/20, 11)
		pf := w.font(ph, 600)
		// the previous line: slides from where the current one was up to its place, dimming as it goes
		py := top - ph*3/2 - int((1-glide)*float64(ph))
		col := mix(th.text, mix(th.bg, th.muted, 0.8), glide)
		dkText(rg, pf, col, lineString(prev.Words), 0, max(py, 0), W, ph*3/2, dkDtLine|dkDtCenter)
	}
	// the words: each fades and rises in from when it appears
	n := len(cur.Words)
	shownW := 0
	for ri, r := range rows {
		x := (W - rowWidth(widths, gap, r)) / 2
		y := top + ri*lineH
		for i := r[0]; i < r[1]; i++ {
			wd := cur.Words[i]
			at, ok := dk.seen[wd.ID]
			if !ok {
				break
			}
			appear := at
			if cur.Featured {
				appear = at.Add(time.Duration(wd.Delay) * time.Millisecond)
			}
			if now.Before(appear) {
				break
			}
			k := capEase(float64(now.Sub(appear)) / float64(dkFadeFor))
			col := th.text
			if cur.Featured && n > 1 {
				col = mix(th.text, th.accent, 0.6*float64(i)/float64(n-1))
			}
			wy := y + int((1-k)*float64(rowH)*0.25)
			if cur.Featured && !compact { // a soft halo: the word in a faint accent, a little around it
				halo := mix(th.bg, th.accent, 0.22*k)
				d := max(rowH/24, 1)
				for _, o := range [4][2]int{{-d, 0}, {d, 0}, {0, -d}, {0, d}} {
					dkText(rg, f, halo, wd.Text, x+o[0], wy+o[1], widths[i]+gap, lineH, dkDtSingle|dkDtNoPrefix)
				}
			}
			dkText(rg, f, mix(th.bg, col, k), wd.Text, x, wy, widths[i]+gap, lineH, dkDtSingle|dkDtNoPrefix)
			if ri == len(rows)-1 {
				shownW = x + widths[i] - (W-rowWidth(widths, gap, r))/2
			}
			x += widths[i] + gap
		}
	}
	// featured: a glow bar under the last row, as wide as what is revealed of it
	if cur.Featured && !compact && shownW > 0 {
		last := rows[len(rows)-1]
		x0 := (W - rowWidth(widths, gap, last)) / 2
		gy := float64(top + blockH + rowH/8)
		rg.c.fillBar(px, float64(x0), float64(x0+shownW), gy, max(float64(rowH)/16, 3), mix(th.bg, th.accent, 0.45+0.35*m.Pulse))
	}
	dkApprox(w, rg, th, m)
}

func dkApprox(w *dkWin, rg *dkRegion, th deskTheme, m *DeskMusic) {
	if !m.Approx || rg.r.compact {
		return
	}
	h := max(rg.r.H/14, 11)
	dkText(rg, w.font(h, 500), th.muted, "≈ approximate (Orbit's speech model)", 0, rg.r.H-h*3/2, rg.r.W-h, h*3/2, dkDtLine|dkDtRight)
}

func sum(v []int) int {
	s := 0
	for _, x := range v {
		s += x
	}
	return s
}

// lineString is a plain line's text: its words as they came, no reveal.
func lineString(ws []music.Word) string {
	parts := make([]string, len(ws))
	for i, w := range ws {
		parts[i] = w.Text
	}
	return strings.Join(parts, " ")
}

// dkDrawBars draws the spectrum as segmented bars, the bass in the middle, mirrored out to the trebles.
func dkDrawBars(rg *dkRegion, px []uint32, th deskTheme, m *DeskMusic) {
	if m == nil {
		return
	}
	W, H := rg.r.W, rg.r.H
	n := 2 * music.NumBands
	slot := float64(W) / float64(n)
	bw := max(int(slot*0.68), 2)
	segs := 14
	if rg.r.compact {
		segs = 6
	}
	segH := float64(H) / float64(segs)
	gapY := max(int(segH*0.22), 1)
	for i := 0; i < n; i++ {
		b := i - music.NumBands // mirrored: the middle is the lowest band
		if b < 0 {
			b = -b - 1
		}
		v := float64(m.Bands[b]) / 255
		v = min(1, v*(0.9+0.25*m.Pulse*th.bounce))
		lit := int(v*float64(segs) + 0.5)
		x0 := int(float64(i)*slot + (slot-float64(bw))/2)
		for s := 0; s < segs; s++ {
			y1 := H - int(float64(s)*segH)
			y0 := H - int(float64(s+1)*segH) + gapY
			col := mix(th.accent, th.accent2, float64(s)/float64(segs-1))
			if s >= lit {
				col = mix(th.bg, th.panel, 0.9) // the unlit segment, barely there
			}
			fillBox(px, int(rg.c.bw), int(rg.c.bh), x0, y0, x0+bw, y1, col)
		}
	}
}

// fillBox fills a rectangle of px (w×h) with col.
func fillBox(px []uint32, w, h, x0, y0, x1, y1 int, col uint32) {
	x0, y0, x1, y1 = max(x0, 0), max(y0, 0), min(x1, w), min(y1, h)
	for y := y0; y < y1; y++ {
		row := px[y*w+x0 : y*w+x1]
		for i := range row {
			row[i] = col
		}
	}
}
