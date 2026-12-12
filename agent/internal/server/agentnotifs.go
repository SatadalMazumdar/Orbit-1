// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"orbit/internal/config"
	"orbit/internal/model"
)

// AI agents read the phone's notifications (docs/PROTOCOL.md 40, "Reading phone notifications"): Orbit's MCP on
// this PC asks what arrived lately ("did Priya message me?"). Only while the user turned on Settings → AI agents → "Let AI agents read phone
// notifications" (config agents.readNotifications, off by default) and Phone notifications is on. What it gets is
// cleaned here, before it leaves Orbit: app, sender or chat name, text and time; one-time codes, phone numbers and
// other long numbers, e-mail addresses and the rest of a link after its host are taken out; no ids, keys, actions or
// packages. An agent machine (PROTOCOL 46) never gets them, and privacy mode answers an empty list.
//
//	GET /api/x/v1/notifications?limit=20&since=<RFC 3339>&app=whatsapp
//	→ {"notifications": [{app, title, text, time, device}], "private": false}   newest first

const (
	agentNotifsDefault = 20
	agentNotifsMax     = 50
	agentNotifTitle    = 120 // runes of a cleaned title
	agentNotifText     = 500 // runes of a cleaned text
	linkRateNotifs     = 20  // reads a minute
	otpHidden          = "[one-time code hidden]"
	numHidden          = "[number]"
	mailHidden         = "[email]"
)

// agentNotif is a phone notification as an AI agent sees it.
type agentNotif struct {
	App    string    `json:"app"`
	Title  string    `json:"title"`
	Text   string    `json:"text"`
	Time   time.Time `json:"time"`
	Device string    `json:"device"`
}

func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		// linkAuth: the token, AI agents on, and Phone notifications on (features.go: the path is the feature's)
		s.mux.Handle("GET /api/x/v1/notifications", s.linkAuth(s.linkNotifications))
	})
}

func (s *Server) linkNotifications(w http.ResponseWriter, r *http.Request) {
	if _, remote := r.Context().Value(remoteAgentKey{}).(config.RemoteAgent); remote {
		writeErr(w, http.StatusForbidden, "phone notifications are read on this PC only")
		return
	}
	if !s.cfg.Get().Agents.ReadNotifications {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "the user hasn't let AI agents read phone notifications",
			"setting": "agents.readNotifications"})
		return
	}
	q := r.URL.Query()
	limit := agentNotifsDefault
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > agentNotifsMax {
			writeErr(w, http.StatusBadRequest, "limit is 1 to 50")
			return
		}
		limit = n
	}
	var since time.Time
	if v := q.Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "since is a time like 2026-12-12T09:00:00Z")
			return
		}
		since = t
	}
	app := strings.TrimSpace(q.Get("app"))
	if utf8.RuneCountInString(app) > 100 {
		writeErr(w, http.StatusBadRequest, "app is at most 100 characters")
		return
	}
	if !s.linkRate(w, r, "notifications", linkRateNotifs) {
		return
	}
	if s.privacyOn() { // the screen may be shared: nothing about the phone goes anywhere
		writeJSON(w, http.StatusOK, map[string]any{"notifications": []agentNotif{}, "private": true})
		return
	}
	s.feedMu.Lock()
	feed := slices.Clone(s.feed)
	s.feedMu.Unlock()
	out := agentNotifs(feed, since, app, limit)
	logf("agents: %s read %d phone notification(s)", s.callerOf(r).name, len(out))
	writeJSON(w, http.StatusOK, map[string]any{"notifications": out, "private": false})
}

// agentNotifs is what an agent gets of the feed (newest first): the phone's notifications only (not the agents' own,
// from "x:…"), newer than since (zero: any), of app (a part of the app's name or package, case ignored; "": any),
// at most limit, each cleaned.
func agentNotifs(feed []model.FeedItem, since time.Time, app string, limit int) []agentNotif {
	app = strings.ToLower(app)
	out := []agentNotif{}
	for _, it := range feed {
		if len(out) >= limit {
			break
		}
		if strings.HasPrefix(it.From, "x:") || !since.IsZero() && !it.Time.After(since) {
			continue
		}
		if app != "" && !strings.Contains(strings.ToLower(it.App), app) && !strings.Contains(strings.ToLower(it.Pkg), app) {
			continue
		}
		out = append(out, cleanNotif(it))
	}
	return out
}

