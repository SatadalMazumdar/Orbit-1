// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package audio

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestMicUsersSeesAnotherProcess (ORBIT_MIC_TEST=1: it opens the default microphone): a second process (this test
// binary, TestMicHolder) records from the default microphone for a few seconds, silently; MicUsers lists it with its
// program's name while it does and not after. Each listing's time is logged (what one poll costs).
func TestMicUsersSeesAnotherProcess(t *testing.T) {
	if os.Getenv("ORBIT_MIC_TEST") != "1" {
		t.Skip("ORBIT_MIC_TEST not set (opens the microphone)")
	}
	exe, _ := os.Executable()
	cmd := exec.Command(exe, "-test.run=^TestMicHolder$")
	cmd.Env = append(os.Environ(), "ORBIT_MIC_HOLD=4s")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	pid := uint32(cmd.Process.Pid)
	held := func() (bool, []MicUser) {
		t0 := time.Now()
		users, err := MicUsers()
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%v: %d ms", users, time.Since(t0).Milliseconds())
		return slices.ContainsFunc(users, func(u MicUser) bool { return u.PID == pid }), users
	}
	seen := false
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end) && !seen; time.Sleep(500 * time.Millisecond) {
		var users []MicUser
		if seen, users = held(); seen {
			i := slices.IndexFunc(users, func(u MicUser) bool { return u.PID == pid })
			if !strings.EqualFold(users[i].Exe, filepath.Base(exe)) {
				t.Errorf("named %q, want %q", users[i].Exe, filepath.Base(exe))
			}
		}
	}
	if !seen {
		t.Fatal("the process holding the microphone wasn't listed")
	}
	if err := <-done; err != nil {
		t.Fatalf("the holder: %v", err)
	}
	time.Sleep(500 * time.Millisecond)
	if still, _ := held(); still {
		t.Fatal("still listed after it let go")
	}
}

// TestMicHolder records from the default microphone for ORBIT_MIC_HOLD (TestMicUsersSeesAnotherProcess runs it).
func TestMicHolder(t *testing.T) {
	d, err := time.ParseDuration(os.Getenv("ORBIT_MIC_HOLD"))
	if err != nil {
		t.Skip("run by TestMicUsersSeesAnotherProcess")
	}
	st, err := StartCapture("", func([]byte) {})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(d)
	st.Stop()
	<-st.Done()
}
