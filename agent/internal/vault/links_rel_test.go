// SPDX-License-Identifier: GPL-3.0-or-later

package vault

import (
	"strings"
	"testing"
)

// A recorded meeting's note links its pictures and transcript relative to its own folder (docs/NOTES.md 1).
func TestRelativeLinks(t *testing.T) {
	v := open(t)
	for _, p := range []string{
		"Meetings/2026-12-09 — Pricing review/shots/0007.jpg",
		"Meetings/2026-12-09 — Pricing review/a (1)#.png",
		"Meetings/pic.png",
		"pic.png",
		"top.png",
		"Shared/logo.png",
	} {
		if _, err := v.PutFile(p, strings.NewReader("x"), false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := v.Write("Meetings/2026-12-09 — Pricing review/transcript.md", "words", ""); err != nil {
		t.Fatal(err)
	}
	body := "# Pricing review\n" +
		"![Pricing slide](2026-12-09%20—%20Pricing%20review/shots/0007.jpg)\n" +
		"[Transcript](2026-12-09%20—%20Pricing%20review/transcript.md)\n" +
		"![odd](2026-12-09%20—%20Pricing%20review/a%20%281%29%23.png)\n" +
		"![spaces](<2026-12-09 — Pricing review/shots/0007.jpg>)\n" +
		"![same](pic.png) ![dot](./pic.png) ![up](../top.png) ![root](Shared/logo.png)\n" +
		"![out](../../top.png) ![dotroot](./top.png)\n"
	if _, err := v.Write("Meetings/2026-12-09 — Pricing review.md", body, ""); err != nil {
		t.Fatal(err)
	}
	n, err := v.Read("Meetings/2026-12-09 — Pricing review.md")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, l := range n.Links {
		got[l.Target] = l.Path
	}
	want := map[string]string{
		"2026-12-09 — Pricing review/shots/0007.jpg": "Meetings/2026-12-09 — Pricing review/shots/0007.jpg",
		"2026-12-09 — Pricing review/transcript.md":  "Meetings/2026-12-09 — Pricing review/transcript.md",
		"2026-12-09 — Pricing review/a (1)#.png":     "Meetings/2026-12-09 — Pricing review/a (1)#.png",
		"pic.png":         "Meetings/pic.png", // the note's folder before the vault root
		"./pic.png":       "Meetings/pic.png",
		"../top.png":      "top.png",
		"Shared/logo.png": "Shared/logo.png", // from the vault root as before
		"../../top.png":   "",                // out of the vault: refused
		"./top.png":       "",                // ./ is relative only
	}
	for k, w := range want {
		if p, ok := got[k]; !ok || p != w {
			t.Errorf("%q → %q (found %v), want %q", k, p, ok, w)
		}
	}
	tr, _ := v.Read("Meetings/2026-12-09 — Pricing review/transcript.md")
	if len(tr.Backlinks) != 1 || tr.Backlinks[0].Path != "Meetings/2026-12-09 — Pricing review.md" {
		t.Fatalf("backlinks %+v", tr.Backlinks)
	}
}

func TestInVault(t *testing.T) {
	for _, c := range [][3]string{
		{"Meetings", "a.png", "Meetings/a.png"},
		{"Meetings", "./a.png", "Meetings/a.png"},
		{"Meetings/x", "../a.png", "Meetings/a.png"},
		{".", "a.png", "a.png"},
		{"Meetings", "../../a.png", ""},
		{".", "../a.png", ""},
		{"Meetings", "..", ""},
	} {
		if got := inVault(c[0], c[1]); got != c[2] {
			t.Errorf("inVault(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