// cleanNotif is a phone notification with what an AI agent mustn't see taken out: a notification with a one-time
// code keeps its app and sender, and its text says the code was hidden; every title and text goes through
// scrubText. Ids, keys, the package, actions and reply hints are left out.
func cleanNotif(it model.FeedItem) agentNotif {
	text := clip(strings.TrimSpace(scrubText(it.Text)), agentNotifText)
	if otpCode(it.Title+"\n"+it.Text) != "" {
		text = otpHidden
	}
	return agentNotif{App: clip(strings.TrimSpace(scrubText(it.App)), 60), Title: clip(strings.TrimSpace(scrubText(it.Title)), agentNotifTitle),
		Text: text, Time: it.Time.UTC(), Device: nonEmpty(it.FromName, "phone")}
}

// linkOrMail finds e-mail addresses (group 1) and links (group 2): with a scheme, starting with www., or a bare
// domain followed by a path ("amzn.in/d/…").
var linkOrMail = regexp.MustCompile(`(?i)([a-z0-9._%+\-]+@[a-z0-9\-]+(?:\.[a-z0-9\-]+)*\.[a-z]{2,})|` +
	`(\b(?:https?://|www\.)[^\s<>"'` + "`" + `]+|\b[a-z0-9\-]+(?:\.[a-z0-9\-]+)*\.[a-z]{2,}/[^\s<>"'` + "`" + `]*)`)

// scrubText takes out of a notification's text what an AI agent mustn't read:
//   - an e-mail address becomes "[email]";
//   - a link keeps its scheme and host: "https://bank.example/…" (no path, query, user or port);
//   - a number with 4 or more digits becomes "[number]": a phone number ("+91 98765 43210", "(022) 2345-6789"),
//     a card, account, order or tracking number, a code, an amount of 1,000 or more. Digits may be grouped by spaces,
//     dashes, dots, commas, slashes and brackets; a word that mixes letters and digits ("1Z999AA10123456784") counts as
//     one number. What stays readable: numbers of up to 3 digits ("2 new messages", "₹450"), times ("10:30",
//     "10.30", "14h30", "10:00-14:00"), short groups ("3-2", "10-20", "v2.14.0"), dates ("12/12/2026", "2026-12-12",
//     "12.12.26") and a year after a month ("12 Dec 2026", "December 2026").
func scrubText(s string) string {
	var b strings.Builder
	at := 0
	for _, m := range linkOrMail.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(scrubNumbers(s[at:m[0]]))
		if m[2] >= 0 {
			b.WriteString(mailHidden)
		} else {
			b.WriteString(linkHost(s[m[0]:m[1]]))
		}
		at = m[1]
	}
	b.WriteString(scrubNumbers(s[at:]))
	return b.String()
}

// linkHost is a link cut to its scheme and host: "https://bank.example/…" ("…" when there was more after the host).
func linkHost(u string) string {
	tail := ""
	for u != "" && strings.ContainsRune(`.,;:!?)]}'"`, rune(u[len(u)-1])) { // the sentence's, not the link's
		tail = u[len(u)-1:] + tail
		u = u[:len(u)-1]
	}
	scheme, rest := "", u
	if i := strings.Index(rest, "://"); i >= 0 {
		scheme, rest = strings.ToLower(rest[:i+3]), rest[i+3:]
	}
	host, more := rest, false
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		host, more = rest[:i], strings.Trim(rest[i:], "/") != ""
	}
	if i := strings.LastIndex(host, "@"); i >= 0 { // user:password@
		host = host[i+1:]
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(host)
	if host == "" {
		return "[link]" + tail
	}
	if more {
		return scheme + host + "/…" + tail
	}
	return scheme + host + tail
}

// numDate: a date written in digits (day, month and year in either order).
var numDate = regexp.MustCompile(`^(?:\d{1,2}([./-])\d{1,2}([./-])(?:\d{2}|\d{4})|\d{4}([./-])\d{1,2}([./-])\d{1,2})$`)

