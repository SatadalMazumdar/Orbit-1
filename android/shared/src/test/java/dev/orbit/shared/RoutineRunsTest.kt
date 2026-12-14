// SPDX-License-Identifier: GPL-3.0-or-later

package dev.orbit.shared

import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant
import java.time.ZoneId
import java.time.ZoneOffset

class RoutineRunsTest {
    private val now = Instant.parse("2026-12-14T18:30:00Z")
    private val utc: ZoneId = ZoneOffset.UTC

    private fun run(time: String, id: String, name: String = id, ok: Boolean = true, message: String = "done") =
        RuleRun(time, id, name, "Pixel 8 left home", ok, message)

    @Test fun parsesTheLogAndSurvivesJunk() {
        val runs = RoutineRuns.parse(
            """{"runs":[{"time":"2026-12-14T18:04:00Z","ruleId":"r:1","name":"Leave home","trigger":"Pixel 8 left home",
               "ok":false,"message":"1 of 3 done · Desk lamp is offline","extra":1}]}""",
        )
        assertEquals(1, runs.size)
        assertEquals("r:1", runs[0].ruleId)
        assertFalse(runs[0].ok)
        assertEquals(Instant.parse("2026-12-14T18:04:00Z"), runs[0].at)
        assertEquals(emptyList<RuleRun>(), RoutineRuns.parse("""{"runs":[]}"""))
        listOf(null, "", "{", "[]", "42").forEach { assertEquals(it, emptyList<RuleRun>(), RoutineRuns.parse(it)) }
        assertEquals(3, RoutineRuns.parseLog("""{"runs":[],"routines":3,"awaySince":"2026-12-14T12:34:00Z"}""").routines)
        assertEquals(0, RoutineRuns.parseLog("""{"runs":[]}""").routines) // an older PC
        assertEquals(0, RoutineRuns.parseLog("{").routines)
    }

    @Test fun mergesPcsNewestFirstAndDedupes() {
        val desk = listOf(run("2026-12-14T18:04:00Z", "r:1"), run("2026-12-14T09:00:00Z", "r:2"))
        val laptop = listOf(run("2026-12-14T18:10:00Z", "r:9"), run("2026-12-14T18:04:00Z", "r:1"), run("not a time", "r:3"))
        val merged = RoutineRuns.merge(mapOf("desk" to desk, "laptop" to laptop))
        assertEquals(listOf("r:9", "r:1", "r:2"), merged.map { it.run.ruleId })
        assertEquals("laptop", merged[0].pcId)
        // Same time, other routine: both stay.
        val two = RoutineRuns.merge(mapOf("a" to listOf(run("2026-12-14T18:04:00Z", "r:1")), "b" to listOf(run("2026-12-14T18:04:00Z", "r:2"))))
        assertEquals(2, two.size)
    }

    @Test fun recentKeepsTheLastDayAtMostFour() {
        val runs = RoutineRuns.merge(
            mapOf(
                "pc" to listOf(
                    run("2026-12-14T18:40:00Z", "ahead"), // 10 min ahead: a broken clock, left out
                    run("2026-12-14T18:33:00Z", "skew"), // 3 min ahead: counts
                    run("2026-12-14T18:29:00Z", "a"), run("2026-12-14T17:00:00Z", "b"),
                    run("2026-12-14T08:00:00Z", "c"), run("2026-12-13T18:31:00Z", "d"),
                    run("2026-12-13T18:29:00Z", "old"),
                ),
            ),
        )
        assertEquals(listOf("skew", "a", "b", "c"), RoutineRuns.recent(runs, now).map { it.run.ruleId })
        assertEquals(listOf("skew", "a", "b", "c", "d"), RoutineRuns.recent(runs, now, max = 10).map { it.run.ruleId })
        assertEquals(emptyList<PcRun>(), RoutineRuns.recent(emptyList(), now))
    }

