// SPDX-License-Identifier: GPL-3.0-or-later

package vault

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// trashed lists the files under .trash (slash paths below the dated folder) with their content.
func trashed(t *testing.T, v *Vault) map[string]string {
	t.Helper()
	got := map[string]string{}
	root := filepath.Join(v.Root(), TrashDir)
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || info.Name() == trashSinceFile {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		_, rest, _ := strings.Cut(filepath.ToSlash(rel), "/")
		b, _ := os.ReadFile(p)
		got[rest] = string(b)
		return nil
	})
	return got
}

// A write from another device, an agent or sync keeps the version it replaces in .trash; the user's own edits don't.
func TestPeerOverwriteKeepsOldVersion(t *testing.T) {
	v := open(t)
	if _, err := v.Write("a.md", "first", IfNew); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Write("a.md", "typed", ""); err != nil { // the dashboard, as the user types
		t.Fatal(err)
	}
	if got := trashed(t, v); len(got) != 0 {
		t.Fatalf("the user's own edit went to the trash: %v", got)
	}
	if _, err := v.WriteBy("a.md", "from the phone", "", ByPeer); err != nil {
		t.Fatal(err)
	}
	if got := trashed(t, v); got["a.md"] != "typed" {
		t.Fatalf("trash after a peer write: %v", got)
	}
	if n, _ := v.Read("a.md"); n.Content != "from the phone" {
		t.Fatalf("note now %q", n.Content)
	}
	// the same bytes again: nothing to keep
	if _, err := v.WriteBy("a.md", "from the phone", "", ByPeer); err != nil {
		t.Fatal(err)
	}
	if got := trashed(t, v); len(got) != 1 {
		t.Fatalf("same bytes kept a copy: %v", got)
	}
	// files
	if _, err := v.PutFile("Files/x.bin", bytes.NewReader([]byte("one")), false); err != nil {
		t.Fatal(err)
	}
	if _, err := v.PutFileBy("Files/x.bin", bytes.NewReader([]byte("two")), false, ByPeer); err != nil {
		t.Fatal(err)
	}
	if got := trashed(t, v); got["Files/x.bin"] != "one" {
		t.Fatalf("trash after a peer file write: %v", got)
	}
	// a row's page replaced by an agent
	body := "new page"
	if _, err := v.UpdateRowBy("a.md", nil, &body, "", ByPeer); err != nil {
		t.Fatal(err)
	}
	found := false
	for k, c := range trashed(t, v) {
		found = found || strings.HasPrefix(k, "a.md") && c == "from the phone"
	}
	if !found {
		t.Fatalf("row page not kept: %v", trashed(t, v))
	}
}

// A sync pull that replaces a local file keeps the local version in .trash.
func TestSyncGetKeepsOldVersion(t *testing.T) {
	a, b := open(t), open(t)
	a.Write("n.md", "mine", IfNew)
	b.Write("n.md", "theirs", IfNew)
	la, _ := a.Manifest()
	rb, _ := b.Manifest()
	op := Op{Kind: OpGet, Path: "n.md", Local: la[0].Hash, Remote: rb[0], Base: rb[0].Hash}
	f, _, err := b.OpenFile("n.md")
	if err != nil {
		t.Fatal(err)
	}
	tmp, err := a.Download(f, rb[0].Hash)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.ApplyGet(op, tmp); err != nil {
		t.Fatal(err)
	}
	if n, _ := a.Read("n.md"); n.Content != "theirs" {
		t.Fatalf("not applied: %q", n.Content)
	}
	if got := trashed(t, a); got["n.md"] != "mine" {
		t.Fatalf("local version not kept: %v", got)
	}
}

// PruneTrash drops Orbit's dated folders older than trashKeep, counted from when this Orbit first pruned the trash at
// the earliest: what 5.1.0 kept for ever goes 30 days after the update, not at once. Other apps' entries stay.
func TestPruneTrash(t *testing.T) {
	v := open(t)
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.Local)
	v.now = func() time.Time { return now }
	root := filepath.Join(v.Root(), TrashDir)
	put := func(rel string, size int) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, bytes.Repeat([]byte{'x'}, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		return err == nil
	}
	old := now.Add(-trashKeep - 24*time.Hour).Format(trashStamp) // deleted under 5.1.0, 31 days ago
	recent := now.Add(-time.Hour).Format(trashStamp)
	put(old+"/gone.md", 10)
	put(recent+"/keep.md", 10)
	put("obsidian-file.md", 10) // another app's trash
	v.PruneTrash()              // the first prune after the update: everything stays, the time is noted
	for _, p := range []string{old + "/gone.md", recent + "/keep.md", "obsidian-file.md", trashSinceFile} {
		if !exists(p) {
			t.Fatalf("first prune removed %s", p)
		}
	}
	now = now.Add(trashKeep - time.Hour) // 29 days on: still there
	v.PruneTrash()
	if !exists(old + "/gone.md") {
		t.Fatal("removed before 30 days from the update")
	}
	now = now.Add(2 * time.Hour) // 30 days and an hour after the update
	v.PruneTrash()
	if exists(old) || exists(recent) {
		t.Fatal("old entries stayed")
	}
	if !exists("obsidian-file.md") {
		t.Fatal("another app's entry removed")
	}
}

