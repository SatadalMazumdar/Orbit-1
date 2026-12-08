// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package claudecode

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

// What WSL has, asked with wsl.exe (wsl.go): each call hidden, in a job object like Claude Code itself, and ended
// after wslWait.

const (
	wslWait   = 30 * time.Second // a probe (a distribution that was stopped starts first)
	wslOutMax = 32 << 20         // Claude Code's file can be big (it keeps each project's history)
)

// WSLExe is wsl.exe in Windows' own folder (never one the PATH names), or ErrNoWSL.
func WSLExe() (string, error) {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return "", ErrNoWSL
	}
	p := filepath.Join(sys, "wsl.exe")
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return "", ErrNoWSL
	}
	return p, nil
}

// wslRun runs wsl.exe with args (standard input empty) and gives its standard output.
func wslRun(args ...string) ([]byte, error) {
	exe, err := WSLExe()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, args...)
	var out bytes.Buffer
	cmd.Stdout = &limitWriter{b: &out, n: wslOutMax}
	g, err := start(cmd)
	if err != nil {
		return nil, err
	}
	defer g.end()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-time.After(wslWait):
		g.end()
		<-done
		return nil, errors.New("WSL didn't answer")
	}
	return out.Bytes(), err
}

// WSLDistros are the distributions WSL has (ParseDistros); ErrNoWSL when it has none or isn't installed.
func WSLDistros() ([]Distro, error) {
	out, err := wslRun("-l", "-v")
	if err != nil { // also what the inbox wsl.exe says when WSL isn't installed: never an install from here
		return nil, ErrNoWSL
	}
	ds := ParseDistros(out)
	if len(ds) == 0 {
		return nil, ErrNoWSL
	}
	return ds, nil
}

// ProbeWSL asks distro ("" = the default one) what it has: its home folder, login shell, Claude Code and its
// version, and how it mounts Windows' drives (probeScript).
func ProbeWSL(distro string) (WSLInfo, error) {
	if distro != "" && !ValidDistro(distro) {
		return WSLInfo{}, errors.New("not a WSL distribution's name: " + distro)
	}
	out, err := wslRun(append(distroArgs(distro), "--cd", "/", "--exec", "/bin/sh", "-c", probeScript)...)
	info := ParseProbe(string(out))
	if info.Distro == "" || info.Home == "" {
		if err == nil {
			err = errors.New("WSL didn't answer")
		}
		return WSLInfo{}, err
	}
	return info, nil
}

// WSLDirOK reports whether dir is a folder in distro.
func WSLDirOK(distro, dir string) bool {
	if !LinuxPath(dir) {
		return false
	}
	_, err := wslRun(append(distroArgs(distro), "--cd", "/", "--exec", "/usr/bin/test", "-d", dir)...)
	return err == nil
}

// WSLReadFile is the file p in distro (Claude Code's own file of MCP servers): read by `cat`, never shown.
func WSLReadFile(distro, p string) ([]byte, error) {
	if !LinuxPath(p) {
		return nil, errors.New("not a full path: " + p)
	}
	return wslRun(append(distroArgs(distro), "--cd", "/", "--exec", "/bin/cat", "--", p)...)
}

func distroArgs(distro string) []string {
	if distro == "" {
		return nil
	}
	return []string{"-d", distro}
}

// limitWriter keeps at most n bytes.
type limitWriter struct {
	b *bytes.Buffer
	n int
}

func (w *limitWriter) Write(p []byte) (int, error) {
	if room := w.n - w.b.Len(); room > 0 {
		w.b.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
