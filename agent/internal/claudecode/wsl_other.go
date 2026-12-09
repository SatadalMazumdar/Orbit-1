// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package claudecode

// WSL is Windows only (wsl_windows.go).

func WSLExe() (string, error)                      { return "", ErrNoWSL }
func WSLDistros() ([]Distro, error)                { return nil, ErrNoWSL }
func ProbeWSL(distro string) (WSLInfo, error)      { return WSLInfo{}, ErrNoWSL }
func WSLDirOK(distro, dir string) bool             { return false }
func WSLReadFile(distro, p string) ([]byte, error) { return nil, ErrNoWSL }
