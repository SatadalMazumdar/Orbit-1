// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"orbit/internal/music"
)

// Probes for the music screen on real hardware (PROTOCOL 58). They show the desktop clock on this PC's desktop,
// measure what it costs and save screenshots of its corner into ORBIT_SHOT_DIR; and read live captions. Run with
//
//	ORBIT_PROBE=1 ORBIT_SHOT_DIR=C:\tmp orbit-probe.test.exe -test.run 'TestDeskClockProbe|TestCaptionsProbe' -test.v

type procMem struct {
	cb                                                                  uint32
	pageFaults                                                          uint32
	peakWS, ws, quotaPeakPaged, quotaPaged, quotaPeakNP, quotaNP, pf, _ uintptr
	private                                                             uintptr
}

var procGetProcessMemoryInfo = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

func memNow() (ws, private float64) {
	var m procMem
	m.cb = uint32(unsafe.Sizeof(m))
	procGetProcessMemoryInfo.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&m)), uintptr(m.cb))
	return float64(m.ws) / (1 << 20), float64(m.private) / (1 << 20)
}

func cpuNow() time.Duration {
	var c, e, k, u windows.Filetime
	windows.GetProcessTimes(windows.CurrentProcess(), &c, &e, &k, &u)
	return time.Duration(k.Nanoseconds() + u.Nanoseconds())
}

// cpuOver is the process's CPU use over d as a share of one core.
func cpuOver(d time.Duration, during func()) float64 {
	c0, t0 := cpuNow(), time.Now()
	if during != nil {
		go during()
	}
	time.Sleep(d)
	return float64(cpuNow()-c0) / float64(time.Since(t0)) * 100
}

// dkSnapshot posts a request to the clock's thread to compose its window from its own buffers (what it blitted).
func dkSnapshot(t *testing.T, name string) {
	dir := os.Getenv("ORBIT_SHOT_DIR")
	if dir == "" {
		return
	}
	done := make(chan struct{})
	dkSnap = func() {
		defer close(done)
		for i, w := range dk.wins {
			img := image.NewRGBA(image.Rect(0, 0, w.w, w.h))
			bg := w.bgShown
			for p := 0; p < len(img.Pix); p += 4 {
				img.Pix[p], img.Pix[p+1], img.Pix[p+2], img.Pix[p+3] = byte(bg>>16), byte(bg>>8), byte(bg), 255
			}
			for _, rg := range w.regions {
				if rg.c.bits == nil {
					continue
				}
				px := unsafe.Slice((*uint32)(rg.c.bits), int(rg.c.bw)*int(rg.c.bh))
				for y := 0; y < int(rg.c.bh); y++ {
					for x := 0; x < int(rg.c.bw); x++ {
						c := px[y*int(rg.c.bw)+x]
						o := img.PixOffset(rg.r.X+x, rg.r.Y+y)
						if o < 0 || o+3 >= len(img.Pix) {
							continue
						}
						img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = byte(c>>16), byte(c>>8), byte(c), 255
					}
				}
			}
			n := name
			if i > 0 {
				n = fmt.Sprintf("%s-%d.png", name[:len(name)-4], i)
			}
			f, _ := os.Create(filepath.Join(dir, n))
			png.Encode(f, img)
			f.Close()
			t.Logf("saved %s (%dx%d on %s)", n, w.w, w.h, w.mon.ID)
		}
	}
	procPostMessageW.Call(dk.host, dkWmUpdate, 2, 0)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Log("snapshot: no answer")
	}
	dkSnap = nil
}

// zorder logs where the clock's windows are in the desktop's window tree.
func zorder(t *testing.T) {
	const gwHwndNext, gwChild = 2, 5
	getWindow := user32.NewProc("GetWindow")
	for _, w := range dk.wins {
		parent, _, _ := dkGetParent.Call(w.hwnd)
		vis, _, _ := procIsWindowVisible.Call(w.hwnd)
		var order []string
		c, _, _ := getWindow.Call(parent, gwChild)
		for i := 0; c != 0 && i < 10; i++ {
			name := windowClass(c)
			if c == w.hwnd {
				name = "[desktop clock]"
			}
			order = append(order, name)
			c, _, _ = getWindow.Call(c, gwHwndNext)
		}
		var r rect
		procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
		t.Logf("%s: parent %s visible=%v screen rect %v; parent's children front to back: %v", w.mon.ID, windowClass(parent), vis != 0, r, order)
	}
}

