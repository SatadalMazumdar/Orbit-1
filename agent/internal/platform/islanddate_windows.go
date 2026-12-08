// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The Windows island's date (island.showDate; the format in islanddate.go): the order from the user's long date
// format (Settings → Time & language → Region), the names from their language, both read at most once a minute.

var procGetDateFormatEx = kernel32.NewProc("GetDateFormatEx")

// userDate caches the user's date style and the widest date it shows (by the bar's font).
var userDate struct {
	at     time.Time
	style  dateStyle
	widest string
}

// mediaDateStyle is the user's date style; unreadable = "Mon 8 Dec" in English.
func mediaDateStyle(now time.Time) dateStyle {
	if !userDate.at.IsZero() && now.Sub(userDate.at) < time.Minute && now.After(userDate.at) {
		return userDate.style
	}
	f := ""
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\International`, registry.QUERY_VALUE); err == nil {
		f, _, _ = k.GetStringValue("sLongDate")
		k.Close()
	}
	s := dateStyle{parts: dateParts(f, false)}
	for i := range s.days { // 2 to 8 January 2000: Sunday to Saturday
		s.days[i] = winDateFormat(time.Date(2000, 1, 2+i, 12, 0, 0, 0, time.Local), "ddd")
	}
	for i := range s.months {
		s.months[i] = winDateFormat(time.Date(2000, time.Month(i+1), 15, 12, 0, 0, 0, time.Local), "MMM")
	}
	s = dateNamesOr(s)
	userDate.at, userDate.style = now, s
	userDate.widest = dateWidest(s, func(t string) int32 { return mediaTextWidth(mfChip, t) })
	return s
}

// winDateFormat is t in the user's language in the date format f ("" = unreadable).
func winDateFormat(t time.Time, f string) string {
	st := windows.Systemtime{Year: uint16(t.Year()), Month: uint16(t.Month()), Day: uint16(t.Day()),
		DayOfWeek: uint16(t.Weekday()), Hour: 12}
	pic, err := windows.UTF16PtrFromString(f)
	if err != nil || procGetDateFormatEx.Find() != nil {
		return ""
	}
	var buf [64]uint16
	// GetDateFormatEx(LOCALE_NAME_USER_DEFAULT, 0, &st, picture, buf, len, NULL)
	n, _, _ := procGetDateFormatEx.Call(0, 0, uintptr(unsafe.Pointer(&st)), uintptr(unsafe.Pointer(pic)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}
