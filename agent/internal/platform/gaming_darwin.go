// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"sync"
	"time"

	"orbit/internal/cocoa"
)

// GameRunning: a game has the screen — the frontmost app (NSWorkspace) is a game by its Info.plist category or
// Steam folder (macGameApp) and one of its windows covers a whole display. Gaming mode's automatic switch
// (docs/NOTES.md 6). Other full-screen apps (a video, a presentation) don't count. Kept 2 s.
func GameRunning() bool {
	gameCache.Lock()
	defer gameCache.Unlock()
	if !gameCache.at.IsZero() && time.Since(gameCache.at) < 2*time.Second {
		return gameCache.on
	}
	gameCache.on, gameCache.at = gameRunning(), time.Now()
	return gameCache.on
}

var gameCache struct {
	sync.Mutex
	on bool
	at time.Time
}

func gameRunning() (on bool) {
	pid := 0
	cocoa.Pool(func() {
		cocoa.Load("AppKit")
		ws := cocoa.Send(cocoa.Class("NSWorkspace"), "sharedWorkspace")
		app := cocoa.Send(ws, "frontmostApplication")
		if app == 0 {
			return
		}
		url := cocoa.Send(app, "bundleURL")
		if url == 0 {
			return
		}
		category := cocoa.GoString(cocoa.Send(cocoa.Send(cocoa.Class("NSBundle"), "bundleWithURL:", url),
			"objectForInfoDictionaryKey:", cocoa.String("LSApplicationCategoryType")))
		if macGameApp(category, cocoa.GoString(cocoa.Send(url, "path"))) {
			pid = int(cocoa.Get[int32](app, "processIdentifier")) // pid_t
		}
	})
	if pid == 0 {
		return false
	}
	sizes := macDisplaySizes()
	cocoa.Pool(func() {
		wins, ok := macWindows()
		if !ok {
			return
		}
		for _, w := range wins {
			if w.pid != pid || w.layer != 0 {
				continue
			}
			for _, s := range sizes {
				if w.w >= s[0] && w.h >= s[1] {
					on = true
					return
				}
			}
		}
	})
	return on
}
