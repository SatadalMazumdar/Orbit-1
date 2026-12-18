// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.routine

import java.security.MessageDigest
import kotlin.math.sqrt

/**
 * Whether a short stretch of the accelerometer looks like walking, without Android. Walking shakes the phone once a
 * step, about 1.4 to 2.8 times a second, hard enough to tell from a hand holding it still. A phone on a table, one bump,
 * one shake, or the fast, faint hum of a car or a train is not walking.
 */
object Walking {
    const val RATE = 50.0
    const val MIN_SECONDS = 1.8
    /** Standard deviation of the magnitude (m/s²) below which the phone is held still, or rides in a vehicle. */
    const val MIN_SPREAD = 0.7
    /** Above this the phone is being shaken, or dropped. */
    const val MAX_SPREAD = 9.0
    const val MIN_HZ = 1.4
    const val MAX_HZ = 2.8
    /** How alike the signal is to itself one step later (autocorrelation, -1–1). */
    const val MIN_LIKENESS = 0.45
    /** …and how much more alike than a half, a third or a quarter step later, so a slow tilt or a fast shake doesn't pass for steps. */
    const val MIN_CONTRAST = 0.5

    /**
     * [times] in nanoseconds (as the sensor gives them, any start) and [magnitudes] (m/s², gravity included), the same
     * length. Too short, too few or out of order samples are not walking.
     */
    fun walking(times: LongArray, magnitudes: FloatArray): Boolean {
        val x = resample(times, magnitudes) ?: return false
        if (x.size < MIN_SECONDS * RATE) return false
        val mean = x.average()
        for (i in x.indices) x[i] -= mean
        val spread = sqrt(x.sumOf { it * it } / x.size)
        if (spread < MIN_SPREAD || spread > MAX_SPREAD) return false
        val shortest = (RATE / MAX_HZ).toInt()
        val longest = (RATE / MIN_HZ).toInt() + 1
        if (x.size < longest * 2) return false
        var best = -1.0
        var bestLag = 0
        for (lag in shortest..longest) {
            val r = likeness(x, lag)
            if (r > best) { best = r; bestLag = lag }
        }
        if (best < MIN_LIKENESS) return false
        // a faster rhythm (a shake, a motor) is alike at a half, a third or a quarter of the lag too: not steps
        return (2..4).all { k -> best - likeness(x, (bestLag + k / 2) / k) >= MIN_CONTRAST }
    }

    /** Normalised autocorrelation of [x] (mean 0) at [lag]. */
    private fun likeness(x: DoubleArray, lag: Int): Double {
        if (lag <= 0 || lag >= x.size) return 0.0
        var num = 0.0; var a = 0.0; var b = 0.0
        for (i in 0 until x.size - lag) { num += x[i] * x[i + lag]; a += x[i] * x[i]; b += x[i + lag] * x[i + lag] }
        val d = sqrt(a * b)
        return if (d <= 0) 0.0 else num / d
    }

    /** The samples at an even [RATE], by straight lines between them. Null when there is nothing to go by. */
    private fun resample(times: LongArray, values: FloatArray): DoubleArray? {
        if (times.size != values.size || times.size < 8) return null
        for (i in 1 until times.size) if (times[i] <= times[i - 1]) return null
        val span = (times.last() - times.first()) / 1e9
        if (span <= 0 || span > 30) return null
        val n = (span * RATE).toInt() + 1
        val out = DoubleArray(n)
        var j = 0
        for (i in 0 until n) {
            val t = times.first() + (i / RATE * 1e9).toLong()
            while (j < times.size - 2 && times[j + 1] < t) j++
            val t0 = times[j]; val t1 = times[j + 1]
            val f = ((t - t0).toDouble() / (t1 - t0)).coerceIn(0.0, 1.0)
            out[i] = values[j] + (values[j + 1] - values[j]) * f
        }
        return out
    }
}

/**
 * Whether what plays sound now is headphones, by Android's output device types ([android.media.AudioDeviceInfo]
 * numbers, passed in plainly): wired, USB headset, Bluetooth audio (A2DP, which may be a speaker) and Bluetooth LE
 * audio headsets.
 */
object Headphones {
    const val TYPE_WIRED_HEADSET = 3
    const val TYPE_WIRED_HEADPHONES = 4
    const val TYPE_BLUETOOTH_A2DP = 8
    const val TYPE_USB_HEADSET = 22
    const val TYPE_BLE_HEADSET = 26
    val TYPES = setOf(TYPE_WIRED_HEADSET, TYPE_WIRED_HEADPHONES, TYPE_BLUETOOTH_A2DP, TYPE_USB_HEADSET, TYPE_BLE_HEADSET)

    fun on(outputs: Collection<Int>): Boolean = outputs.any { it in TYPES }
}

/**
 * A name for a Wi-Fi network that says nothing about it: SHA-256 over a salt kept on this device and how the network
 * is set up (its gateway, address prefixes, DHCP server, search domains and DNS servers), never its name or where it
 * is. Two networks set up alike (two routers with factory settings) give the same id.
 */
object PlaceId {
    fun of(salt: String, gateway: String?, prefixes: Collection<String>, dhcp: String?, domains: String?, dns: Collection<String>): String? {
        if (gateway.isNullOrBlank() && prefixes.isEmpty()) return null
        val text = listOf(
            "g=" + gateway.orEmpty(),
            "p=" + prefixes.map { it.trim() }.sorted().joinToString(","),
            "d=" + dhcp.orEmpty(),
            "s=" + domains.orEmpty().trim().lowercase(),
            "n=" + dns.map { it.trim() }.sorted().joinToString(","),
        ).joinToString("\n")
        val digest = MessageDigest.getInstance("SHA-256").digest((salt + "\n" + text).toByteArray(Charsets.UTF_8))
        return digest.joinToString("") { "%02x".format(it) }.take(32)
    }
}

/** One event of Android's app use, as much as Routines look at: the package, the activity, when (ms), and whether it came to the front. */
data class UseEvent(val pkg: String, val cls: String, val at: Long, val front: Boolean)

/**
 * Android's app-use events ("Learn from all app use") folded into app opens, without Android. An activity coming to
 * the front is an open, several activities of one app in a row are one, and each is mapped to the app's launch
 * activity in the personal profile ([keys]: package to key, [launchers]: activity class to key). Not counted: the
 * launcher itself, apps it doesn't list, events up to [after] (already imported), and an open right after the launcher
 * was in front, which the launcher counted itself, unless it happened before the log began ([began], ms; 0: no log).
 */
object UsageFold {
    /** How much before the new events to read as well, to know what was in front when they start. */
    const val LOOK_BACK_MS = 3_600_000L

    fun opens(events: List<UseEvent>, keys: Map<String, String>, launchers: Map<String, String>, self: String, after: Long, began: Long): List<Pair<Long, String>> {
        val out = ArrayList<Pair<Long, String>>()
        var previous: String? = null
        for (e in events.sortedBy { it.at }) {
            if (!e.front) continue
            val was = previous
            previous = e.pkg
            if (e.pkg == was || e.pkg == self || e.at <= after) continue
            val key = launchers[e.cls]?.takeIf { e.pkg == keyPackage(it) } ?: keys[e.pkg] ?: continue
            if (was == self && began > 0 && e.at >= began) continue
            out += e.at to key
        }
        return out
    }

    /** The package of an app key ("pkg/.Activity#0"). */
    fun keyPackage(key: String): String = key.substringBefore('/')
}
