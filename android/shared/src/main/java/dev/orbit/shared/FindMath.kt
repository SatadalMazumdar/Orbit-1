// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import kotlinx.serialization.Serializable
import java.time.Duration
import java.time.Instant
import java.util.Locale
import kotlin.math.abs
import kotlin.math.atan2
import kotlin.math.cos
import kotlin.math.roundToInt
import kotlin.math.sin
import kotlin.math.sqrt

/**
 * Find my devices (docs/PROTOCOL.md 12, "Find my devices"): how far and in which direction each of the user's devices
 * was last seen, from this phone. Pure helpers for the app's FindScreen (covered by FindMathTest): great-circle
 * distance and bearing, the words under each row, the arrow's angle relative to the phone's heading, merging the
 * positions the PCs report with the last ones kept, and the Navigate intent URIs.
 */
object FindMath {
    private const val EARTH_M = 6_371_008.8 // mean Earth radius
    private const val STALE_MS = 24 * 3600_000L

    /** Great-circle distance in metres (haversine). */
    fun distanceM(lat1: Double, lon1: Double, lat2: Double, lon2: Double): Double {
        val p1 = Math.toRadians(lat1); val p2 = Math.toRadians(lat2)
        val dp = p2 - p1; val dl = Math.toRadians(lon2 - lon1)
        val a = sin(dp / 2).let { it * it } + cos(p1) * cos(p2) * sin(dl / 2).let { it * it }
        return 2 * EARTH_M * atan2(sqrt(a), sqrt(1 - a))
    }

    fun distanceM(a: Location, b: Location): Double = distanceM(a.lat, a.lon, b.lat, b.lon)

    /** Initial compass bearing from 1 to 2, degrees clockwise from true north, 0 ≤ b < 360. */
    fun bearingDeg(lat1: Double, lon1: Double, lat2: Double, lon2: Double): Double {
        val p1 = Math.toRadians(lat1); val p2 = Math.toRadians(lat2); val dl = Math.toRadians(lon2 - lon1)
        val y = sin(dl) * cos(p2)
        val x = cos(p1) * sin(p2) - sin(p1) * cos(p2) * cos(dl)
        return norm(Math.toDegrees(atan2(y, x)))
    }

    fun bearingDeg(from: Location, to: Location): Double = bearingDeg(from.lat, from.lon, to.lat, to.lon)

    /** [deg] folded into 0 ≤ d < 360. */
    fun norm(deg: Double): Double = ((deg % 360) + 360) % 360

    private val POINTS = listOf("N", "NE", "E", "SE", "S", "SW", "W", "NW")

    /** The 8-point compass word of a bearing: "N", "NE", … (each covers 45°, N = 337.5°..22.5°). */
    fun compassPoint(deg: Double): String = POINTS[((norm(deg) + 22.5) / 45).toInt() % 8]

    /** "NE · 42°". */
    fun bearingWords(deg: Double): String = "${compassPoint(deg)} · ${norm(deg).roundToInt() % 360}°"

    /**
     * Where the arrow points on screen, degrees clockwise from the phone's top: the bearing to the device minus the
     * phone's [headingDeg] (both from true north).
     */
    fun arrowDeg(bearingDeg: Double, headingDeg: Double): Double = norm(bearingDeg - headingDeg)

    /**
     * One low-pass step for an angle: moves [prev] toward [next] by [alpha] (0..1) along the short way round, so
     * 359° → 1° turns 2°, not 358°. [prev] null → [next].
     */
    fun smoothAngle(prev: Double?, next: Double, alpha: Double): Double {
        if (prev == null || prev.isNaN()) return norm(next)
        val diff = ((next - prev + 540) % 360) - 180
        return norm(prev + alpha * diff)
    }

    /** "45 m", "1.2 km", "320 km". */
    fun distanceWords(m: Double): String = when {
        m < 1000 -> "${m.roundToInt()} m"
        m < 10_000 -> String.format(Locale.ROOT, "%.1f km", m / 1000)
        else -> "${(m / 1000).roundToInt()} km"
    }

    /** "±30 m", "±1.2 km"; "" when unknown. */
    fun accuracyWords(m: Int?): String = when {
        m == null || m <= 0 -> ""
        m < 1000 -> "±$m m"
        m < 10_000 -> String.format(Locale.ROOT, "±%.1f km", m / 1000.0)
        else -> "±${(m / 1000.0).roundToInt()} km"
    }

    /**
     * The range from this phone: "1.2 km", or "nearby (within ±80 m)" when the two fixes' uncertainty (the device's
     * accuracy plus this phone's) is at least the distance, where a distance would be made up.
     */
    fun rangeWords(distanceM: Double, accuracyM: Int?, ownAccuracyM: Int? = null): String {
        val unsure = (accuracyM ?: 0) + (ownAccuracyM ?: 0)
        return if (unsure > 0 && unsure >= distanceM) "nearby (within ${accuracyWords(unsure)})" else distanceWords(distanceM)
    }

    /** Whether the direction means anything: not when the device is within the fixes' uncertainty. */
    fun directionKnown(distanceM: Double, accuracyM: Int?, ownAccuracyM: Int? = null): Boolean =
        distanceM > (accuracyM ?: 0) + (ownAccuracyM ?: 0) && distanceM >= 1

