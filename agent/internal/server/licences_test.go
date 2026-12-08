// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"strings"
	"testing"
)

// The licences page reads the embedded texts through the dashboard session; a paired device on the tailnet can't.
func TestLicencesLocalOnly(t *testing.T) {
	e := newEnv(t, nil)
	w := e.req("GET", "/api/app/licences", local, "session", "")
	var got struct{ Notices, Licence string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatalf("local: %d %s", w.Code, w.Body.String()[:min(200, w.Body.Len())])
	}
	if !strings.HasPrefix(got.Notices, "# Third-party notices") || !strings.Contains(got.Licence, "GNU GENERAL PUBLIC LICENSE") {
		t.Fatalf("texts: %.40q / %.40q", got.Notices, got.Licence)
	}
	if w := e.req("GET", "/api/app/licences", local, "", ""); w.Code != 401 {
		t.Fatalf("no session: %d", w.Code)
	}
	if w := e.req("GET", "/api/app/licences", tsPeer, testKey, ""); w.Code != 403 {
		t.Fatalf("paired device: %d", w.Code)
	}
}
