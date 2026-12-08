// SPDX-License-Identifier: GPL-3.0-or-later

package server

import "strings"

// Calls on a Mac (PROTOCOL 49.8): audio.MicUsers gives each recording process's app by bundle ID (Core Audio's
// process objects, macOS 14.2 and later) rather than a program's file name. bundleApps are the call apps' bundle IDs,
// lowercase, with the name shown for them; an app's helpers (Chromium's and Electron's, which do the recording) have
// IDs that start with the app's and a dot. Safari and every other WebKit app record in WebKit's GPU process.
var bundleApps = map[string]string{
	"us.zoom.xos": "Zoom", "com.microsoft.teams": "Teams", "com.microsoft.teams2": "Teams",
	"com.tinyspeck.slackmacgap": "Slack", "com.hnc.discord": "Discord",
	"com.cisco.webexmeetingsapp": "Webex", "cisco-systems.spark": "Webex",
	"net.whatsapp.whatsapp": "WhatsApp", "desktop.whatsapp": "WhatsApp", "com.skype.skype": "Skype",
	"ru.keepcoder.telegram": "Telegram", "org.telegram.desktop": "Telegram",
	"org.whispersystems.signal-desktop": "Signal", "com.apple.facetime": "FaceTime",
	"com.google.chrome": "Chrome", "com.microsoft.edgemac": "Edge", "org.mozilla.firefox": "Firefox",
	"com.brave.browser": "Brave", "company.thebrowser.browser": "Arc", "com.operasoftware.opera": "Opera",
	"com.vivaldi.vivaldi": "Vivaldi", "com.apple.safari": "Safari", "com.apple.webkit.gpu": "Safari",
}

// bundleApp is a call app's name for a Mac app's bundle ID ("": not a call app, or no ID).
func bundleApp(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	for id != "" {
		if a, ok := bundleApps[id]; ok {
			return a
		}
		i := strings.LastIndexByte(id, '.')
		if i < 0 {
			break
		}
		id = id[:i]
	}
	return ""
}
