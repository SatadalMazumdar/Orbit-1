// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package codingmode

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"orbit/internal/platform"
)

// Processes on Windows: Toolhelp for the list (this session only), GetProcessTimes for CPU and creation time, the
// token's user for the owner, PDH "GPU Engine" for GPU, EcoQoS + priority class for efficiency mode, WM_CLOSE /
// taskkill for a polite close and TerminateProcess after the grace time. Every call on one process opens it, checks
// its creation time against the one sampled (a reused pid is another process: ErrGone) and closes it again.

var (
	kernel32                  = windows.NewLazySystemDLL("kernel32.dll")
	procGetProcessInformation = kernel32.NewProc("GetProcessInformation")
	procSetProcessInformation = kernel32.NewProc("SetProcessInformation")
	user32                    = windows.NewLazySystemDLL("user32.dll")
	procPostMessageW          = user32.NewProc("PostMessageW")
	procGetWindow             = user32.NewProc("GetWindow")
	pdh                       = windows.NewLazySystemDLL("pdh.dll")
	procPdhOpenQuery          = pdh.NewProc("PdhOpenQueryW")
	procPdhAddEnglishCounter  = pdh.NewProc("PdhAddEnglishCounterW")
	procPdhCollectQueryData   = pdh.NewProc("PdhCollectQueryData")
	procPdhGetFormattedArray  = pdh.NewProc("PdhGetFormattedCounterArrayW")
)

const (
	processPowerThrottling    = 4 // PROCESS_INFORMATION_CLASS ProcessPowerThrottling
	throttleExecutionSpeed    = 0x1
	idlePriorityClass         = 0x40
	normalPriorityClass       = 0x20
	stillActive               = 259
	wmClose                   = 0x0010
	gwOwner                   = 4
	pdhFmtDouble              = 0x00000200
	pdhMoreData               = 0x800007D2
	pdhCstatusValidData       = 0x0
	pdhCstatusNewData         = 0x1
	createNewConsole          = 0x00000010
	queryLimited              = windows.PROCESS_QUERY_LIMITED_INFORMATION
	gpuCounter                = `\GPU Engine(*)\Utilization Percentage`
	maxGPUPercent             = 100.0
	throttleStateSize         = 12
	processSetInformationMask = 0x0200 // PROCESS_SET_INFORMATION
)

type powerThrottlingState struct {
	Version, ControlMask, StateMask uint32
}

func init() {
	sysProcs = Procs{List: listProcs, GPU: gpuUsage, Foreground: foreground, ReadPriority: readPriority,
		SetEfficiency: setEfficiency, Restore: restorePriority, Close: closePolitely, Alive: alive, Terminate: terminate,
		KillTree: killTree, CommandLine: commandLine, Start: start}
}

// selfSID is the user Orbit runs as.
var selfSID = sync.OnceValue(func() *windows.SID {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil
	}
	sid, err := tu.User.Sid.Copy()
	if err != nil {
		return nil
	}
	return sid
})

func ownerOf(h windows.Handle) int {
	var tok windows.Token
	if windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok) != nil {
		return OwnerUnknown
	}
	defer tok.Close()
	tu, err := tok.GetTokenUser()
	if err != nil {
		return OwnerUnknown
	}
	switch tu.User.Sid.String() {
	case "S-1-5-18", "S-1-5-19", "S-1-5-20": // SYSTEM, LOCAL SERVICE, NETWORK SERVICE
		return OwnerSystem
	}
	if me := selfSID(); me != nil && tu.User.Sid.Equals(me) {
		return OwnerSelf
	}
	return OwnerOther
}

func times(h windows.Handle) (created int64, cpu time.Duration, ok bool) {
	var c, x, k, u windows.Filetime
	if windows.GetProcessTimes(h, &c, &x, &k, &u) != nil {
		return 0, 0, false
	}
	ft := func(f windows.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) } // 100 ns units
	return c.Nanoseconds(), time.Duration(ft(k)+ft(u)) * 100, true
}

func listProcs() ([]Proc, error) {
	var mine uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &mine); err != nil {
		return nil, err
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var out []Proc
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		var sess uint32
		if e.ProcessID == 0 || windows.ProcessIdToSessionId(e.ProcessID, &sess) != nil || sess != mine {
			continue
		}
		p := Proc{PID: int(e.ProcessID), PPID: int(e.ParentProcessID), Name: windows.UTF16ToString(e.ExeFile[:])}
		if h, err := windows.OpenProcess(queryLimited, false, e.ProcessID); err == nil {
			p.Created, p.CPU, _ = times(h)
			p.Owner = ownerOf(h)
			windows.CloseHandle(h)
		}
		out = append(out, p)
	}
	return out, nil
}

