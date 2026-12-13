// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows && probe

package codingmode

import (
	"testing"
	"time"
)

// Read-only probe of the real Windows APIs (go test -tags probe). Changes nothing.
func TestProbeReadOnly(t *testing.T) {
	scheme, err := sysPower.ActiveScheme()
	t.Logf("active scheme %s err=%v", scheme, err)
	for _, s := range [][3]string{
		{"boost", "54533251-82be-4824-96c1-47b60b740d00", "be337238-0d82-4146-a960-4f3749d470c7"},
		{"max", "54533251-82be-4824-96c1-47b60b740d00", "bc5038f7-23e0-4960-96da-33abaf5935ec"},
		{"videoidle", "7516b95f-f776-4464-8c53-06167f40cc99", "3c0bc021-c8a8-4e07-a973-6b14cbcb2b7e"},
	} {
		ac, e1 := sysPower.Read(scheme, s[1], s[2], true)
		dc, e2 := sysPower.Read(scheme, s[1], s[2], false)
		t.Logf("%s AC=%d (%v) DC=%d (%v)", s[0], ac, e1, dc, e2)
	}
	p1, err := sysProcs.List()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d processes", len(p1))
	owners := map[int]int{}
	for _, p := range p1 {
		owners[p.Owner]++
	}
	t.Logf("owners unknown/self/system/other: %v", owners)
	g, err := sysProcs.GPU()
	t.Logf("gpu first: %d pids err=%v", len(g), err)
	time.Sleep(3 * time.Second)
	g, err = sysProcs.GPU()
	t.Logf("gpu: %d pids err=%v", len(g), err)
	for pid, v := range g {
		if v >= 1 {
			t.Logf("  gpu pid %d %.1f%%", pid, v)
		}
	}
	p2, _ := sysProcs.List()
	before := map[int]Proc{}
	for _, p := range p1 {
		before[p.PID] = p
	}
	for _, p := range p2 {
		if b, ok := before[p.PID]; ok && b.Created == p.Created {
			if pct := float64(p.CPU-b.CPU) / float64(3*time.Second) * 100; pct >= 5 {
				t.Logf("  cpu %s(%d) %.0f%% of one core", p.Name, p.PID, pct)
			}
		}
	}
	t.Logf("foreground pid %d", sysProcs.Foreground())
	n := 0
	for _, p := range p2 {
		if p.Owner != OwnerSelf || n >= 4 {
			continue
		}
		switch p.Name {
		case "node.exe", "chrome.exe", "Code.exe", "WindowsTerminal.exe", "msedge.exe", "claude.exe":
			cls, thr, err := sysProcs.ReadPriority(p.PID, p.Created)
			cl, cwd := sysProcs.CommandLine(p.PID, p.Created)
			if len(cl) > 120 {
				cl = cl[:120]
			}
			t.Logf("  %s(%d) class=%#x thr=%+v err=%v cmd=%q cwd=%q", p.Name, p.PID, cls, thr, err, cl, cwd)
			n++
		}
	}
}
