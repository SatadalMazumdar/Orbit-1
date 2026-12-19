// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Do Not Disturb (Focus) on macOS (docs/SYNC.md 4, docs/MAC.md "Focus").
//
// macOS has no public API that reads or switches Focus. Reading: macOS keeps the Focus turned on by hand (Control
// Centre, a shortcut, another Apple device) in ~/Library/DoNotDisturb/DB/Assertions.json, which only an app with
// Full Disk Access may read (the "fulldisk" row of OSPerms); without it DNDState is not ok, as before. A Focus
// that a schedule turns on isn't recorded there, so it isn't seen.
//
// Switching: through two shortcuts the user makes once in the Shortcuts app, each one "Set Focus" action — "Orbit
// Focus On" (Do Not Disturb, turned on until turned off) and "Orbit Focus Off" — run with `shortcuts run`. Without
// both, DNDSettable is false and another device's Do Not Disturb only silences Orbit's own notifications here
// (server/sync.go).

const (
	focusShortcutOn  = "Orbit Focus On"
	focusShortcutOff = "Orbit Focus Off"
	shortcutsTool    = "/usr/bin/shortcuts"
)

// focusAssertions is the file macOS keeps manual Focus in.
func focusAssertions() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "DoNotDisturb", "DB", "Assertions.json")
}

func DNDState() (on, ok bool) {
	b, err := os.ReadFile(focusAssertions())
	if err != nil {
		return false, false
	}
	return parseFocusAssertions(b)
}

// fullDiskAccess: Orbit may read Focus's folder (Full Disk Access). Unknown when the folder isn't there.
func fullDiskAccess() permState {
	_, err := os.ReadDir(filepath.Dir(focusAssertions()))
	switch {
	case err == nil:
		return permGranted
	case errors.Is(err, os.ErrPermission):
		return permDenied
	}
	return permUnknown
}

var dndShortcuts struct {
	sync.Mutex
	ok bool
	at time.Time
}

// DNDSettable: both shortcuts exist (`shortcuts list`, checked again after a minute: they can be made or deleted
// while Orbit runs).
func DNDSettable() bool {
	dndShortcuts.Lock()
	defer dndShortcuts.Unlock()
	if dndShortcuts.at.IsZero() || time.Since(dndShortcuts.at) >= time.Minute {
		dndShortcuts.at = time.Now()
		out, err := tool(10*time.Second, shortcutsTool, "list")
		names := strings.Split(strings.ReplaceAll(out, "\r", ""), "\n")
		for i := range names {
			names[i] = strings.TrimSpace(names[i])
		}
		dndShortcuts.ok = err == nil && slices.Contains(names, focusShortcutOn) && slices.Contains(names, focusShortcutOff)
	}
	return dndShortcuts.ok
}

func SetDND(on bool) error {
	if !DNDSettable() {
		return ErrUnsupported
	}
	name := focusShortcutOff
	if on {
		name = focusShortcutOn
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, shortcutsTool, "run", name)
	cmd.WaitDelay = time.Second
	if out, err := cmd.CombinedOutput(); err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return errors.New("shortcuts: " + msg)
		}
		return err
	}
	return nil
}
