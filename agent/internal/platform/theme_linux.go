// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package platform

// The system accent colour on Linux: xdg-desktop-portal's Settings interface, namespace org.freedesktop.appearance,
// key accent-color — three doubles (r, g, b) in [0, 1]; outside that range = no accent set (GNOME 47+, KDE Plasma
// 6, elementary). ReadOne needs Settings version 2 (xdg-desktop-portal 1.15+); older portals answer Read, which
// wraps the value in one more variant.

import (
	"github.com/godbus/dbus/v5"
)

const ifaceSettings = "org.freedesktop.portal.Settings"

// SystemAccent is the desktop's accent colour as 0xRRGGBB.
func SystemAccent() (uint32, bool) {
	importSessionEnv()
	conn, err := sessionBus()
	if err != nil {
		return 0, false
	}
	var v dbus.Variant
	if err := dbusCall(conn, portalDest, portalObj, ifaceSettings+".ReadOne", []any{&v}, "org.freedesktop.appearance", "accent-color"); err != nil {
		if err := dbusCall(conn, portalDest, portalObj, ifaceSettings+".Read", []any{&v}, "org.freedesktop.appearance", "accent-color"); err != nil {
			return 0, false
		}
	}
	return accentFromVariant(v)
}

// accentFromVariant unwraps nested variants down to the (ddd) struct.
func accentFromVariant(v dbus.Variant) (uint32, bool) {
	val := v.Value()
	for i := 0; i < 3; i++ {
		inner, ok := val.(dbus.Variant)
		if !ok {
			break
		}
		val = inner.Value()
	}
	parts, ok := val.([]any)
	if !ok || len(parts) != 3 {
		return 0, false
	}
	var c [3]float64
	for i, p := range parts {
		f, ok := p.(float64)
		if !ok {
			return 0, false
		}
		c[i] = f
	}
	return portalAccent(c[0], c[1], c[2])
}

// themeChanged: Linux has no native islands to redraw.
func themeChanged() {}
