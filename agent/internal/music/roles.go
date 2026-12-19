// SPDX-License-Identifier: GPL-3.0-or-later

package music

// Roles on the screens while music plays (PROTOCOL 58.5): with one screen it shows everything; with two or more the
// first shows what's playing, the others the visualizer.
const (
	RoleVisualizer = "visualizer"
	RoleNowPlaying = "nowplaying"
)

// Roles gives each of n screens (in the order the caller ranks them: the control screen first, then the desktop
// clocks left to right) its roles.
func Roles(n int) [][]string {
	out := make([][]string, n)
	switch {
	case n <= 0:
		return nil
	case n == 1:
		out[0] = []string{RoleVisualizer, RoleNowPlaying}
	default:
		out[0] = []string{RoleNowPlaying}
		for i := 1; i < n; i++ {
			out[i] = []string{RoleVisualizer}
		}
	}
	return out
}