// monthBefore: text ending in a month's name (and a day): a year after it stays ("12 Dec 2026", "Dec 12, 2026").
var monthBefore = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:jan|january|feb|february|mar|march|apr|april|may|jun|june|jul|july|aug|august|sep|sept|september|oct|october|nov|november|dec|december|` +
	`januar|februar|märz|juni|juli|oktober|dezember|janv|janvier|févr|février|mars|avr|avril|mai|juin|juil|juillet|août|déc|décembre|` +
	`ene|enero|febrero|marzo|abr|abril|mayo|junio|julio|ago|agosto|septiembre|octubre|noviembre|dic|diciembre|` +
	`gen|gennaio|febbraio|aprile|maggio|giugno|luglio|ott|ottobre|novembre|dicembre)\.?,?\s+(?:\d{1,2}(?:st|nd|rd|th|\.)?,?\s+)?$`)

const numSeps = " -.,/()"

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// numJoin: sep may stand between two digits of one number: spaces, a dash (with spaces around it or not) and
// brackets ("98765 43210", "415-555", "(022) 2345", "+44 (0)20"), or a dot, a comma or a slash alone ("1,250",
// "12.12.2026", "030/1234"). "1, 2" and "10. 20" are two numbers.
func numJoin(sep string) bool {
	if len(sep) == 0 || len(sep) > 3 || strings.Count(sep, "(") > 1 || strings.Count(sep, ")") > 1 {
		return false
	}
	core := strings.NewReplacer("(", "", ")", "").Replace(sep)
	switch strings.TrimSpace(core) {
	case "", "-":
		return true
	case ".", ",", "/":
		return len(core) == 1
	}
	return false
}

// scrubNumbers replaces the numbers in s that scrubText hides with "[number]".
func scrubNumbers(s string) string {
	var b strings.Builder
	done, p := 0, 0
	for p < len(s) {
		if !isDigit(s[p]) {
			p++
			continue
		}
		a, e := p, p+1
		for {
			for e < len(s) && isDigit(s[e]) {
				e++
			}
			j := e
			for j < len(s) && j-e < 3 && strings.IndexByte(numSeps, s[j]) >= 0 {
				j++
			}
			if j > e && j < len(s) && isDigit(s[j]) && numJoin(s[e:j]) {
				e = j
				continue
			}
			break
		}
		// an opening bracket and a "+" just before it, and the bracket that closes one opened inside
		if a > done && s[a-1] == '(' {
			a--
		}
		if a > done && s[a-1] == '+' {
			a--
		}
		if e < len(s) && s[e] == ')' && strings.Count(s[a:e], "(") > strings.Count(s[a:e], ")") {
			e++
		}
		// glued to letters ("1Z999AA1012", "14h30", "1080p"): the whole word is the number
		glued := false
		for a > done {
			r, n := utf8.DecodeLastRuneInString(s[:a])
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				break
			}
			a, glued = a-n, true
		}
		for e < len(s) {
			r, n := utf8.DecodeRuneInString(s[e:])
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				break
			}
			e, glued = e+n, true
		}
		run := s[a:e]
		if hideNumber(run, glued, s[:a]) {
			b.WriteString(s[done:a])
			b.WriteString(numHidden)
			done = e
		}
		p = e
	}
	b.WriteString(s[done:])
	return b.String()
}

// hideNumber: run (a number, or a word with digits when glued) is one scrubNumbers hides; before is the text before it.
func hideNumber(run string, glued bool, before string) bool {
	digits, group, longest := 0, 0, 0
	for i := 0; i < len(run); i++ {
		if isDigit(run[i]) {
			digits++
			group++
			longest = max(longest, group)
		} else {
			group = 0
		}
	}
	// short groups only (a score, a range, a time, a version) stay; so do dates and a year after a month
	if digits < 4 || longest < 3 && digits < 6 {
		return false
	}
	if glued {
		return true
	}
	if numDate.MatchString(run) {
		return !validDate(run)
	}
	if len(run) == 4 && digits == 4 && (strings.HasPrefix(run, "19") || strings.HasPrefix(run, "20")) && monthBefore.MatchString(before) {
		return false
	}
	return true
}

// validDate: a numDate whose day and month can be a day and a month.
func validDate(run string) bool {
	f := strings.FieldsFunc(run, func(r rune) bool { return r == '.' || r == '/' || r == '-' })
	if len(f) != 3 {
		return false
	}
	n := make([]int, 3)
	for i, x := range f {
		n[i], _ = strconv.Atoi(x)
	}
	if len(f[0]) == 4 { // year first: month, day
		return n[1] >= 1 && n[1] <= 12 && n[2] >= 1 && n[2] <= 31
	}
	// day and month in either order
	return n[0] >= 1 && n[1] >= 1 && (n[0] <= 31 && n[1] <= 12 || n[0] <= 12 && n[1] <= 31)
}
