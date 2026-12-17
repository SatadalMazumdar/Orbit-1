// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package platform

// Laptop location on Linux through GeoClue2 (org.freedesktop.GeoClue2 on the system bus): on a private connection
// (the client GeoClue makes for it dies with the connection) Manager.GetClient → set DesktopId "orbit" and
// RequestedAccuracyLevel street → Start → the first LocationUpdated (or a Location already there) → read
// Latitude / Longitude / Accuracy → Stop. GeoClue's agent (GNOME Shell, KDE's) applies the desktop's location
// switch (Settings → Privacy → Location Services): off or denied → Start fails → no fix (nil, nil), like Windows.
// Without GeoClue, or without a fix within geoclueWait (no Wi-Fi geolocation provider configured), there is none
// either; nearby phones still place the laptop (registry).

import (
	"context"
	"math"
	"time"

	"github.com/godbus/dbus/v5"

	"orbit/internal/model"
)

const (
	geoclueDest    = "org.freedesktop.GeoClue2"
	geoclueClient  = "org.freedesktop.GeoClue2.Client"
	geoclueLoc     = "org.freedesktop.GeoClue2.Location"
	geoclueStreet  = uint32(6) // GClueAccuracyLevel STREET
	geoclueWait    = 15 * time.Second
	geoclueDesktop = "orbit" // orbit.desktop
)

// Location takes one GeoClue fix; nil, nil when location is off, denied or unavailable.
func Location(ctx context.Context) (*model.Location, error) {
	ctx, cancel := context.WithTimeout(ctx, geoclueWait)
	defer cancel()
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return nil, nil
	}
	defer conn.Close()
	if !dbusAvailable(conn, geoclueDest) {
		return nil, nil
	}
	var client dbus.ObjectPath
	if err := dbusCall(conn, geoclueDest, "/org/freedesktop/GeoClue2/Manager", "org.freedesktop.GeoClue2.Manager.GetClient",
		[]any{&client}); err != nil || client == "" {
		return nil, nil
	}
	if err := dbusSetProp(conn, geoclueDest, client, geoclueClient, "DesktopId", geoclueDesktop); err != nil {
		return nil, nil
	}
	_ = dbusSetProp(conn, geoclueDest, client, geoclueClient, "RequestedAccuracyLevel", geoclueStreet)
	sig := make(chan *dbus.Signal, 4)
	conn.Signal(sig)
	if err := conn.AddMatchSignal(dbus.WithMatchObjectPath(client), dbus.WithMatchInterface(geoclueClient),
		dbus.WithMatchMember("LocationUpdated")); err != nil {
		return nil, nil
	}
	if err := dbusCall(conn, geoclueDest, client, geoclueClient+".Start", nil); err != nil {
		return nil, nil // location services off, or the agent denied Orbit
	}
	defer dbusCall(conn, geoclueDest, client, geoclueClient+".Stop", nil)

	loc := dbus.ObjectPath("/")
	if v, err := dbusProp(conn, geoclueDest, client, geoclueClient, "Location"); err == nil {
		if p, ok := v.Value().(dbus.ObjectPath); ok {
			loc = p
		}
	}
	for loc == "/" || loc == "" {
		select {
		case <-ctx.Done():
			return nil, nil
		case s, open := <-sig:
			if !open {
				return nil, nil
			}
			if s.Name == geoclueClient+".LocationUpdated" && len(s.Body) == 2 {
				if p, ok := s.Body[1].(dbus.ObjectPath); ok {
					loc = p
				}
			}
		}
	}
	props, err := dbusProps(conn, geoclueDest, loc, geoclueLoc)
	if err != nil {
		return nil, nil
	}
	lat, ok1 := props["Latitude"].Value().(float64)
	lon, ok2 := props["Longitude"].Value().(float64)
	if !ok1 || !ok2 || (lat == 0 && lon == 0) {
		return nil, nil
	}
	acc, _ := props["Accuracy"].Value().(float64)
	at := time.Now().UTC()
	var ts struct{ Sec, Usec uint64 }
	if v, has := props["Timestamp"]; has && dbus.Store([]any{v.Value()}, &ts) == nil && ts.Sec > 0 {
		at = time.Unix(int64(ts.Sec), int64(ts.Usec)*1000).UTC()
	}
	return &model.Location{Lat: lat, Lon: lon, AccuracyM: math.Round(acc), Time: at, Source: "geoclue"}, nil
}
