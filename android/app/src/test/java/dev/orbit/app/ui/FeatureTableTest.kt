// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import dev.orbit.app.data.SettingsData
import dev.orbit.shared.Features
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

// The Features table (FeatureTable.kt) against features.json and the settings index: one row per Android feature and
// no other, the new switches are exactly Features.NEW_ON_ANDROID, every tagged index id exists, the words fit.
class FeatureTableTest {
    private val file = File("../../agent/web/ui/src/lib/shared/features.json")
    private fun android() = Features.parse(file.also { assertTrue("features.json not found at ${it.absolutePath}", it.exists()) }.readText())

    @Test fun everyFeatureHasARowAndEveryRowAFeature() {
        val ids = android().map { it.id }.toSet()
        val rows = FeatureTable.ROWS.map { it.id }
        assertEquals("a row twice", rows.size, rows.toSet().size)
        assertEquals("features without a row", emptySet<String>(), ids - rows.toSet())
        assertEquals("rows without a feature", emptySet<String>(), rows.toSet() - ids)
    }

    @Test fun theNewSwitchesAreExactlyTheFeaturesWithoutOne() {
        assertEquals(Features.NEW_ON_ANDROID, FeatureTable.ROWS.filter { it.new }.map { it.id }.toSet())
        FeatureTable.ROWS.forEach { assertTrue(it.id, it.switch.isNotBlank() && it.hides.isNotBlank() && it.refuses.isNotBlank()) }
    }

    @Test fun wordsFitAndKeepTheRules() {
        android().forEach { assertEquals(it.id, emptyList<String>(), Features.problems(it)) }
    }

    @Test fun everyTaggedSettingIsIndexedAndNamesAnAndroidFeature() {
        val ids = android().map { it.id }.toSet()
        val indexed = SettingsCats.ITEMS.map { it.id }.toSet()
        SettingsCats.featureItems().forEach { (f, items) ->
            assertTrue("$f isn't an Android feature", f in ids)
            items.forEach { assertTrue("$it ($f) isn't in the index", it in indexed) }
        }
        SettingsCats.ITEMS.filter { it.feature != null }.forEach { assertTrue(it.id, it.feature in ids) }
        // Not features (pairing, permissions, lock, look, connections, about…) never hide.
        val never = setOf(SettingsCats.PAIR, SettingsCats.PAIRED, SettingsCats.PERMS, SettingsCats.LOCK, SettingsCats.LOOK, SettingsCats.CONN, SettingsCats.ABOUT, SettingsCats.GENERAL)
        SettingsCats.ITEMS.filter { it.cat in never }.forEach { assertEquals(it.id, null, it.feature) }
    }

    @Test fun nothingIsOffOnAnExistingInstall() {
        // Defaults as a fresh read gives them, apart from what was always off by default (calendar; calls and
        // notifications as modules on a fresh install): the new switches start on.
        val off = FeatureTable.offIds(SettingsData(), emptySet())
        assertTrue(off.none { it in Features.NEW_ON_ANDROID })
        assertTrue(Features.CALENDAR in off) // calendarSync has always been off by default
    }

    @Test fun offHidesItsRowsEverywhereAndKeepsTheRest() {
        val off = setOf(Features.CALENDAR, Features.MEDIA, Features.SYNC)
        assertFalse(SettingsCats.catShown(SettingsCats.CALENDAR, off))
        assertTrue(SettingsCats.catShown(SettingsCats.CALENDAR))
        // Sync & automation: everything there is Media or Sync.
        assertFalse(SettingsCats.catShown(SettingsCats.SYNC, off))
        assertTrue(SettingsCats.featureOff(SettingsCats.SYNC, "Sync media", off))
        assertFalse(SettingsCats.featureOff(SettingsCats.SYNC, "Sync media", emptySet()))
        assertFalse(SettingsCats.hasSimple(SettingsCats.SYNC, off))
        assertEquals(0, SettingsCats.advancedCount(SettingsCats.SYNC, off))
        assertTrue(SettingsCats.howToRows(SettingsCats.SYNC, false, mapOf("y-media" to dev.orbit.shared.HowToText("a", "b")), off).isEmpty())
        // A row shared by an off feature and an on one stays.
        assertFalse(SettingsCats.featureOff(SettingsCats.MODULES, "Notifications", setOf(Features.NOTIFICATIONS)))
    }

    // Features and Turn Orbit off: found by search, in Simple, never hidden by a feature being off.
    @Test fun featuresAndOrbitOffAreAlwaysFound() {
        assertEquals(SettingsCats.FEATURES, SettingsCats.catOf(SettingsCats.FEATURES))
        assertFalse(SettingsCats.needsAdvanced(SettingsCats.FEATURES, null))
        val everything = FeatureTable.ROWS.map { it.id }.toSet()
        listOf("features" to "features", "orbit-off" to "turn orbit off", "orbit-off" to "turn on", "orbit-off" to "flight").forEach { (id, q) ->
            val hit = SettingsCats.search(q).flatMap { it.second }.firstOrNull { it.id == id }
            assertTrue("“$q” doesn't find $id", hit != null && hit.simple && hit.feature == null && SettingsCats.itemOn(hit, everything))
        }
        SettingsCats.TOP.forEach { assertTrue(it, SettingsCats.catShown(it, everything) && SettingsCats.hasSimple(it, everything)) }
    }
}
