// SPDX-License-Identifier: GPL-3.0-or-later

package vault

// Checklists (docs/NOTES.md 8): a short-lived list of steps, usually made by an AI agent, that the user follows and
// ticks in a full-page view on the PC and on Android. It is an ordinary note, so sync, Obsidian and the note tools
// keep working:
//
//	---
//	type: checklist
//	made: 2026-12-12T13:40:00Z   (RFC 3339 UTC)
//	by: Claude Code              (the agent's name, or "You")
//	keep: 7                      (days kept after made; 0 = until deleted)
//	---
//	An optional intro.
//
//	- [ ] First step
//	  A line indented under a step is that step's note.
//	- [x] Second step
//
// A note is a checklist when its front matter says type: checklist, wherever it lies. Once made + keep days has
// passed it is expired: never shown, and removed (to the vault's .trash) by SweepChecklists on any device.
//
// How it reads (the same on the PC's Go and TypeScript and on Android; the cases all three must agree on are in
// web/ui/src/lib/shared/checklist-cases.json):
//   - A step is a task line with no indent: -, * or +, a space, then [ ], [x] or [X]. Lines inside a fenced code
//     block (``` or ~~~) are never steps.
//   - A step's note: the lines after it indented by two spaces (or a tab) or more, an indented task line too, up to
//     a line that is neither indented nor blank; blank lines don't end it. It loses its common indent and the blank
//     lines at its start and end.
//   - Anything else is text, shown in its place. The intro is the text before the first step, without a leading
//     "# heading" (the title shows already).
//   - keep: a whole number of days, 0 = until deleted; missing or anything else = kept until deleted too.
//   - made: RFC 3339; a bare date or a time without a zone is UTC. Missing or unreadable = never expires.
//   - Expired when now ≥ made + keep days (keep > 0).

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	ChecklistType     = "checklist"
	ChecklistDir      = "Checklists"
	ChecklistMaxSteps = 50
	ChecklistMaxKeep  = 30 // days an agent may ask for
	ChecklistKeepDays = 7  // the default of the "Keep checklists for" setting (a note without keep is kept until deleted)
)

// ChecklistStep is one step of a new checklist.
type ChecklistStep struct {
	Text string
	Note string // optional, shown under the step
}

// NewChecklist is what a new checklist note is made of.
type NewChecklist struct {
	Title string
	Intro string
	Steps []ChecklistStep
	By    string    // who made it: an agent's name, or "You"
	Made  time.Time // when
	Keep  int       // days; 0 = until deleted
}

// ChecklistInfo is what a list shows of a checklist (Entry.Checklist).
type ChecklistInfo struct {
	Made    int64  `json:"made,omitempty"` // unix ms; 0 = unknown
	By      string `json:"by,omitempty"`
	Keep    int    `json:"keep"`              // days; 0 = until deleted
	Expires int64  `json:"expires,omitempty"` // unix ms; 0 = never
	Done    int    `json:"done"`
	Steps   int    `json:"steps"`
}

// Checklist is a checklist note as read: its front matter and its steps.
type Checklist struct {
	ChecklistInfo
	Intro string
	Items []ChecklistItem // the steps, in order
}

// ChecklistItem is one step as read; Line is its line in the note's content (0-based).
type ChecklistItem struct {
	Text string
	Done bool
	Note string
	Line int
}

var (
	stepRe      = regexp.MustCompile(`^[-*+][ \t]+\[([ xX])\](?:[ \t]+(.*))?$`)
	fenceRe     = regexp.MustCompile("^[ \t]*(`{3,}|~{3,})")
	introHeadRe = regexp.MustCompile(`^#[ \t]+[^\n]*(\n|$)`)
	errSteps    = fmt.Errorf("a checklist has 1 to %d steps", ChecklistMaxSteps)
)

