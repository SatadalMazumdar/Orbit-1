// SPDX-License-Identifier: GPL-3.0-or-later

package dev.orbit.shared

import java.time.Duration
import java.time.Instant

/** PROTOCOL 26.6: the routine about to run on a PC, as the line under its ring ("Sleep Desk PC in 4:12"). */
object ComingUp {
    /**
     * The soonest routine of [d] still ahead at [now]. Entries that are another device's `pending` timer are left out:
     * that device's own line shows the timer already.
     */
    fun nearest(d: Device, now: Instant = Instant.now()): Upcoming? =
        if (!d.online) null
        else d.upcoming.filter { it.pending.isNullOrEmpty() && it.what.isNotBlank() && it.atInstant?.isAfter(now) == true }
            .minByOrNull { it.atInstant!! }

    /** "Sleep Desk PC in 4:12"; "" once it is due. */
    fun text(u: Upcoming?, now: Instant = Instant.now()): String {
        val at = u?.atInstant?.takeIf { it.isAfter(now) } ?: return ""
        return u.what + " in " + Coding.countdown(Duration.between(now, at))
    }
}
