// SPDX-License-Identifier: GPL-3.0-or-later

package tailscale

import (
	"slices"
	"testing"
)

func TestCLIEnv(t *testing.T) {
	got := cliEnv([]string{"HOME=/Users/a", "TAILSCALE_BE_CLI=0", "PATH=/usr/bin:/bin"})
	want := []string{"HOME=/Users/a", "PATH=/usr/bin:/bin", "TAILSCALE_BE_CLI=1"}
	if !slices.Equal(got, want) {
		t.Fatalf("cliEnv = %q, want %q", got, want)
	}
	if got := cliEnv(nil); !slices.Equal(got, []string{"TAILSCALE_BE_CLI=1"}) {
		t.Fatalf("cliEnv(nil) = %q", got)
	}
}