func TestDeskClockProbe(t *testing.T) {
	if os.Getenv("ORBIT_PROBE") != "1" {
		t.Skip("set ORBIT_PROBE=1 to probe this machine")
	}
	ws0, pv0 := memNow()
	t.Logf("before: working set %.1f MB, private %.1f MB", ws0, pv0)
	ShowDeskClock(DeskClockOptions{Place: "top-right", Size: "medium"})
	time.Sleep(3 * time.Second)
	st := DeskClockStatus()
	t.Logf("status: %+v", st)
	if st.Windows == 0 {
		t.Fatalf("no window on the desktop: %s", st.Error)
	}
	zorder(t)

	idle := cpuOver(10*time.Second, nil)
	ws1, pv1 := memNow()
	t.Logf("clock only: CPU %.2f%% of a core over 10 s; working set %.1f MB (+%.1f), private %.1f MB (+%.1f); paints %d",
		idle, ws1, ws1-ws0, pv1, pv1-pv0, DeskClockStatus().Paints)
	dkSnapshot(t, "music-desk-clock.png")

	// the music mode at 30 fps (pausing off: this PC's windows may cover the clock)
	dkNoPause = true
	defer func() { dkNoPause = false }()
	ShowDeskClock(DeskClockOptions{Place: "top-right", Size: "medium", Music: true})
	time.Sleep(500 * time.Millisecond)
	var stop chan struct{}
	var start time.Time
	words := func(base int) []music.Word {
		return []music.Word{{ID: base + 1, Text: "We"}, {ID: base + 2, Text: "will", Delay: 200}, {ID: base + 3, Text: "run", Delay: 400},
			{ID: base + 4, Text: "away", Delay: 600}, {ID: base + 5, Text: "together", Delay: 800}}
	}
	roles := map[string][]string{}
	feed := func() {
		tk := time.NewTicker(33 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tk.C:
			}
			el := time.Since(start).Seconds()
			var b [music.NumBands]uint8
			for k := range b {
				v := 0.55 + 0.4*math.Sin(el*3+float64(k)*0.7)*math.Exp(-float64(k)/14)
				b[k] = uint8(max(0, min(255, v*255)))
			}
			pulse := math.Exp(-math.Mod(el, 0.469) * 8)
			base := int(el/3) * 10 // a new featured line every 3 s, revealed word by word
			SetDeskMusic(&DeskMusic{Title: "Run Away Together", Artist: "Probe Band", Mood: music.Energetic, Bands: b, Pulse: pulse, Roles: roles,
				Lines: []music.Line{{ID: 1, Words: []music.Word{{ID: 2, Text: "Under"}, {ID: 3, Text: "the"}, {ID: 4, Text: "city"}, {ID: 5, Text: "lights"}}, Done: true},
					{ID: 100 + base, Words: words(1000 + base), Featured: true, Why: []string{"hook"}}}})
		}
	}
	stop, start = make(chan struct{}), time.Now()
	anim := cpuOver(8*time.Second, feed)
	ws2, pv2 := memNow()
	st = DeskClockStatus()
	t.Logf("music mode (corner): CPU %.1f%% of a core over 8 s, feeding included; working set %.1f MB (+%.1f), private %.1f MB (+%.1f); %+v",
		anim, ws2, ws2-ws0, pv2, pv2-pv0, st)
	time.Sleep(700 * time.Millisecond)
	dkSnapshot(t, "music-desk-corner-music.png")
	close(stop)

	// the whole main display, single screen: all roles
	ShowDeskClock(DeskClockOptions{Place: "full", Music: true})
	stop, start = make(chan struct{}), time.Now()
	fullCPU := cpuOver(6*time.Second, feed)
	ws3, pv3 := memNow()
	t.Logf("music mode (full 1920x1080): CPU %.1f%% of a core over 6 s; working set %.1f MB (+%.1f), private %.1f MB (+%.1f); %+v",
		fullCPU, ws3, ws3-ws0, pv3, pv3-pv0, DeskClockStatus())
	time.Sleep(900 * time.Millisecond)
	dkSnapshot(t, "music-desk-full-music.png")
	close(stop)

	// every display, each with its role
	ShowDeskClock(DeskClockOptions{Monitor: "all", Place: "full", Music: true})
	time.Sleep(2 * time.Second)
	mons := DeskClockStatus().Monitors
	rs := music.Roles(len(mons))
	for i, m := range mons {
		roles[m] = rs[i]
	}
	t.Logf("all displays: %v roles %v", mons, roles)
	stop, start = make(chan struct{}), time.Now()
	go feed()
	time.Sleep(2500 * time.Millisecond)
	zorder(t)
	dkSnapshot(t, "music-desk-roles.png")
	close(stop)
	SetDeskMusic(nil)

	// back to the clock: buffers of the music regions are freed
	ShowDeskClock(DeskClockOptions{Place: "top-right", Size: "medium"})
	time.Sleep(2 * time.Second)
	ws4, pv4 := memNow()
	t.Logf("back to the corner clock: working set %.1f MB (+%.1f), private %.1f MB (+%.1f)", ws4, ws4-ws0, pv4, pv4-pv0)
	HideDeskClock()
	time.Sleep(time.Second)
	if DeskClockShown() {
		t.Fatal("still shown after HideDeskClock")
	}
}

func TestCaptionsProbe(t *testing.T) {
	if os.Getenv("ORBIT_PROBE") != "1" {
		t.Skip("set ORBIT_PROBE=1 to probe this machine")
	}
	t.Logf("Live Captions installed=%v running=%v", LiveCaptionsInstalled(), LiveCaptionsRunning())
	var caps music.Captions
	end := time.Now().Add(12 * time.Second)
	last := ""
	for time.Now().Before(end) {
		text, src, err := ReadCaptions("")
		if err == nil && text != last {
			last = text
			caps.Update(text, time.Now(), music.Cue{Level: 0.5})
			ls := caps.Lines()
			l := ls[len(ls)-1]
			t.Logf("[%s] %q → line %d featured=%v why=%v", src, tail(text, 60), l.ID, l.Featured, l.Why)
		} else if err != nil && err != ErrNoCaptions {
			t.Logf("read: %v", err)
		}
		time.Sleep(250 * time.Millisecond)
	}
	for _, l := range caps.Lines() {
		t.Logf("line %d done=%v featured=%v why=%v: %s", l.ID, l.Done, l.Featured, l.Why, fmt.Sprint(l.Words))
	}
}

func tail(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return "…" + string(r[len(r)-n:])
}
