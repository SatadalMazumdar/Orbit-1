// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package claudecode

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Find is Claude Code on this PC: on the PATH, else where npm or the native installer put it. An npm shim
// (claude.cmd) gives way to the program it starts when that is there, so no cmd.exe sits in between. Never WSL.
func Find() (string, error) {
	var cands []string
	if p, err := exec.LookPath("claude"); err == nil {
		cands = append(cands, p)
	}
	if a := os.Getenv("APPDATA"); a != "" {
		cands = append(cands, filepath.Join(a, "npm", "claude.cmd"))
	}
	if u := os.Getenv("USERPROFILE"); u != "" {
		cands = append(cands, filepath.Join(u, ".local", "bin", "claude.exe"))
	}
	for _, p := range cands {
		if !filepath.IsAbs(p) || strings.EqualFold(filepath.Base(p), "wsl.exe") {
			continue
		}
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			continue
		}
		if batch(p) {
			exe := filepath.Join(filepath.Dir(p), "node_modules", "@anthropic-ai", "claude-code", "bin", "claude.exe")
			if st, err := os.Stat(exe); err == nil && !st.IsDir() {
				return exe, nil
			}
		}
		return p, nil
	}
	return "", ErrNotFound
}

// start starts cmd hidden, suspended, inside a new job that kills everything in it when its handle closes (Orbit
// closing it, or Orbit going away), then lets it run: claude.cmd starts claude.exe, which starts its own helpers, and
// all of them are in the job before any of them runs.
func start(cmd *exec.Cmd) (group, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_SUSPENDED}
	cmd.WaitDelay = 2 * time.Second
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	limit := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limit.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limit)), uint32(unsafe.Sizeof(limit))); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	if err := adopt(job, uint32(cmd.Process.Pid)); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		windows.CloseHandle(job)
		return nil, err
	}
	return &jobGroup{h: job}, nil
}

// jobGroup is the job a process runs in.
type jobGroup struct {
	once sync.Once
	h    windows.Handle
}

func (j *jobGroup) end() {
	j.once.Do(func() {
		windows.TerminateJobObject(j.h, 1)
		windows.CloseHandle(j.h)
	})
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
		return errors.New("couldn't start Claude Code")
	}
	return nil
}
