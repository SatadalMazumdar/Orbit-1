// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"os"
	"slices"
	"testing"

	"orbit/internal/audio"
)

func TestBundleApp(t *testing.T) {
	for id, want := range map[string]string{
		"us.zoom.xos":                     "Zoom",
		"com.google.Chrome.helper":        "Chrome",
		"com.google.Chrome.helper.Plugin": "Chrome",
		"com.microsoft.teams2":            "Teams",
		"com.hnc.Discord.helper":          "Discord",
		"com.apple.WebKit.GPU":            "Safari",
		"com.apple.FaceTime":              "FaceTime",
		"com.google":                      "",
		"com.google.chromecast":           "",
		"com.superduper.superwhisper":     "",
		"com.apple.SpeechRecognitionCore": "",
		"":                                "",
		"   ":                             "",
	} {
		if got := bundleApp(id); got != want {
			t.Errorf("bundleApp(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestCallHoldersMac(t *testing.T) {
	users := []audio.MicUser{
		{PID: 10, Bundle: "us.zoom.xos"},
		{PID: 11, Bundle: "com.google.Chrome.helper"},
		{PID: 12, Bundle: "com.google.Chrome.helper"},
		{PID: uint32(os.Getpid()), Bundle: "us.zoom.xos"}, // never Orbit itself
		{PID: 13, Bundle: "com.superduper.superwhisper"},
		{PID: 14, Exe: "Teams.exe"}, // Windows' names still count
	}
	if got := callHolders(users); !slices.Equal(got, []string{"Zoom", "Chrome", "Teams"}) {
		t.Fatalf("callHolders = %q", got)
	}
}
