// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orbit/internal/config"
	"orbit/internal/platform"
)

// fakeAppWins replaces the native app windows for one test.
type fakeAppWins struct {
	native bool
	opened []platform.AppWindow
	ops    map[string][]platform.AppWindowOp
	gone   map[string]bool // SetAppWindow answers false for these
}

func stubAppWins(t *testing.T, native bool) *fakeAppWins {
	f := &fakeAppWins{native: native, ops: map[string][]platform.AppWindowOp{}, gone: map[string]bool{}}
	oldNative, oldOpen, oldSet := appWindowsNative, openAppWindow, setAppWindow
	appWindowsNative = func() bool { return f.native }
	openAppWindow = func(a platform.AppWindow) bool { f.opened = append(f.opened, a); return f.native }
	setAppWindow = func(win string, op platform.AppWindowOp) bool {
		if f.gone[win] {
			return false
		}
		f.ops[win] = append(f.ops[win], op)
		return true
	}
	appWins.Lock()
	appWins.byID = nil
	appWins.Unlock()
	t.Cleanup(func() {
		appWindowsNative, openAppWindow, setAppWindow = oldNative, oldOpen, oldSet
		appWins.Lock()
		appWins.byID = nil
		appWins.Unlock()
	})
	return f
}

type appWinOut struct {
	OK     bool
	Native bool
	Win    string
	Error  string
}

func popout(t *testing.T, f *feat, body string) (int, appWinOut) {
	t.Helper()
	w := as(localPeer, f.srv.appPopout, "POST", "/api/app/popout", body, nil)
	var out appWinOut
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestAppWindowOpen(t *testing.T) {
	fw := stubAppWins(t, true)
	f := newFeat(t, nil)
	code, out := popout(t, f, `{"kind":"app","device":"phone 1&x","pkg":"com.google.android.youtube","title":"You\u0007Tube","w":412,"h":915}`)
	if code != 200 || !out.OK || !out.Native || !validWinID(out.Win) || len(fw.opened) != 1 {
		t.Fatalf("open: %d %+v %v", code, out, fw.opened)
	}
	a := fw.opened[0]
	if a.Win != out.Win || a.Device != "phone 1&x" || a.Pkg != "com.google.android.youtube" || a.Title != "YouTube" || a.W != 412 || a.H != 915 || a.Icon != nil {
		t.Fatalf("window %+v", a)
	}
	tail := "&pop=app&dev=phone+1%26x&pkg=com.google.android.youtube&win=" + out.Win
	if !strings.HasPrefix(a.URL, "http://127.0.0.1:") || !strings.Contains(a.URL, "/#launch=") || !strings.HasSuffix(a.URL, tail) {
		t.Fatalf("url %q", a.URL)
	}
	// a one-time launch token, locked exactly when the caller is (no session here: not unlocked)
	tok := strings.TrimSuffix(a.URL[strings.Index(a.URL, "#launch=")+8:], tail)
	if l, ok := f.srv.useLaunch(tok); !ok || l.unlocked || l.launcher {
		t.Fatalf("launch token: usable %v, unlocked %v, launcher %v", ok, l.unlocked, l.launcher)
	}

	// the same phone's app again: that window comes to the front, no second one
	if code, again := popout(t, f, `{"kind":"app","device":"phone 1&x","pkg":"com.google.android.youtube"}`); code != 200 || again.Win != out.Win || !again.Native || len(fw.opened) != 1 {
		t.Fatalf("again: %d %+v, %d opened", code, again, len(fw.opened))
	}
	if ops := fw.ops[out.Win]; len(ops) != 1 || !ops[0].Raise {
		t.Fatalf("raise: %+v", ops)
	}
	// another app, or the same app of another phone: new windows
	_, other := popout(t, f, `{"kind":"app","device":"phone 1&x","pkg":"com.whatsapp"}`)
	_, phone2 := popout(t, f, `{"kind":"app","device":"phone2","pkg":"com.google.android.youtube"}`)
	if len(fw.opened) != 3 || other.Win == out.Win || phone2.Win == out.Win || other.Win == phone2.Win {
		t.Fatalf("others: %+v %+v %d", other, phone2, len(fw.opened))
	}
	// a window that went (closed by the user just now) is opened afresh
	fw.gone[other.Win] = true
	if _, re := popout(t, f, `{"kind":"app","device":"phone 1&x","pkg":"com.whatsapp"}`); re.Win == other.Win || len(fw.opened) != 4 {
		t.Fatalf("reopen: %+v %d", re, len(fw.opened))
	}
}

func TestAppWindowIcon(t *testing.T) {
	fw := stubAppWins(t, true)
	f := newFeat(t, nil)
	var b bytes.Buffer
	png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 48, 48)))
	icon := base64.StdEncoding.EncodeToString(b.Bytes())
	if code, _ := popout(t, f, `{"kind":"app","device":"p","pkg":"com.a.b","icon":"`+icon+`"}`); code != 200 || !bytes.Equal(fw.opened[0].Icon, b.Bytes()) {
		t.Fatalf("icon: %d", code)
	}
	for _, bad := range []string{"not base64!", base64.StdEncoding.EncodeToString([]byte("GIF89a....")), strings.Repeat("A", appWinIconMax+4)} {
		if code, out := popout(t, f, `{"kind":"app","device":"p","pkg":"com.a.c","icon":"`+bad+`"}`); code != 400 {
			t.Fatalf("icon %.20q: %d %+v", bad, code, out)
		}
	}
	var big bytes.Buffer
	png.Encode(&big, image.NewNRGBA(image.Rect(0, 0, 1025, 1)))
	if code, _ := popout(t, f, `{"kind":"app","device":"p","pkg":"com.a.c","icon":"`+base64.StdEncoding.EncodeToString(big.Bytes())+`"}`); code != 400 {
		t.Fatalf("icon 1025 px wide: %d", code)
	}
}

