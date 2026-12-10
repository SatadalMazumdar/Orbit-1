// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"orbit/internal/claudecode"
	"orbit/internal/platform"
	"orbit/internal/vault"
)

// Notes after a recorded meeting (PROTOCOL 49.9). When a recorded meeting ends with at least notesMinSpeech of
// speech and asking Claude is on, Claude Code (the same rules as for questions: Windows, read-only tools, the text on
// stdin, nothing that skips asking) gets the owner's own instructions, a fixed instruction, the whole transcript with
// times and the list of screenshots it may look at, and answers with the notes in Markdown. Orbit writes them
// (Claude writes nothing) beside the meeting's folder, renamed "<date> — <title>", as a row of the Meetings database
// (voice_rows.go), with only the meeting's own screenshots shown in them and links to the transcript, the audio and
// the screenshots, and the island says so with a button that opens them. When the meeting's folder can't be given to
// Claude Code where it runs (a drive WSL doesn't mount), Claude reads a copy in Orbit's data folder instead
// (voice_notes_copy.go). Notes that failed can be written later: Write notes on the card, or in Settings
// (voice_notes_again.go).

const (
	notesCardID    = "voice-notes"
	notesCardOn    = time.Minute
	notesMinSpeech = time.Minute
)

// notesWait is how long Claude may take for the notes (a variable for tests).
var notesWait = 5 * time.Minute

// recOpenPath opens a file with its app (notes saved outside the vault; a variable for tests).
var recOpenPath = platform.OpenPath

// notesPrompt is appended to Claude Code's system prompt for the notes (instead of claudecode.Prompt, which is for
// short spoken answers).
const notesPrompt = `You write the notes of a meeting from its transcript, for the user's own notes. ` +
	`Reply with the notes in plain Markdown and nothing else: no preamble, no closing remarks. ` +
	`Don't create files, documents or artifacts: your reply is saved as the note.` + "\n"

// notesAsk is the instruction that goes before the transcript.
const notesAsk = `Write the notes of a meeting I was in, from its transcript below. The transcript was written down by a ` +
	`speech model on my PC as people spoke, so it may contain mishearings: "Me" is me, "Them" is everyone else, and ` +
	`each line starts with its time since the recording began. Screenshots of the meeting window taken during it are ` +
	`listed after the transcript with their times, file names and full paths: before you write, look at them with ` +
	`your Read tool (all of them when there are up to 20, else the ones from when something was being shown), so ` +
	`the notes can say what was on the screen. Use only what was said or shown: never invent names, numbers, dates or ` +
	`decisions, and where a word is unclear, say so. Line 1 is "# " and a short title for the meeting. Line 2 is ` +
	`"With: " and the people or companies in the meeting other than me, separated by commas, only names that were ` +
	`said or shown ("With: unknown" when there are none). Then a short summary paragraph of two or three sentences. ` +
	`Then "## Discussion": what was discussed, topic by topic in the order it came up, each topic a "### " heading ` +
	`and a few sentences or points. Then the sections "## Decisions", "## Action items" (who, what, and when if it ` +
	`was said) and "## Open questions"; write "None." in a section with nothing in it.`

// notesShotsAsk follows the list of screenshots: each picture goes beside the words it explains, so the notes read
// with the slide in view, never several in one block (Claude, left to it, puts them all after the summary).
const notesShotsAsk = `Where a screenshot shows what the notes are talking about at that point (a slide, a shared ` +
	`document, a diagram, a screen being shown), put it in "## Discussion" right after the sentence or point it ` +
	`explains, on a line of its own as ![what it shows](0007.jpg): its file name, and a few words, from what you saw ` +
	`in it, that say what is on it. Each picture goes with its own topic, so a reader sees it next to the words ` +
	`about it: never two pictures in a row, never in the summary, never the same one twice, never one that only ` +
	`shows faces. Only the ones that add something.`

// recNotes writes the notes of a finished recording, or says on the island why there are none.
func (v *voiceState) recNotes(d recDone) {
	switch {
	case d.spoken() < notesMinSpeech:
		v.notesCard(d.file(recTranscript), "Meeting saved", "Recording and transcript saved; no notes: under a minute of speech")
		return
	case !v.claudeOn():
		v.notesCard(d.file(recTranscript), "Meeting saved", "Recording and transcript saved. Turn on “Ask Claude” for notes")
		return
	}
	v.notesRun(d)
}

