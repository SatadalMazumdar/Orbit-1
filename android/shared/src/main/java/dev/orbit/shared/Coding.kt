// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import java.time.Duration
import java.time.Instant
import java.time.LocalTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

/**
 * Coding mode (PROTOCOL 53) on a phone: control and status only. A PC reports [Device.codingMode] only while its
 * Coding mode feature is on; `coding_on` takes `value` minutes (none = until turned off), `coding_off` none.
 */
object Coding {
    /** One choice of the "Coding mode" sheet: [minutes] null = until turned off; [until] "HH:MM" is sent as minutes. */
    data class Choice(val label: String, val minutes: Int? = null, val until: String? = null)

    const val MORNING = "09:00"

    val CHOICES: List<Choice> = listOf(
        Choice("30 min", 30),
        Choice("1 hour", 60),
        Choice("2 hours", 120),
        Choice("Until $MORNING", until = MORNING),
        Choice("Until I turn it off"),
    )

    /** The PC shows Coding mode (its feature is on) and takes the actions. */
    fun offered(d: Device): Boolean = d.codingMode != null && Actions.CODING_ON in d.actions

    fun isOn(d: Device): Boolean = d.codingMode?.on == true

    /** Minutes from [now] to the next [hhmm] on this phone's clock (1..1440), or null when [hhmm] isn't a time. */
    fun minutesUntil(hhmm: String, now: Instant = Instant.now(), zone: ZoneId = ZoneId.systemDefault()): Int? {
        val t = runCatching { LocalTime.parse(hhmm) }.getOrNull() ?: return null
        val here = now.atZone(zone)
        var at = here.with(t).withSecond(0).withNano(0)
        if (!at.isAfter(here)) at = at.plusDays(1)
        val min = (Duration.between(here, at).seconds + 59) / 60
        return min.toInt().coerceIn(1, 1440)
    }

    /** The `value` minutes [c] sends with `coding_on` (null = no limit). */
    fun minutes(c: Choice, now: Instant = Instant.now(), zone: ZoneId = ZoneId.systemDefault()): Int? =
        c.until?.let { minutesUntil(it, now, zone) } ?: c.minutes

    /**
     * Status of a PC card: "Coding mode · auto", "Coding mode · until 09:00", "Coding mode · paused", plus
     * "96 W · ₹11 today" with a meter; "" while off (and not paused) or not reported.
     */
    fun line(cm: CodingMode?, now: Instant = Instant.now(), zone: ZoneId = ZoneId.systemDefault()): String {
        if (cm == null) return ""
        val paused = cm.source == "pause" || cm.pausedUntilInstant?.isAfter(now) == true
        if (!cm.on && !paused) return ""
        val until = cm.untilInstant?.takeIf { it.isAfter(now) }
        val how = when {
            paused -> "paused"
            cm.source == "auto" -> "auto"
            cm.source == "test" -> "test"
            until != null -> "until " + time(until, now, zone)
            else -> null
        }
        val watts = cm.watts?.let { "${Math.round(it)} W" }
        val cost = cm.costToday?.let { money(it, cm.currency) + " today" }
        return listOfNotNull("Coding mode", how, watts, cost).joinToString(" · ")
    }

    /**
     * The line under the device page's Coding mode chip, so the state shows even when the schedule runs it:
     * "On · auto", "On · until 09:00", "On", "On · test", "Paused", "On in 4:59" (auto turns it on then if nobody touches
     * the PC), "Off until 09:00" (turned off by hand: auto waits), "Off · auto" (the schedule turns it on by itself),
     * "Off"; "" when not reported.
     */
    fun chip(cm: CodingMode?, now: Instant = Instant.now(), zone: ZoneId = ZoneId.systemDefault()): String {
        if (cm == null) return ""
        if (cm.source == "pause" || cm.pausedUntilInstant?.isAfter(now) == true) return "Paused"
        if (!cm.on) {
            if (cm.hand == "off") return cm.handUntilInstant?.takeIf { it.isAfter(now) }?.let { "Off until " + time(it, now, zone) } ?: "Off"
            cm.autoAtInstant?.takeIf { it.isAfter(now) }?.let { return "On in " + countdown(java.time.Duration.between(now, it)) }
            return if (cm.schedule == "auto") "Off · auto" else "Off"
        }
        val until = cm.untilInstant?.takeIf { it.isAfter(now) }
        return when {
            cm.source == "auto" -> "On · auto"
            cm.source == "test" -> "On · test"
            until != null -> "On · until " + time(until, now, zone)
            else -> "On"
        }
    }

    /** The PC page's line: "No input for 12 min · away for 9 min", "No input for 3 min"; "" while in use. */
    fun presence(cm: CodingMode?, now: Instant = Instant.now()): String {
        if (cm == null) return ""
        fun since(at: Instant?): String? {
            if (at == null || at.isAfter(now)) return null
            val m = java.time.Duration.between(at, now).toMinutes()
            return if (m < 60) "$m min" else "${m / 60} h %02d min".format(m % 60)
        }
        return listOfNotNull(since(cm.idleSinceInstant)?.let { "No input for $it" }, since(cm.awaySinceInstant)?.let { "away for $it" })
            .joinToString(" · ")
    }

    /** A hand choice holds while the schedule is auto: "Back to auto" is offered. */
    fun canGoAuto(cm: CodingMode?): Boolean = cm != null && cm.schedule == "auto" && (cm.hand == "on" || cm.hand == "off")

    /** "4:59", "12:00", "1:02:03". */
    fun countdown(d: java.time.Duration): String {
        val s = maxOf(0L, (d.toMillis() + 999) / 1000)
        val h = s / 3600; val m = s % 3600 / 60; val sec = s % 60
        return if (h > 0) "%d:%02d:%02d".format(h, m, sec) else "%d:%02d".format(m, sec)
    }

    /** "09:00" today, "Mon 09:00" on another day. */
    private fun time(at: Instant, now: Instant, zone: ZoneId): String {
        val t = at.atZone(zone)
        val pattern = if (t.toLocalDate() == now.atZone(zone).toLocalDate()) "HH:mm" else "EEE HH:mm"
        return t.format(DateTimeFormatter.ofPattern(pattern, Locale.getDefault()))
    }

    /** "₹11", "₹0.4", "EUR 2.5". */
    private fun money(v: Double, currency: String?): String {
        val n = if (v >= 10) Math.round(v).toString() else String.format(Locale.US, "%.1f", v).removeSuffix(".0")
        return when (currency?.uppercase()) {
            null, "", "INR" -> "₹$n"
            "USD" -> "\$$n"
            "EUR" -> "€$n"
            "GBP" -> "£$n"
            else -> "$currency $n"
        }
    }
}
