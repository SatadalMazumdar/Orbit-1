// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"orbit/internal/platform"
)

// fakePDFWindow replaces the window: it writes a PDF (or fails) where it is told.
func fakePDFWindow(t *testing.T, fail error) (dir string, asked *[]string, shown *[]string) {
	t.Helper()
	dir = t.TempDir()
	var a, s []string
	op, of, os_ := printWindowPDF, pdfFolder, pdfShow
	t.Cleanup(func() { printWindowPDF, pdfFolder, pdfShow = op, of, os_ })
	pdfFolder = func() string { return dir }
	printWindowPDF = func(p string) error {
		a = append(a, p)
		if fail != nil {
			os.WriteFile(p, []byte("%PDF-half"), 0o600) // written partly, then failed
			return fail
		}
		return os.WriteFile(p, []byte("%PDF-1.7 note"), 0o600)
	}
	pdfShow = func(p string) error { s = append(s, p); return nil }
	lastPDF.path = ""
	return dir, &a, &s
}

func TestNotePDF(t *testing.T) {
	dir, asked, shown := fakePDFWindow(t, nil)
	save := func(body string) (int, map[string]any) {
		w := as(localPeer, (&Server{}).appPDF, "POST", "/api/app/pdf", body, nil)
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	if code, out := save(`{"show":true}`); code != 404 {
		t.Fatalf("show before any: %d %v", code, out)
	}
	code, out := save(`{"title":"2026-12-09 — Pricing review"}`)
	if code != 200 || out["native"] != true || out["name"] != "2026-12-09 — Pricing review.pdf" {
		t.Fatalf("first: %d %v", code, out)
	}
	if code, out = save(`{"title":"2026-12-09 — Pricing review"}`); out["name"] != "2026-12-09 — Pricing review (2).pdf" {
		t.Fatalf("taken: %d %v", code, out)
	}
	if code, out = save(`{"title":"2026-12-09 — Pricing review"}`); out["name"] != "2026-12-09 — Pricing review (3).pdf" {
		t.Fatalf("taken twice: %d %v", code, out)
	}
	// the page names the note, never where it goes
	for _, body := range []string{`{"title":"x","path":"C:\\Windows\\x.pdf"}`, `{"title":"x","dir":"/tmp"}`, `{"title":"x","name":"a.exe"}`} {
		if code, _ := save(body); code != 400 {
			t.Errorf("%s: %d, want 400", body, code)
		}
	}
	if code, out = save(`{"title":"..\\..\\Windows\\evil"}`); code != 200 || strings.ContainsAny(out["name"].(string), `/\`) {
		t.Fatalf("path in the title: %d %v", code, out)
	}
	for _, p := range *asked {
		if filepath.Dir(p) != dir {
			t.Fatalf("window asked to write outside Downloads: %s", p)
		}
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 4 { // the three PDFs and "..-..-Windows-evil.pdf"; no temp files left
		t.Fatalf("files %v", files)
	}
	if code, _ := save(`{"show":true}`); code != 200 || len(*shown) != 1 || filepath.Base((*shown)[0]) != out["name"] {
		t.Fatalf("show: %d %v", code, *shown)
	}
}

func TestNotePDFFailsCleanly(t *testing.T) {
	dir, _, _ := fakePDFWindow(t, errors.New("the PDF took too long"))
	w := as(localPeer, (&Server{}).appPDF, "POST", "/api/app/pdf", `{"title":"Notes"}`, nil)
	if w.Code != 500 || !strings.Contains(w.Body.String(), "Couldn’t save the PDF: the PDF took too long") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatalf("left behind: %v", files)
	}
	// no window here: the page prints itself
	printWindowPDF = func(string) error { return platform.ErrNoWindowPDF }
	w = as(localPeer, (&Server{}).appPDF, "POST", "/api/app/pdf", `{"title":"Notes"}`, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"native":false`) {
		t.Fatalf("no window: %d %s", w.Code, w.Body)
	}
	// not a PDF
	printWindowPDF = func(p string) error { return os.WriteFile(p, []byte("<html>"), 0o600) }
	if w = as(localPeer, (&Server{}).appPDF, "POST", "/api/app/pdf", `{"title":"Notes"}`, nil); w.Code != 500 {
		t.Fatalf("not a PDF: %d", w.Code)
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatalf("left behind: %v", files)
	}
}

func TestNotePDFRouteIsLocal(t *testing.T) {
	fakePDFWindow(t, nil)
	e := newEnv(t, nil)
	if w := e.req("POST", "/api/app/pdf", "100.64.1.2:5000", "", `{"title":"x"}`); w.Code != 401 && w.Code != 403 {
		t.Fatalf("from another device: %d", w.Code)
	}
}

func TestPdfName(t *testing.T) {
	for in, want := range map[string]string{
		"Pricing review":           "Pricing review.pdf",
		"Q1/Q2 plan":               "Q1-Q2 plan.pdf",
		`a\b`:                      "a-b.pdf",
		"Time: 10:30":              "Time - 10-30.pdf",
		"  ":                       "Note.pdf",
		"report.pdf":               "report.pdf",
		"Meetings/Notes.md":        "Meetings-Notes.pdf",
		"con":                      "_con.pdf",
		"what? <now> \"quoted\" |": "what now quoted.pdf",
		strings.Repeat("é", 200):   strings.Repeat("é", 60) + ".pdf",
	} {
		if got := pdfName(in); got != want {
			t.Errorf("pdfName(%q) = %q, want %q", in, got, want)
		}
	}
}
