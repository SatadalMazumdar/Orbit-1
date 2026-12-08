// SPDX-License-Identifier: GPL-3.0-or-later

package speak

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"
)

// fakeSay records what say was asked and blocks until told to finish (or stopped).
type fakeSay struct {
	mu     sync.Mutex
	said   []string
	args   [][2]any
	finish chan struct{}
	start  chan struct{}
}

func (f *fakeSay) run(ctx context.Context, voice string, wpm int, text string) error {
	f.mu.Lock()
	f.said = append(f.said, text)
	f.args = append(f.args, [2]any{voice, wpm})
	f.mu.Unlock()
	f.start <- struct{}{}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-f.finish:
		return nil
	}
}

func sayVoices() ([]Voice, error) {
	return []Voice{{ID: "Samantha", Name: "Samantha", Lang: "en-US"}}, nil
}

func sayDone(t *testing.T, e Engine) {
	t.Helper()
	select {
	case <-e.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("never done")
	}
}

func TestSayEngine(t *testing.T) {
	f := &fakeSay{finish: make(chan struct{}), start: make(chan struct{}, 8)}
	e := newSay(f.run, sayVoices)
	defer e.Close()
	if e.Speaking() {
		t.Fatal("speaking before anything was said")
	}
	if err := e.SetVoice("Nobody"); err != ErrUnknownVoice {
		t.Fatalf("SetVoice(unknown) = %v", err)
	}
	if err := e.SetVoice("Samantha"); err != nil {
		t.Fatal(err)
	}
	e.SetRate(5)
	e.Say("  First.  ")
	<-f.start
	if !e.Speaking() {
		t.Fatal("not speaking while saying")
	}
	// what is queued while it speaks is said in one go next
	e.Say("Second.")
	e.Say("Third.")
	e.Say("   ")
	f.finish <- struct{}{}
	<-f.start
	f.finish <- struct{}{}
	sayDone(t, e)
	f.mu.Lock()
	if !slices.Equal(f.said, []string{"First.", "Second. Third."}) {
		t.Fatalf("said %q", f.said)
	}
	if f.args[0] != [2]any{"Samantha", sayWPM(5)} {
		t.Fatalf("args %v", f.args[0])
	}
	f.mu.Unlock()

	// Stop ends what is said and drops what is queued
	e.Say("Long answer.")
	<-f.start
	e.Say("Dropped.")
	e.Stop()
	sayDone(t, e)
	time.Sleep(50 * time.Millisecond)
	f.mu.Lock()
	if n := len(f.said); n != 3 || f.said[2] != "Long answer." {
		t.Fatalf("said after Stop %q", f.said)
	}
	f.mu.Unlock()
	if e.Speaking() {
		t.Fatal("speaking after Stop")
	}
}

func TestSayClose(t *testing.T) {
	f := &fakeSay{finish: make(chan struct{}), start: make(chan struct{}, 8)}
	e := newSay(f.run, sayVoices)
	e.Say("Something.")
	<-f.start
	done := make(chan struct{})
	go func() { e.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Close waits for what is being said")
	}
	e.Say("After close.")
	if e.Speaking() {
		t.Fatal("speaking after Close")
	}
}

func TestSayWPM(t *testing.T) {
	if sayWPM(0) != 0 {
		t.Fatal("rate 0 sets a speed")
	}
	if w := sayWPM(MaxRate); w < 300 || w > 330 {
		t.Fatalf("fastest %d", w)
	}
	if w := sayWPM(MinRate); w < 105 || w > 120 {
		t.Fatalf("slowest %d", w)
	}
	if sayWPM(99) != sayWPM(MaxRate) || sayWPM(-99) != sayWPM(MinRate) {
		t.Fatal("rates aren't clamped")
	}
	for r := MinRate; r < MaxRate; r++ {
		if r != -1 && r != 0 && sayWPM(r) >= sayWPM(r+1) {
			t.Fatalf("not faster from %d to %d", r, r+1)
		}
	}
}

func TestParseVoices(t *testing.T) {
	out := "Albert              en_US    # Hello! My name is Albert.\n" +
		"Eddy (English (US)) en_US    # Hello! My name is Eddy.\n" +
		"Moira               en_IE    # Hello! My name is Moira.\n" +
		"Fiona               en-scotland # Hello! My name is Fiona.\n" +
		"Albert              en_US    # again\n" +
		"broken line without a hash\n" +
		"-v                  en_US    # not a name\n" +
		"\n"
	got := parseVoices(out)
	want := []Voice{{"Albert", "Albert", "en-US"}, {"Eddy (English (US))", "Eddy (English (US))", "en-US"},
		{"Moira", "Moira", "en-IE"}, {"Fiona", "Fiona", "en-scotland"}}
	if !slices.Equal(got, want) {
		t.Fatalf("parseVoices = %+v", got)
	}
	if l := parseVoices(""); l == nil || len(l) != 0 {
		t.Fatalf("no voices = %#v", l)
	}
}
