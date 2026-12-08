// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package server

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"orbit/internal/config"
	"orbit/internal/platform"
)

// The recorded meeting's screenshots end to end (PROTOCOL 49.9), on the real desktop: a child process (this test
// binary again: Orbit never lists its own windows) opens real windows titled like a call app's, the call's window
// changing what it shows every 250 ms; a recorded meeting is started and stopped through the server's API with fake
// audio, and the real window list, window picking and capture take the screenshots. Checked: the call's window was
// the one captured, picked by its title among its app's others; at least two different JPEGs are in the
// recording's shots/; the log says "meeting recorded: N lines, M screenshots" with M > 0. Cases: Meet in Chrome,
// Teams' meeting window next to its main window and sharing toolbar, and Whole screen.
//
// It shows windows on the screen for a few seconds, so it runs only when asked (CI's Windows job asks):
//
//	ORBIT_WINDOW_TESTS=1 go test ./internal/server -run TestShotsE2E
//
// ORBIT_SHOT_SAMPLES=<dir> also copies the screenshots there. With no desktop to draw on it skips.
func TestShotsE2E(t *testing.T) {
	if os.Getenv("ORBIT_WINDOW_TESTS") == "" {
		t.Skip("opens windows: set ORBIT_WINDOW_TESTS=1")
	}
	for _, c := range []struct {
		name   string
		exe    string
		titles []string // the first is the call's window
		mode   string
	}{
		{"meet", "chrome.exe", []string{"Meet - standup - Google Chrome", "Inbox - Google Chrome"}, ""},
		{"teams", "ms-teams.exe", []string{"Meeting with Alex | Microsoft Teams", "Chat | Microsoft Teams",
			"Sharing control bar | Microsoft Teams"}, ""},
		{"screen", "chrome.exe", []string{"Meet - standup - Google Chrome", "Inbox - Google Chrome"}, config.MeetShotsScreen},
	} {
		t.Run(c.name, func(t *testing.T) { shotsE2E(t, c.exe, c.titles, c.mode) })
	}
}