func TestAppWindowRefusals(t *testing.T) {
	fw := stubAppWins(t, true)
	f := newFeat(t, nil)
	for _, body := range []string{
		`{"kind":"app","pkg":"com.a.b"}`,                      // no device
		`{"kind":"app","device":"p"}`,                         // no app
		`{"kind":"app","device":"p","pkg":"youtube"}`,         // not an application id
		`{"kind":"app","device":"p","pkg":"com.a.b&win=x"}`,   // nor this
		`{"kind":"app","device":"p","pkg":"com.a.b","w":412}`, // half a size
		`{"kind":"app","device":"p","pkg":"com.a.b","w":-1,"h":5}`,
		`{"kind":"app","device":"p","pkg":"com.a.b","w":16385,"h":900}`,
		`{"kind":"app","device":"p","pkg":"com.a.b","title":"` + strings.Repeat("x", 257) + `"}`,
		`{"kind":"apps","device":"p","pkg":"com.a.b"}`,
	} {
		if code, out := popout(t, f, body); code != 400 || out.Error == "" {
			t.Fatalf("%s: %d %+v", body, code, out)
		}
	}
	if len(fw.opened) != 0 {
		t.Fatalf("opened %v", fw.opened)
	}
}

func TestAppWindowCap(t *testing.T) {
	fw := stubAppWins(t, true)
	f := newFeat(t, nil)
	var wins []string
	for i := range appWinMax {
		code, out := popout(t, f, `{"kind":"app","device":"p","pkg":"com.app.n`+string(rune('a'+i))+`"}`)
		if code != 200 {
			t.Fatalf("window %d: %d", i, code)
		}
		wins = append(wins, out.Win)
	}
	code, out := popout(t, f, `{"kind":"app","device":"p","pkg":"com.app.more"}`)
	if code != 409 || out.Error != appWinFull || len(fw.opened) != appWinMax {
		t.Fatalf("past the cap: %d %+v %d", code, out, len(fw.opened))
	}
	// an open one still comes to the front at the cap
	if code, again := popout(t, f, `{"kind":"app","device":"p","pkg":"com.app.na"}`); code != 200 || again.Win != wins[0] {
		t.Fatalf("at the cap: %d %+v", code, again)
	}
	// the user closed one: room again
	appWinGone(wins[3])
	if code, _ := popout(t, f, `{"kind":"app","device":"p","pkg":"com.app.more"}`); code != 200 {
		t.Fatalf("after one went: %d", code)
	}
	// closed through the API: room at once (the window is going)
	if code, _ := popout(t, f, `{"win":"`+wins[4]+`","close":true}`); code != 200 {
		t.Fatalf("close: %d", code)
	}
	if code, _ := popout(t, f, `{"kind":"app","device":"p","pkg":"com.app.evenmore"}`); code != 200 {
		t.Fatalf("after a close: %d", code)
	}
}

