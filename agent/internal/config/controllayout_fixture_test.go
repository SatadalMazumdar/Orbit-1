// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// controlFixture is test/controllayout.fixture.json in the dashboard: layouts both sides must read the same way.
type controlFixture struct {
	OK []struct {
		Name string          `json:"name"`
		In   json.RawMessage `json:"in"`
		Out  json.RawMessage `json:"out"`
	} `json:"ok"`
	Bad []struct {
		Name  string          `json:"name"`
		In    json.RawMessage `json:"in"`
		Error string          `json:"error"`
	} `json:"bad"`
	Kind []struct {
		Name  string          `json:"name"`
		In    json.RawMessage `json:"in"`
		Field string          `json:"field"`
	} `json:"kind"`
}

func loadControlFixture(t *testing.T) controlFixture {
	t.Helper()
	b, err := os.ReadFile("../../web/ui/test/controllayout.fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	var f controlFixture
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.OK) == 0 || len(f.Bad) == 0 || len(f.Kind) == 0 {
		t.Fatalf("fixture has %d ok, %d bad, %d kind cases", len(f.OK), len(f.Bad), len(f.Kind))
	}
	return f
}

// sameJSON compares two JSON texts as values (key order and number spelling don't matter).
func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(x, y)
}

func TestControlLayoutFixture(t *testing.T) {
	f := loadControlFixture(t)
	for _, c := range f.OK {
		t.Run("ok/"+c.Name, func(t *testing.T) {
			l, err := ParseControlLayout(c.In)
			if err != nil {
				t.Fatalf("refused: %v", err)
			}
			got, err := json.Marshal(l)
			if err != nil {
				t.Fatal(err)
			}
			if !sameJSON(t, got, c.Out) {
				t.Fatalf("read as\n%s\nwant\n%s", got, c.Out)
			}
		})
	}
	for _, c := range f.Bad {
		t.Run("bad/"+c.Name, func(t *testing.T) {
			_, err := ParseControlLayout(c.In)
			if err == nil || err.Error() != c.Error {
				t.Fatalf("err = %v, want %q", err, c.Error)
			}
		})
	}
	for _, c := range f.Kind {
		t.Run("kind/"+c.Name, func(t *testing.T) {
			_, err := ParseControlLayout(c.In)
			if err == nil || !strings.HasPrefix(err.Error(), c.Field+":") {
				t.Fatalf("err = %v, want one about %s", err, c.Field)
			}
		})
	}
}

// The default is the dashboard's: the fixture's first case is the empty object, read as the default.
func TestDefaultControlLayoutIsFixture(t *testing.T) {
	f := loadControlFixture(t)
	d := DefaultControlLayout()
	got, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if !sameJSON(t, got, f.OK[0].Out) {
		t.Fatalf("default is\n%s\nfixture says\n%s", got, f.OK[0].Out)
	}
	if err := d.Valid(); err != nil {
		t.Fatalf("default not valid: %v", err)
	}
}
