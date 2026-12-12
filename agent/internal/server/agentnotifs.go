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
		if strings.HasPrefix(it.From, "x:") || !since.IsZero() && !it.Time.After(since) || secretApp(it.Pkg, it.App) {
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
// code keeps its app and sender, its text says the code was hidden and every word with a digit in its title is
// hidden; every title and text goes through scrubText. Digits of any script are read as ASCII digits first.
// Ids, keys, the package, actions and reply hints are left out.
func cleanNotif(it model.FeedItem) agentNotif {
	title, body := foldText(it.Title), foldText(it.Text)
	text := clip(strings.TrimSpace(scrubText(body)), agentNotifText)
	if agentOtp(title, body) {
		text = otpHidden
		title = hideTitleCodes(title)
	}
	return agentNotif{App: clip(strings.TrimSpace(scrubText(foldText(it.App))), 60), Title: clip(strings.TrimSpace(scrubText(title)), agentNotifTitle),
		Text: text, Time: it.Time.UTC(), Device: nonEmpty(it.FromName, "phone")}
}

// secretApps are apps whose notifications an AI agent never reads, whatever they say: authenticators and password
// managers (their notifications are codes and sign-in prompts), and banking and payment apps (codes, amounts,
// account numbers). secretApp also matches any package or app name with "bank" or "authenticator" in it.
var secretApps = map[string]bool{
	// authenticators
	"com.google.android.apps.authenticator2": true, "com.azure.authenticator": true, "com.authy.authy": true,
	"com.duosecurity.duomobile": true, "com.okta.android.auth": true, "org.fedorahosted.freeotp": true,
	"org.liberty.android.freeotpplus": true, "com.beemdevelopment.aegis": true, "com.yubico.yubioath": true,
	"com.twofasapp": true, "com.lastpass.authenticator": true, "me.jmh.authenticatorpro": true,
	// password managers
	"com.x8bit.bitwarden": true, "com.onepassword.android": true, "com.agilebits.onepassword": true,
	"com.lastpass.lpandroid": true, "com.dashlane": true, "keepass2android.keepass2android": true,
	"keepass2android.keepass2android_nonet": true, "com.kunzisoft.keepass.free": true, "com.kunzisoft.keepass.libre": true,
	"com.callpod.android_apps.keeper": true, "proton.android.pass": true, "com.google.android.gms.auth": true,
	// banking and payments whose package doesn't say "bank"
	"com.sbi.lotusintouch": true, "com.sbi.upi": true, "com.snapwork.hdfc": true, "com.axis.mobile": true,
	"com.phonepe.app": true, "net.one97.paytm": true, "com.google.android.apps.nbu.paisa.user": true,
	"in.org.npci.upiapp": true, "com.paypal.android.p2pmobile": true, "com.revolut.revolut": true,
	"com.transferwise.android": true, "com.venmo": true, "com.squareup.cash": true, "com.monzo.android": true,
	"com.starlingbank.android": true, "com.chase.sig.android": true, "com.wf.wellsfargomobile": true,
	"com.infonow.bofa": true, "com.konylabs.capitalone": true, "com.usaa.mobile.android.usaa": true,
}

// secretApp: notifications of pkg (or of an app called app) are left out of what AI agents read; see secretApps.
func secretApp(pkg, app string) bool {
	pkg, app = strings.ToLower(pkg), strings.ToLower(app)
	if secretApps[pkg] {
		return true
	}
	for _, w := range []string{"bank", "authenticator"} {
		if strings.Contains(pkg, w) || strings.Contains(app, w) {
			return true
		}
	}
	return false
}

// foldText is s with every decimal digit of any script as its ASCII digit ("٤٨٢" "४८२" "４８２" are "482") and the
// full-width forms of ASCII as ASCII ("ＯＴＰ" is "OTP"), so the passes below see codes however they are written.
func foldText(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r < utf8.RuneSelf:
			return r
		case r >= 0xFF01 && r <= 0xFF5E:
			return r - 0xFEE0
		case unicode.IsDigit(r):
			if d := digitValue(r); d >= 0 {
				return '0' + rune(d)
			}
		}
		return r
	}, s)
}

// digitValue is the value of the decimal digit r (-1 if r isn't one). Unicode keeps each script's digits as ten
// code points in a row, zero first (its stability policy for Nd), so a range of Nd starts with a zero.
func digitValue(r rune) int {
	for _, g := range unicode.Nd.R16 {
		if r >= rune(g.Lo) && r <= rune(g.Hi) {
			if g.Stride != 1 {
				return -1
			}
			return int(r-rune(g.Lo)) % 10
		}
	}
	for _, g := range unicode.Nd.R32 {
		if r >= rune(g.Lo) && r <= rune(g.Hi) {
			if g.Stride != 1 {
				return -1
			}
			return int(r-rune(g.Lo)) % 10
		}
	}
	return -1
}

// otpKeywordIntl: the one-time code keywords of scripts that otpKeyword's \b can't mark (Hindi, Arabic, Russian,
// Japanese, Chinese, Korean).
var otpKeywordIntl = regexp.MustCompile(`ओटीपी|कोड|सत्यापन|पिन|पासवर्ड|رمز|كود|تحقق|كلمة السر|كلمة المرور|` +
	`(?i:код|пароль|подтвержд|вход)|認証|コード|確認番号|暗証|ワンタイム|パスワード|ログイン|` +
	`验证码|驗證碼|校验码|校驗碼|动态码|動態碼|密码|密碼|登录|登入|인증|코드|비밀번호|로그인`)