// open opens pid with access and checks that it is still the process created at created (0 = not checked).
func open(pid int, created int64, access uint32) (windows.Handle, error) {
	h, err := windows.OpenProcess(access|queryLimited, false, uint32(pid))
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return 0, ErrGone
		}
		return 0, err
	}
	if c, _, ok := times(h); created != 0 && (!ok || c != created) {
		windows.CloseHandle(h)
		return 0, ErrGone
	}
	var code uint32
	if windows.GetExitCodeProcess(h, &code) == nil && code != stillActive {
		windows.CloseHandle(h)
		return 0, ErrGone
	}
	return h, nil
}

func alive(pid int, created int64) bool {
	h, err := open(pid, created, 0)
	if err != nil {
		return !errors.Is(err, ErrGone) // can't open but not gone (access denied): count it as alive
	}
	windows.CloseHandle(h)
	return true
}

func readPriority(pid int, created int64) (uint32, *Throttle, error) {
	h, err := open(pid, created, 0)
	if err != nil {
		return 0, nil, err
	}
	defer windows.CloseHandle(h)
	class, err := windows.GetPriorityClass(h)
	if err != nil {
		return 0, nil, err
	}
	var st powerThrottlingState
	st.Version = 1
	if r, _, _ := procGetProcessInformation.Call(uintptr(h), processPowerThrottling, uintptr(unsafe.Pointer(&st)), throttleStateSize); r == 0 {
		return class, nil, nil // older Windows can't read it: restored to "system decides"
	}
	return class, &Throttle{Control: st.ControlMask, State: st.StateMask}, nil
}

func setThrottle(h windows.Handle, control, state uint32) error {
	st := powerThrottlingState{Version: 1, ControlMask: control, StateMask: state}
	if r, _, e := procSetProcessInformation.Call(uintptr(h), processPowerThrottling, uintptr(unsafe.Pointer(&st)), throttleStateSize); r == 0 {
		return e
	}
	return nil
}

// setEfficiency is Task Manager's efficiency mode: EcoQoS (execution speed throttled) and idle priority.
func setEfficiency(pid int, created int64) error {
	h, err := open(pid, created, processSetInformationMask)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if err := setThrottle(h, throttleExecutionSpeed, throttleExecutionSpeed); err != nil {
		return err
	}
	return windows.SetPriorityClass(h, idlePriorityClass)
}

func restorePriority(pid int, created int64, class uint32, t *Throttle) error {
	h, err := open(pid, created, processSetInformationMask)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	control, state := uint32(0), uint32(0) // the system decides
	if t != nil {
		control, state = t.Control, t.State
	}
	err1 := setThrottle(h, control, state)
	if class == 0 {
		class = normalPriorityClass
	}
	err2 := windows.SetPriorityClass(h, class)
	return errors.Join(err1, err2)
}

func foreground() int {
	fg := windows.GetForegroundWindow()
	if fg == 0 {
		return 0
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(fg, &pid); err != nil {
		return 0
	}
	return int(pid)
}

// windowsOf finds pid's visible top-level windows without an owner (its main windows). EnumWindows' callback is
// made once (callbacks are never freed), so one search runs at a time.
var enumWin struct {
	sync.Mutex
	cb   uintptr
	pid  uint32
	list []windows.HWND
}

func windowsOf(pid int) []windows.HWND {
	enumWin.Lock()
	defer enumWin.Unlock()
	if enumWin.cb == 0 {
		enumWin.cb = syscall.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
			var p uint32
			windows.GetWindowThreadProcessId(hwnd, &p)
			if p == enumWin.pid && windows.IsWindowVisible(hwnd) {
				if owner, _, _ := procGetWindow.Call(uintptr(hwnd), gwOwner); owner == 0 {
					enumWin.list = append(enumWin.list, hwnd)
				}
			}
			return 1
		})
	}
	enumWin.pid, enumWin.list = uint32(pid), nil
	windows.EnumWindows(enumWin.cb, nil)
	return enumWin.list
}

func taskkill(args ...string) error {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	return platform.HiddenCommand(filepath.Join(dir, "taskkill.exe"), args...).Run()
}

// closePolitely asks the process to end: WM_CLOSE to its windows, else taskkill without /F (a console program
// gets the close request too). The caller waits the grace time, then Terminate.
func closePolitely(pid int, created int64) (string, error) {
	h, err := open(pid, created, 0)
	if err != nil {
		return "", err
	}
	windows.CloseHandle(h)
	if ws := windowsOf(pid); len(ws) > 0 {
		for _, w := range ws {
			procPostMessageW.Call(uintptr(w), wmClose, 0, 0)
		}
		return "closed its window", nil
	}
	if err := taskkill("/PID", strconv.Itoa(pid)); err != nil {
		return "", err
	}
	return "asked it to end", nil
}

func terminate(pid int, created int64) error {
	h, err := open(pid, created, windows.PROCESS_TERMINATE)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}

func killTree(pid int, created int64) error {
	h, err := open(pid, created, 0)
	if err != nil {
		return err
	}
	windows.CloseHandle(h)
	return taskkill("/T", "/F", "/PID", strconv.Itoa(pid))
}

