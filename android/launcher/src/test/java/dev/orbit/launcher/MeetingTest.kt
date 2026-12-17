// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher

import dev.orbit.launcher.home.CalendarEvent
import dev.orbit.launcher.home.NextMeeting
import java.time.LocalDateTime
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** The one meeting under the clock. */
class MeetingTest {
    private val now = LocalDateTime.of(2026, 12, 18, 9, 50)
    private fun ev(id: Long, title: String, from: LocalDateTime, mins: Long, allDay: Boolean = false, declined: Boolean = false) =
        CalendarEvent(id, title, from, from.plusMinutes(mins), allDay, declined)

    @Test fun theOneOnNowBeatsTheNext() {
        val block = ev(1, "Focus", now.minusHours(2), 240)
        val standup = ev(2, "Standup", now.minusMinutes(5), 15)
        val next = ev(3, "Review", now.plusMinutes(10), 30)
        assertEquals(2L, NextMeeting.pick(listOf(block, next, standup), now)?.id)
        assertEquals("Standup · now, until 10:00", NextMeeting.line(listOf(standup, next), now, h24 = true)?.text)
        assertTrue(NextMeeting.line(listOf(standup), now, true)!!.now)
    }

    @Test fun elseTheNextToStart() {
        val later = ev(1, "Lunch", now.plusHours(3), 60)
        val soon = ev(2, "Review", now.plusMinutes(12), 30)
        assertEquals(2L, NextMeeting.pick(listOf(later, soon), now)?.id)
        assertEquals("Review · in 12 min", NextMeeting.line(listOf(later, soon), now, true)?.text)
        assertEquals("Lunch · 12:50", NextMeeting.line(listOf(later), now, true)?.text)
        assertEquals("Lunch · 12:50 PM", NextMeeting.line(listOf(later), now, false)?.text)
        assertEquals("Call · tomorrow 08:00", NextMeeting.line(listOf(ev(3, "Call", now.plusDays(1).withHour(8).withMinute(0), 30)), now, true)?.text)
        assertEquals("Call · starting", NextMeeting.line(listOf(ev(3, "Call", now.plusSeconds(20), 30)), now, true)?.text)
    }

    @Test fun allDayDeclinedOverAndFarAwayDontCount() {
        val events = listOf(
            ev(1, "Holiday", now.toLocalDate().atStartOfDay(), 1440, allDay = true),
            ev(2, "Skipped", now.plusMinutes(5), 30, declined = true),
            ev(3, "Done", now.minusHours(1), 30),
            ev(4, "Next week", now.plusDays(3), 30),
        )
        assertNull(NextMeeting.pick(events, now))
        assertNull(NextMeeting.line(emptyList(), now, true))
    }

    @Test fun aBlankOrLongTitleStaysOneShortLine() {
        assertEquals("Busy · in 5 min", NextMeeting.line(listOf(ev(1, "  ", now.plusMinutes(5), 30)), now, true)?.text)
        val long = NextMeeting.line(listOf(ev(1, "x".repeat(200), now.plusMinutes(5), 30)), now, true)!!.text
        assertTrue(long.length < 80, long)
        assertEquals("A B · in 5 min", NextMeeting.line(listOf(ev(1, "A\n  B", now.plusMinutes(5), 30)), now, true)?.text)
    }
}
