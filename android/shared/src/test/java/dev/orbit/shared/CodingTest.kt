// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import java.time.Instant
import java.time.ZoneId
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** Coding mode on phones (PROTOCOL 53): wire parsing, the PC card status text, the toggle and the "until" minutes. */
class CodingTest {
    private val zone = ZoneId.of("Asia/Kolkata")
    private val now = Instant.parse("2026-12-13T14:00:00Z") // 19:30 in Kolkata

    @Test fun parsesStatusAndDevice() {
        val st = OrbitJson.decodeFromString<Status>(
            """{"id":"a","codingMode":{"on":true,"source":"manual","until":"2026-12-14T03:30:00Z","schedule":"auto",
               "watts":96.4,"costToday":11.2,"currency":"INR","needsAdmin":true,"future":1}}""",
        )
        val cm = st.codingMode!!
        assertTrue(cm.on)
        assertEquals("manual", cm.source)
        assertEquals("auto", cm.schedule)
        assertEquals(Instant.parse("2026-12-14T03:30:00Z"), cm.untilInstant)
        assertEquals(96.4, cm.watts)
        assertEquals(true, cm.needsAdmin)
        val d = OrbitJson.decodeFromString<Device>("""{"id":"a","codingMode":{"on":false,"schedule":"off"}}""")
        assertFalse(d.codingMode!!.on)
        assertNull(d.codingMode!!.watts)
        assertNull(OrbitJson.decodeFromString<Device>("""{"id":"a"}""").codingMode) // feature off / older agent
    }

    @Test fun chipText() {
        fun chip(cm: CodingMode?) = Coding.chip(cm, now, zone)
        assertEquals("", chip(null))
        assertEquals("Off · auto", chip(CodingMode(on = false, schedule = "auto")))
        assertEquals("Off", chip(CodingMode(on = false, schedule = "manual")))
        assertEquals("Off", chip(CodingMode(on = false, schedule = "off")))
        assertEquals("On · auto", chip(CodingMode(on = true, source = "auto", schedule = "auto")))
        assertEquals("On · test", chip(CodingMode(on = true, source = "test")))
        assertEquals("On · until 22:00", chip(CodingMode(on = true, source = "manual", until = "2026-12-13T16:30:00Z")))
        assertEquals("On", chip(CodingMode(on = true, source = "manual", until = "2026-12-13T03:30:00Z")))
        assertEquals("Paused", chip(CodingMode(on = false, source = "pause", schedule = "auto", pausedUntil = "2026-12-13T14:20:00Z")))
        // off by hand: auto waits until then; auto about to turn it on: a countdown
        assertEquals("Off until Mon 09:00", chip(CodingMode(on = false, schedule = "auto", hand = "off", handUntil = "2026-12-14T03:30:00Z")))
        assertEquals("On in 7:00", chip(CodingMode(on = false, schedule = "auto", autoAt = "2026-12-13T14:07:00Z")))
        assertEquals("Off · auto", chip(CodingMode(on = false, schedule = "auto", autoAt = "2026-12-13T13:00:00Z")))
        assertTrue(Coding.canGoAuto(CodingMode(on = false, schedule = "auto", hand = "off")))
        assertFalse(Coding.canGoAuto(CodingMode(on = false, schedule = "manual", hand = "off")))
        assertEquals("1:02:03", Coding.countdown(java.time.Duration.ofSeconds(3723)))
        assertEquals("No input for 12 min · away for 9 min",
            Coding.presence(CodingMode(idleSince = "2026-12-13T13:48:00Z", awaySince = "2026-12-13T13:51:00Z"), now))
        assertEquals("No input for 1 h 05 min", Coding.presence(CodingMode(idleSince = "2026-12-13T12:55:00Z"), now))
        assertEquals("", Coding.presence(CodingMode(), now))
    }

    @Test fun statusText() {
        fun line(cm: CodingMode?) = Coding.line(cm, now, zone)
        assertEquals("", line(null))
        assertEquals("", line(CodingMode(on = false, schedule = "auto")))
        assertEquals("Coding mode · auto", line(CodingMode(on = true, source = "auto")))
        assertEquals("Coding mode", line(CodingMode(on = true, source = "manual")))
        // an "until" already past (09:00 today, it is 19:30) says nothing about the time
        assertEquals("Coding mode", line(CodingMode(on = true, source = "manual", until = "2026-12-13T03:30:00Z")))
        assertEquals("Coding mode · until 22:00", line(CodingMode(on = true, source = "manual", until = "2026-12-13T16:30:00Z")))
        assertEquals("Coding mode · until Mon 09:00", line(CodingMode(on = true, source = "manual", until = "2026-12-14T03:30:00Z")))
        assertEquals("Coding mode · paused", line(CodingMode(on = false, source = "pause", pausedUntil = "2026-12-13T14:20:00Z")))
        assertEquals("Coding mode · paused", line(CodingMode(on = true, pausedUntil = "2026-12-13T14:20:00Z")))
        assertEquals("Coding mode · auto · 96 W · ₹11 today", line(CodingMode(on = true, source = "auto", watts = 96.4, costToday = 11.2, currency = "INR")))
        assertEquals("Coding mode · auto · 80 W · ₹0.4 today", line(CodingMode(on = true, source = "auto", watts = 80.0, costToday = 0.4)))
    }

    @Test fun untilMinutes() {
        assertEquals(810, Coding.minutesUntil("09:00", now, zone)) // 19:30 → 09:00 tomorrow
        assertEquals(30, Coding.minutesUntil("20:00", now, zone))
        assertEquals(1440, Coding.minutesUntil("19:30", now, zone)) // now: the next one, a day later
        assertNull(Coding.minutesUntil("nine", now, zone))
        assertEquals(listOf(30, 60, 120, 810, null), Coding.CHOICES.map { Coding.minutes(it, now, zone) })
        assertEquals(listOf("30 min", "1 hour", "2 hours", "Until 09:00", "Until I turn it off"), Coding.CHOICES.map { it.label })
    }

    @Test fun toggle() {
        val pc = Device("a1", "Desk PC", "pc", source = "agent", agent = true, online = true,
            actions = listOf("lock", "coding_on", "coding_off"), codingMode = CodingMode(on = false, schedule = "auto"))
        assertTrue(Coding.offered(pc))
        assertFalse(Coding.offered(pc.copy(codingMode = null))) // feature off on the PC
        assertTrue(Actions.CODING in Quick.deviceActions(pc))
        assertFalse(Actions.CODING_ON in Actions.forDevice(pc).map { it.id }) // never a grid tile
        val q = QuickAction.OnDevice("a1", Actions.CODING)
        assertEquals(q, Quick.parse("dev:coding:a1"))
        assertEquals(listOf("a1" to "coding_on"), Quick.targets(q, listOf(pc)))
        val on = pc.copy(codingMode = CodingMode(on = true, source = "auto"))
        assertEquals(listOf("a1" to "coding_off"), Quick.targets(q, listOf(on)))
        assertEquals("Desk PC", Quick.codingSubtitle(pc, now, zone))
        assertEquals("Desk PC · auto", Quick.codingSubtitle(on, now, zone))
        assertEquals("Desk PC · on", Quick.codingSubtitle(pc.copy(codingMode = CodingMode(on = true, source = "manual")), now, zone))
        assertEquals("Coding mode · Desk PC · auto", Quick.describe(q, listOf(on), emptyList()).name)
        assertTrue(Quick.canRun(pc, Actions.CODING))
        assertFalse(Quick.canRun(pc.copy(online = false), Actions.CODING))
    }
}
