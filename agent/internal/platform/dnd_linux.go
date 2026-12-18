// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package platform

// Do Not Disturb on Linux (docs/SYNC.md 4), per desktop:
//
//   - GNOME (and Ubuntu's session, Unity, Budgie on Mutter): gsettings org.gnome.desktop.notifications show-banners
//     (false = Do Not Disturb, the same key the top bar's switch flips). Cinnamon: org.cinnamon.desktop.notifications
//     display-notifications.
//   - KDE Plasma: on = org.freedesktop.Notifications Inhibit (the cookie is kept on Orbit's session bus connection,
//     so Plasma ends the inhibition by itself if Orbit quits), off = UnInhibit. Read = the server's Inhibited
//     property, Orbit's own inhibition, or a Do Not Disturb the user set in Plasma (plasmanotifyrc
//     [DoNotDisturb] Until in the future). One the user set in Plasma can't be ended from here: SetDND(false) then
//     says so.
//   - Xfce: xfconf xfce4-notifyd /do-not-disturb.
//
// Anything else reads as unknown (ok false) and isn't settable. Reads are cached for dndCache, so the status poll
// doesn't start a process each time.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const dndCache = 3 * time.Second

var errKDEUserDND = errors.New("Do Not Disturb was turned on in Plasma: turn it off there")

var dndLinux struct {
	sync.Mutex
	at      time.Time
	on, ok  bool
	backend string
	cookie  uint32 // KDE: Orbit's inhibition (0 = none)
	hasCk   bool
}

// dndBackendFor picks the mechanism for a desktop ("gnome", "cinnamon", "kde", "xfce" or "").
func dndBackendFor(desk string) string {
	switch desk {
	case "gnome":
		return "gnome"
	case "cinnamon":
		return "cinnamon"
	case "kde":
		return "kde"
	case "xfce":
		return "xfce"
	}
	return ""
}

func dndBackend() string {
	importSessionEnv()
	b := dndBackendFor(desktop())
	switch b {
	case "gnome", "cinnamon":
		if !have("gsettings") {
			return ""
		}
	case "xfce":
		if !have("xfconf-query") {
			return ""
		}
	case "":
		// Another desktop on GNOME's notification schema (Budgie, Pantheon) honours show-banners too.
		if os.Getenv("XDG_CURRENT_DESKTOP") != "" && have("gsettings") {
			if _, ok := gsettingsBool(must(tool(2*time.Second, "gsettings", "get", "org.gnome.desktop.notifications", "show-banners"))); ok {
				return "gnome"
			}
		}
	}
	return b
}

func must(s string, _ error) string { return s }

func DNDState() (on, ok bool) {
	dndLinux.Lock()
	defer dndLinux.Unlock()
	if time.Since(dndLinux.at) < dndCache {
		return dndLinux.on, dndLinux.ok
	}
	dndLinux.backend = dndBackend()
	dndLinux.on, dndLinux.ok = dndRead(dndLinux.backend)
	dndLinux.at = time.Now()
	return dndLinux.on, dndLinux.ok
}

// dndRead reads DND with backend b (dndLinux held).
func dndRead(b string) (on, ok bool) {
	switch b {
	case "gnome":
		v, ok := gsettingsBool(must(tool(2*time.Second, "gsettings", "get", "org.gnome.desktop.notifications", "show-banners")))
		return ok && !v, ok
	case "cinnamon":
		v, ok := gsettingsBool(must(tool(2*time.Second, "gsettings", "get", "org.cinnamon.desktop.notifications", "display-notifications")))
		return ok && !v, ok
	case "xfce":
		out, err := tool(2*time.Second, "xfconf-query", "-c", "xfce4-notifyd", "-p", "/do-not-disturb")
		if err != nil {
			return false, true // the property doesn't exist until DND was switched once: off
		}
		v, ok := gsettingsBool(out)
		return v, ok
	case "kde":
		if dndLinux.hasCk || kdeUserDND() {
			return true, true
		}
		conn, err := sessionBus()
		if err != nil {
			return false, false
		}
		v, err := dbusProp(conn, "org.freedesktop.Notifications", "/org/freedesktop/Notifications", "org.freedesktop.Notifications", "Inhibited")
		if err != nil {
			return false, true
		}
		return vBool(v), true
	}
	return false, false
}

// kdeUserDND: Plasma's own Do Not Disturb is on (plasmanotifyrc Until in the future).
func kdeUserDND() bool {
	data, err := os.ReadFile(filepath.Join(xdgDir("XDG_CONFIG_HOME", ".config"), "plasmanotifyrc"))
	if err != nil {
		return false
	}
	t, ok := kdeDNDUntil(string(data))
	return ok && t.After(time.Now())
}

func DNDSettable() bool {
	DNDState()
	dndLinux.Lock()
	defer dndLinux.Unlock()
	return dndLinux.backend != "" && dndLinux.ok
}

func SetDND(on bool) error {
	dndLinux.Lock()
	defer dndLinux.Unlock()
	if dndLinux.backend == "" {
		dndLinux.backend = dndBackend()
	}
	dndLinux.at = time.Time{} // read again next time
	b := dndLinux.backend
	bool2 := map[bool]string{true: "true", false: "false"}
	var err error
	switch b {
	case "gnome":
		_, err = tool(toolWait, "gsettings", "set", "org.gnome.desktop.notifications", "show-banners", bool2[!on])
	case "cinnamon":
		_, err = tool(toolWait, "gsettings", "set", "org.cinnamon.desktop.notifications", "display-notifications", bool2[!on])
	case "xfce":
		_, err = tool(toolWait, "xfconf-query", "-c", "xfce4-notifyd", "-p", "/do-not-disturb", "-n", "-t", "bool", "-s", bool2[on])
	case "kde":
		err = kdeSetDND(on)
	default:
		return ErrUnsupported
	}
	return err
}

// kdeSetDND inhibits or un-inhibits Plasma's notifications (dndLinux held).
func kdeSetDND(on bool) error {
	conn, err := sessionBus()
	if err != nil {
		return err
	}
	const dest, path, iface = "org.freedesktop.Notifications", dbus.ObjectPath("/org/freedesktop/Notifications"), "org.freedesktop.Notifications"
	if on {
		if dndLinux.hasCk {
			return nil
		}
		var cookie uint32
		if err := dbusCall(conn, dest, path, iface+".Inhibit", []any{&cookie}, "orbit", "Do Not Disturb is on on another device",
			map[string]dbus.Variant{}); err != nil {
			return err
		}
		dndLinux.cookie, dndLinux.hasCk = cookie, true
		return nil
	}
	if dndLinux.hasCk {
		if err := dbusCall(conn, dest, path, iface+".UnInhibit", nil, dndLinux.cookie); err != nil &&
			!strings.Contains(err.Error(), "UnknownMethod") {
			return err
		}
		dndLinux.hasCk = false
	}
	if kdeUserDND() {
		return errKDEUserDND
	}
	return nil
}