// otpKeywordSignIn: signing in, which agentOtp counts as a code keyword too (otpKeyword is the phone's list).
var otpKeywordSignIn = regexp.MustCompile(`(?i)\b(log ?in|sign ?in|logon)\b`)

// digitWord is a word with a digit in it.
var digitWord = regexp.MustCompile(`[\p{L}\p{N}_]*[0-9][\p{L}\p{N}_]*`)

// ordinal: a day or a time written as one word ("10th", "5pm"), not a code.
var ordinal = regexp.MustCompile(`(?i)^[0-9]{1,2}(st|nd|rd|th|am|pm)$`)

// agentOtp: title or text (folded) has a one-time code keyword anywhere (otpKeyword, otpKeywordIntl,
// otpKeywordSignIn). A code may then be anywhere and in any form (letters only: "RKQVP"; far from the keyword), so the
// whole text is hidden, not only what looks like a code.
func agentOtp(title, text string) bool {
	s := capText(title+"\n"+text, otpMax)
	return otpKeyword.MatchString(s) || otpKeywordIntl.MatchString(s) || otpKeywordSignIn.MatchString(s)
}

// codeKeyword: s has a one-time code keyword (agentOtp's).
func codeKeyword(s string) bool { return agentOtp(s, "") }

// hideTitleCodes hides the words of a title that may be a code, when agentOtp said the notification has one: every
// word with a digit, and when the title itself names a code, words of 4 to 10 capital letters ("RKQVP"; a sender's
// name such as "HDFCBK" stays when only the text names the code).
func hideTitleCodes(title string) string {
	title = digitWord.ReplaceAllString(title, numHidden)
	if !codeKeyword(title) {
		return title
	}
	return capsWord.ReplaceAllStringFunc(title, func(w string) string {
		if n := utf8.RuneCountInString(w); n >= 4 && n <= 10 && !codeKeyword(w) {
			return numHidden
		}
		return w
	})
}

// capsWord is a word of capital letters only.
var capsWord = regexp.MustCompile(`\p{Lu}+`)

// linkOrMail finds e-mail addresses (group 1: letters of any script, a host without a dot too: "bob@localhost") and
// links (group 2): with a scheme (any: "otpauth://…"), starting with www. or otpauth:, or a bare domain followed by a
// path, a query or a fragment ("amzn.in/d/…", "example.com?token=…").
var linkOrMail = regexp.MustCompile(`(?i)([\p{L}\p{N}._%+\-]+@[\p{L}\p{N}\-]+(?:\.[\p{L}\p{N}\-]+)*)|` +
	`(\b(?:[a-z][a-z0-9+.\-]*://|www\.|otpauth:)[^\s<>"'` + "`" + `]+|\b[a-z0-9\-]+(?:\.[a-z0-9\-]+)*\.[a-z]{2,}[/?#][^\s<>"'` + "`" + `]*)`)

// scrubText takes out of a notification's text what an AI agent mustn't read:
//   - an e-mail address becomes "[email]";
//   - a link keeps its scheme and host: "https://bank.example/…" (no path, query, user or port); an otpauth: link
//     (a two-factor secret) becomes "[link]";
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
	if len(u) >= 8 && strings.EqualFold(u[:8], "otpauth:") {
		return "[link]" + tail
	}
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
	digits, group, longest, groups := 0, 0, 0, 0
	for i := 0; i < len(run); i++ {
		if isDigit(run[i]) {
			digits++
			group++
			if group == 1 {
				groups++
			}
			longest = max(longest, group)
		} else {
			group = 0
		}
	}
	// short groups only (a score, a range, a time, a version) stay; so do dates and a year after a month. Three or
	// more groups split by spaces or dashes only ("1 2 3 4 5", "1-2-3-4") are a number spelled out.
	if glued && mixedCode(run) { // "6vt4bxa2", "K4Z9QX": a code even with no keyword near
		return true
	}
	spaced := !strings.ContainsAny(run, ".,/")
	if digits < 4 || longest < 3 && digits < 6 && !(groups >= 3 && spaced) {
		return false
	}
	if glued {
		return true
	}
	if numDate.MatchString(run) {
		// a date with dashes has a 4-digit year: "11-11-11" may as well be a reference number
		return !validDate(run) || strings.Contains(run, "-") && strings.IndexByte(run, '-') < 4 && len(run)-strings.LastIndexByte(run, '-') == 3
	}
	if len(run) == 4 && digits == 4 && (strings.HasPrefix(run, "19") || strings.HasPrefix(run, "20")) && monthBefore.MatchString(before) {
		return false
	}
	return true
}

// mixedCode: w is one word of 5 to 10 letters and digits, both, that isn't a time ("14h30") or an ordinal.
func mixedCode(w string) bool {
	n, digits, letters := 0, 0, 0
	for _, r := range w {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case unicode.IsLetter(r):
			letters++
		default:
			return false
		}
		n++
	}
	return n >= 5 && n <= 10 && digits > 0 && letters > 0 && !hourWord.MatchString(w) && !ordinal.MatchString(w)
}

// hourWord: a time written as one word ("14h30").
var hourWord = regexp.MustCompile(`^[0-9]{1,2}h[0-9]{2}$`)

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
