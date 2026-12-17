// SPDX-License-Identifier: GPL-3.0-or-later

package codingmode

// The Mac's process list (procs_darwin.go) comes from `ps -axww -o pid=,ppid=,uid=,time=,comm=`; reading it is
// here, without build tags, so the tests run everywhere.

import (
	"bufio"
	"errors"
	"path"
	"strconv"
	"strings"
	"time"
)

// MacApps are the Mac programs efficiency mode is for by default (added to the Windows names, Defaults).
var MacApps = []string{"Google Chrome*", "Microsoft Edge*", "Brave Browser*", "firefox", "plugin-container",
	"Arc", "Arc Helper*", "Microsoft Teams*", "MSTeams", "Discord*", "Spotify*", "Slack*", "steam_osx", "Steam Helper*",
	"EpicGamesLauncher*", "Epic Games Launcher*", "OneDrive*", "Dropbox*", "Google Drive*", "WhatsApp*"}

// MacProtect are the Mac programs never slowed down by default: terminals, shells, editors, runtimes; added to the
// Windows names (case doesn't matter: docker*, tailscale*, claude* and codex* are there already)
var MacProtect = []string{"Orbit*", "Terminal", "iTerm2", "ghostty", "WezTerm*", "Alacritty", "kitty", "Warp*",
	"zsh", "bash", "fish", "login", "tmux", "ssh", "nvim", "vim", "Code*", "Cursor*", "Zed", "Xcode", "Electron*",
	"OrbStack*", "colima", "limactl", "qemu*", "node", "bun", "deno", "python*", "ruby", "git", "go", "cargo", "make", "java"}

// PSLine is one line of that ps output: comm is the program's path (it may contain spaces, so it comes last).
type PSLine struct {
	PID, PPID, UID int
	CPU            time.Duration
	Comm           string
}

// ParsePS reads ps's lines; lines that don't parse are skipped.
func ParsePS(out string) []PSLine {
	var lines []PSLine
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		rest := strings.TrimLeft(sc.Text(), " \t")
		var f [4]string
		ok := true
		for i := range f {
			j := strings.IndexAny(rest, " \t")
			if j < 0 {
				ok = false
				break
			}
			f[i], rest = rest[:j], strings.TrimLeft(rest[j:], " \t")
		}
		if !ok || rest == "" {
			continue
		}
		pid, e1 := strconv.Atoi(f[0])
		ppid, e2 := strconv.Atoi(f[1])
		uid, e3 := strconv.Atoi(f[2])
		cpu, e4 := ParseCPUTime(f[3])
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || pid <= 0 {
			continue
		}
		lines = append(lines, PSLine{PID: pid, PPID: ppid, UID: uid, CPU: cpu, Comm: strings.TrimRight(rest, " \t")})
	}
	return lines
}

// ParseCPUTime reads ps's processor time: "0:01.23" (minutes:seconds), "1:02:03.45", "2-01:02:03" (days-…).
func ParseCPUTime(s string) (time.Duration, error) {
	bad := errors.New("not a processor time: " + s)
	var days int
	if d, rest, ok := strings.Cut(s, "-"); ok {
		n, err := strconv.Atoi(d)
		if err != nil || n < 0 {
			return 0, bad
		}
		days, s = n, rest
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, bad
	}
	sec, err := strconv.ParseFloat(parts[len(parts)-1], 64)
	if err != nil || sec < 0 || sec >= 61 {
		return 0, bad
	}
	total := time.Duration(sec*float64(time.Second)) + time.Duration(days)*24*time.Hour
	unit := time.Minute
	for i := len(parts) - 2; i >= 0; i-- {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return 0, bad
		}
		total += time.Duration(n) * unit
		unit *= 60
	}
	return total, nil
}

// ProgramName is the name shown and matched for a ps comm: the file name, without a login shell's "-"
// ("-zsh" → "zsh") or the parentheses of a process that is exiting.
func ProgramName(comm string) string {
	if strings.HasPrefix(comm, "(") && strings.HasSuffix(comm, ")") {
		comm = comm[1 : len(comm)-1]
	}
	return strings.TrimPrefix(path.Base(comm), "-")
}

// SystemPath: the program is part of macOS (it lives in the sealed system volume's folders): never touched.
func SystemPath(comm string) bool {
	for _, p := range []string{"/System/", "/usr/libexec/", "/usr/sbin/", "/sbin/", "/Library/Apple/"} {
		if strings.HasPrefix(comm, p) {
			return true
		}
	}
	return false
}

// AppBundle is the .app folder a program runs from ("/Applications/Slack.app/Contents/MacOS/Slack" →
// "/Applications/Slack.app"), the outermost one when apps are nested (a browser's helper apps); "" if none.
func AppBundle(program string) string {
	if i := strings.Index(program, ".app/"); i >= 0 && strings.HasPrefix(program, "/") {
		return program[:i+len(".app")]
	}
	return ""
}

// ParseLsofCwd reads `lsof -a -p <pid> -d cwd -Fn`: the line starting with "n" is the folder.
func ParseLsofCwd(out string) string {
	for line := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(line, "n/") {
			return strings.TrimPrefix(line, "n")
		}
	}
	return ""
}

// ParseLsappPID reads `lsappinfo info -only pid <asn>`: `"pid"=1234`; 0 if none.
func ParseLsappPID(out string) int {
	_, v, ok := strings.Cut(strings.TrimSpace(out), "=")
	if !ok {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
