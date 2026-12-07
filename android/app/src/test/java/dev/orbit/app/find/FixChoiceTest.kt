// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.find

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Which last known fix Locator trusts (FixChoice.best): newest, then most accurate among the recent ones. */
class FixChoiceTest {
    private data class Fix(val name: String, val atMs: Long, val accuracyM: Float?)

    private fun best(vararg f: Fix) = FixChoice.best(f.toList(), Fix::atMs, Fix::accuracyM)?.name

    @Test fun noFixes() = assertNull(best())

    @Test fun oneFix() = assertEquals("gps", best(Fix("gps", 1_000, 5f)))

    @Test fun moreAccurateFromTheSameMinutesWins() {
        // A GPS fix a minute old beats a cell fix from now.
        assertEquals("gps", best(Fix("cell", 600_000, 1500f), Fix("gps", 540_000, 8f)))
    }

    @Test fun anOldFixLosesHoweverAccurate() {
        assertEquals("wifi", best(Fix("gps", 0, 5f), Fix("wifi", 600_000, 40f)))
    }

    @Test fun unknownAccuracyIsTrustedLeast() {
        assertEquals("wifi", best(Fix("passive", 600_000, null), Fix("wifi", 599_000, 40f)))
        assertEquals("passive", best(Fix("passive", 600_000, null)))
    }

    @Test fun tiesGoToTheNewer() {
        assertEquals("new", best(Fix("old", 500_000, 20f), Fix("new", 560_000, 20f)))
    }
}
