// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import dev.orbit.shared.ControlRules.Service
import dev.orbit.shared.ControlRules.Wake
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * "Control from your PC" can't be turned back on after a switch (10 Dec 2026): one truth for the service, a wake that
 * waits for a rebinding service instead of asking to turn it on, a stuck stream replaced, a report retried.
 */
class ControlRulesTest {
    private val grace = ControlRules.BIND_GRACE_MS

    @Test fun oneTruth() {
        assertEquals(Service.ON, ControlRules.service(enabled = true, bound = true, unboundForMs = 0))
        assertEquals(Service.STARTING, ControlRules.service(enabled = true, bound = false, unboundForMs = 0))
        assertEquals(Service.STARTING, ControlRules.service(enabled = true, bound = false, unboundForMs = grace - 1))
        assertEquals(Service.NOT_RUNNING, ControlRules.service(enabled = true, bound = false, unboundForMs = grace))
        assertEquals(Service.OFF, ControlRules.service(enabled = false, bound = false, unboundForMs = 0))
        // turned off in settings: off, even while the old instance hasn't been unbound yet
        assertEquals(Service.OFF, ControlRules.service(enabled = false, bound = true, unboundForMs = 0))
    }

    @Test fun theReportSaysOnOnlyWhenConnected() {
        assertTrue(ControlRules.reportOn(Service.ON, previous = false, orbitOff = false))
        // a rebind (the old instance went, the new one is coming) is not an off-and-on
        assertTrue(ControlRules.reportOn(Service.STARTING, previous = true, orbitOff = false))
        // turned on for the first time: not "on" before Android connected it
        assertFalse(ControlRules.reportOn(Service.STARTING, previous = false, orbitOff = false))
        assertFalse(ControlRules.reportOn(Service.NOT_RUNNING, previous = true, orbitOff = false))
        assertFalse(ControlRules.reportOn(Service.OFF, previous = true, orbitOff = false))
        assertFalse(ControlRules.reportOn(Service.ON, previous = true, orbitOff = true))
    }

    @Test fun aWakeNeverAsksToTurnOnWhatIsOn() {
        assertEquals(Wake.OPEN, ControlRules.onWake(Service.ON))
        assertEquals(Wake.WAIT, ControlRules.onWake(Service.STARTING))
        assertEquals(Wake.NOT_RUNNING, ControlRules.onWake(Service.NOT_RUNNING))
        assertEquals(Wake.OFF, ControlRules.onWake(Service.OFF))
        assertNull(ControlRules.busyWhy(Service.ON, orbitOff = false))
        assertNull(ControlRules.busyWhy(Service.STARTING, orbitOff = false)) // waiting: say nothing yet
        assertEquals(ControlRules.SERVICE_OFF, ControlRules.busyWhy(Service.OFF, orbitOff = false))
        assertEquals(ControlRules.ORBIT_OFF, ControlRules.busyWhy(Service.ON, orbitOff = true))
        val stuck = assertNotNull(ControlRules.busyWhy(Service.NOT_RUNNING, orbitOff = false))
        assertTrue("off and on again" in stuck)
        assertFalse("turn on control" in stuck.lowercase().replace("turn it off and on", ""))
    }

    @Test fun aStuckStreamIsReplaced() {
        val dead = ControlRules.DEAD_MS
        assertTrue(ControlRules.keepSession(samePc = true, active = true, sinceLineMs = 0))
        assertTrue(ControlRules.keepSession(samePc = true, active = true, sinceLineMs = dead - 1))
        // after the PC closed it (a switch) the phone's side may still look active but hears nothing: replaced
        assertFalse(ControlRules.keepSession(samePc = true, active = true, sinceLineMs = dead))
        assertFalse(ControlRules.keepSession(samePc = true, active = false, sinceLineMs = 0))
        assertFalse(ControlRules.keepSession(samePc = false, active = true, sinceLineMs = 0))
    }

    @Test fun busyEveryCoupleOfSecondsNotOnce() {
        assertTrue(ControlRules.busyDue(null))
        assertFalse(ControlRules.busyDue(0))
        assertFalse(ControlRules.busyDue(ControlRules.BUSY_EVERY_MS - 1))
        assertTrue(ControlRules.busyDue(ControlRules.BUSY_EVERY_MS))
    }

    @Test fun aReportThatReachedNoPcIsTriedAgain() {
        val waits = (0 until 8).map { ControlRules.reportRetryMs(it, 0) }
        assertEquals(listOf(1_000L, 2_000L, 4_000L, 8_000L, 15_000L, 30_000L, 30_000L, 30_000L), waits)
        assertNull(ControlRules.reportRetryMs(3, ControlRules.REPORT_RETRY_FOR_MS))
        // the whole run: the first try plus every retry inside the window, never giving up after one failure
        var elapsed = 0L
        var tries = 1
        var attempt = 0
        while (true) {
            val w = ControlRules.reportRetryMs(attempt++, elapsed) ?: break
            elapsed += w
            tries++
        }
        assertTrue(tries > 20, "$tries tries")
        assertTrue(elapsed in ControlRules.REPORT_RETRY_FOR_MS until ControlRules.REPORT_RETRY_FOR_MS + 30_000L)

        assertTrue(ControlRules.reportReached(listOf("pc1", "pc2"), failed = listOf("pc1")))
        assertFalse(ControlRules.reportReached(listOf("pc1", "pc2"), failed = listOf("pc1", "pc2")))
        assertTrue(ControlRules.reportReached(emptyList(), failed = emptyList()))
    }

    /** Audit 5.1.0 mobile 1: a securely locked phone refuses every line that acts on the screen, not only the first pointer. */
    @Test fun aLockedPhoneRefusesInput() {
        val touch = MirrorCommands.TouchAction.DOWN
        listOf(ControlLines.Pointer(0.5f, 0.5f, 1), ControlLines.Wheel(0f, 1f), ControlLines.Key(29, false),
            ControlLines.Text("1234"), ControlLines.Touch(touch, 0.5f, 0.5f), ControlLines.NamedKey("notifications"),
            ControlLines.NamedKey("back"), ControlLines.NamedKey("home"), ControlLines.NamedKey("recents"))
            .forEach { assertTrue(ControlRules.refusedWhenLocked(it), "$it") }
        listOf(ControlLines.Hide, ControlLines.Ping(1), ControlLines.ClipGet, ControlLines.ScreenStop,
            ControlLines.NamedKey("power"), ControlLines.NamedKey("volume_up"), ControlLines.NamedKey("volume_down"))
            .forEach { assertFalse(ControlRules.refusedWhenLocked(it), "$it") }
    }
}