func shotsE2E(t *testing.T, exe string, titles []string, mode string) {
	pid, hwnds := shotWindows(t, titles)
	call := hwnds[0]
	if _, err := platform.CaptureWindow(call); err != nil {
		t.Skipf("no desktop to capture: %v", err)
	}
	if mode == config.MeetShotsScreen && platform.ScreenLocked() {
		t.Skip("the screen is locked: Whole screen takes none then")
	}

	re := newRecEnv(t)
	re.cfg.Update(func(c *config.Config) error {
		c.Voice.Meeting.AskOff = true
		c.Voice.Meeting.Shots = mode
		return nil
	})
	oldProc, oldCap, oldScreen := recWindowProc, recCapture, recScreen
	t.Cleanup(func() { recWindowProc, recCapture, recScreen = oldProc, oldCap, oldScreen })
	// the real window list, only the child's windows (never another app's), the child playing the call app
	recWindows = func() ([]platform.WindowInfo, error) {
		all, err := platform.ListWindows()
		return slices.DeleteFunc(all, func(w platform.WindowInfo) bool { return !slices.Contains(hwnds, w.ID) }), err
	}
	recWindowProc = func(id uint64) (uint32, string) {
		p, e := platform.WindowProcess(id)
		if p == pid {
			e = exe
		}
		return p, e
	}
	var mu sync.Mutex
	var captured []uint64
	took := func(id uint64) { mu.Lock(); captured = append(captured, id); mu.Unlock() }
	recCapture = func(id uint64) (*image.RGBA, error) { took(id); return platform.CaptureWindow(id) }
	recScreen = func(id uint64) (*image.RGBA, error) { took(id); return platform.CaptureScreen(id) }
	recShotFirst, recShotEvery = 100*time.Millisecond, 300*time.Millisecond
	logs := captureLog(t)

	if w := re.req("POST", "/api/voice/meeting/toggle", local, testKey, `{"record":true}`); w.Code != 200 {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	r := re.v.meetNow()
	if r == nil || r.rec == nil || !r.rec.recording() {
		t.Fatal("not recording")
	}
	for range 4 { // 2 s: 6 intervals
		meetSpeak(r, 0.5, 0.5)
		time.Sleep(500 * time.Millisecond)
	}
	if w := re.req("POST", "/api/voice/meeting", local, testKey, `{"on":false}`); w.Code != 200 {
		t.Fatalf("stop: %d %s", w.Code, w.Body)
	}
	re.v.meet.notes.Wait()

	mu.Lock()
	got := slices.Clone(captured)
	mu.Unlock()
	if len(got) < 3 || slices.ContainsFunc(got, func(id uint64) bool { return id != call }) {
		t.Fatalf("captured %v, want only the call's window %d (of %v)", got, call, hwnds)
	}
	list := re.meetings(t)
	if len(list) != 1 {
		t.Fatalf("recordings %q", list)
	}
	shots, _ := filepath.Glob(filepath.Join(re.srv.vaultDir(), recMeetings, list[0], recShotsDir, "*.jpg"))
	if dir := os.Getenv("ORBIT_SHOT_SAMPLES"); dir != "" {
		name := strings.ReplaceAll(strings.ToLower(t.Name()), "/", "-")
		for i, f := range shots {
			if b, err := os.ReadFile(f); err == nil {
				os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s-%02d.jpg", name, i+1)), b, 0o644)
			}
		}
	}
	seen := map[[32]byte]bool{}
	for _, f := range shots {
		b, err := os.ReadFile(f)
		if err != nil || len(b) == 0 {
			t.Fatalf("%s: %v", f, err)
		}
		seen[sha256.Sum256(b)] = true
	}
	if len(shots) < 2 || len(seen) != len(shots) {
		t.Fatalf("%d screenshots, %d different", len(shots), len(seen))
	}
	m := regexp.MustCompile(`meeting recorded: (\d+) lines, (\d+) screenshots`).FindStringSubmatch(logs())
	if m == nil {
		t.Fatalf("no recorded line in the log:\n%s", logs())
	}
	if n, _ := strconv.Atoi(m[2]); n != len(shots) || n == 0 {
		t.Fatalf("log %q, %d files", m[0], len(shots))
	}
	t.Logf("%s: captured %d times, %d screenshots kept", m[0], len(got), len(shots))

}

// shotWindows starts the child process with the titled windows → its pid and the windows (in titles' order). The
// windows close when the test ends.
func shotWindows(t *testing.T, titles []string) (uint32, []uint64) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "-test.run=^TestShotWindowChild$")
	cmd.Env = append(os.Environ(), "ORBIT_SHOT_CHILD="+strings.Join(titles, "\n"))
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	lines := make(chan string)
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	var hwnds []uint64
	deadline := time.After(10 * time.Second)
	for len(hwnds) < len(titles) {
		select {
		case l, ok := <-lines:
			if !ok {
				t.Skip("the test window couldn't open: no desktop?")
			}
			if s, found := strings.CutPrefix(l, "hwnd="); found {
				h, _ := strconv.ParseUint(s, 10, 64)
				hwnds = append(hwnds, h)
			} else if strings.HasPrefix(l, "nodesktop") {
				t.Skipf("no desktop: %s", l)
			}
		case <-deadline:
			t.Fatal("the test windows didn't open")
		}
	}
	go func() { // keep reading so the child never blocks
		for range lines {
		}
	}()
	time.Sleep(300 * time.Millisecond) // shown and painted
	return uint32(cmd.Process.Pid), hwnds
}