// notesRun writes the notes of the recording d (when it ended, or Write notes): Claude's notes placed as a row of
// the Meetings database, or the card says why there are none, with Write notes to try again. One run per meeting at
// a time.
func (v *voiceState) notesRun(d recDone) {
	runs := &v.meet.runs
	if !runs.begin(d.dir) {
		return // being written already
	}
	t0 := time.Now()
	v.meet.catch.claude.take() // at most notesAtOnce at once, in order (voice_catch_side.go)
	text, at, err := v.notesWrite(d)
	v.meet.catch.claude.give()
	var n notesParts
	var f recFile
	if err == nil {
		d.shotsAt = at
		n = notesSplit(text)
		f, err = v.recPlaceNotes(&d, n)
	}
	if err != nil {
		why := recErr(err).Error()
		runs.end(d.dir, why)
		logf("voice: the meeting's notes: %v", recErr(err))
		v.notesFailCard(d, why)
		return
	}
	runs.end(d.dir, "")
	logf("voice: the meeting's notes written in %s", time.Since(t0).Round(time.Second))
	v.notesCard(f, "Meeting notes saved", nonEmpty(n.title, d.title()))
}

// notesWrite asks Claude Code for the notes, in a conversation of their own, and says where the screenshots it was
// given are (the meeting's folder, or its copy, as Orbit and as Claude Code see it).
func (v *voiceState) notesWrite(d recDone) (string, []string, error) {
	o, err := v.claudeOptionsFor(v.s.cfg.Get().Voice.MeetModel()) // meetings' own model (PROTOCOL 49.20)
	if err != nil {
		return "", nil, err
	}
	o.Prompt = filepath.Join(claudeDir(), "notes-prompt.txt")
	o.NoWeb = true // the transcript holds other people's words: no web, so they can't have Claude send files out
	if err := promptWrite(o.Prompt, notesPrompt); err != nil { // other notes may be written at the same time
		return "", nil, err
	}
	at := d.dir // where Claude reads the screenshots
	if !inDirs(d.dir, append([]string{o.Dir}, o.AddDirs...)) {
		with := o
		with.AddDirs = append(slices.Clone(o.AddDirs), d.dir) // the screenshots
		if _, err := claudecode.Args(with); err != nil {
			// The folder can't be given to Claude Code where it runs (a drive WSL doesn't mount): a copy it can
			// reach, in Orbit's data folder, gone when the notes are done.
			cp, drop, cerr := notesCopy(d)
			if cerr != nil {
				logf("voice: couldn't copy the meeting for its notes: %v", recErr(cerr))
				return "", nil, errors.New("couldn't start Claude Code: " + err.Error())
			}
			defer drop()
			with.AddDirs[len(with.AddDirs)-1] = cp
			if _, cerr := claudecode.Args(with); cerr != nil {
				return "", nil, errors.New("couldn't start Claude Code: " + err.Error())
			}
			logf("voice: the meeting's folder isn't reachable from where Claude Code runs: its notes are written from a copy in Orbit's data folder")
			at = cp
		}
		o = with
	}
	seen := []string{at}
	if p, err := o.Path(at); err == nil && p != at {
		seen = append(seen, p)
	}
	conv, err := claudeStart(o)
	if err != nil {
		return "", nil, errors.New("couldn't start Claude Code: " + err.Error())
	}
	defer conv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), notesWait)
	defer cancel()
	var text strings.Builder
	res, err := claudeCount{conv, useNotes}.Ask(ctx, v.notesQuestion(d, o, at), func(l claudecode.Line) {
		switch l.Kind {
		case claudecode.Message: // what came before a tool was a preamble
			text.Reset()
		case claudecode.Text:
			text.WriteString(l.Text)
		}
	})
	switch {
	case err != nil:
		return "", nil, err
	case res.IsError:
		return "", nil, errors.New("Claude: " + nonEmpty(strings.TrimSpace(res.Text), "something went wrong"))
	}
	out := strings.TrimSpace(nonEmpty(res.Text, text.String()))
	if out == "" {
		return "", nil, errors.New("Claude had no notes")
	}
	return out, seen, nil
}

