// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher

import dev.orbit.launcher.apps.History
import dev.orbit.launcher.apps.Suggest
import dev.orbit.launcher.routine.Activity
import dev.orbit.launcher.routine.ActivityCodec
import dev.orbit.launcher.routine.ActivityLog
import dev.orbit.launcher.routine.Cell
import dev.orbit.launcher.routine.Headphones
import dev.orbit.launcher.routine.Moment
import dev.orbit.launcher.routine.NotNow
import dev.orbit.launcher.routine.PlaceId
import dev.orbit.launcher.routine.Quiet
import dev.orbit.launcher.routine.UsageFold
import dev.orbit.launcher.routine.UseEvent
import dev.orbit.launcher.routine.Walking
import dev.orbit.launcher.routine.localMinutes
import java.time.LocalDateTime
import kotlin.math.PI
import kotlin.math.sin
import kotlin.random.Random
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** The activity log, its codec and the signals Routines read, all without Android. */
class ActivityTest {
    private val now = LocalDateTime.of(2025, 3, 3, 10, 30)
    private val today = now.toLocalDate().toEpochDay()

    @Test fun recordsCountsPerHourWithoutMinutesOrPlaces() {
        var log = Activity.record(ActivityLog(), "a/b#0", now, moving = true, headphones = false)
        log = Activity.record(log, "a/b#0", now.plusMinutes(20), moving = true, headphones = false)
        log = Activity.record(log, "a/b#0", now, moving = false, headphones = true)
        assertEquals(mapOf(Cell(today, 10, "a/b#0", true, false) to 2, Cell(today, 10, "a/b#0", false, true) to 1), log.cells)
        assertEquals(localMinutes(now), log.began)
        assertEquals(log, Activity.record(log, "", now, false, false)) // nothing to record
    }

    @Test fun sixtyDaysOnWriteAndOnRead() {
        var log = Activity.record(ActivityLog(), "old", now.minusDays(60), false, false)
        log = Activity.record(log, "edge", now.minusDays(59), false, false)
        assertEquals(setOf("old", "edge"), log.cells.keys.map { it.key }.toSet()) // as of 60 days ago, both are recent
        // a write today drops what is older than 60 days
        val written = Activity.record(log, "new", now, false, false)
        assertEquals(setOf("edge", "new"), written.cells.keys.map { it.key }.toSet())
        // a read today ignores it even if it is still stored
        val raw = ActivityCodec.encode(log)
        assertEquals(setOf("edge"), ActivityCodec.decode(raw, today).cells.keys.map { it.key }.toSet())
        assertEquals(emptySet(), ActivityCodec.decode(raw, today + 59).cells.keys.map { it.key }.toSet())
        assertEquals(setOf("edge"), Activity.recent(log, today).cells.keys.map { it.key }.toSet())
        // and a day far ahead (the clock was set back) isn't read either
        val ahead = Activity.record(ActivityLog(), "future", now.plusDays(5), false, false)
        assertTrue(ActivityCodec.decode(ActivityCodec.encode(ahead), today).cells.isEmpty())
        // the six forget what is older than 60 days too
        val minute = 29_000_000L
        val h = Suggest.launched(History(), "x", minute - 61 * 1440, 1)
        assertEquals(0.0, Suggest.scores(Suggest.Input(minute, 1, listOf(Suggest.Candidate("x", "p")), h)).getValue("x"))
        assertTrue(Suggest.launched(h, "y", minute, 1).apps.keys == setOf("y"))
        assertEquals(History(), Suggest.recent(h, minute))
    }

