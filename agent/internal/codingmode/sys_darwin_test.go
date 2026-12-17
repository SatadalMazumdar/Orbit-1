// SPDX-License-Identifier: GPL-3.0-or-later

//go:build darwin

package codingmode

import (
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"
)

// The real Mac process calls, on this test and a sleep it starts (nothing else is touched): the list, start times,
// the background policy on and off again, and a kill.
func TestMacProcs(t *testing.T) {
	cmd := exec.Command("/bin/sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	pid := cmd.Process.Pid
	time.Sleep(100 * time.Millisecond)

	list, err := sysProcs.List()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(p Proc) bool { return p.PID == pid })
	if i < 0 {
		t.Fatalf("the sleep (pid %d) isn't listed among %d processes", pid, len(list))
	}
	p := list[i]
	if p.Name != "sleep" || p.PPID != os.Getpid() || p.Owner != OwnerSelf || p.Created == 0 || p.Created != created(pid) {
		t.Fatalf("sleep listed as %+v (created now %d)", p, created(pid))
	}
	if launchd := slices.IndexFunc(list, func(p Proc) bool { return p.PID == 1 }); launchd < 0 || list[launchd].Owner != OwnerSystem {
		t.Error("launchd isn't the system's")
	}
	if !sysProcs.Alive(pid, p.Created) || sysProcs.Alive(pid, p.Created+1) {
		t.Error("alive doesn't check the start time")
	}
	class, _, err := sysProcs.ReadPriority(pid, p.Created)
	if err != nil || class != 0 {
		t.Fatalf("priority %d, %v", class, err)
	}
	if err := sysProcs.SetEfficiency(pid, p.Created); err != nil {
		t.Fatalf("background policy: %v", err)
	}
	// setpriority succeeded; some Macs (the CI's virtual ones) don't report the policy back through getpriority for
	// another process, so reading it back is only noted.
	if class, _, _ := sysProcs.ReadPriority(pid, p.Created); class != 1 {
		t.Log("the background policy doesn't read back on this Mac")
	}
	if err := sysProcs.Restore(pid, p.Created, 0, nil); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if class, _, _ := sysProcs.ReadPriority(pid, p.Created); class != 0 {
		t.Error("the background policy wasn't taken away")
	}
	if line, _ := sysProcs.CommandLine(pid, p.Created); line != "/bin/sleep 30" {
		t.Errorf("command line %q", line)
	}
	if err := sysProcs.SetEfficiency(pid, p.Created+1); err != ErrGone {
		t.Errorf("a reused pid: %v", err)
	}
	t.Logf("foreground pid %d", sysProcs.Foreground())
	if err := sysProcs.Terminate(pid, p.Created); err != nil {
		t.Fatal(err)
	}
	cmd.Wait()
	if sysProcs.Alive(pid, p.Created) {
		t.Error("still alive after terminate")
	}
}
