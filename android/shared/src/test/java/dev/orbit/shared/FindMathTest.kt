// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import java.time.Instant
import kotlin.math.abs
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class FindMathTest {
    private fun near(expected: Double, actual: Double, tol: Double) =
        assertTrue(abs(expected - actual) <= tol, "expected $expected ± $tol, was $actual")

    @Test fun distance() {
        near(0.0, FindMath.distanceM(51.5, -0.12, 51.5, -0.12), 1e-6)
        // London → Paris ≈ 343.5 km.
        near(343_500.0, FindMath.distanceM(51.5074, -0.1278, 48.8566, 2.3522), 1_000.0)
        // One degree of latitude ≈ 111.2 km.
        near(111_195.0, FindMath.distanceM(10.0, 20.0, 11.0, 20.0), 50.0)
        // Across the antimeridian: short way.
        near(22_239.0, FindMath.distanceM(0.0, 179.9, 0.0, -179.9), 50.0)
    }

    @Test fun bearing() {
        near(0.0, FindMath.bearingDeg(0.0, 0.0, 1.0, 0.0), 1e-6)
        near(90.0, FindMath.bearingDeg(0.0, 0.0, 0.0, 1.0), 1e-6)
        near(180.0, FindMath.bearingDeg(1.0, 0.0, 0.0, 0.0), 1e-6)
        near(270.0, FindMath.bearingDeg(0.0, 1.0, 0.0, 0.0), 1e-6)
        near(90.0, FindMath.bearingDeg(0.0, 179.9, 0.0, -179.9), 1e-6) // east across the antimeridian
        near(148.1, FindMath.bearingDeg(51.5074, -0.1278, 48.8566, 2.3522), 0.5) // London → Paris
    }

    @Test fun compass() {
        assertEquals("N", FindMath.compassPoint(0.0))
        assertEquals("N", FindMath.compassPoint(359.0))
        assertEquals("N", FindMath.compassPoint(22.4))
        assertEquals("NE", FindMath.compassPoint(22.5))
        assertEquals("NE", FindMath.compassPoint(42.0))
        assertEquals("E", FindMath.compassPoint(90.0))
        assertEquals("SW", FindMath.compassPoint(225.0))
        assertEquals("NW", FindMath.compassPoint(-30.0))
        assertEquals("NE · 42°", FindMath.bearingWords(42.4))
        assertEquals("N · 0°", FindMath.bearingWords(359.7))
    }

    @Test fun arrowAndSmoothing() {
        near(30.0, FindMath.arrowDeg(40.0, 10.0), 1e-9)
        near(350.0, FindMath.arrowDeg(10.0, 20.0), 1e-9)
        near(0.0, FindMath.arrowDeg(90.0, 90.0), 1e-9)
        near(50.0, FindMath.smoothAngle(null, 50.0, 0.1), 1e-9)
        near(1.0, FindMath.smoothAngle(359.0, 3.0, 0.5), 1e-9) // the short way round
        near(358.0, FindMath.smoothAngle(2.0, 354.0, 0.5), 1e-9)
        near(20.0, FindMath.smoothAngle(10.0, 30.0, 0.5), 1e-9)
    }

    @Test fun words() {
        assertEquals("45 m", FindMath.distanceWords(45.4))
        assertEquals("999 m", FindMath.distanceWords(999.0))
        assertEquals("1.2 km", FindMath.distanceWords(1_234.0))
        assertEquals("320 km", FindMath.distanceWords(320_400.0))
        assertEquals("±30 m", FindMath.accuracyWords(30))
        assertEquals("±1.5 km", FindMath.accuracyWords(1_500))
        assertEquals("", FindMath.accuracyWords(null))
        assertEquals("", FindMath.accuracyWords(0))
        assertEquals("1.2 km", FindMath.rangeWords(1_234.0, 30))
        assertEquals("nearby (within ±80 m)", FindMath.rangeWords(60.0, 80))
        assertEquals("nearby (within ±90 m)", FindMath.rangeWords(60.0, 80, 10)) // this phone's own uncertainty counts
        assertEquals("60 m", FindMath.rangeWords(60.0, null))
        assertTrue(FindMath.directionKnown(100.0, 30, 10))
        assertFalse(FindMath.directionKnown(30.0, 30, 10))
        assertEquals("GPS", FindMath.sourceWords("gps"))
        assertEquals("Windows location", FindMath.sourceWords("windows"))
        assertEquals("Mac location", FindMath.sourceWords("macos"))
        assertEquals("where it was dropped", FindMath.sourceWords("disconnect"))
        assertEquals("from a nearby phone", FindMath.sourceWords("nearby"))
        assertEquals("", FindMath.sourceWords("weird"))
        assertEquals("", FindMath.sourceWords(null))
    }

    @Test fun validAndStale() {
        assertTrue(FindMath.valid(Location(12.9, 77.6)))
        assertFalse(FindMath.valid(null))
        assertFalse(FindMath.valid(Location(0.0, 0.0)))
        assertFalse(FindMath.valid(Location(91.0, 0.0)))
        assertFalse(FindMath.valid(Location(Double.NaN, 1.0)))
        val now = Instant.parse("2026-12-13T12:00:00Z")
        assertFalse(FindMath.stale(Location(1.0, 1.0, time = "2026-12-13T01:00:00Z"), now))
        assertTrue(FindMath.stale(Location(1.0, 1.0, time = "2026-12-12T11:00:00Z"), now))
        assertTrue(FindMath.stale(Location(1.0, 1.0), now))
    }

    @Test fun mergeNewestLocationWins() {
        val old = Location(1.0, 1.0, time = "2026-12-13T08:00:00Z")
        val new = Location(2.0, 2.0, time = "2026-12-13T10:00:00Z")
        val current = listOf(Device("pc", "Desk", agent = true, online = true), Device("ph", "Pixel", location = old))
        val pcA = listOf(Device("ph", "Pixel (A)", location = new), Device("acc", "Buds", parentId = "pc", location = Location(0.0, 0.0)))
        val cache = listOf(Device("ph", "Pixel", location = old), Device("lap", "Laptop", location = old))
        val out = FindMath.merge(listOf(current, pcA, cache)).associateBy { it.id }
        assertEquals("Pixel", out.getValue("ph").name) // the row from the first list
        assertEquals(new, out.getValue("ph").location) // the newest position from any
        assertEquals(null, out.getValue("acc").location) // 0,0 is no position
        assertEquals(old, out.getValue("lap").location) // kept from the last copy while no PC lists it
        assertEquals(null, out.getValue("pc").location)
        assertEquals(listOf("pc", "ph", "acc", "lap"), FindMath.merge(listOf(current, pcA, cache)).map { it.id })
        // An untimed fix loses to a timed one either way round.
        assertEquals(new, FindMath.newer(Location(3.0, 3.0), new))
        assertEquals(new, FindMath.newer(new, Location(3.0, 3.0)))
    }

    @Test fun splitAndReasons() {
        val devices = listOf(
            Device("me", "This phone", kind = "phone", source = "self"),
            Device("desk", "Desk", kind = "pc", agent = true, os = "windows", online = true),
            Device("nas", "NAS", kind = "server", agent = true, os = "linux"),
            Device("lap", "Laptop", kind = "laptop", agent = true, location = Location(1.0, 1.0, time = "2026-12-13T08:00:00Z")),
            Device("lap2", "Old laptop", kind = "laptop", agent = true, online = true),
            Device("ph", "Pixel", kind = "phone", online = true, lastSeen = "2026-12-13T08:00:00Z", location = Location(2.0, 2.0, time = "2026-12-13T10:00:00Z")),
            Device("tab", "Tab", kind = "tablet"),
            Device("buds", "Buds", kind = "earbuds", parentId = "me"),
            Device("ts", "tv", kind = "other", source = "tailscale"),
        )
        val (located, unlocated) = FindMath.split(devices, "me")
        assertEquals(listOf("ph", "lap"), located.map { it.device.id }) // newest fix first
        assertEquals(listOf("Desk", "NAS", "Old laptop", "Tab"), unlocated.map { it.device.name })
        val why = unlocated.associate { it.device.id to it.why }
        assertEquals("Desktop PCs don't report one", why["desk"])
        assertEquals("Linux PCs don't report one", why["nas"])
        assertEquals("Location turned off on that PC, or this phone isn't allowed it", why["lap2"])
        assertEquals("Never received", why["tab"])
        assertFalse(FindMath.noneFromPcs(devices, "me"))
        assertTrue(FindMath.noneFromPcs(listOf(devices[1], Device("x", parentId = "me", location = Location(1.0, 1.0))), "me"))
    }

    @Test fun navigateUris() {
        val l = Location(12.9715987, 77.594566)
        assertEquals("google.navigation:q=12.971599,77.594566", FindMath.googleNavUri(l))
        assertEquals("geo:12.971599,77.594566?q=12.971599,77.594566(Ayan%27s%20Laptop%20%26%20co)", FindMath.geoUri(l, "Ayan's Laptop & co"))
        assertEquals("geo:12.971599,77.594566?q=12.971599,77.594566(Desk%20%201)", FindMath.geoUri(l, "Desk (1)"))
        assertEquals("geo:12.971599,77.594566?q=12.971599,77.594566", FindMath.geoUri(l, " "))
        assertEquals("https://www.google.com/maps/dir/?api=1&destination=12.971599,77.594566", FindMath.webDirectionsUrl(l))
        assertEquals("google.navigation:q=-33.868800,151.209300", FindMath.googleNavUri(Location(-33.8688, 151.2093)))
    }
}
