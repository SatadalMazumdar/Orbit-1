// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// sayPause is voice setup's test sample (voice_setup.go): the Mac's own voice says "Orbit, pause" into a WAV file
// in a temporary folder (16 kHz mono 16-bit, what the speech model reads); nothing is played aloud. The file is
// deleted right after.
func sayPause() ([]float32, error) {
	dir, err := os.MkdirTemp("", "orbit-voice-test-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "test.wav")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/say", "-o", out, "--file-format=WAVE", "--data-format=LEI16@16000", "Orbit, pause.")
	if b, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("%v %s", err, bytes.TrimSpace(b))
	}
	b, err := os.ReadFile(out)
	if err != nil {
		return nil, err
	}
	return wavSamples(b)
}
