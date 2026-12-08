// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"net/http"
	"net/url"
	"sync"

	"orbit/internal/adb"
	"orbit/internal/platform"
)

// Phone app windows (PROTOCOL 20.6, POST /api/app/popout with "kind":"app" or "win"): a phone app in a native window
// of its own, as many as appWinMax at once, one per phone and app. This file keeps which are open; platform
// (appwin*.go) makes the windows.

const (
	appWinMax     = 8       // native app windows open at once: a page in a loop can't open hundreds
	appWinIconMax = 60000   // base64 characters of the app's icon (about 45 KB of PNG; the body is ≤ 64 KB)
	appWinTitle   = 256     // bytes
	appWinSizeMax = 16384   // CSS px, each side
	appWinPadMax  = 4096    // CSS px
	appWinRatio   = 1 << 20 // the largest side of an aspect
	appWinIDLen   = 16      // characters of a window id we make (4 to 32 of [A-Za-z0-9_-] are taken)
	appWinFull    = "close a phone app window first"
	appWinUnknown = "no such window"
	appWinNoIcon  = "icon must be a PNG in base64"
	appWinBadSize = "bad size"
	appWinBadWin  = "bad win"
)

// The native app windows; tests replace them.
var (
	appWindowsNative = platform.AppWindowsNative
	openAppWindow    = platform.OpenAppWindow
	setAppWindow     = platform.SetAppWindow
)

// appWins: the open native app windows by id (one Orbit, one set of windows).
var appWins struct {
	sync.Mutex
	byID map[string]appWinRef
}

type appWinRef struct{ device, pkg string }

func init() {
	platform.OnAppWindowGone(appWinGone)
}

// appWinGone: the user closed a window (or it couldn't be made).
func appWinGone(win string) {
	appWins.Lock()
	delete(appWins.byID, win)
	appWins.Unlock()
}

// validWinID: a window id as PROTOCOL 20.6 has it.
func validWinID(s string) bool {
	if len(s) < 4 || len(s) > 32 {
		return false
	}
	for _, r := range s {
		if !tokenChar(r) {
			return false
		}
	}
	return true
}

func newWinID() string {
	b := make([]byte, appWinIDLen*3/4)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// appWinIn is the part of the pop-out request for app windows.
type appWinIn struct {
	Pkg    string          `json:"pkg"`
	Title  *string         `json:"title"`
	W      int             `json:"w"`
	H      int             `json:"h"`
	Icon   string          `json:"icon"`
	Win    string          `json:"win"`
	Aspect json.RawMessage `json:"aspect"` // [w,h] or null (unlocks)
	PadW   int             `json:"padW"`
	PadH   int             `json:"padH"`
	Size   *[2]int         `json:"size"`
	Top    *bool           `json:"top"`
}

// openAppWin: {"kind":"app","device","pkg","title"?,"w"?,"h"?,"icon"?} → {"ok":true,"native","win"}. A new window,
// or the one already showing that phone's app brought to the front.
func (s *Server) openAppWin(w http.ResponseWriter, r *http.Request, device string, in appWinIn) {
	if !adb.ValidPackage(in.Pkg) {
		writeErr(w, http.StatusBadRequest, "bad pkg")
		return
	}
	title := ""
	if in.Title != nil {
		if len(*in.Title) > appWinTitle {
			writeErr(w, http.StatusBadRequest, "title too long")
			return
		}
		title = cleanTitle(*in.Title)
	}
	if in.W != 0 || in.H != 0 {
		if in.W < 1 || in.H < 1 || in.W > appWinSizeMax || in.H > appWinSizeMax {
			writeErr(w, http.StatusBadRequest, appWinBadSize)
			return
		}
	}
	var icon []byte
	if in.Icon != "" {
		var err error
		if len(in.Icon) > appWinIconMax {
			writeErr(w, http.StatusBadRequest, "icon too large")
			return
		}
		if icon, err = base64.StdEncoding.DecodeString(in.Icon); err != nil {
			writeErr(w, http.StatusBadRequest, appWinNoIcon)
			return
		}
		if c, err := png.DecodeConfig(bytes.NewReader(icon)); err != nil || c.Width < 1 || c.Height < 1 || c.Width > 1024 || c.Height > 1024 {
			writeErr(w, http.StatusBadRequest, appWinNoIcon)
			return
		}
	}
	win := newWinID()
	if !appWindowsNative() { // the page shows the app in the Orbit window, under this id
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "native": false, "win": win})
		return
	}
	ref := appWinRef{device, in.Pkg}
	appWins.Lock()
	defer appWins.Unlock()
	for id, o := range appWins.byID {
		if o != ref {
			continue
		}
		if setAppWindow(id, platform.AppWindowOp{Raise: true}) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "native": true, "win": id})
			return
		}
		delete(appWins.byID, id) // it went just now
	}
	if len(appWins.byID) >= appWinMax {
		writeErr(w, http.StatusConflict, appWinFull)
		return
	}
	// localOnly let the caller in, so its session is unlocked; the new window shares the cookie jar (as the
	// pop-out does): it must not come up locked.
	u := s.launchURL(s.checkSession(r) == sessionOK) + "&pop=app&dev=" + url.QueryEscape(device) +
		"&pkg=" + in.Pkg + "&win=" + win
	native := openAppWindow(platform.AppWindow{Win: win, Device: device, Pkg: in.Pkg, URL: u, Title: title, W: in.W, H: in.H, Icon: icon})
	if native {
		if appWins.byID == nil {
			appWins.byID = map[string]appWinRef{}
		}
		appWins.byID[win] = ref
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "native": native, "win": win})
}

