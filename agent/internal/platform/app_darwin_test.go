// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import "testing"

// Sandboxed tells the App Store build by its container home folder (or the variable macOS sets for it).
func TestSandboxed(t *testing.T) {
	t.Setenv("APP_SANDBOX_CONTAINER_ID", "")
	t.Setenv("HOME", "/Users/me")
	if Sandboxed() {
		t.Error("Sandboxed() = true with an ordinary home folder")
	}
	t.Setenv("HOME", "/Users/me/Library/Containers/com.example.orbit/Data")
	if !Sandboxed() {
		t.Error("Sandboxed() = false with a container home folder")
	}
	t.Setenv("HOME", "/Users/me")
	t.Setenv("APP_SANDBOX_CONTAINER_ID", "com.example.orbit")
	if !Sandboxed() {
		t.Error("Sandboxed() = false with APP_SANDBOX_CONTAINER_ID set")
	}
}
