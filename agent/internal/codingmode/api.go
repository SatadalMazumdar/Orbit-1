// SPDX-License-Identifier: GPL-3.0-or-later

package codingmode

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// Power setting GUIDs (lower case, no braces) Coding mode writes on the active power plan, AC and DC.
const (
	SubProcessor      = "54533251-82be-4824-96c1-47b60b740d00"
	SetPerfBoostMode  = "be337238-0d82-4146-a960-4f3749d470c7" // PERFBOOSTMODE
	SetProcThrottleMx = "bc5038f7-23e0-4960-96da-33abaf5935ec" // PROCTHROTTLEMAX (%)
	SubVideo          = "7516b95f-f776-4464-8c53-06167f40cc99"
	SetVideoIdle      = "3c0bc021-c8a8-4e07-a973-6b14cbcb2b7e" // VIDEOIDLE (seconds; 0 = never)
)

// BoostValue maps profile.cpuBoost to PERFBOOSTMODE: off → 0 (Disabled), efficient → 3 (Efficient Enabled),
// on → 2 (Aggressive).
func BoostValue(boost string) uint32 {
	switch boost {
	case BoostOn:
		return 2
	case BoostEfficient:
		return 3
	}
	return 0
}

// ErrUnsupported: this machine can't do that part (it is reported as "Windows only" and skipped).
var ErrUnsupported = errors.New("Windows only")

// ErrAccessDenied: Windows refused a power setting without admin rights (policy-locked or OEM plans).
var ErrAccessDenied = errors.New("access denied")

// ErrGone: the process ended, or its id now belongs to another one (its creation time differs).
var ErrGone = errors.New("the process isn't running any more")

// Power is the per-user power plan API (powrprof on Windows). Nil functions are unsupported here.
type Power struct {
	ActiveScheme func() (string, error)
	Read         func(scheme, sub, setting string, ac bool) (uint32, error)
	Write        func(scheme, sub, setting string, ac bool, v uint32) error // ErrAccessDenied when refused
	Apply        func(scheme string) error                                  // PowerSetActiveScheme: new values take effect
	ScreenOff    func() error                                               // turn the display off now (Mac: pmset displaysleepnow)
}

// Owner kinds of a process (Proc.Owner).
const (
	OwnerUnknown = iota // couldn't read its token: never touched
	OwnerSelf           // the user Orbit runs as
	OwnerSystem         // SYSTEM, LOCAL SERVICE, NETWORK SERVICE
	OwnerOther          // another user
)

// Proc is one process as sampled: Created identifies it together with PID (a reused id has another creation
// time); CPU is its total processor time so far (kernel + user).
type Proc struct {
	PID     int           `json:"pid"`
	PPID    int           `json:"ppid"`
	Name    string        `json:"name"`
	Created int64         `json:"created"` // creation time, Unix nanoseconds (0 = unknown)
	CPU     time.Duration `json:"-"`
	Owner   int           `json:"-"`
}

// Throttle is a process's power throttling state (PROCESS_POWER_THROTTLING_STATE): Control says which bits the
// process sets itself, State their values.
type Throttle struct {
	Control uint32 `json:"control"`
	State   uint32 `json:"state"`
}

// Procs is the process API. Every call that acts on a process takes its creation time and fails with ErrGone when
// the id belongs to another process by now.
type Procs struct {
	List          func() ([]Proc, error)          // this session's processes
	GPU           func() (map[int]float64, error) // GPU % per pid (summed over engines)
	Foreground    func() int                      // the foreground window's process (0 = none)
	ReadPriority  func(pid int, created int64) (class uint32, t *Throttle, err error)
	SetEfficiency func(pid int, created int64) error                            // EcoQoS + idle priority
	Restore       func(pid int, created int64, class uint32, t *Throttle) error // the saved class; throttling as saved or "system decides"
	Close         func(pid int, created int64) (how string, err error)          // politely: WM_CLOSE to its windows, else taskkill without /F
	Alive         func(pid int, created int64) bool
	Terminate     func(pid int, created int64) error
	KillTree      func(pid int, created int64) error // taskkill /T /F
	CommandLine   func(pid int, created int64) (cmdline, cwd string)
	Start         func(cmdline, cwd string) error // a visible start (Restart it)
}

// sysPower and sysProcs are set by the platform files (Windows: power_windows.go, procs_windows.go; Mac:
// sys_darwin.go); elsewhere they stay empty and every part reports ErrUnsupported.
var (
	sysPower Power
	sysProcs Procs
)

// gpuPID reads the pid from a GPU Engine instance name ("pid_1234_luid_0x…_phys_0_eng_0_engtype_3D").
func gpuPID(name string) int {
	rest, ok := strings.CutPrefix(name, "pid_")
	if !ok {
		return 0
	}
	if i := strings.IndexByte(rest, '_'); i >= 0 {
		rest = rest[:i]
	}
	pid, _ := strconv.Atoi(rest)
	return pid
}