    @Test fun codecRoundTripAndGarbage() {
        var log = ActivityLog()
        for (d in 0..10L) log = Activity.record(log, "k ${d % 3}/a#0", now.minusDays(10 - d).withHour((d % 24).toInt()), d % 2 == 0L, d % 3 == 0L, (d + 1).toInt())
        assertEquals(log, ActivityCodec.decode(ActivityCodec.encode(log), today))
        listOf(null, "", "2\nb 1", "garbage", "1\nc 1 2 3", "1\nk a\nc x 1 0 0 1", "1\nk a\nc ${today} 99 0 0 1", "1\nk a\nc ${today} 1 9 0 1", "1\nk a\nc ${today} 1 0 7 1",
            "1\nk a\nc ${today} 1 0 0 -4", "1\nb -5\n\u0000", "1\nk\nc ${today} 1 0 0 1").forEach {
            assertTrue(ActivityCodec.decode(it, today).cells.isEmpty(), it.toString())
        }
        // counts stay in range
        assertEquals(Activity.MAX_COUNT, ActivityCodec.decode("1\nk a\nc $today 1 0 0 99999999", today).cells.values.single())
        // Not now memory
        val q = Quiet(listOf(NotNow(Moment.Work, localMinutes(now) - 60)), mapOf(Moment.Study to mapOf(9 to localMinutes(now) - 100)), mapOf(Moment.Move to localMinutes(now) + 50))
        assertEquals(q, ActivityCodec.decodeQuiet(ActivityCodec.encode(q), localMinutes(now)))
        assertEquals(Quiet(), ActivityCodec.decodeQuiet("1\nn nope 5\no work x\ns work\nn work 999999999999999999", localMinutes(now)))
        assertEquals(Quiet(), ActivityCodec.decodeQuiet("garbage", 0))
        // a snooze that ended is dropped on read
        assertTrue(ActivityCodec.decodeQuiet(ActivityCodec.encode(q), localMinutes(now) + 60).snoozed.isEmpty())
    }

    @Test fun theLogStaysSmall() {
        var log = ActivityLog()
        val opens = (0 until 600).map { now.minusHours(it.toLong()) to "app${it % 450}" }
        log = Activity.recordAll(log, opens, today)
        assertTrue(log.cells.keys.map { it.key }.toSet().size <= Activity.MAX_KEYS)
        val big = Activity.recordAll(ActivityLog(), (0 until 59 * 24).flatMap { h -> (0 until 6).map { now.minusHours(h.toLong()) to "k$it" } }, today)
        assertTrue(big.cells.size <= Activity.MAX_CELLS)
        assertEquals(today, big.cells.keys.maxOf { it.day }) // the newest days are the ones kept
        // uninstalled apps are pruned
        assertEquals(setOf("k1"), Activity.prune(big, setOf("k1")).cells.keys.map { it.key }.toSet())
    }

    /** A synthetic accelerometer: gravity plus [signal] at 50 Hz for [seconds], with a little noise. */
    private fun sensor(seconds: Double = 2.5, rate: Double = 50.0, signal: (Double) -> Double): Pair<LongArray, FloatArray> {
        val n = (seconds * rate).toInt()
        val r = Random(7)
        val t = LongArray(n) { 1_000_000_000L + (it / rate * 1e9).toLong() + r.nextLong(0, 2_000_000) }
        val v = FloatArray(n) { (9.81 + signal(it / rate) + r.nextDouble(-0.08, 0.08)).toFloat() }
        return t to v
    }

    @Test fun walkingAndNotWalking() {
        // steps at 1.5, 1.9 and 2.6 Hz
        for (hz in listOf(1.5, 1.9, 2.6)) {
            val (t, v) = sensor { s -> 2.4 * sin(2 * PI * hz * s) + 0.6 * sin(4 * PI * hz * s) }
            assertTrue(Walking.walking(t, v), "$hz Hz")
        }
        // held still, or on a table
        sensor { 0.0 }.let { (t, v) -> assertFalse(Walking.walking(t, v)) }
        // one bump on the table
        sensor { s -> if (s in 1.0..1.06) 8.0 else 0.0 }.let { (t, v) -> assertFalse(Walking.walking(t, v)) }
        // one shake
        sensor { s -> if (s in 0.8..1.3) 7 * sin(2 * PI * 6 * s) else 0.0 }.let { (t, v) -> assertFalse(Walking.walking(t, v)) }
        // a car or a train: fast and faint
        sensor { s -> 0.35 * sin(2 * PI * 14 * s) + 0.25 * sin(2 * PI * 23 * s) }.let { (t, v) -> assertFalse(Walking.walking(t, v)) }
        // rough road: strong, but noise, not steps
        val r = Random(3)
        sensor { r.nextDouble(-2.5, 2.5) }.let { (t, v) -> assertFalse(Walking.walking(t, v)) }
        // the phone slowly turned in the hand
        sensor { s -> 2.0 * s }.let { (t, v) -> assertFalse(Walking.walking(t, v)) }
        // shaken hard and fast
        sensor { s -> 6.0 * sin(2 * PI * 5 * s) }.let { (t, v) -> assertFalse(Walking.walking(t, v)) }
        // too short, out of order, or nothing
        sensor(0.6) { s -> 2.4 * sin(2 * PI * 2 * s) }.let { (t, v) -> assertFalse(Walking.walking(t, v)) }
        assertFalse(Walking.walking(LongArray(0), FloatArray(0)))
        sensor { s -> 2.4 * sin(2 * PI * 2 * s) }.let { (t, v) -> assertFalse(Walking.walking(t.reversedArray(), v)) }
    }

