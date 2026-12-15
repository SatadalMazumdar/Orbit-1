// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// The control screen (PROTOCOL 55): the dashboard's control page full screen on a display of the user's choosing
// (controlscreen_windows.go; elsewhere OpenControl says it can't). ControlDisplay is one display it can go on.

// ControlDisplay is a display: ID is its device name ("\\.\DISPLAY2"), the rectangle is in physical pixels of the
// virtual screen.
type ControlDisplay struct {
	ID      string `json:"id"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	W       int    `json:"w"`
	H       int    `json:"h"`
	Primary bool   `json:"primary"`
}
