// SPDX-License-Identifier: GPL-3.0-or-later

package speak

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// macOS: answers are read by the Mac's own voices through /usr/bin/say (say.go), and the natural voice plays on the
// default output (player_darwin.go). `say` was chosen over AVSpeechSynthesizer or NSSpeechSynthesizer through the
// Objective-C bridge: the same voices, no run loop or main thread to depend on, and Stop is ending a process.

const supported = true

const sayPath = "/usr/bin/say"

func newEngine() (Engine, error) {
	if _, err := exec.LookPath(sayPath); err != nil {
		return nil, ErrUnsupported
	}
	return newSay(runSay, listVoices), nil
}

// runSay runs say with text on its standard input.
func runSay(ctx context.Context, voice string, wpm int, text string) error {
	var args []string
	if voice != "" {
		args = append(args, "-v", voice)
	}
	if wpm > 0 {
		args = append(args, "-r", strconv.Itoa(wpm))
	}
	cmd := exec.CommandContext(ctx, sayPath, args...)
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

// listVoices asks say for the installed voices.
func listVoices() ([]Voice, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, sayPath, "-v", "?").Output()
	if err != nil {
		return nil, err
	}
	return parseVoices(string(out)), nil
}