// setAppWin: {"win", then any of "aspect":[w,h]|null,"padW","padH" / "size":[w,h] / "title" / "top" / "close"} →
// {"ok":true,"native"}; 404 for a window that isn't open.
func (s *Server) setAppWin(w http.ResponseWriter, in appWinIn, closeIt bool) {
	if !validWinID(in.Win) {
		writeErr(w, http.StatusBadRequest, appWinBadWin)
		return
	}
	op := platform.AppWindowOp{Close: closeIt, Top: in.Top}
	if in.Title != nil {
		if len(*in.Title) > appWinTitle {
			writeErr(w, http.StatusBadRequest, "title too long")
			return
		}
		t := cleanTitle(*in.Title)
		op.Title = &t
	}
	if len(in.Aspect) > 0 {
		op.Lock = true
		if string(in.Aspect) != "null" {
			var a [2]int
			if json.Unmarshal(in.Aspect, &a) != nil || a[0] < 1 || a[1] < 1 || a[0] > appWinRatio || a[1] > appWinRatio ||
				in.PadW < 0 || in.PadH < 0 || in.PadW > appWinPadMax || in.PadH > appWinPadMax {
				writeErr(w, http.StatusBadRequest, "bad aspect")
				return
			}
			op.Shape = &platform.AppShape{W: a[0], H: a[1], PadW: in.PadW, PadH: in.PadH}
		}
	}
	if in.Size != nil {
		if in.Size[0] < 1 || in.Size[1] < 1 || in.Size[0] > appWinSizeMax || in.Size[1] > appWinSizeMax {
			writeErr(w, http.StatusBadRequest, appWinBadSize)
			return
		}
		op.Size = *in.Size
	}
	if !op.Close && op.Top == nil && op.Title == nil && !op.Lock && in.Size == nil {
		writeErr(w, http.StatusBadRequest, "nothing to change")
		return
	}
	if !appWindowsNative() {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true, "native": false})
		return
	}
	appWins.Lock()
	_, open := appWins.byID[in.Win]
	if open && (!setAppWindow(in.Win, op) || op.Close) { // gone, or going: a reopen makes a new window
		delete(appWins.byID, in.Win)
		open = open && op.Close
	}
	appWins.Unlock()
	if !open {
		writeErr(w, http.StatusNotFound, appWinUnknown)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true, "native": true})
}