    @Test fun wordsOfARun() {
        val r = run("2026-12-14T18:26:00Z", "r:1", "  ")
        assertEquals("Routine", RoutineRuns.title(r))
        assertEquals("Pixel 8 left home · 4 min ago", RoutineRuns.line(r, now))
        assertEquals("Pixel 8 left home · just now", RoutineRuns.line(r.copy(time = "2026-12-14T18:32:00Z"), now))
        assertEquals("Pixel 8 left home · 2 h ago", RoutineRuns.line(r.copy(time = "2026-12-14T16:00:00Z"), now))
        assertNull(RoutineRuns.failure(r))
        assertEquals("1 of 3 done · Desk lamp is offline", RoutineRuns.failure(r.copy(ok = false, message = "1 of 3 done · Desk lamp is offline")))
        assertEquals("Didn’t finish", RoutineRuns.failure(r.copy(ok = false, message = "")))
        listOf(RoutineRuns.title(r), RoutineRuns.failure(r.copy(ok = false, message = ""))!!).forEach {
            assertEquals(it, emptyList<String>(), Features.wordProblems(it))
        }
    }

    @Test fun presenceLineOnlyOnceDecided() {
        val since = Instant.parse("2026-12-14T18:04:00Z").toEpochMilli()
        assertEquals("Away since 18:04", RoutineRuns.presenceLine(HomePresence(home = false, since = since), true, now, utc))
        assertEquals("Home since 18:04", RoutineRuns.presenceLine(HomePresence(home = true, since = since), true, now, utc))
        // Another day: with the day's name (it follows the locale).
        val older = RoutineRuns.presenceLine(HomePresence(home = true, since = Instant.parse("2026-12-12T07:15:00Z").toEpochMilli()), true, now, utc)!!
        assertTrue(older, older.startsWith("Home since ") && older.endsWith(" 07:15") && older.length > "Home since 07:15".length)
        assertNull(RoutineRuns.presenceLine(HomePresence(), true, now, utc)) // never decided
        assertNull(RoutineRuns.presenceLine(HomePresence(home = false, since = since), false, now, utc)) // no home Wi-Fi
        assertNull(RoutineRuns.presenceLine(HomePresence(home = false, since = 0), true, now, utc))
        assertNull(RoutineRuns.presenceLine(HomePresence(home = false, since = now.plusSeconds(3600).toEpochMilli()), true, now, utc))
    }

    @Test fun soonestAcrossPcs() {
        val json = Json { ignoreUnknownKeys = true }
        val desk = json.decodeFromString<Device>(
            """{"id":"desk","name":"Desk","agent":true,"online":true,"upcoming":[{"rule":"r:1","name":"Bed","what":"Sleep Desk","at":"2026-12-14T19:00:00Z"}]}""",
        )
        val lap = json.decodeFromString<Device>(
            """{"id":"lap","name":"Laptop","agent":true,"online":true,"upcoming":[{"rule":"r:2","name":"Off","what":"Shut down Laptop","at":"2026-12-14T18:40:00Z"}]}""",
        )
        val off = lap.copy(id = "off", online = false)
        assertEquals("lap", RoutineRuns.soonest(listOf(desk, lap, off), now)?.id)
        assertEquals("desk", RoutineRuns.soonest(listOf(desk, off), now)?.id)
        assertNull(RoutineRuns.soonest(listOf(desk), Instant.parse("2026-12-14T19:01:00Z")))
    }

    @Test fun shownAndRefused() {
        assertFalse(RoutineRuns.shown(featureOn = false, routines = 3, recent = 2, comingUp = true))
        assertFalse(RoutineRuns.shown(featureOn = true, routines = 0, recent = 0, comingUp = false))
        assertTrue(RoutineRuns.shown(featureOn = true, routines = 1, recent = 0, comingUp = false))
        assertTrue(RoutineRuns.shown(featureOn = true, routines = 0, recent = 1, comingUp = false))
        assertTrue(RoutineRuns.shown(featureOn = true, routines = 0, recent = 0, comingUp = true))
        listOf(401, 404).forEach { assertTrue(RoutineRuns.refused(it)) }
        listOf(0, 403, 408, 409, 500, 502).forEach { assertFalse(RoutineRuns.refused(it)) }
        assertTrue(RoutineRuns.forbidden(403))
        listOf(0, 401, 404, 500).forEach { assertFalse(RoutineRuns.forbidden(it)) }
    }
}
