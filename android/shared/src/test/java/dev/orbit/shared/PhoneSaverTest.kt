// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PhoneSaverTest {
    private val json = Json { ignoreUnknownKeys = true }
    private fun pc(saver: Boolean?, old: Boolean? = null, online: Boolean = true) = Device("a1", "Desk", "pc", source = "agent",
        agent = true, online = online, orbitSaver = saver, powerSaver = old, actions = listOf("orbit_saver_on", "orbit_saver_off"))

    // The status field (PROTOCOL 18): orbitSaver and why, powerSaver kept for older apps
    @Test fun statusFieldParses() {
        val d = json.decodeFromString(Device.serializer(), """{"id":"a","name":"Desk","kind":"pc","orbitSaver":true,"orbitSaverWhy":"battery","powerSaver":true}""")
        assertEquals(true, d.orbitSaver)
        assertEquals("battery", d.orbitSaverWhy)
        assertTrue(Quick.saverOn(d))
        val old = json.decodeFromString(Device.serializer(), """{"id":"a","name":"Desk","kind":"pc","powerSaver":true}""")
        assertNull(old.orbitSaver)
        assertTrue(Quick.saverOn(old)) // an agent without the new field: powerSaver
        val st = json.decodeFromString(Status.serializer(), """{"id":"a","orbitSaver":false,"powerSaver":false}""")
        assertEquals(false, st.orbitSaver)
    }

    @Test fun onForTheOwnSwitchBatterySaverOrAPc() {
        assertEquals(PhoneSaver.Why.OWN, PhoneSaver.why(own = true, follow = false, batterySaver = false, devices = emptyList()))
        assertEquals(PhoneSaver.Why.BATTERY_SAVER, PhoneSaver.why(own = false, follow = true, batterySaver = true, devices = emptyList()))
        assertNull(PhoneSaver.why(own = false, follow = false, batterySaver = true, devices = emptyList()))
        assertEquals(PhoneSaver.Why.PC, PhoneSaver.why(false, false, false, listOf(pc(true))))
        assertNull(PhoneSaver.why(false, false, false, listOf(pc(true, online = false))))
        assertNull(PhoneSaver.why(false, false, false, listOf(pc(false, old = true)))) // orbitSaver wins over powerSaver
    }

    @Test fun refreshesLessOftenWhileOn() {
        assertTrue(PhoneSaver.update(false, false, false, listOf(pc(true))))
        assertEquals(40_000L, PhoneSaver.refreshMs(10_000))
        assertFalse(PhoneSaver.update(false, false, false, listOf(pc(false))))
        assertEquals(10_000L, PhoneSaver.refreshMs(10_000))
    }

    // The phone sends the new ids to a PC that lists them, the old ones to an older agent
    @Test fun toggleSendsTheIdThePcKnows() {
        val newer = pc(false)
        val older = Device("a2", "Old", "pc", source = "agent", agent = true, online = true, powerSaver = true,
            actions = listOf("power_saver_on", "power_saver_off"))
        assertEquals(listOf("a1" to "orbit_saver_on"), Quick.targets(QuickAction.OnDevice("a1", Actions.POWER_SAVER), listOf(newer)))
        assertEquals(listOf("a2" to "power_saver_off"), Quick.targets(QuickAction.OnDevice("a2", Actions.POWER_SAVER), listOf(older)))
        assertEquals(listOf("a1" to "orbit_saver_on", "a2" to "power_saver_on"), Quick.targets(QuickAction.AllPcs(Actions.POWER_SAVER), listOf(newer, older)))
    }
}
