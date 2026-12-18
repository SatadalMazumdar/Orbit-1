// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"fmt"
	"os"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"orbit/internal/music"
)

// Probes on real hardware (PROTOCOL 58). They show the desktop clock on this PC's desktop and measure what it costs;
// and read live captions. Run with
//
//	ORBIT_PROBE=1 ORBIT_DESK_URL=http://127.0.0.1:<port>/ orbit-probe.test.exe -test.run 'TestDeskClockProbe|TestCaptionsProbe' -test.v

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

// zorder logs where the clock's windows are among the top-level windows (front to back, the first few and the last).
func zorder(t *testing.T) {
	tops, _ := topWindows()
	for _, w := range dk.wins {
		at := -1
		for i, h := range tops {
			if h == w.hwnd {
				at = i
			}
		}
		vis, _, _ := procIsWindowVisible.Call(w.hwnd)
		var r rect
		procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
		t.Logf("%s: visible=%v screen rect %v; %d of %d top-level windows (front to back); page hidden: %q", w.mon.ID, vis != 0, r, at+1, len(tops), w.hidden)
	}
}

// TestDeskClockProbe shows the desktop clock with the page at ORBIT_DESK_URL (a launch URL of the running Orbit:
// GET it from the agent, or any page on the dashboard's origin), and measures what it costs.
func TestDeskClockProbe(t *testing.T) {
	if os.Getenv("ORBIT_PROBE") != "1" {
		t.Skip("set ORBIT_PROBE=1 to probe this machine")
	}
	u := os.Getenv("ORBIT_DESK_URL")
	if u == "" {
		t.Skip("set ORBIT_DESK_URL to a dashboard URL")
	}
	ws0, pv0 := memNow()
	t.Logf("before: working set %.1f MB, private %.1f MB", ws0, pv0)
	launch := func(string) string { return u }
	ShowDeskClock(DeskClockOptions{Place: "top-right", Size: "medium"}, launch)
	time.Sleep(5 * time.Second)
	st := DeskClockStatus()
	t.Logf("status: %+v", st)
	if st.Windows == 0 {
		t.Fatalf("no window on the desktop: %s", st.Error)
	}
	zorder(t)
	idle := cpuOver(10*time.Second, nil)
	ws1, pv1 := memNow()
	t.Logf("corner: CPU %.2f%% of a core over 10 s (this process; the page runs in WebView2's); working set %.1f MB (+%.1f), private %.1f MB (+%.1f)",
		idle, ws1, ws1-ws0, pv1, pv1-pv0)

	ShowDeskClock(DeskClockOptions{Monitor: "all", Place: "full"}, launch)
	time.Sleep(5 * time.Second)
	t.Logf("every display, full: %+v", DeskClockStatus())
	zorder(t)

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