// ChecklistContent renders a new checklist note. Step texts and notes are made single-line where needed: a step is
// one line, its note one or more indented lines.
func ChecklistContent(c NewChecklist) (string, error) {
	steps := make([]ChecklistStep, 0, len(c.Steps))
	for _, s := range c.Steps {
		if t := oneLine(s.Text); t != "" {
			steps = append(steps, ChecklistStep{Text: t, Note: s.Note})
		}
	}
	if len(steps) == 0 || len(steps) > ChecklistMaxSteps {
		return "", errSteps
	}
	var fm frontMatter
	fm.set("type", ChecklistType)
	fm.set("made", c.Made.UTC().Format(time.RFC3339))
	fm.set("by", oneLine(c.By))
	fm.set("keep", float64(max(c.Keep, 0)))
	var b strings.Builder
	b.WriteString(fm.render())
	if intro := strings.TrimSpace(strings.ReplaceAll(c.Intro, "\r", "")); intro != "" {
		b.WriteString(intro)
		b.WriteString("\n\n")
	}
	for _, s := range steps {
		b.WriteString("- [ ] ")
		b.WriteString(s.Text)
		b.WriteByte('\n')
		for _, l := range strings.Split(strings.ReplaceAll(s.Note, "\r", ""), "\n") {
			if l = strings.TrimSpace(l); l == "" {
				continue
			}
			b.WriteString("  ") // indented: the step's note, a task line too
			b.WriteString(l)
			b.WriteByte('\n')
		}
	}
	return b.String(), nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// ParseChecklist reads a note's content; ok = it is a checklist (type: checklist).
func ParseChecklist(content string) (c Checklist, ok bool) {
	lines, body := splitFrontMatter(content)
	if lines == nil {
		return Checklist{}, false
	}
	fm := parseFrontMatter(lines)
	if !isChecklist(&fm) {
		return Checklist{}, false
	}
	c.ChecklistInfo = checklistMeta(&fm)
	var intro string
	c.Items, intro = scanChecklist(body, len(lines)+2) // the body's first line: after "---", the block and "---"
	c.Intro = strings.TrimSpace(introHeadRe.ReplaceAllString(intro, ""))
	c.Steps = len(c.Items)
	for _, it := range c.Items {
		if it.Done {
			c.Done++
		}
	}
	return c, true
}

// scanChecklist reads a checklist's body: its steps (Line counts from first) and the intro, trimmed, line ends as
// "\n". The rules are at the top of this file.
func scanChecklist(body string, first int) (items []ChecklistItem, intro string) {
	var pre []string
	var note []string // the note going on: the last step's
	inNote := false
	fence := "" // the fence a code block opened with ("" = none)
	end := func() {
		if len(items) > 0 && inNote {
			items[len(items)-1].Note = noteText(note)
		}
		note, inNote = nil, false
	}
	for i, l := range strings.Split(body, "\n") {
		l = strings.TrimSuffix(l, "\r")
		blank := strings.TrimSpace(l) == ""
		indented := strings.HasPrefix(l, "  ") || strings.HasPrefix(l, "\t")
		if inNote && !blank && !indented {
			end()
		}
		if fence == "" {
			if m := stepRe.FindStringSubmatch(l); m != nil {
				end()
				items = append(items, ChecklistItem{Text: strings.TrimSpace(m[2]), Done: m[1] != " ", Line: first + i})
				inNote = true
				continue
			}
		}
		if f := fenceRe.FindStringSubmatch(l); f != nil {
			switch {
			case fence == "":
				fence = f[1]
			case f[1][0] == fence[0] && len(f[1]) >= len(fence) && strings.TrimSpace(l) == f[1]: // closes it
				fence = ""
			}
		}
		switch {
		case inNote:
			note = append(note, l)
		case len(items) == 0:
			pre = append(pre, l)
		}
	}
	end()
	return items, strings.TrimSpace(strings.Join(pre, "\n"))
}

// noteText is a step's note: its lines without their common indent (a tab counts as two spaces) and without the
// blank lines at its start and end.
func noteText(lines []string) string {
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	width := func(l string) int {
		w := 0
		for _, r := range l {
			switch r {
			case ' ':
				w++
			case '\t':
				w += 2
			default:
				return w
			}
		}
		return w
	}
	common := -1
	for _, l := range lines {
		if strings.TrimSpace(l) != "" && (common < 0 || width(l) < common) {
			common = width(l)
		}
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		rest := strings.TrimLeft(l, " \t")
		out[i] = strings.Repeat(" ", width(l)-common) + rest
	}
	return strings.Join(out, "\n")
}

func isChecklist(fm *frontMatter) bool {
	t, _ := fm.get("type")
	s, _ := t.(string)
	return strings.EqualFold(strings.TrimSpace(s), ChecklistType)
}

// checklistMeta reads made, by and keep. A made that can't be read never expires (nothing is removed by mistake).
func checklistMeta(fm *frontMatter) ChecklistInfo {
	var ci ChecklistInfo
	if v, _ := fm.get("by"); v != nil {
		ci.By = oneLine(fmt.Sprint(v))
	}
	keep := 0 // missing, or something that isn't a whole number of 0 or more: kept until deleted
	switch v, _ := fm.get("keep"); x := v.(type) {
	case float64:
		if x >= 0 && x == float64(int(x)) {
			keep = int(x)
		}
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(x)); err == nil && n >= 0 {
			keep = n
		}
	}
	ci.Keep = keep
	if v, _ := fm.get("made"); v != nil {
		if t, ok := parseMade(fmt.Sprint(v)); ok {
			ci.Made = t.UnixMilli()
			if keep > 0 {
				ci.Expires = t.Add(time.Duration(keep) * 24 * time.Hour).UnixMilli()
			}
		}
	}
	return ci
}