func TestAppWindowOps(t *testing.T) {
	fw := stubAppWins(t, true)
	f := newFeat(t, nil)
	_, out := popout(t, f, `{"kind":"app","device":"p","pkg":"com.a.b"}`)
	win := out.Win
	ok := func(body string) platform.AppWindowOp {
		t.Helper()
		before := len(fw.ops[win])
		code, o := popout(t, f, body)
		if code != 200 || !o.OK || !o.Native || len(fw.ops[win]) != before+1 {
			t.Fatalf("%s: %d %+v", body, code, o)
		}
		return fw.ops[win][before]
	}
	if op := ok(`{"win":"` + win + `","aspect":[1080,2400],"padW":0,"padH":40}`); !op.Lock || op.Shape == nil || *op.Shape != (platform.AppShape{W: 1080, H: 2400, PadH: 40}) {
		t.Fatalf("aspect: %+v", op)
	}
	if op := ok(`{"win":"` + win + `","aspect":null}`); !op.Lock || op.Shape != nil {
		t.Fatalf("unlock: %+v", op)
	}
	if op := ok(`{"win":"` + win + `","size":[500,900]}`); op.Size != [2]int{500, 900} || op.Lock {
		t.Fatalf("size: %+v", op)
	}
	if op := ok(`{"win":"` + win + `","title":"Maps‮"}`); op.Title == nil || *op.Title != "Maps" {
		t.Fatalf("title: %+v", op)
	}
	if op := ok(`{"win":"` + win + `","top":true}`); op.Top == nil || !*op.Top {
		t.Fatalf("top: %+v", op)
	}
	if op := ok(`{"win":"` + win + `","top":false}`); op.Top == nil || *op.Top {
		t.Fatalf("not on top: %+v", op)
	}
	for _, body := range []string{
		`{"win":"` + win + `"}`, // nothing to change
		`{"win":"` + win + `","aspect":[0,16]}`,
		`{"win":"` + win + `","aspect":[9]}`,
		`{"win":"` + win + `","aspect":"9:16"}`,
		`{"win":"` + win + `","aspect":[9,16],"padH":-1}`,
		`{"win":"` + win + `","aspect":[9,16],"padW":5000}`,
		`{"win":"` + win + `","size":[0,900]}`,
		`{"win":"` + win + `","size":[500,16385]}`,
		`{"win":"` + win + `","title":"` + strings.Repeat("x", 257) + `"}`,
		`{"win":"abc","close":true}`,                             // too short
		`{"win":"` + strings.Repeat("a", 33) + `","close":true}`, // too long
		`{"win":"ab&cd","close":true}`,
	} {
		if code, o := popout(t, f, body); code != 400 {
			t.Fatalf("%s: %d %+v", body, code, o)
		}
	}
	if code, o := popout(t, f, `{"win":"nosuchwindow","close":true}`); code != 404 || o.Error != appWinUnknown {
		t.Fatalf("unknown: %d %+v", code, o)
	}
	// gone underneath (the user closed it): 404, and forgotten
	fw.gone[win] = true
	if code, _ := popout(t, f, `{"win":"`+win+`","top":true}`); code != 404 {
		t.Fatalf("gone: %d", code)
	}
	delete(fw.gone, win)
	if code, _ := popout(t, f, `{"win":"`+win+`","top":true}`); code != 404 {
		t.Fatalf("forgotten: %d", code)
	}
	// close: the window gets the close, then it is unknown
	_, out = popout(t, f, `{"kind":"app","device":"p","pkg":"com.a.b"}`)
	if op := func() platform.AppWindowOp { win = out.Win; return ok(`{"win":"` + win + `","close":true}`) }(); !op.Close {
		t.Fatalf("close: %+v", op)
	}
	if code, _ := popout(t, f, `{"win":"`+win+`","close":true}`); code != 404 {
		t.Fatalf("closed twice: %d", code)
	}
	// "close" without a window id still closes the single pop-out
	closed := 0
	oldClose := closePopout
	closePopout = func() { closed++ }
	t.Cleanup(func() { closePopout = oldClose })
	if code, _ := popout(t, f, `{"close":true}`); code != 200 || closed != 1 {
		t.Fatalf("pop-out close: %d %d", code, closed)
	}
}

