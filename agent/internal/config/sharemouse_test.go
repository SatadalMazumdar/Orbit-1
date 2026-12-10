// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"testing"
)

// A config file written before "Shared mouse and keyboard" existed gets its defaults: off, copy and paste on,
// accepting the owner's other PCs on (PROTOCOL 51).
func TestShareMouseDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"id":"abc","name":"Desk","kind":"pc","port":7777}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if sm := c.ShareMouse; sm.On || !sm.Clipboard || !sm.Accept || len(sm.Places) != 0 {
		t.Fatalf("defaults: %+v", sm)
	}
	// A section with only some keys keeps the defaults of the others.
	os.WriteFile(path, []byte(`{"shareMouse":{"on":true,"places":[{"id":"p","screen":0,"edge":"left","at":10}]}}`), 0o600)
	c, _ = Read(path)
	if sm := c.ShareMouse; !sm.On || !sm.Clipboard || !sm.Accept || len(sm.Places) != 1 || sm.Places[0].At != 10 {
		t.Fatalf("partial: %+v", sm)
	}
	os.WriteFile(path, []byte(`{"shareMouse":{"clipboard":false,"accept":false}}`), 0o600)
	c, _ = Read(path)
	if sm := c.ShareMouse; sm.Clipboard || sm.Accept {
		t.Fatalf("turned off: %+v", sm)
	}
	if sm := Memory(Config{}).Get().ShareMouse; sm.On || !sm.Clipboard || !sm.Accept {
		t.Fatalf("memory: %+v", sm)
	}
	// Get is a deep copy.
	st := Memory(Config{ShareMouse: ShareMouse{Places: []SharePlace{{ID: "a"}}}})
	g := st.Get()
	g.ShareMouse.Places[0].ID = "b"
	if st.Get().ShareMouse.Places[0].ID != "a" {
		t.Fatal("places shared between copies")
	}
}
