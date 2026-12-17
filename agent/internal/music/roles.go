// SPDX-License-Identifier: GPL-3.0-or-later

package music

// Roles on the screens while music plays (PROTOCOL 58.5): with one screen it shows everything; with two the first
// shows the captions and what's playing, the second the visualizer; with three each has one: captions, visualizer,
// now playing; a fourth and more show the visualizer too.
const (
	RoleCaptions   = "captions"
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
		out[0] = []string{RoleCaptions, RoleVisualizer, RoleNowPlaying}
	case n == 2:
		out[0] = []string{RoleCaptions, RoleNowPlaying}
		out[1] = []string{RoleVisualizer}
	default:
		out[0] = []string{RoleCaptions}
		out[1] = []string{RoleVisualizer}
		out[2] = []string{RoleNowPlaying}
		for i := 3; i < n; i++ {
			out[i] = []string{RoleVisualizer}
		}
	}
	return out
}
