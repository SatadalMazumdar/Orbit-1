// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"errors"
	"io"
	"time"
)

// ScreenAdminPromptLimit is how long the elevated password prompt waits for typing before it gives up, so a window
// nobody answers doesn't stay for ever. Shorter than the wait of the Orbit that started it.
const ScreenAdminPromptLimit = 9 * time.Minute

// Admin mode for screen sharing (PROTOCOL 48.4): Orbit's elevated screen helper. On Windows a scheduled task
// (registered once, after the user's UAC consent) runs a protected copy of Orbit as SYSTEM on the user's desktop;
// the normal Orbit starts it on demand and talks to it over a named pipe. Other platforms don't have it.

var (
	// ErrScreenAdminUnsupported: this platform (or build) has no elevated screen helper.
	ErrScreenAdminUnsupported = errors.New("admin mode for screen sharing is only available on Windows")
	// ErrScreenAdminDeclined: the user said no to Windows' permission (UAC) prompt.
	ErrScreenAdminDeclined = errors.New("Windows didn't allow it: the permission prompt on this PC was declined")
	// ErrScreenAdminClosed: the helper's listener was closed.
	ErrScreenAdminClosed = errors.New("screen helper: closed")
	// ErrScreenAdminNoPassword: the admin password prompt was closed without setting one.
	ErrScreenAdminNoPassword = errors.New("no admin password was set")
)

// ScreenAdminListener accepts the normal Orbit's connections in the helper (already checked: Orbit of the
// signed-in user, from its install path; the admin password is checked on each connection by the helper).
type ScreenAdminListener interface {
	Accept() (io.ReadWriteCloser, error)
	Close() error
	User() string // the SID of the user signed in on the helper's desktop
}
