// SPDX-License-Identifier: GPL-3.0-or-later

//go:build darwin

package codingmode

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Coding mode on a Mac (PROTOCOL 53.4, docs/MAC-FEATURES.md):
//   - power saver is Low Power Mode (powersave_darwin.go, through the Saver like on Windows);
//   - keep awake for the system only (platform.SetSystemAwake, caffeinate -s) and the display turned off after the
//     idle time by Orbit itself (Engine.ScreenTick, pmset displaysleepnow): macOS has no per-user screen timeout to
//     write and restore;
//   - CPU boost and CPU maximum don't exist on a Mac (Low Power Mode is what lowers the clocks): "unsupported";
//   - efficiency mode is macOS's background policy (setpriority PRIO_DARWIN_PROCESS PRIO_DARWIN_BG, what
//     `taskpolicy -b -p` sets): the process runs at background QoS, its CPU and disk use throttled and, on Apple
//     silicon, on the efficiency cores. Only for this user's processes; never terminals, editors or agents (protect);
//   - the power hog watchdog samples `ps` (processor time per process) every minute; there is no GPU per process
//     without root (powermetrics), so only the CPU limit applies;
//   - closing: SIGTERM ("asked it to end"), then SIGKILL after the grace time; Restart it reopens the app bundle
//     (a program outside an .app isn't restarted).
//
// Every call on one process checks its start time (kern.proc.pid) against the one sampled: a reused pid is another
// process (ErrGone).

const (
	prioDarwinProcess = 4      // PRIO_DARWIN_PROCESS
	prioDarwinBG      = 0x1000 // PRIO_DARWIN_BG
)

func init() {
	sysPower = Power{ScreenOff: func() error { return exec.Command("/usr/bin/pmset", "displaysleepnow").Run() }}
	sysProcs = Procs{List: listProcs, Foreground: foreground, ReadPriority: readPriority, SetEfficiency: setEfficiency,
		Restore: restorePriority, Close: closePolitely, Alive: alive, Terminate: terminate, KillTree: killTree,
		CommandLine: commandLine, Start: start}
	osName = "macOS"
	platformApps, platformProtect = MacApps, MacProtect
}

func run(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return cmd.Output()
}

// startTimes reads every process's start time (Unix nanoseconds) from the kernel.
func startTimes() map[int]int64 {
	kps, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil
	}
	out := make(map[int]int64, len(kps))
	for _, k := range kps {
		out[int(k.Proc.P_pid)] = startNano(k.Proc.P_starttime)
	}
	return out
}

func startNano(tv unix.Timeval) int64 { return int64(tv.Sec)*1e9 + int64(tv.Usec)*1e3 }

// created is pid's start time now (0 = not running).
func created(pid int) int64 {
	if pid <= 0 {
		return 0
	}
	k, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || int(k.Proc.P_pid) != pid {
		return 0
	}
	return startNano(k.Proc.P_starttime)
}

// check: pid is still the process sampled with this start time.
func check(pid int, at int64) error {
	if c := created(pid); c == 0 || (at != 0 && c != at) {
		return ErrGone
	}
	return nil
}

func alive(pid int, at int64) bool { return check(pid, at) == nil }

func listProcs() ([]Proc, error) {
	out, err := run(10*time.Second, "/bin/ps", "-axww", "-o", "pid=,ppid=,uid=,time=,comm=")
	if err != nil {
		return nil, err
	}
	starts := startTimes()
	me := os.Getuid()
	var ps []Proc
	for _, l := range ParsePS(string(out)) {
		owner := OwnerOther
		switch {
		case l.UID == 0 || SystemPath(l.Comm):
			owner = OwnerSystem
		case l.UID == me:
			owner = OwnerSelf
		}
		ps = append(ps, Proc{PID: l.PID, PPID: l.PPID, Name: ProgramName(l.Comm), Created: starts[l.PID], CPU: l.CPU, Owner: owner})
	}
	if len(ps) == 0 {
		return nil, errors.New("ps listed no processes")
	}
	return ps, nil
}

// foreground is the frontmost app's process (Launch Services through lsappinfo; 0 = none).
func foreground() int {
	asn, err := run(3*time.Second, "/usr/bin/lsappinfo", "front")
	if err != nil || len(asn) == 0 {
		return 0
	}
	out, err := run(3*time.Second, "/usr/bin/lsappinfo", "info", "-only", "pid", string(trimNL(asn)))
	if err != nil {
		return 0
	}
	return ParseLsappPID(string(out))
}

func trimNL(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == ' ') {
		b = b[:len(b)-1]
	}
	return b
}

// readPriority: class 1 when the process already runs in the background policy, else 0 (no throttling state on a
// Mac: t is nil).
func readPriority(pid int, at int64) (uint32, *Throttle, error) {
	if err := check(pid, at); err != nil {
		return 0, nil, err
	}
	p, err := syscall.Getpriority(prioDarwinProcess, pid)
	if err != nil {
		return 0, nil, err
	}
	if p != 0 {
		return 1, nil, nil
	}
	return 0, nil, nil
}

func setEfficiency(pid int, at int64) error {
	if err := check(pid, at); err != nil {
		return err
	}
	return syscall.Setpriority(prioDarwinProcess, pid, prioDarwinBG)
}

// restorePriority takes the background policy away again unless the process had it before.
func restorePriority(pid int, at int64, class uint32, _ *Throttle) error {
	if err := check(pid, at); err != nil {
		return err
	}
	if class != 0 {
		return nil
	}
	return syscall.Setpriority(prioDarwinProcess, pid, 0)
}

func closePolitely(pid int, at int64) (string, error) {
	if err := check(pid, at); err != nil {
		return "", err
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return "", err
	}
	return "asked it to end", nil
}

func terminate(pid int, at int64) error {
	if err := check(pid, at); err != nil {
		return err
	}
	return syscall.Kill(pid, syscall.SIGKILL)
}

// killTree ends pid and every process it started (children first), each checked by start time.
func killTree(pid int, at int64) error {
	if err := check(pid, at); err != nil {
		return err
	}
	list, err := listProcs()
	if err != nil {
		return err
	}
	byPID := make(map[int]Proc, len(list))
	for _, p := range list {
		byPID[p.PID] = p
	}
	var tree []Proc
	for _, p := range list {
		if Descendant(p, pid, byPID) && p.Owner == OwnerSelf {
			tree = append(tree, p)
		}
	}
	for i := len(tree) - 1; i >= 0; i-- {
		if alive(tree[i].PID, tree[i].Created) {
			syscall.Kill(tree[i].PID, syscall.SIGKILL)
		}
	}
	return syscall.Kill(pid, syscall.SIGKILL)
}

// commandLine is the process's arguments (ps) and its working folder (lsof); "" when they can't be read.
func commandLine(pid int, at int64) (string, string) {
	if check(pid, at) != nil {
		return "", ""
	}
	out, err := run(5*time.Second, "/bin/ps", "-ww", "-o", "command=", "-p", strconv.Itoa(pid))
	if err != nil {
		return "", ""
	}
	cwd, _ := run(5*time.Second, "/usr/sbin/lsof", "-a", "-p", strconv.Itoa(pid), "-d", "cwd", "-Fn")
	return string(trimNL(out)), ParseLsofCwd(string(cwd))
}

// start reopens the app the command line ran from; a program outside an app bundle isn't restarted (ps doesn't keep
// its arguments' quoting, so the line can't be run again safely).
func start(cmdline, _ string) error {
	app := AppBundle(cmdline)
	if app == "" {
		return errors.New("only apps can be restarted on a Mac")
	}
	return exec.Command("/usr/bin/open", app).Run()
}
