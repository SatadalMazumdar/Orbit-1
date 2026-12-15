// SPDX-License-Identifier: GPL-3.0-or-later

package runcmd

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"

	"orbit/internal/config"
)

// ErrNoFolder: the folder the command starts in is gone, or Orbit may not open it.
var ErrNoFolder = errors.New("the folder it starts in isn't there")

// Start starts c on this computer, as the user Orbit runs as (never elevated: Orbit asks for nothing), without a
// window, its standard input empty, its standard output and error going to out. The process and everything it starts
// are one group (a job object on Windows, a process group elsewhere), which Kill ends. A command that ends by itself
// leaves what it started running, as it would from a terminal.
func Start(c config.SavedCommand, out io.Writer) (Proc, error) {
	plan, err := Build(c, runtime.GOOS, shellExe)
	if err != nil {
		return nil, err
	}
	if plan.Dir != "" {
		// Said here in plain words: the system's own error names the folder, which a phone isn't told.
		if st, err := os.Stat(plan.Dir); err != nil || !st.IsDir() {
			return nil, ErrNoFolder
		}
	}
	cmd := exec.Command(plan.Exe, plan.Args...)
	cmd.Dir = plan.Dir
	if cmd.Dir == "" {
		cmd.Dir, _ = os.UserHomeDir()
	}
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 2 * time.Second // something it started that still holds the output doesn't keep the run open
	kill, release, err := startGroup(cmd, plan)
	if err != nil {
		return nil, err
	}
	return &proc{cmd: cmd, kill: kill, release: release}, nil
}

type proc struct {
	cmd     *exec.Cmd
	once    sync.Once
	kill    func() // ends the group and lets go of it
	release func() // lets go of the group without ending it
}

func (p *proc) Wait() int {
	p.cmd.Wait()
	p.once.Do(p.release)
	if p.cmd.ProcessState == nil {
		return -1
	}
	return p.cmd.ProcessState.ExitCode()
}

func (p *proc) Kill() { p.once.Do(p.kill) }
