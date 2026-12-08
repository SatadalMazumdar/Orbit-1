// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"log"

	"github.com/ebitengine/purego/objc"

	"orbit/internal/cocoa"
)

// The Microphone permission (Privacy & Security → Microphone): voice commands and meetings (PROTOCOL 49), and this
// Mac's mic as a remote mic on another computer (PROTOCOL 15). macOS asks the first time a recording starts; the
// setup page can ask earlier. Its usage text is NSMicrophoneUsageDescription in Info.plist
// (cmd/orbit-release/macapp.go), and the hardened runtime needs the audio-input entitlement
// (agent/mac/Orbit.entitlements).

// avAudio is AVMediaTypeAudio (nil when AVFoundation can't be loaded).
func avAudio() ID {
	if cocoa.Load("AVFoundation") == 0 {
		return 0
	}
	return cocoa.StringConst("AVFoundation", "AVMediaTypeAudio")
}

// micPerm is +[AVCaptureDevice authorizationStatusForMediaType:] for audio. AVAuthorizationStatus has
// CBManagerAuthorization's values (not determined, restricted, denied, authorized).
func micPerm() permState {
	media := avAudio()
	if media == 0 || cocoa.Class("AVCaptureDevice") == 0 {
		return permUnknown
	}
	return bluetoothState(cocoa.Get[int64](cocoa.Class("AVCaptureDevice"), "authorizationStatusForMediaType:", media))
}

// askMic shows macOS's microphone prompt (only while Orbit was never answered).
func askMic() {
	media := avAudio()
	if media == 0 {
		return
	}
	cocoa.Pool(func() {
		blk := cocoa.Block(func(_ objc.Block, granted bool) {
			if !granted {
				log.Printf("microphone: not allowed (System Settings → Privacy & Security → Microphone)")
			}
		})
		cocoa.Send(cocoa.Class("AVCaptureDevice"), "requestAccessForMediaType:completionHandler:", media, blk)
		blk.Release()
	})
}