// notesQuestion is what goes to Claude on stdin: the owner's instructions, the instruction, the transcript and the
// screenshots, each with its full path as Claude Code started with o sees it (in the folder at).
func (v *voiceState) notesQuestion(d recDone, o claudecode.Options, at string) string {
	var b strings.Builder
	if in := strings.TrimSpace(v.s.cfg.Get().Voice.Meeting.Instructions); in != "" {
		b.WriteString(meetMine + "\n" + in + "\n\n")
	}
	b.WriteString(notesAsk + "\n\nThe meeting: " + d.title() + ".\n\nTranscript:\n\n" + d.transcript())
	if len(d.shots) > 0 {
		b.WriteString("\nScreenshots (time, file name, full path):\n\n")
		for _, s := range d.shots {
			p := filepath.Join(at, filepath.FromSlash(s.name))
			if lp, err := o.Path(p); err == nil {
				p = lp
			}
			fmt.Fprintf(&b, "[%s] %s %s\n", d.stamp(s.at), path.Base(s.name), p)
		}
		b.WriteString("\n" + notesShotsAsk + "\n")
	}
	return b.String()
}

// notesFile is the meeting's notes: the properties of a row of the Meetings database, Claude's notes with only the
// meeting's own screenshots in them, then links to what was recorded. shotsAt are the folder the screenshots' paths
// given to Claude were in, as Orbit and as Claude Code see it; prefix is the meeting's folder as a link from where the note is
// ("2026-12-09%20—%20Pricing%20review/"; "" for notes.md in it).
func notesFile(d recDone, n notesParts, shotsAt []string, prefix string) string {
	props := map[string]any{"meeting": d.at.Format("2006-01-02T15:04"), "tags": []any{"meeting", "meeting-notes"},
		"date": d.begin().Format("2006-01-02T15:04")}
	if len(n.with) > 0 {
		props["with"] = n.with
	}
	if n.summary != "" {
		props["summary"] = n.summary
	}
	var b strings.Builder
	b.WriteString(vault.SetProps("", props))
	if n.title == "" {
		b.WriteString("\n# " + d.title() + "\n")
	}
	b.WriteString("\n" + notesImages(n.body, d.shots, shotsAt, prefix) + "\n\n## Recording\n\n- [Transcript](" + prefix + recTranscript + ")\n")
	for _, f := range []struct{ name, label string }{{recMeFile, "My microphone"}, {recThemFile, "The PC's sound"}} {
		if _, err := os.Stat(filepath.Join(d.dir, f.name)); err == nil {
			b.WriteString("- [" + f.label + "](" + prefix + f.name + ")\n")
		}
	}
	if len(d.shots) > 0 {
		fmt.Fprintf(&b, "- Screenshots (%d, in %s/):", len(d.shots), recShotsDir)
		for _, s := range d.shots {
			b.WriteString(" [" + d.stamp(s.at) + "](" + prefix + linkPath(strings.Split(s.name, "/")...) + ")")
		}
		b.WriteString("\n")
	} else if d.shotsWhy != "" {
		b.WriteString("- No screenshots: " + d.shotsWhy + "\n")
	}
	if d.why != "" {
		b.WriteString("\nRecording stopped early: " + d.why + "\n")
	}
	return b.String()
}

// notesCard says the meeting is saved, with a button that opens f (its notes, else its transcript): in Orbit Notes
// when it's in the vault, else with its app.
func (v *voiceState) notesCard(f recFile, title, text string) {
	v.s.ShowCard(platform.IslandCard{ID: notesCardID, Kind: "info", Icon: "check", Title: title, Text: text,
		Until: time.Now().Add(notesCardOn), Buttons: []platform.IslandButton{{ID: "open", Label: "Open", Primary: true}}},
		func(b string) {
			if b == "open" && !v.s.opt.Demo {
				v.notesOpen(f)
			}
		})
}

// notesOpen opens f: in Orbit Notes when it's in the vault, else with its app.
func (v *voiceState) notesOpen(f recFile) {
	if f.note != "" {
		v.s.want("note:" + f.note)
		if v.s.opt.OnShow != nil {
			v.s.opt.OnShow()
		}
		return
	}
	if err := recOpenPath(f.disk); err != nil {
		logf("voice: couldn't open the meeting's notes: %v", recErr(err))
	}
}

// inDirs reports whether dir is one of dirs or inside one.
func inDirs(dir string, dirs []string) bool {
	for _, d := range dirs {
		if rel, err := filepath.Rel(d, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
