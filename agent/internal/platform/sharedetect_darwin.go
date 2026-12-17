// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// ScreenShareApp names the app sharing this screen now ("Zoom", "Google Chrome"), "" when none seems to: the
// on-screen windows' titles and owners (CGWindowList, appwindows_darwin.go) through shareApp (PROTOCOL 48), the same
// rule as on Windows. Window titles need Screen & System Audio Recording: without it macOS hides them and nothing is
// found (privacy mode still turns on while a paired device views this screen through Orbit).

import "orbit/internal/cocoa"

func ScreenShareApp() (app string) {
	cocoa.Pool(func() {
		wins, ok := macWindows()
		if !ok {
			return
		}
		for _, w := range wins {
			if w.name == "" {
				continue
			}
			if a := shareApp(w.name, macShareExe(w.owner)); a != "" {
				app = a
				return
			}
		}
	})
	return app
}
