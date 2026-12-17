// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.home

import java.time.Duration
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter
import java.util.Locale

/** One calendar event instance as the phone's calendar has it. [declined]: the user said no to it. */
data class CalendarEvent(
    val id: Long,
    val title: String,
    val begin: LocalDateTime,
    val end: LocalDateTime,
    val allDay: Boolean = false,
    val declined: Boolean = false,
)

/** The one meeting home shows: the line and what the screen reader says. */
data class MeetingLine(val event: CalendarEvent, val text: String, val now: Boolean)

/**
 * The next meeting, without Android. Only one: the one on now, else the next to start within [HORIZON_H] hours. An
 * all-day event isn't a meeting, nor is one declined, nor one already over.
 */
object NextMeeting {
    const val HORIZON_H = 36L

    fun pick(events: List<CalendarEvent>, now: LocalDateTime): CalendarEvent? {
        val real = events.filter { !it.allDay && !it.declined && it.end.isAfter(now) && it.end.isAfter(it.begin) }
        // On now: the one that started last (a meeting that just began beats an all-morning block).
        real.filter { !it.begin.isAfter(now) }.maxByOrNull { it.begin }?.let { return it }
        return real.filter { it.begin.isAfter(now) && !it.begin.isAfter(now.plusHours(HORIZON_H)) }.minWithOrNull(compareBy({ it.begin }, { it.end }))
    }

    /**
     * "Standup · now, until 10:30", "Standup · in 12 min", "Standup · 14:00", "Standup · tomorrow 9:00". Within the
     * hour the minutes count down; [h24] picks the clock.
     */
    fun line(events: List<CalendarEvent>, now: LocalDateTime, h24: Boolean): MeetingLine? {
        val e = pick(events, now) ?: return null
        val title = e.title.replace(Regex("\\s+"), " ").trim().ifEmpty { "Busy" }.let { if (it.length > 60) it.take(59).trimEnd() + "…" else it }
        val fmt = DateTimeFormatter.ofPattern(if (h24) "HH:mm" else "h:mm a", Locale.ENGLISH)
        if (!e.begin.isAfter(now)) return MeetingLine(e, "$title · now, until ${e.end.format(fmt)}", true)
        val mins = Duration.between(now, e.begin).toMinutes()
        val whenText = when {
            mins < 1 -> "starting"
            mins < 60 -> "in $mins min"
            e.begin.toLocalDate() == now.toLocalDate() -> e.begin.format(fmt)
            e.begin.toLocalDate() == now.toLocalDate().plusDays(1) -> "tomorrow " + e.begin.format(fmt)
            else -> e.begin.format(DateTimeFormatter.ofPattern("EEE ", Locale.ENGLISH)) + e.begin.format(fmt)
        }
        return MeetingLine(e, "$title · $whenText", false)
    }
}
