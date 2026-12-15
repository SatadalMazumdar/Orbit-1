// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package runcmd

import (
	"os/exec"
	"syscall"

	"orbit/internal/config"
)

// shellExe is a shell's program here: /bin/sh, the only one Linux and macOS use.
func shellExe(shell string) (string, error) {
	if shell != config.ShellSh {
		return "", ErrNotHere
	}
	return "/bin/sh", nil
}

// Shells are the shells this computer can run a saved command in.
func Shells() []string { return []string{config.ShellSh} }

// startGroup starts cmd in a process group of its own; kill ends the whole group.
func startGroup(cmd *exec.Cmd, _ Plan) (kill, release func(), err error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	pid := cmd.Process.Pid
	return func() {
		if syscall.Kill(-pid, syscall.SIGKILL) != nil {
			cmd.Process.Kill()
		}
	}, func() {}, nil
}
