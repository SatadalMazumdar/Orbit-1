// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import dev.orbit.app.data.PcCommands
import dev.orbit.shared.CommandRun
import dev.orbit.shared.Device
import dev.orbit.shared.OrbitOff
import dev.orbit.shared.PhoneCommand
import dev.orbit.shared.PhoneRun
import dev.orbit.shared.RunCommands
import dev.orbit.shared.RunTone
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant

/** Home's Commands section and the command's sheet (PROTOCOL 57): what they say, without a screen. */
class HomeCommandsTest {
    private val now = Instant.parse("2026-12-16T10:00:00Z")
    private val desk = Device("a1", "Desk PC", "pc", source = "agent", agent = true, online = true)
    private val laptop = Device("a2", "Laptop", "laptop", source = "agent", agent = true, online = false)
    private val deploy = PhoneCommand("d3pl0y", "Deploy the site", "globe", last = PhoneRun("r1", RunCommands.FAILED, 3, 2_000, "2026-12-16T09:58:00Z", mine = true))
    private val disk = PhoneCommand("fr33", "Free disk space", oneTap = true)

    @Test fun rowsFollowThePcsOrderAndSkipPcsThisPhoneNoLongerLists() {
        val all = linkedMapOf("a1" to PcCommands.Pc(listOf(deploy, disk)), "gone" to PcCommands.Pc(listOf(disk)), "a2" to PcCommands.Pc(listOf(disk)))
        val rows = commandRows(all, listOf(laptop, desk))
        assertEquals(listOf("Desk PC/d3pl0y", "Desk PC/fr33", "Laptop/fr33"), rows.map { "${it.pc.name}/${it.cmd.id}" })
        assertTrue(commandRows(emptyMap(), listOf(desk)).isEmpty())
    }

    @Test fun saysWhyACommandCannotStart() {
        assertNull(commandBlocked(desk, deploy, orbitOff = false))
        assertEquals("${OrbitOff.MESSAGE}.", commandBlocked(desk, deploy, orbitOff = true))
        assertEquals("That PC isn't paired with this phone any more.", commandBlocked(null, deploy, false))
        assertEquals("Laptop is offline.", commandBlocked(laptop, deploy, false))
        assertEquals("This command isn't on Desk PC any more, or phones may no longer run it.", commandBlocked(desk, null, false))
    }

    @Test fun theSheetFollowsTheRun() {
        val open = PcCommands.Open("a1", "d3pl0y")
        // before anything: the last result the PC reported
        val (tone, line) = sheetStatus(open, deploy, "Desk PC", asks = false, now = now)
        assertEquals(RunTone.Failed, tone)
        assertTrue(line, line.startsWith("Failed, exit 3 after 2 s"))
        assertEquals(RunTone.None to "Not run yet", sheetStatus(PcCommands.Open("a1", "fr33"), disk, "Desk PC", false, now))
        // starting: a PC that asks first says so, since the wait is a person's
        assertEquals(RunTone.Running to "Starting on Desk PC…", sheetStatus(open.copy(starting = true), deploy, "Desk PC", asks = false, now = now))
        assertEquals(RunTone.Running to "Waiting for someone at Desk PC to allow it…", sheetStatus(open.copy(starting = true), deploy, "Desk PC", asks = true, now = now))
        // its own run wins over the list's last result
        assertEquals(RunTone.Running to "Running for 5 s", sheetStatus(open.copy(run = CommandRun("r2", state = RunCommands.RUNNING, ms = 5_000)), deploy, "Desk PC", false, now))
        assertEquals(RunTone.Ok to "Worked in 48 s", sheetStatus(open.copy(run = CommandRun("r2", state = RunCommands.DONE, ms = 48_000)), deploy, "Desk PC", false, now))
        assertEquals(RunTone.Warn to "Stopped", sheetStatus(open.copy(run = CommandRun("r2", state = RunCommands.STOPPED, exit = -1)), deploy, "Desk PC", false, now))
        // another device's run: running, without a run of its own to show
        assertEquals(RunTone.Running to "Running on Desk PC", sheetStatus(open, deploy.copy(running = true, last = null), "Desk PC", false, now))
    }
}