    @Test fun headphonesAndPlaces() {
        assertTrue(Headphones.on(listOf(2, Headphones.TYPE_WIRED_HEADPHONES)))
        assertTrue(Headphones.on(listOf(Headphones.TYPE_BLUETOOTH_A2DP)))
        assertFalse(Headphones.on(listOf(2 /* the phone's speaker */, 1)))
        val a = PlaceId.of("salt", "192.168.1.1", listOf("192.168.1.0/24"), "192.168.1.1", null, listOf("192.168.1.1"))!!
        assertEquals(32, a.length)
        assertEquals(a, PlaceId.of("salt", "192.168.1.1", listOf("192.168.1.0/24"), "192.168.1.1", "", listOf("192.168.1.1")))
        assertNotEquals(a, PlaceId.of("other salt", "192.168.1.1", listOf("192.168.1.0/24"), "192.168.1.1", null, listOf("192.168.1.1")))
        assertNotEquals(a, PlaceId.of("salt", "10.0.0.1", listOf("10.0.0.0/24"), "10.0.0.1", null, listOf("10.0.0.1")))
        // the order Android lists DNS servers in doesn't matter
        assertEquals(PlaceId.of("s", "g", listOf("p"), null, null, listOf("1", "2")), PlaceId.of("s", "g", listOf("p"), null, null, listOf("2", "1")))
        assertNull(PlaceId.of("salt", null, emptyList(), null, null, emptyList()))
        assertFalse(a.contains("192"))
    }

    @Test fun usageEventsFoldIntoOpens() {
        val keys = mapOf("com.a" to "com.a/.Main#0", "com.b" to "com.b/.Main#0", "com.c" to "com.c/.Main#0")
        val launchers = mapOf("com.a.Main" to "com.a/.Main#0", "com.b.Main" to "com.b/.Main#0", "com.c.Main" to "com.c/.Main#0")
        val self = "dev.orbit.launcher"
        val events = listOf(
            UseEvent("com.a", "com.a.Main", 100, true),
            UseEvent("com.a", "com.a.Settings", 110, true), // the same app, another screen: one open
            UseEvent("com.a", "com.a.Settings", 115, false),
            UseEvent(self, "dev.orbit.launcher.LauncherActivity", 200, true),
            UseEvent("com.b", "com.b.Main", 210, true), // opened from the launcher, which counted it: skipped
            UseEvent("com.c", "com.c.Other", 300, true), // from b (a link, a share): counted, under its launch activity
            UseEvent("com.unknown", "x", 400, true), // not an app the launcher lists
            UseEvent("com.a", "com.a.Main", 500, true),
        )
        assertEquals(listOf(100L to "com.a/.Main#0", 300L to "com.c/.Main#0", 500L to "com.a/.Main#0"), UsageFold.opens(events, keys, launchers, self, after = 0, began = 150))
        // before the log began, an open from the launcher wasn't counted by it: it is imported
        assertEquals(listOf(100L, 210L, 300L, 500L), UsageFold.opens(events, keys, launchers, self, after = 0, began = 250).map { it.first })
        assertEquals(listOf(100L, 210L, 300L, 500L), UsageFold.opens(events, keys, launchers, self, after = 0, began = 0).map { it.first })
        // what was imported before isn't imported again
        assertEquals(listOf(300L, 500L), UsageFold.opens(events, keys, launchers, self, after = 210, began = 150).map { it.first })
        // the order Android gives them in doesn't matter
        assertEquals(UsageFold.opens(events, keys, launchers, self, 0, 150), UsageFold.opens(events.reversed(), keys, launchers, self, 0, 150))
        // an import starts where the last one ended, right after the launcher came to the front: the look back shows it was there
        assertEquals(emptyList(), UsageFold.opens(listOf(UseEvent(self, "L", 900, true), UseEvent("com.a", "x", 1000, true)), keys, launchers, self, after = 950, began = 1))
        assertEquals("com.a", UsageFold.keyPackage("com.a/.Main#0"))
    }
}
