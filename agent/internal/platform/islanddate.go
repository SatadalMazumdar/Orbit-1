// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"strconv"
	"strings"
	"time"
)

// The island's date (island.showDate, beside the time of island.showTime): short, in the user's own words and order
// ("Mon 8 Dec", "Mon, Dec 8", "Mo., 8. Dez."), from the OS — Windows' long date format and its abbreviated names
// (islanddesign_windows.go), the Mac's NSDateFormatter for the template "EEEdMMM" (islandclock_darwin.go). What
// follows builds and is tested on every OS.

// dateStyle is how the island writes the date: its parts in order and the names it uses.
type dateStyle struct {
	parts  []datePart
	days   [7]string  // abbreviated weekdays, Sunday first (time.Weekday)
	months [12]string // abbreviated months, January first
}

// datePart is a piece of the date: the weekday, the day of the month, the month's name or number, or text.
type datePart struct {
	kind byte // 'E' weekday, 'd' day, 'M' month name, 'N' month number, 0 text
	text string
}

// dateSep goes between the date and the time when both show in one line.
const dateSep = " · "

// islandDate is now's date in style s ("" when s has no parts).
func islandDate(now time.Time, s dateStyle) string {
	now = now.Local()
	var b strings.Builder
	for _, p := range s.parts {
		switch p.kind {
		case 'E':
			b.WriteString(s.days[now.Weekday()])
		case 'd':
			b.WriteString(strconv.Itoa(now.Day()))
		case 'M':
			b.WriteString(s.months[now.Month()-1])
		case 'N':
			b.WriteString(strconv.Itoa(int(now.Month())))
		default:
			b.WriteString(p.text)
		}
	}
	return strings.TrimSpace(b.String())
}

// islandDateTime is what the bar shows with island.showDate: the date, then the time ("Mon 8 Dec · 21:15").
func islandDateTime(now time.Time, c clockStyle, s dateStyle) string {
	d := islandDate(now, s)
	if d == "" {
		return islandClock(now, c)
	}
	return d + dateSep + islandClock(now, c)
}

// dateWidest is the widest date style s can show, by width: its widest weekday and month names and a two-digit day
// and month, so what holds it never changes size with the date.
func dateWidest(s dateStyle, width func(string) int32) string {
	widest := func(names []string) string {
		w, best := int32(-1), ""
		for _, n := range names {
			if nw := width(n); nw > w {
				w, best = nw, n
			}
		}
		return best
	}
	day, month := widest(s.days[:]), widest(s.months[:])
	var b strings.Builder
	for _, p := range s.parts {
		switch p.kind {
		case 'E':
			b.WriteString(day)
		case 'd', 'N':
			b.WriteString("28")
		case 'M':
			b.WriteString(month)
		default:
			b.WriteString(p.text)
		}
	}
	return strings.TrimSpace(b.String())
}

// dateParts turns a date format into the island's short date: the weekday and month abbreviated, the day without a
// leading zero, no year or era (and the text that joined them), and the weekday in front when the format has none.
// f is a Windows date format (icu false: dddd, MMMM, yyyy, gg) or a Unicode pattern (icu true: EEEE, LLL, y, G);
// either way quoted text stays as it is. Nothing usable = "Mon 8 Dec".
func dateParts(f string, icu bool) []datePart {
	var parts []datePart
	text := func(s string) {
		if n := len(parts); n > 0 && parts[n-1].kind == 0 {
			parts[n-1].text += s
			return
		}
		parts = append(parts, datePart{text: s})
	}
	rs := []rune(f)
	for i := 0; i < len(rs); {
		r := rs[i]
		if r == '\'' { // quoted text; '' is a quote
			j := i + 1
			var q strings.Builder
			for j < len(rs) {
				if rs[j] == '\'' {
					if j+1 < len(rs) && rs[j+1] == '\'' {
						q.WriteRune('\'')
						j += 2
						continue
					}
					break
				}
				q.WriteRune(rs[j])
				j++
			}
			if i+1 < len(rs) && rs[i+1] == '\'' {
				q.WriteRune('\'')
			}
			text(q.String())
			i = j + 1
			continue
		}
		j := i
		for j < len(rs) && rs[j] == r {
			j++
		}
		n := j - i
		switch {
		case icu && (r == 'E' || r == 'e' || r == 'c') || !icu && r == 'd' && n >= 3:
			parts = append(parts, datePart{kind: 'E'})
		case r == 'd':
			parts = append(parts, datePart{kind: 'd'})
		case (r == 'M' || icu && r == 'L') && n >= 3:
			parts = append(parts, datePart{kind: 'M'})
		case r == 'M' || icu && r == 'L':
			parts = append(parts, datePart{kind: 'N'})
		case r == 'y' || r == 'g' || icu && (r == 'G' || r == 'Y' || r == 'u' || r == 'U' || r == 'r'):
			parts = append(parts, datePart{kind: 'y'}) // dropped below with the text that joins it
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
			if icu { // another field (a week, a quarter…): not part of a short date
				parts = append(parts, datePart{kind: 'y'})
			} else {
				text(string(rs[i:j]))
			}
		default:
			text(string(rs[i:j]))
		}
		i = j
	}
	// drop the year and era with the text before them (or, first, after them)
	var out []datePart
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if p.kind != 'y' {
			out = append(out, p)
			continue
		}
		if n := len(out); n > 0 && out[n-1].kind == 0 {
			out = out[:n-1]
		} else if i+1 < len(parts) && parts[i+1].kind == 0 {
			i++
		}
	}
	for len(out) > 0 && out[0].kind == 0 && strings.TrimSpace(out[0].text) == "" {
		out = out[1:]
	}
	for len(out) > 0 && out[len(out)-1].kind == 0 && strings.Trim(out[len(out)-1].text, " ,") == "" {
		out = out[:len(out)-1]
	}
	has := func(k byte) bool {
		for _, p := range out {
			if p.kind == k {
				return true
			}
		}
		return false
	}
	if !has('d') || !has('M') && !has('N') {
		return []datePart{{kind: 'E'}, {text: " "}, {kind: 'd'}, {text: " "}, {kind: 'M'}}
	}
	if !has('E') {
		out = append([]datePart{{kind: 'E'}, {text: " "}}, out...)
	}
	return out
}

// dateNamesEnglish are the names when the OS gives none.
var dateNamesEnglish = dateStyle{
	days:   [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
	months: [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
}

// dateNamesOr fills the names s lacks with dateNamesEnglish's.
func dateNamesOr(s dateStyle) dateStyle {
	for i, n := range s.days {
		if n == "" {
			s.days[i] = dateNamesEnglish.days[i]
		}
	}
	for i, n := range s.months {
		if n == "" {
			s.months[i] = dateNamesEnglish.months[i]
		}
	}
	return s
}
