// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"orbit/internal/adb"
	"orbit/internal/config"
)

// App windows on a real phone or emulator, through the dashboard's routes: two app windows and the phone's screen at
// once, a tap and typing in one, a resize and a density change, one closed. Each step saves a key frame of every
// stream (raw H.264, ready for ffmpeg) to ORBIT_WINDOW_OUT. Skipped unless ORBIT_WINDOW_LIVE names the device's serial:
//
//	ORBIT_WINDOW_LIVE=<serial> ORBIT_MIRROR_ADB=<adb> [ORBIT_MIRROR_ADB_PORT=5037] ORBIT_WINDOW_OUT=<folder>
//	[ORBIT_WINDOW_APPS=com.android.settings,com.google.android.deskclock] go test ./internal/server -run TestWindowLive -v
func TestWindowLive(t *testing.T) {
	serial := os.Getenv("ORBIT_WINDOW_LIVE")
	if serial == "" {
		t.Skip("set ORBIT_WINDOW_LIVE to a device's adb serial")
	}
	out := os.Getenv("ORBIT_WINDOW_OUT")
	os.MkdirAll(out, 0o755)
	apps := strings.Split(os.Getenv("ORBIT_WINDOW_APPS"), ",")
	if len(apps) != 2 {
		apps = []string{"com.android.settings", "com.google.android.deskclock"}
	}
	adbPath := os.Getenv("ORBIT_MIRROR_ADB")
	port, _ := strconv.Atoi(os.Getenv("ORBIT_MIRROR_ADB_PORT"))
	oldF, oldE, oldP := adbFinder, adbExec, adbPort
	adbFinder = func() adb.Finder {
		return adb.Finder{GOOS: "linux", IsFile: func(p string) bool { return p == adbPath }, LookPath: func(string) (string, error) { return adbPath, nil }}
	}
	adbExec, adbPort = exec.CommandContext, port
	t.Cleanup(func() { adbFinder, adbExec, adbPort = oldF, oldE, oldP })
	c := adb.Client{Path: adbPath, Exec: exec.CommandContext, Port: port}
	sh := func(args ...string) string {
		cmd := c.Exec(context.Background(), adbPath, append([]string{"-s", serial, "shell"}, args...)...)
		cmd.Env = append(os.Environ(), "ANDROID_ADB_SERVER_PORT="+strconv.Itoa(port))
		b, _ := cmd.CombinedOutput()
		return string(b)
	}

	e := newEnv(t, nil)
	e.phone(t, "android-1")
	e.cfg.Update(func(cf *config.Config) error { cf.Adb = map[string]string{"android-1": serial}; return nil })

	// the first app is open on the phone's own screen already: what happens to it when a window opens it?
	sh("am", "start", "-W", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER", "-p", apps[0])
	time.Sleep(time.Second)
	t.Logf("before: %s", tasks(sh))

	streams := map[string]*liveStream{}
	open := func(name, query string) {
		t0 := time.Now()
		code, recs, stop := openMirror(t, e, query)
		if code != 200 {
			t.Fatalf("%s: %d", name, code)
		}
		ls := &liveStream{name: name, stop: stop, t0: t0, resp: time.Now(), first: make(chan struct{})}
		go ls.read(t, recs)
		select {
		case <-ls.first:
		case <-time.After(20 * time.Second):
			t.Fatalf("%s: no picture", name)
		}
		t.Logf("%s: response after %d ms, first key frame after %d ms", name, ls.resp.Sub(t0).Milliseconds(), ls.firstAt.Sub(t0).Milliseconds())
		streams[name] = ls
	}
	snap := func(step string) {
		time.Sleep(1500 * time.Millisecond) // let the app draw
		for name, ls := range streams {
			if ls.closed() {
				continue
			}
			ls.mu.Lock()
			os.WriteFile(filepath.Join(out, name+"-"+step+".h264"), ls.gop, 0o644) // ffmpeg's last picture = now
			ls.mu.Unlock()
		}
	}
	first := apps[0][strings.LastIndex(apps[0], ".")+1:]
	second := apps[1][strings.LastIndex(apps[1], ".")+1:]
	open("phone", "?kbps=6000")
	open("win-"+first, "?win="+first+"&app="+apps[0]+"&w=720&h=1440&dpi=320")
	open("win-"+second, "?win="+second+"&app="+apps[1]+"&w=720&h=1440&dpi=320")
	time.Sleep(2 * time.Second)
	t.Logf("windows: %s", e.req("GET", "/api/devices/android-1/adb", local, testKey, "").Body)
	t.Logf("after opening: %s", tasks(sh))
	t.Logf("displays: %s", displays(sh))
	snap("1-open")

	// a tap on the first window's top (Settings' search field) and typing: only that window changes
	post := func(path, body string) string {
		w := e.req("POST", "/api/devices/android-1"+path, local, testKey, body)
		if w.Code != 200 {
			t.Errorf("%s %s: %d %s", path, body, w.Code, w.Body)
		}
		return w.Body.String()
	}
	post("/mirror/input?win="+first, `{"events":[{"t":"down","x":0.5,"y":0.06},{"t":"up","x":0.5,"y":0.06}]}`)
	time.Sleep(1500 * time.Millisecond)
	post("/mirror/input?win="+first, `{"events":[{"t":"text","s":"display"}]}`)
	time.Sleep(time.Second)
	ime := sh("dumpsys", "input_method")
	for _, l := range strings.Split(ime, "\n") {
		if strings.Contains(l, "mInputShown") || strings.Contains(l, "mCurFocusedWindowName") || strings.Contains(l, "isInputViewShown") || strings.Contains(l, "mImeShowing") {
			t.Logf("ime: %s", strings.TrimSpace(l))
		}
	}
	snap("2-typed")

	// zoom (a denser display: everything bigger), then a wider window
	t.Logf("zoom: %s", post("/mirror/window?win="+first, `{"dpi":480}`))
	snap("3-zoom")
	t.Logf("resize: %s", post("/mirror/window?win="+first, `{"w":1200,"h":900}`))
	snap("4-resized")

	// close the second window: its display goes, the first and the phone's screen go on
	streams["win-"+second].stop()
	time.Sleep(2 * time.Second)
	t.Logf("after closing %s: displays %s", second, displays(sh))
	t.Logf("tasks: %s", tasks(sh))
	snap("5-closed")
	for _, ls := range streams {
		ls.stop()
	}
	time.Sleep(2 * time.Second)
	t.Logf("all closed: displays %s; processes: %q", displays(sh), strings.TrimSpace(sh("pgrep", "-fl", "app_process")))
	t.Logf("tasks at the end: %s", tasks(sh))
}

// tasks: the app tasks and the display each is on.
func tasks(sh func(...string) string) string {
	var lines []string
	for _, l := range strings.Split(sh("dumpsys", "activity", "activities"), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "* Task{") && (strings.Contains(l, " A=") || strings.Contains(l, " I=")) && !strings.Contains(l, "type=home") ||
			strings.HasPrefix(l, "Display #") {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, " | ")
}

func displays(sh func(...string) string) string {
	var ids []string
	for _, l := range strings.Split(sh("dumpsys", "display"), "\n") {
		if i := strings.Index(l, "DisplayDeviceInfo{\""); i >= 0 {
			ids = append(ids, strings.SplitN(l[i+19:], "\"", 2)[0])
		}
	}
	return strings.Join(ids, ", ")
}

// liveStream reads one stream's records: the time of the first key frame, and key frames on request.
type liveStream struct {
	name          string
	stop          func()
	t0            time.Time
	resp, firstAt time.Time
	first         chan struct{}
	mu            sync.Mutex
	gop           []byte // the pictures since the last key frame (Annex B; the key frame carries SPS and PPS)
	ended         bool
}

func (ls *liveStream) closed() bool { ls.mu.Lock(); defer ls.mu.Unlock(); return ls.ended }

func (ls *liveStream) read(t *testing.T, recs chan mrec) {
	defer func() { ls.mu.Lock(); ls.ended = true; ls.mu.Unlock() }()
	for r := range recs {
		switch r.typ {
		case recFrame:
			ls.mu.Lock()
			if r.flags&1 != 0 {
				ls.gop = nil
				if ls.firstAt.IsZero() {
					ls.firstAt = time.Now()
					close(ls.first)
				}
			}
			if !ls.firstAt.IsZero() {
				ls.gop = append(ls.gop, r.body[4:]...)
			}
			ls.mu.Unlock()
		case recInfo:
			var v map[string]any
			json.Unmarshal(r.body, &v)
			if _, ok := v["fps"]; !ok {
				t.Logf("%s info %s", ls.name, r.body)
			}
		case recConfig:
			t.Logf("%s config %s", ls.name, r.body)
		}
	}
}