    private val SOURCES = mapOf(
        "gps" to "GPS", "network" to "network", "windows" to "Windows location", "macos" to "Mac location",
        "disconnect" to "where it was dropped", "nearby" to "from a nearby phone",
    )

    /** Location.source in words (PROTOCOL 3, 12); "" when unknown. */
    fun sourceWords(source: String?): String = SOURCES[source] ?: ""

    /** A position that really is one (data from other devices is never trusted to be well-formed). */
    fun valid(l: Location?): Boolean = l != null && l.lat.isFinite() && l.lon.isFinite() &&
        abs(l.lat) <= 90 && abs(l.lon) <= 180 && !(l.lat == 0.0 && l.lon == 0.0)

    /** The fix is more than a day old, or its time unknown: its row is dimmed. */
    fun stale(l: Location, now: Instant = Instant.now()): Boolean {
        val t = Times.parse(l.time) ?: return true
        return Duration.between(t, now).toMillis() > STALE_MS
    }

    /** Whichever of two positions is newer (a missing or invalid one loses; no time loses to a time). */
    fun newer(a: Location?, b: Location?): Location? {
        val va = a?.takeIf(::valid); val vb = b?.takeIf(::valid)
        if (va == null) return vb
        if (vb == null) return va
        val ta = Times.parse(va.time) ?: Instant.MIN
        val tb = Times.parse(vb.time) ?: Instant.MIN
        return if (tb > ta) vb else va
    }

    /**
     * Merges device lists by id: the row comes from the first list holding the device (the phone's current merged
     * list first, then each PC's own list, then the last kept copy); the location is the newest valid one any list
     * has for it. So a PC that may not send positions, or one out of reach, doesn't hide where another saw the device.
     */
    fun merge(lists: List<List<Device>>): List<Device> {
        val out = LinkedHashMap<String, Device>()
        for (d in lists.flatten()) {
            val cur = out[d.id]
            out[d.id] = if (cur == null) d.copy(location = d.location?.takeIf(::valid)) else cur.copy(location = newer(cur.location, d.location))
        }
        return out.values.toList()
    }

    data class Located(val device: Device, val location: Location)
    data class Unlocated(val device: Device, val why: String)

    /** Why a device has no position, in a few words. */
    fun noLocationWhy(d: Device): String = when {
        d.agent && d.os == "linux" -> "Linux PCs don't report one"
        d.agent && d.kind != Kinds.LAPTOP -> "Desktop PCs don't report one"
        d.agent -> "Location turned off on that PC, or this phone isn't allowed it"
        !d.online && d.lastSeen == null && d.updatedAt == null -> "Never received"
        else -> "Location turned off or not shared"
    }

    /**
     * The devices with a position (newest fix first) and Orbit's own PCs and phones without one, with the reason.
     * This phone ([selfId]) is left out; accessories, Tailscale-only and hand-added machines are listed only when
     * they have a position (they never report one themselves).
     */
    fun split(devices: List<Device>, selfId: String): Pair<List<Located>, List<Unlocated>> {
        val located = ArrayList<Located>(); val unlocated = ArrayList<Unlocated>()
        for (d in devices) {
            if (d.id == selfId || d.hidden) continue
            val l = d.location
            if (l != null && valid(l)) located += Located(d, l)
            else if (!d.isAccessory && (d.agent || d.kind == Kinds.PHONE || d.kind == Kinds.TABLET) &&
                d.source != "tailscale" && d.source != "manual") unlocated += Unlocated(d, noLocationWhy(d))
        }
        located.sortByDescending { Times.parse(it.location.time) ?: Instant.MIN }
        unlocated.sortBy { it.device.name.lowercase() }
        return located to unlocated
    }

    /**
     * No PC sends this phone a single position (other than its own accessories'): most likely the PC doesn't allow
     * it "Location" (its trust is "control" or "ask"), so the screen says where to change that.
     */
    fun noneFromPcs(devices: List<Device>, selfId: String): Boolean =
        devices.none { d -> d.id != selfId && d.parentId != selfId && valid(d.location) }

    private fun coord(v: Double) = String.format(Locale.ROOT, "%.6f", v)

    /** Google Maps turn-by-turn: `google.navigation:q=<lat>,<lon>` (package com.google.android.apps.maps). */
    fun googleNavUri(l: Location): String = "google.navigation:q=${coord(l.lat)},${coord(l.lon)}"

    /** Any maps app: `geo:<lat>,<lon>?q=<lat>,<lon>(<label>)`, the label URI-encoded. */
    fun geoUri(l: Location, label: String): String {
        val p = "${coord(l.lat)},${coord(l.lon)}"
        val name = label.replace(Regex("[()\\n\\r]"), " ").trim()
        return if (name.isEmpty()) "geo:$p?q=$p" else "geo:$p?q=$p(${encode(name)})"
    }

    /** Google Maps directions in a browser (from wherever the phone is); only the destination is in it. */
    fun webDirectionsUrl(l: Location): String =
        "https://www.google.com/maps/dir/?api=1&destination=${coord(l.lat)},${coord(l.lon)}"

    private fun encode(s: String): String = java.net.URLEncoder.encode(s, "UTF-8").replace("+", "%20")
}

/** The last device list Find my devices showed with positions, and when the PCs were last reached ([at], RFC3339). */
@Serializable
data class FindSnapshot(val devices: List<Device> = emptyList(), val at: String? = null)
