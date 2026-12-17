// SPDX-License-Identifier: GPL-3.0-or-later

// Package runcmd runs the commands a person saved on this PC (PROTOCOL 57): how each shell is started with the
// command's text (plan.go), what is kept of its output (output.go) and the runs themselves (runs.go). Nothing here
// reads the network: a run is asked for by the saved command's id, and the text comes from this PC's config only.
package runcmd

import (
	"errors"
	"slices"
	"strings"

	"orbit/internal/config"
)

// Plan is how one saved command is started: the shell's program and its arguments, the command's text being exactly
// one of them. Orbit never puts the text inside another string, never quotes or escapes it itself and never adds to
// it: on Unix an argument reaches the program as it is, on Windows Go's own argument quoting (syscall.EscapeArg, the
// inverse of how programs read their command line) carries it. Command Prompt alone doesn't read arguments that way,
// so it gets its command line whole (CmdLine).
type Plan struct {
	Exe  string
	Args []string
	// CmdLine (Command Prompt only) is the process's whole command line: cmd.exe /d /s /c "<text>". With /s, cmd.exe
	// takes everything between the first and the last quote as the command, whatever is in it.
	CmdLine string
	// Dir is the folder the process starts in ("" = the person's home folder). A WSL command's folder is a Linux one
	// and goes to wsl.exe instead (--cd).
	Dir string
}

// ErrNotHere: the command's shell isn't one this computer has.
var ErrNotHere = errors.New("this computer can't run that kind of command")

// Build plans c for a computer running goos. exe gives a shell's program (an absolute path), or an error when it
// isn't installed.
func Build(c config.SavedCommand, goos string, exe func(shell string) (string, error)) (Plan, error) {
	if err := c.Valid(); err != nil {
		return Plan{}, err
	}
	if !slices.Contains(config.ShellsFor(goos), c.Shell) {
		return Plan{}, ErrNotHere
	}
	path, err := exe(c.Shell)
	if err != nil {
		return Plan{}, err
	}
	p := Plan{Exe: path, Dir: c.Dir}
	switch c.Shell {
	case config.ShellSh:
		p.Args = []string{"-c", c.Text}
	case config.ShellPowerShell, config.ShellPwsh:
		p.Args = []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", c.Text}
	case config.ShellCmd:
		// One line (SavedCommand.Valid); the line break a paste ends with would end the command line early.
		p.CmdLine = `"` + path + `" /d /s /c "` + strings.TrimSpace(c.Text) + `"`
	case config.ShellWSL:
		if c.Distro != "" {
			p.Args = append(p.Args, "-d", c.Distro)
		}
		dir := c.Dir
		if dir == "" {
			dir = "~" // the Linux home folder, not Orbit's Windows folder as WSL mounts it
		}
		// --exec: wsl.exe starts bash itself with these arguments. Without it (wsl.exe -- …) the distribution's
		// default shell would read the whole line first, and then bash would read the text a second time.
		p.Args = append(p.Args, "--cd", dir, "--exec", "/bin/bash", "-lc", c.Text)
		p.Dir = ""
	default:
		return Plan{}, ErrNotHere
	}
	return p, nil
}