// TestShotWindowChild is TestShotsE2E's child process: it opens a window per line of ORBIT_SHOT_CHILD (the first
// on top, topmost, never activated so the app in front keeps the keyboard), each changing its colours every
// 250 ms, prints "hwnd=<id>" for each and closes them after a minute (or when the test kills it).
func TestShotWindowChild(t *testing.T) {
	spec := os.Getenv("ORBIT_SHOT_CHILD")
	if spec == "" {
		t.Skip("TestShotsE2E's child process")
	}
	runtime.LockOSThread()
	var (
		u32        = windows.NewLazySystemDLL("user32.dll")
		g32        = windows.NewLazySystemDLL("gdi32.dll")
		regClass   = u32.NewProc("RegisterClassExW")
		create     = u32.NewProc("CreateWindowExW")
		show       = u32.NewProc("ShowWindow")
		update     = u32.NewProc("UpdateWindow")
		defProc    = u32.NewProc("DefWindowProcW")
		getMsg     = u32.NewProc("GetMessageW")
		dispatch   = u32.NewProc("DispatchMessageW")
		setTimer   = u32.NewProc("SetTimer")
		invalidate = u32.NewProc("InvalidateRect")
		beginPaint = u32.NewProc("BeginPaint")
		endPaint   = u32.NewProc("EndPaint")
		clientRect = u32.NewProc("GetClientRect")
		fillRect   = u32.NewProc("FillRect")
		postQuit   = u32.NewProc("PostQuitMessage")
		brush      = g32.NewProc("CreateSolidBrush")
		delObj     = g32.NewProc("DeleteObject")
	)
	type wndClassEx struct {
		size, style            uint32
		proc                   uintptr
		clsExtra, wndExtra     int32
		inst, icon, cursor, bg uintptr
		menu, name             *uint16
		iconSm                 uintptr
	}
	const (
		wmPaint, wmTimer, wmPrintClient = 0x000F, 0x0113, 0x0318
		wsOverlappedWindow              = 0x00CF0000
		wsExTopmost, wsExNoActivate     = 0x00000008, 0x08000000
		wsExAppWindow                   = 0x00040000
		swShowNoActivate                = 4
		tickID, quitID                  = 1, 2
	)
	ticks := map[uintptr]int{}
	paint := func(h, dc uintptr) {
		n := ticks[h]
		var r struct{ l, t, r, b int32 }
		clientRect.Call(h, uintptr(unsafe.Pointer(&r)))
		bg := uintptr(0x00202020) // dark, then light: a change any screenshot sees
		if n%2 == 1 {
			bg = 0x00E8E8E8
		}
		b, _, _ := brush.Call(bg)
		fillRect.Call(dc, uintptr(unsafe.Pointer(&r)), b)
		delObj.Call(b)
		bar := r // a coloured bar that moves: every frame differs
		bar.l = int32(n*37) % max(1, r.r-60)
		bar.r = bar.l + 60
		b, _, _ = brush.Call(uintptr(0x000000FF) << (8 * (n % 3)))
		fillRect.Call(dc, uintptr(unsafe.Pointer(&bar)), b)
		delObj.Call(b)
	}
	name, _ := syscall.UTF16PtrFromString("OrbitShotsE2E")
	wc := wndClassEx{proc: syscall.NewCallback(func(h, m, w, l uintptr) uintptr {
		switch m {
		case wmTimer:
			if w == quitID {
				postQuit.Call(0)
				return 0
			}
			ticks[h]++
			invalidate.Call(h, 0, 0)
			return 0
		case wmPaint:
			var ps [128]byte
			dc, _, _ := beginPaint.Call(h, uintptr(unsafe.Pointer(&ps[0])))
			paint(h, dc)
			endPaint.Call(h, uintptr(unsafe.Pointer(&ps[0])))
			return 0
		case wmPrintClient:
			paint(h, w)
			return 0
		}
		r, _, _ := defProc.Call(h, m, w, l)
		return r
	}), name: name}
	wc.size = uint32(unsafe.Sizeof(wc))
	if r, _, err := regClass.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		fmt.Printf("nodesktop RegisterClassExW: %v\n", err)
		return
	}
	titles := strings.Split(spec, "\n")
	var hwnds []uintptr
	for i := len(titles) - 1; i >= 0; i-- { // the last first: the call's window ends up on top
		title, _ := syscall.UTF16PtrFromString(titles[i])
		ex, x, y, w, h := uintptr(wsExNoActivate|wsExAppWindow), 120+i*40, 120+i*40, 560, 380
		if i == 0 {
			ex |= wsExTopmost
			w, h = 720, 460
		}
		hw, _, err := create.Call(ex, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(title)), wsOverlappedWindow,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, 0, 0)
		if hw == 0 {
			fmt.Printf("nodesktop CreateWindowExW: %v\n", err)
			return
		}
		show.Call(hw, swShowNoActivate)
		update.Call(hw)
		setTimer.Call(hw, tickID, 250, 0)
		hwnds = append(hwnds, hw)
	}
	setTimer.Call(hwnds[0], quitID, 60_000, 0)
	slices.Reverse(hwnds)
	var b bytes.Buffer
	for _, h := range hwnds {
		fmt.Fprintf(&b, "hwnd=%d\n", h)
	}
	os.Stdout.Write(b.Bytes())
	var msg [48]byte
	for {
		if r, _, _ := getMsg.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0); r == 0 || int32(r) == -1 {
			return
		}
		dispatch.Call(uintptr(unsafe.Pointer(&msg[0])))
	}
}
