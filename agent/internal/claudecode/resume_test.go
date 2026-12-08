// SPDX-License-Identifier: GPL-3.0-or-later

package claudecode

import (
	"slices"
	"testing"
)

// Resume adds --resume and its id, checked, and changes nothing else.
func TestArgsResume(t *testing.T) {
	o := Options{Exe: `C:\claude.exe`, Dir: `C:\Users\A`, Prompt: absPrompt, Model: "haiku", NoWeb: true}
	plain, err := Args(o)
	if err != nil {
		t.Fatal(err)
	}
	o.Resume = "0b6c2f3e-1a2b-4c3d-8e9f-0123456789ab"
	a, err := Args(o)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a, append(slices.Clone(plain), "--resume", o.Resume)) {
		t.Fatalf("resume: %q", a)
	}
	for _, bad := range []string{"0B6C2F3E-1A2B-4C3D-8E9F-0123456789AB", "x", "--fork-session", "0b6c2f3e-1a2b-4c3d-8e9f-0123456789ab --x",
		"0b6c2f3e-1a2b-4c3d-8e9f-0123456789ab\n", "../0b6c2f3e-1a2b-4c3d-8e9f-0123456789"} {
		o.Resume = bad
		if _, err := Args(o); err == nil {
			t.Errorf("took %q", bad)
		}
	}
}
