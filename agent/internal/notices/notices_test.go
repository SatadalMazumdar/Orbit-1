// SPDX-License-Identifier: GPL-3.0-or-later

package notices

import (
	"os"
	"path/filepath"
	"testing"
)

// The embedded copies must match the repo-root files they stand in for (refresh: see the package comment).
func TestCopiesMatchRepoRoot(t *testing.T) {
	for name, embedded := range map[string]string{"THIRD_PARTY_NOTICES.md": ThirdParty, "LICENSE": Licence} {
		root, err := os.ReadFile(filepath.Join("..", "..", "..", name))
		if err != nil {
			t.Fatalf("read the repo-root %s: %v", name, err)
		}
		if string(root) != embedded {
			t.Errorf("agent/internal/notices/%s differs from the repo-root %s; run: cp THIRD_PARTY_NOTICES.md LICENSE agent/internal/notices/", name, name)
		}
		if len(embedded) < 1000 {
			t.Errorf("%s looks empty (%d bytes)", name, len(embedded))
		}
	}
}
