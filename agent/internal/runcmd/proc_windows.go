// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package runcmd

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"orbit/internal/config"
)

// shellExe is a shell's program on this PC: Windows' own cmd.exe, powershell.exe and wsl.exe from the system folder
// (never one the PATH names), and PowerShell 7 (pwsh.exe) where the PATH has it, since it has no fixed place.
func shellExe(shell string) (string, error) {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	var p, name string
	switch shell {
	case config.ShellCmd:
		p, name = filepath.Join(sys, "cmd.exe"), "Command Prompt"
	case config.ShellPowerShell:
		p, name = filepath.Join(sys, "WindowsPowerShell", "v1.0", "powershell.exe"), "PowerShell"
	case config.ShellWSL:
		p, name = filepath.Join(sys, "wsl.exe"), "WSL"
	case config.ShellPwsh:
		if p, err = exec.LookPath("pwsh.exe"); err != nil || !filepath.IsAbs(p) {
			return "", errors.New("PowerShell 7 isn't installed on this PC")
		}
		return p, nil
	default:
		return "", ErrNotHere
	}
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return "", errors.New(name + " isn't installed on this PC")
	}
	return p, nil
}

// Shells are the shells this PC can run a saved command in.
func Shells() []string {
	var out []string
	for _, s := range config.ShellsFor("windows") {
		if _, err := shellExe(s); err == nil {
			out = append(out, s)
		}
	}
	return out
}

// startGroup starts cmd without a window, suspended, inside a new job object, then lets it run: whatever the command
// starts is in the job before any of it runs. kill ends everything in the job. For a WSL command that ends wsl.exe,
// and with it the Linux process and what it started in its session; a Linux process that left the session (setsid,
// nohup … &) stays. release closes the job without ending what is still in it.
func startGroup(cmd *exec.Cmd, plan Plan) (kill, release func(), err error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CmdLine: plan.CmdLine,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_SUSPENDED}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		windows.CloseHandle(job)
		return nil, nil, err
	}
	if err := adopt(job, uint32(cmd.Process.Pid)); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		windows.CloseHandle(job)
		return nil, nil, err
	}
	return func() {
		windows.TerminateJobObject(job, 1)
		windows.CloseHandle(job)
	}, func() { windows.CloseHandle(job) }, nil
}

// adopt puts the suspended process pid in job and resumes it.
func adopt(job windows.Handle, pid uint32) error {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		return err
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snap)
	var te windows.ThreadEntry32
	te.Size = uint32(unsafe.Sizeof(te))
	resumed := false
	for err = windows.Thread32First(snap, &te); err == nil; err = windows.Thread32Next(snap, &te) {
		if te.OwnerProcessID != pid {
			continue
		}
		th, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, te.ThreadID)
		if err != nil {
			continue
		}
		if _, err := windows.ResumeThread(th); err == nil {
			resumed = true
		}
		windows.CloseHandle(th)
	}
	if !resumed {
		return errors.New("couldn't start the command")
	}
	return nil
}
