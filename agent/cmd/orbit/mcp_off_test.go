// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"testing"
)

// While Orbit is off (PROTOCOL 48.2) an agent's message is kept and the answer says so, not "muted".
func TestQuietAnswerWhileOrbitIsOff(t *testing.T) {
	var q quietAnswer
	if err := json.Unmarshal([]byte(`{"ok":true,"quiet":true,"off":true}`), &q); err != nil {
		t.Fatal(err)
	}
	want := "Orbit is off on the user's PC until they turn it on: stored in the inbox, the user will see it then."
	if got := q.line(inInbox); got != want {
		t.Errorf("line %q, want %q", got, want)
	}
	var muted quietAnswer
	json.Unmarshal([]byte(`{"ok":true,"quiet":true}`), &muted)
	if got := muted.why(); got != "The user muted this agent in Orbit" {
		t.Errorf("muted: %q", got)
	}
}
