// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/** Audit 5.1.0 mobile 3: a PC's own `origin` no longer skips the phone's "Allow?"; reading texts is per PC. */
class PcGrantsTest {
    @Test fun onlyAGrantedPairedPcSkipsTheQuestion() {
        assertTrue(PcGrants.withoutAsking(paired = true, granted = true, relayed = false, from = "desk", deliveredBy = "desk"))
        assertFalse(PcGrants.withoutAsking(paired = true, granted = false, relayed = false, from = "desk", deliveredBy = "desk")) // origin local alone: asks
        assertFalse(PcGrants.withoutAsking(paired = true, granted = true, relayed = true, from = "desk", deliveredBy = "desk"))
        assertFalse(PcGrants.withoutAsking(paired = false, granted = true, relayed = false, from = "desk", deliveredBy = "desk"))
    }

    /** Review of 5.1.1: a paired PC with no grant puts a Msg in the name of a granted PC into its own inbox. */
    @Test fun aMsgAnotherPcDeliveredNeverGetsAGrant() {
        assertFalse(PcGrants.withoutAsking(paired = true, granted = true, relayed = false, from = "desk", deliveredBy = "laptop"))
        assertFalse(PcGrants.withoutAsking(paired = true, granted = true, relayed = false, from = "desk", deliveredBy = null))
        assertFalse(PcGrants.canGrant(paired = true, relayed = false, from = "desk", deliveredBy = "laptop"))
        assertTrue(PcGrants.canGrant(paired = true, relayed = false, from = "desk", deliveredBy = "desk"))
        assertFalse(PcGrants.canGrant(paired = true, relayed = true, from = "desk", deliveredBy = "desk"))
        // a read request in another PC's name: answered only straight to the PC named, never back through the deliverer
        assertTrue(PcGrants.answerStraightOnly(from = "desk", deliveredBy = "laptop", relayed = false))
        assertTrue(PcGrants.answerStraightOnly(from = "desk", deliveredBy = "desk", relayed = true))
        assertFalse(PcGrants.answerStraightOnly(from = "desk", deliveredBy = "desk", relayed = false))
    }

    /** Review of 5.1.1: texts, call state and recent calls go only to the PCs allowed to read them. */
    @Test fun pushesGoOnlyToThePcsInTheReadList() {
        assertEquals(listOf(Msgs.ALL), PcGrants.pushTargets(null)) // no list yet (5.1.0): every device, as before
        assertEquals(listOf(Msgs.ALL), PcGrants.pushTargets(null, listOf("pixel")))
        assertEquals(listOf("desk", "laptop"), PcGrants.pushTargets(setOf("laptop", "desk")))
        assertEquals(emptyList(), PcGrants.pushTargets(emptySet()))
        // call state: the other phones keep getting it, the PCs left out don't
        assertEquals(listOf("desk", "pixel"), PcGrants.pushTargets(setOf("desk"), listOf("pixel")))
        assertEquals(listOf("pixel"), PcGrants.pushTargets(emptySet(), listOf("pixel")))
    }

    @Test fun pcsPairedBeforeTheUpdateKeepReading() {
        // no list stored (5.1.0): every paired PC, as the global switch says
        assertTrue(PcGrants.canRead(shareOn = true, paired = true, readPcs = null, pcId = "desk"))
        assertFalse(PcGrants.canRead(shareOn = false, paired = true, readPcs = null, pcId = "desk"))
        assertFalse(PcGrants.canRead(shareOn = true, paired = false, readPcs = null, pcId = "desk"))
        // a new PC paired after the update with the choice left off: the old ones keep it, the new one doesn't
        val after = PcGrants.readPcsAfterPairing(null, listOf("desk", "laptop"), "new", allow = false)
        assertEquals(setOf("desk", "laptop"), after)
        assertTrue(PcGrants.canRead(true, true, after, "desk"))
        assertFalse(PcGrants.canRead(true, true, after, "new"))
        assertEquals(setOf("desk", "laptop", "new"), PcGrants.readPcsAfterPairing(null, listOf("desk", "laptop"), "new", allow = true))
        assertEquals(setOf("desk"), PcGrants.readPcsAfterPairing(setOf("desk"), listOf("desk", "laptop"), "x", allow = false))
    }

    @Test fun switchingOnePcLeavesTheOthers() {
        assertEquals(setOf("laptop"), PcGrants.toggle(null, listOf("desk", "laptop"), "desk", on = false))
        assertEquals(setOf("desk", "laptop"), PcGrants.toggle(setOf("desk"), listOf("desk", "laptop"), "laptop", on = true))
    }

    /** Audit 5.1.0 mobile 4: the confirmation names what the PC will get, and only what is left on. */
    @Test fun thePairingTextNamesWhatThePcGets() {
        assertEquals("Desk will be able to send this phone files and messages.", PcGrants.pairingText("Desk", reads = false, notifications = false))
        assertEquals("Desk will be able to send this phone files and messages and read your texts, contacts and call log.",
            PcGrants.pairingText("Desk", reads = true, notifications = false))
        assertEquals("Desk will be able to send this phone files and messages, read your texts, contacts and call log and see this phone's notifications.",
            PcGrants.pairingText("Desk", reads = true, notifications = true))
    }
}
