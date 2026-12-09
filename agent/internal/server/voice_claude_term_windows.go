// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"os/exec"
	"syscall"
)

// claudeTermStart opens a terminal window running name with args in dir (voice_claude_chat.go: claudeTermCmd made
// them): a console of its own, so a program that isn't Windows Terminal gets one. Nobody waits for it.
func claudeTermStart(name string, args []string, dir string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000010} // CREATE_NEW_CONSOLE
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
