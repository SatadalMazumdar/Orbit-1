// SPDX-License-Identifier: GPL-3.0-or-later

package tailscale

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"orbit/internal/platform"
)

// beCLI makes the macOS Tailscale app's executable run as the CLI (https://tailscale.com/kb/1080/cli, macOS tab).
const beCLI = "TAILSCALE_BE_CLI=1"

// command is `<cli> <args…>` without a console window, killed when ctx ends. On macOS the CLI of the App Store and
// Standalone Tailscale apps is the app's own executable (/Applications/Tailscale.app/Contents/MacOS/Tailscale),
// which decides from the environment (SHLVL, TERM, TERM_PROGRAM, PS1) whether to run as the CLI or to start the
// app. Orbit started from Finder or at login has none of them, so without TAILSCALE_BE_CLI the app would start
// instead and print nothing: no Tailscale address to listen on, no WhoIs, and phones couldn't reach the Mac.
// Other tailscale CLIs ignore the variable.
func command(ctx context.Context, cli string, args ...string) *exec.Cmd {
	cmd := platform.HiddenCommandContext(ctx, cli, args...)
	if runtime.GOOS == "darwin" {
		cmd.Env = cliEnv(os.Environ())
	}
	return cmd
}

// cliEnv is env with TAILSCALE_BE_CLI=1 in place of any value it had.
func cliEnv(env []string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if !strings.HasPrefix(kv, "TAILSCALE_BE_CLI=") {
			out = append(out, kv)
		}
	}
	return append(out, beCLI)
}
