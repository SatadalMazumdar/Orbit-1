// SPDX-License-Identifier: GPL-3.0-or-later

package onvif

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// liveCamera reads a real camera's address and the files holding its user name and password from the environment
// (ORBIT_CAM_HOST, ORBIT_CAM_USER_FILE, ORBIT_CAM_PASS_FILE); the test is skipped without them. Nothing secret is
// printed.
func liveCamera(t *testing.T) *Client {
	host := os.Getenv("ORBIT_CAM_HOST")
	if host == "" {
		t.Skip("no ORBIT_CAM_HOST")
	}
	u, err1 := os.ReadFile(os.Getenv("ORBIT_CAM_USER_FILE"))
	p, err2 := os.ReadFile(os.Getenv("ORBIT_CAM_PASS_FILE"))
	if err1 != nil || err2 != nil {
		t.Skip("camera credentials not readable")
	}
	c, err := New(host, strings.TrimSpace(string(u)), strings.TrimSpace(string(p)))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

var credRE = regexp.MustCompile(`//[^@/]*@`)

func TestLiveCamera(t *testing.T) {
	c := liveCamera(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	info, err := c.Info(ctx)
	if err != nil {
		t.Fatalf("info: %v", err)
	}
	t.Logf("info %+v", info)
	svcs, err := c.Services(ctx)
	t.Logf("services %v %v", svcs, err)
	profs, err := c.Profiles(ctx)
	if err != nil {
		t.Fatalf("profiles: %v", err)
	}
	for _, p := range profs {
		uri, err := c.StreamURI(ctx, p.Token)
		snap, err2 := c.SnapshotURI(ctx, p.Token)
		t.Logf("profile %+v stream %s %v snapshot %s %v", p, credRE.ReplaceAllString(uri, "//***@"), err, snap, err2)
	}
	topics, err := c.EventTopics(ctx)
	t.Logf("topics %v %v", topics, err)
	if os.Getenv("ORBIT_CAM_EVENTS") == "" {
		return
	}
	sub, err := c.Subscribe(ctx)
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	defer sub.Close(context.Background())
	if os.Getenv("ORBIT_CAM_PTZ") != "" && len(profs) > 0 { // move the camera there and back: its motion detection fires
		go func() {
			time.Sleep(5 * time.Second)
			for _, pan := range []float64{0.6, -0.6} {
				t.Logf("ptz pan %v: %v", pan, c.Move(ctx, profs[0].Token, pan, 0, 0))
				time.Sleep(1500 * time.Millisecond)
				c.Stop(ctx, profs[0].Token)
				time.Sleep(time.Second)
			}
		}()
	}
	end := time.Now().Add(40 * time.Second)
	for time.Now().Before(end) {
		evs, err := sub.Pull(ctx, 10*time.Second)
		if err != nil {
			t.Fatalf("pull: %v", err)
		}
		for _, e := range evs {
			m := "-"
			if e.Motion != nil {
				m = map[bool]string{true: "motion", false: "still"}[*e.Motion]
			}
			t.Logf("event %s %s %s", e.At.Format(time.TimeOnly), e.Topic, m)
		}
	}
}