// Without native windows (Linux, or no WebView2) the page shows the app itself: an id, no window, and every change
// answered native:false.
func TestAppWindowNotNative(t *testing.T) {
	fw := stubAppWins(t, false)
	f := newFeat(t, nil)
	code, out := popout(t, f, `{"kind":"app","device":"p","pkg":"com.a.b","w":412,"h":915}`)
	if code != 200 || !out.OK || out.Native || !validWinID(out.Win) || len(fw.opened) != 0 {
		t.Fatalf("open: %d %+v %v", code, out, fw.opened)
	}
	for _, body := range []string{`{"win":"` + out.Win + `","aspect":[9,16],"padH":40}`, `{"win":"anyw","close":true}`, `{"win":"anyw","size":[300,400]}`} {
		w := as(localPeer, f.srv.appPopout, "POST", "/api/app/popout", body, nil)
		if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"native":false,"ok":true}` {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	if code, _ := popout(t, f, `{"kind":"app","device":"p","pkg":"bad"}`); code != 400 {
		t.Fatalf("still validated: %d", code)
	}
}

// Only the local dashboard opens windows: a tailnet peer is refused before the handler.
func TestAppWindowLocalOnly(t *testing.T) {
	fw := stubAppWins(t, true)
	f := newFeat(t, nil)
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47800/api/app/popout", strings.NewReader(`{"kind":"app","device":"p","pkg":"com.a.b"}`))
	r.RemoteAddr = "100.64.1.2:50000"
	w := httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || len(fw.opened) != 0 {
		t.Fatalf("from the tailnet: %d %s", w.Code, w.Body)
	}
}

func TestValidWinID(t *testing.T) {
	for _, s := range []string{"abcd", "A-b_9", strings.Repeat("z", 32), newWinID()} {
		if !validWinID(s) {
			t.Errorf("%q refused", s)
		}
	}
	for _, s := range []string{"", "abc", strings.Repeat("z", 33), "ab cd", "ab/cd", "abcé"} {
		if validWinID(s) {
			t.Errorf("%q taken", s)
		}
	}
	if len(newWinID()) != appWinIDLen {
		t.Errorf("id length %d", len(newWinID()))
	}
}

// The app window's launch token opens an unlocked session exactly when the caller's is (as the pop-out's).
func TestAppWindowLaunchKeepsUnlock(t *testing.T) {
	fw := stubAppWins(t, true)
	e := newEnv(t, nil)
	e.cfg.Update(func(c *config.Config) error { c.Lock = config.Lock{Mode: config.LockPIN, PinHash: "x"}; return nil })
	token := func(u, tail string) string {
		_, tok, _ := strings.Cut(u, "#launch=")
		return strings.TrimSuffix(tok, tail)
	}
	tray := token(e.srv.LaunchURL(), "")
	r := httptest.NewRequest("POST", "http://127.0.0.1:47800/api/app/session", strings.NewReader(`{"launch":"`+tray+`"}`))
	r.RemoteAddr = local
	w := httptest.NewRecorder()
	e.srv.Handler().ServeHTTP(w, r)
	ck := ""
	for _, c := range w.Result().Cookies() {
		ck = c.Value
	}
	if w.Code != 200 || ck == "" {
		t.Fatalf("session: %d %s", w.Code, w.Body)
	}
	e.cookie = ck
	open := func() bool {
		t.Helper()
		before := len(fw.opened)
		if w := e.req("POST", "/api/app/popout", local, "session", `{"kind":"app","device":"p","pkg":"com.a.b`+string(rune('a'+before))+`"}`); w.Code != 200 || len(fw.opened) != before+1 {
			t.Fatalf("open: %d %s", w.Code, w.Body)
		}
		a := fw.opened[before]
		l, ok := e.srv.useLaunch(token(a.URL, "&pop=app&dev=p&pkg="+a.Pkg+"&win="+a.Win))
		if !ok {
			t.Fatalf("token unusable: %q", a.URL)
		}
		return l.unlocked
	}
	// a locked caller can't open anything (localOnly answers 423 first); unlocked, the window comes up unlocked
	if w := e.req("POST", "/api/app/popout", local, "session", `{"kind":"app","device":"p","pkg":"com.a.b"}`); w.Code != 423 || len(fw.opened) != 0 {
		t.Fatalf("locked caller: %d %s", w.Code, w.Body)
	}
	r = httptest.NewRequest("POST", "http://127.0.0.1:47800/api/app/unlock", nil)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: ck})
	e.srv.SessionUnlock(r)
	if !open() {
		t.Fatal("unlocked caller: the window's token is locked")
	}
}