func parseMade(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.Parse(f, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// Expired reports whether the checklist is past made + keep days at now.
func (ci ChecklistInfo) Expired(now time.Time) bool {
	return ci.Expires > 0 && now.UnixMilli() >= ci.Expires
}

// ChecklistExpired: content is a checklist and it has expired at now.
func ChecklistExpired(content string, now time.Time) bool {
	c, ok := ParseChecklist(content)
	return ok && c.Expired(now)
}

// docChecklist is the list's view of a parsed note; nil when it isn't a checklist.
func docChecklist(d *doc) *ChecklistInfo {
	if d == nil || !isChecklist(&d.fm) {
		return nil
	}
	ci := checklistMeta(&d.fm)
	items, _ := scanChecklist(d.body, 0)
	for _, it := range items {
		ci.Steps++
		if it.Done {
			ci.Done++
		}
	}
	return &ci
}

// WriteChecklist saves a new checklist as Checklists/<title>.md (" 2", " 3"… when the name is taken).
func (v *Vault) WriteChecklist(c NewChecklist) (Note, error) {
	content, err := ChecklistContent(c)
	if err != nil {
		return Note{}, err
	}
	name := SafeName(c.Title)
	for range 5 {
		p, err := v.FreeName(ChecklistDir + "/" + name + ".md")
		if err != nil {
			return Note{}, err
		}
		n, err := v.Write(p, content, IfNew)
		if errors.Is(err, ErrExists) {
			continue // taken meanwhile
		}
		return n, err
	}
	return Note{}, ErrExists
}

// SweepChecklists moves every expired checklist to the trash and returns their paths. A note that changed since
// it was looked at (its keep made longer elsewhere) is left for the next sweep.
func (v *Vault) SweepChecklists(now time.Time) []string {
	type cand struct{ path, hash string }
	v.mu.Lock()
	v.refresh()
	var cs []cand
	for _, it := range v.items {
		if it.dir || it.doc == nil {
			continue
		}
		if ci := it.doc.check; ci != nil && ci.Expired(now) {
			cs = append(cs, cand{it.path, v.hashOf(it)})
		}
	}
	var gone []string
	for _, c := range cs {
		if err := v.deleteLocked(c.path, c.hash, ByUser); err == nil {
			gone = append(gone, c.path)
		}
	}
	v.mu.Unlock()
	for _, p := range gone {
		v.wrote(p)
	}
	return gone
}
