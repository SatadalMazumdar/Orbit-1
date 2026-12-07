// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"runtime"
	"slices"

	"orbit/internal/platform"
)

// Layouts are how the Windows island can look (island.layout, docs/SYNC.md 2a): minimal (the default), compact,
// classic. The island defines them (platform.IslandLayouts); "" means DefaultLayout.
var Layouts = platform.IslandLayouts

const DefaultLayout = platform.DefaultIslandLayout

// ValidLayout: name is one of Layouts.
func ValidLayout(name string) bool { return slices.Contains(Layouts, name) }

// LayoutName is the island's layout ("" or unknown = DefaultLayout).
func (i Island) LayoutName() string {
	if ValidLayout(i.Layout) {
		return i.Layout
	}
	return DefaultLayout
}

// Designs are the island's looks on Windows and the Mac (island.design, docs/SYNC.md 2f): twenty, the first three
// the layouts' names. The island defines them (platform.IslandDesigns).
var Designs = platform.IslandDesignIDs()

// ValidDesign: id is one of Designs.
func ValidDesign(id string) bool { return platform.ValidIslandDesign(id) }

// DesignName is the island's design: island.design when it is one, else the layout it had before designs (Windows:
// a stored compact or classic layout), else the platform's default (the notch on the Mac, minimal elsewhere). The
// Mac never used island.layout, so a stored one doesn't count there.
func (i Island) DesignName() string { return i.designOn(runtime.GOOS, platform.DefaultIslandDesign) }

// designOn is DesignName on the OS goos, whose default design is def.
func (i Island) designOn(goos, def string) string {
	switch {
	case ValidDesign(i.Design):
		return i.Design
	case goos != "darwin" && i.Layout != "" && ValidLayout(i.Layout):
		return i.Layout
	}
	return def
}

// BatteryRingOn: the battery ring shows, on the island or in the taskbar (the default; docs/SYNC.md 2e).
func (i Island) BatteryRingOn() bool { return i.BatteryRing == nil || *i.BatteryRing }

// Where the battery ring shows (island.batteryRingAt, docs/SYNC.md 2e). batteryRing false is RingOff wherever
// batteryRingAt points, so a dashboard that only knows the switch still turns it off and back on in its place.
const (
	RingIsland  = "island"  // at the island's right
	RingTaskbar = "taskbar" // Orbit's notification-area icon becomes the ring (Windows; the default)
	RingOff     = "off"
)

// RingPlaces are the values island.batteryRingAt takes.
var RingPlaces = []string{RingIsland, RingTaskbar}

// ValidRingPlace: name is one of RingPlaces.
func ValidRingPlace(name string) bool { return slices.Contains(RingPlaces, name) }

// BatteryRingPlace is where the ring shows now: RingIsland, RingTaskbar or RingOff.
func (i Island) BatteryRingPlace() string {
	switch {
	case !i.BatteryRingOn():
		return RingOff
	case i.BatteryRingAt == RingIsland:
		return RingIsland
	}
	return RingTaskbar // the default since 4.9 (migrateRingTaskbar)
}

// FloatShortcutsOn: the shortcuts float in their own pill beside the open island (the default).
func (i Island) FloatShortcutsOn() bool { return i.FloatShortcuts == nil || *i.FloatShortcuts }