// At the size limit, a peer's write or delete that needs a copy in .trash is refused and nothing is evicted for it;
// the user's own delete goes on and the oldest dated folders make room.
func TestTrashFull(t *testing.T) {
	v := open(t)
	old := trashMax
	trashMax = 100
	t.Cleanup(func() { trashMax = old })
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.Local)
	v.now = func() time.Time { return now }
	root := filepath.Join(v.Root(), TrashDir)
	first := now.Add(-48 * time.Hour).Format(trashStamp)
	second := now.Add(-24 * time.Hour).Format(trashStamp)
	for _, d := range []string{first, second} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
		os.WriteFile(filepath.Join(root, d, "original.md"), bytes.Repeat([]byte{'o'}, 45), 0o644)
	}
	if _, err := v.Write("a.md", strings.Repeat("a", 20), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Write("b.md", strings.Repeat("b", 20), ""); err != nil {
		t.Fatal(err)
	}
	// 90 + 20 > 100: a peer can't replace or delete a.md, by any path
	if _, err := v.WriteBy("a.md", "peer", "", ByPeer); !errors.Is(err, ErrTrashFull) {
		t.Fatalf("peer write: %v", err)
	}
	if err := v.DeleteBy("a.md", ByPeer); !errors.Is(err, ErrTrashFull) {
		t.Fatalf("peer delete: %v", err)
	}
	if n, _ := v.Read("a.md"); n.Content != strings.Repeat("a", 20) {
		t.Fatalf("a.md changed: %q", n.Content)
	}
	for _, d := range []string{first, second} {
		if _, err := os.Stat(filepath.Join(root, d, "original.md")); err != nil {
			t.Fatalf("a peer pushed %s out: %v", d, err)
		}
	}
	// the user deletes b.md: done, the oldest folder goes to make room, the newer one stays
	now = now.Add(time.Minute)
	if err := v.Delete("b.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, first)); err == nil {
		t.Fatal("the oldest folder stayed")
	}
	if _, err := os.Stat(filepath.Join(root, second, "original.md")); err != nil {
		t.Fatal("more removed than needed: ", err)
	}
	if got := trashed(t, v); got["b.md"] != strings.Repeat("b", 20) {
		t.Fatalf("b.md not in the trash: %v", got)
	}
	// with room again, a peer's write keeps its copy
	if _, err := v.WriteBy("a.md", "peer", "", ByPeer); err != nil {
		t.Fatal("peer write with room: ", err)
	}
}

// PruneTrash and a delete at the same moment: the delete's new folder in .trash is never lost.
func TestPruneTrashRace(t *testing.T) {
	v := open(t)
	now := time.Now()
	v.now = func() time.Time { return now }
	root := filepath.Join(v.Root(), TrashDir)
	os.MkdirAll(root, 0o755)
	os.WriteFile(filepath.Join(root, trashSinceFile), []byte(now.Add(-2*trashKeep).UTC().Format(time.RFC3339)), 0o644)
	for i := range 50 {
		d := filepath.Join(root, now.Add(-trashKeep-time.Duration(i+1)*time.Hour).Format(trashStamp), "x")
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "old.md"), []byte("old"), 0o644)
	}
	done := make(chan struct{})
	go func() { v.PruneTrash(); close(done) }()
	for i := range 20 {
		p := fmt.Sprintf("n%d.md", i)
		if _, err := v.Write(p, "keep me", ""); err != nil {
			t.Fatal(err)
		}
		if err := v.Delete(p); err != nil {
			t.Fatal(err)
		}
	}
	<-done
	got := trashed(t, v)
	for i := range 20 {
		if got[fmt.Sprintf("n%d.md", i)] != "keep me" {
			t.Fatalf("n%d.md lost: %v", i, got)
		}
	}
}

// PeerRules: refused names stay out of every peer write path, marks run on what a peer wrote, never on the user's.
func TestPeerRules(t *testing.T) {
	v := open(t)
	var marked []string
	v.SetPeerRules(PeerRules{
		Refuse: func(p string) bool { return strings.EqualFold(filepath.Base(p), "desktop.ini") },
		Mark:   func(p, fp string) { marked = append(marked, p) },
	})
	if _, err := v.PutFileBy("Files/desktop.ini", strings.NewReader("[x]"), false, ByPeer); err != ErrRefused {
		t.Fatalf("desktop.ini from a peer: %v", err)
	}
	if _, err := v.PutFileBy("Files/a.exe", strings.NewReader("MZ"), false, ByPeer); err != nil {
		t.Fatal(err)
	}
	if _, err := v.WriteBy("Inbox/n.md", "x", "", ByPeer); err != nil {
		t.Fatal(err)
	}
	if err := v.MoveBy("Files/a.exe", "Files/Desktop.INI", ByPeer); err != ErrRefused {
		t.Fatalf("move to desktop.ini: %v", err)
	}
	if err := v.MoveBy("Inbox/n.md", "Inbox/n.lnk", ByPeer); err != nil {
		t.Fatal(err)
	}
	if _, err := v.PutFile("Files/mine.exe", strings.NewReader("MZ"), false); err != nil { // the user's own
		t.Fatal(err)
	}
	if strings.Join(marked, ",") != "Files/a.exe,Inbox/n.md,Inbox/n.lnk" {
		t.Fatalf("marked %v", marked)
	}
	if !v.PeerRefused("x/DESKTOP.ini") || v.PeerRefused("x/a.md") {
		t.Fatal("PeerRefused")
	}
	// sync
	b := open(t)
	b.PutFile("desktop.ini", strings.NewReader("[x]"), false)
	rb, _ := b.Manifest()
	f, _, _ := b.OpenFile("desktop.ini")
	tmp, err := v.Download(f, rb[0].Hash)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmp)
	if err := v.ApplyGet(Op{Kind: OpGet, Path: "desktop.ini", Remote: rb[0], Base: rb[0].Hash}, tmp); err != ErrRefused {
		t.Fatalf("sync of desktop.ini: %v", err)
	}
}