// commandLine reads the process's command line and working folder from its PEB (same user, best effort: "" when
// it can't be read).
func commandLine(pid int, created int64) (string, string) {
	h, err := open(pid, created, windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ)
	if err != nil {
		return "", ""
	}
	defer windows.CloseHandle(h)
	var pbi windows.PROCESS_BASIC_INFORMATION
	if windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation, unsafe.Pointer(&pbi), uint32(unsafe.Sizeof(pbi)), nil) != nil || pbi.PebBaseAddress == nil {
		return "", ""
	}
	var peb windows.PEB
	if windows.ReadProcessMemory(h, uintptr(unsafe.Pointer(pbi.PebBaseAddress)), (*byte)(unsafe.Pointer(&peb)), unsafe.Sizeof(peb), nil) != nil || peb.ProcessParameters == nil {
		return "", ""
	}
	var pp windows.RTL_USER_PROCESS_PARAMETERS
	if windows.ReadProcessMemory(h, uintptr(unsafe.Pointer(peb.ProcessParameters)), (*byte)(unsafe.Pointer(&pp)), unsafe.Sizeof(pp), nil) != nil {
		return "", ""
	}
	return readUnicode(h, pp.CommandLine), strings.TrimSuffix(readUnicode(h, pp.CurrentDirectory.DosPath), `\`)
}

func readUnicode(h windows.Handle, s windows.NTUnicodeString) string {
	n := int(s.Length / 2)
	if n == 0 || n > 32768 || s.Buffer == nil {
		return ""
	}
	buf := make([]uint16, n)
	if windows.ReadProcessMemory(h, uintptr(unsafe.Pointer(s.Buffer)), (*byte)(unsafe.Pointer(&buf[0])), uintptr(n*2), nil) != nil {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// start runs cmdline in cwd as a visible program (a console program gets its own console window).
func start(cmdline, cwd string) error {
	exe := cmdline
	if strings.HasPrefix(exe, `"`) {
		if i := strings.Index(exe[1:], `"`); i >= 0 {
			exe = exe[1 : i+1]
		}
	} else if i := strings.IndexByte(exe, ' '); i >= 0 {
		exe = exe[:i]
	}
	if exe == "" {
		return errors.New("no command line")
	}
	cmd := exec.Command(exe)
	cmd.Dir = cwd
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: cmdline, CreationFlags: createNewConsole}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// ---- GPU (PDH "GPU Engine") -----------------------------------------------------------------------------------

// gpuQuery is the one PDH query, kept between samples: Utilization Percentage is a rate, so each read is the
// average since the one before (the watchdog's minute). The first read only sets the baseline.
var gpuQuery struct {
	sync.Mutex
	query, counter uintptr
	failed         bool
}

// pdhItem is PDH_FMT_COUNTERVALUE_ITEM_W with a double value; the pad keeps the C layout on 32-bit too.
type pdhItem struct {
	Name    *uint16
	_       [8 - unsafe.Sizeof(uintptr(0))]byte
	CStatus uint32
	_       uint32
	Value   float64
}

func gpuUsage() (map[int]float64, error) {
	gpuQuery.Lock()
	defer gpuQuery.Unlock()
	if gpuQuery.failed {
		return nil, ErrUnsupported
	}
	first := false
	if gpuQuery.query == 0 {
		if err := procPdhOpenQuery.Find(); err != nil {
			gpuQuery.failed = true
			return nil, err
		}
		var q uintptr
		if r, _, _ := procPdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&q))); r != 0 {
			gpuQuery.failed = true
			return nil, syscall.Errno(r)
		}
		path, _ := windows.UTF16PtrFromString(gpuCounter)
		var c uintptr
		if r, _, _ := procPdhAddEnglishCounter.Call(q, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&c))); r != 0 {
			gpuQuery.failed = true // no GPU counters on this PC
			return nil, syscall.Errno(r)
		}
		gpuQuery.query, gpuQuery.counter, first = q, c, true
	}
	if r, _, _ := procPdhCollectQueryData.Call(gpuQuery.query); r != 0 {
		return nil, syscall.Errno(r)
	}
	if first {
		return map[int]float64{}, nil
	}
	var size, count uint32
	r, _, _ := procPdhGetFormattedArray.Call(gpuQuery.counter, pdhFmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if r != pdhMoreData || size == 0 {
		return map[int]float64{}, nil
	}
	n := (int(size) + int(unsafe.Sizeof(pdhItem{})) - 1) / int(unsafe.Sizeof(pdhItem{}))
	buf := make([]pdhItem, n)
	if r, _, _ := procPdhGetFormattedArray.Call(gpuQuery.counter, pdhFmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
		return nil, syscall.Errno(r)
	}
	out := map[int]float64{}
	for i := 0; i < int(count) && i < len(buf); i++ {
		it := buf[i]
		if it.CStatus != pdhCstatusValidData && it.CStatus != pdhCstatusNewData {
			continue
		}
		if pid := gpuPID(windows.UTF16PtrToString(it.Name)); pid > 0 {
			out[pid] = min(out[pid]+it.Value, maxGPUPercent)
		}
	}
	return out, nil
}
