// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

// Settings' Simple view (SettingsView.kt): the index's `simple` flag drives the list, the pages, the counts and search.
class SettingsViewTest {
    private val cats = SettingsCats.ALL.map { it.id }

    /** Every title the Settings code hides in Simple: the string literals passed to IndexedRow / settingShown. */
    private val hiddenTitles: Set<String> by lazy {
        val call = Regex("""(?:IndexedRow|settingShown)\(((?:"[^"]*"\s*,?\s*)+)""")
        val lit = Regex("\"([^\"]*)\"")
        File("src/main/java/dev/orbit/app/ui").listFiles { f -> f.name.endsWith(".kt") && f.name != "SettingsView.kt" }!!
            .flatMap { f -> call.findAll(f.readText()).flatMap { m -> lit.findAll(m.groupValues[1]).map { it.groupValues[1] } } }
            .toSet()
    }

    private fun simpleLabels(cat: String) = SettingsCats.ITEMS.filter { it.cat == cat && it.simple }.map { it.label }

    // The table the report gives: Simple rows / all rows per category. Change it together with the flags.
    @Test fun simpleCountsPerCategory() {
        val counts = cats.associateWith { c -> SettingsCats.ITEMS.count { it.cat == c && it.simple } to SettingsCats.ITEMS.count { it.cat == c } }
        assertEquals(
            mapOf(
                SettingsCats.GENERAL to (2 to 7), SettingsCats.LOOK to (2 to 3), SettingsCats.LOCK to (1 to 2), SettingsCats.PERMS to (1 to 1),
                SettingsCats.PAIR to (2 to 3), SettingsCats.PAIRED to (2 to 4), SettingsCats.SCREEN to (1 to 2), SettingsCats.MODULES to (3 to 13),
                SettingsCats.ALERTS to (2 to 5), SettingsCats.SYNC to (2 to 4), SettingsCats.CALENDAR to (0 to 1), SettingsCats.CLIPS to (1 to 5),
                SettingsCats.AGENT_CALLS to (1 to 4), SettingsCats.CONN to (0 to 2), SettingsCats.ABOUT to (2 to 6),
            ),
            counts,
        )
        assertTrue(SettingsCats.ITEMS.count { it.simple } <= 22)
        SettingsCats.ALL.forEach { assertEquals(it.id, counts.getValue(it.id).second - counts.getValue(it.id).first, SettingsCats.advancedCount(it.id)) }
    }

    @Test fun simpleKeepsEachBigFeatureSwitch() {
        assertEquals(listOf("Calls & SMS", "Notifications", "Remote control"), simpleLabels(SettingsCats.MODULES))
        assertEquals(listOf("Scan a pairing code", "Show this phone's code"), simpleLabels(SettingsCats.PAIR))
        assertEquals(listOf("Paired PCs", "Paired phones"), simpleLabels(SettingsCats.PAIRED))
        assertEquals(listOf("Lock Orbit"), simpleLabels(SettingsCats.LOCK))
        assertEquals(listOf("Clipboard sync"), simpleLabels(SettingsCats.CLIPS))
        assertEquals(listOf("Updates", "Tour and what's new"), simpleLabels(SettingsCats.ABOUT))
    }

    // Connections and Calendar have nothing Simple: the list leaves them out, and the "Advanced" heading with them.
    @Test fun categoriesWithNothingSimpleAreLeftOut() {
        assertFalse(SettingsCats.hasSimple(SettingsCats.CONN))
        assertFalse(SettingsCats.hasSimple(SettingsCats.CALENDAR))
        val shownGroups = SettingsCats.ALL.filter { SettingsCats.hasSimple(it.id) }.map { it.group }.toSet()
        assertFalse("Advanced" in shownGroups)
        assertEquals(13, SettingsCats.ALL.count { SettingsCats.hasSimple(it.id) })
    }

    // The flag drives what is drawn: a title the code hides must be indexed (a typo would always show)…
    @Test fun everyHiddenTitleIsIndexed() {
        assertTrue(hiddenTitles.size >= 20)
        val indexed = SettingsCats.ITEMS.flatMap { listOf(it.label, it.target) }.toSet()
        hiddenTitles.forEach { assertTrue("“$it” is hidden by title but not in SettingsCats.ITEMS", it in indexed) }
    }

    // …and every Advanced setting on a page Simple draws must be hidden there by its title or its anchor.
    @Test fun everyAdvancedSettingIsHiddenInSimple() {
        SettingsCats.ITEMS.filter { !it.simple && SettingsCats.hasSimple(it.cat) }.forEach { item ->
            val by = listOfNotNull(item.label, item.anchor).firstOrNull { it in hiddenTitles && !SettingsCats.simpleRow(item.cat, it) }
            assertNotNull("${item.cat} “${item.label}” is Advanced but nothing hides it in Simple", by)
        }
    }

    @Test fun simpleRowsAreNeverHidden() {
        SettingsCats.ITEMS.filter { it.simple }.forEach { assertTrue(it.label, SettingsCats.simpleRow(it.cat, it.label)) }
        // A row the index doesn't name (a permission under its switch) belongs to its neighbour and shows.
        assertTrue(SettingsCats.simpleRow(SettingsCats.MODULES, "Notification access"))
        // A module's row stays although Advanced settings scroll to it.
        assertTrue(SettingsCats.simpleRow(SettingsCats.MODULES, "Notifications"))
        assertFalse(SettingsCats.simpleRow(SettingsCats.MODULES, "Forward one-time codes"))
        assertFalse(SettingsCats.simpleRow(SettingsCats.ALERTS, "Left-behind alerts"))
    }

    // Search always searches everything; each result knows whether only Advanced shows it.
    @Test fun searchFindsAdvancedSettingsAndMarksThem() {
        val otp = SettingsCats.search("one-time").single().second.single()
        assertEquals("Forward one-time codes", otp.label)
        assertFalse(otp.simple)
        assertTrue(SettingsCats.search("dark").single().second.single().simple)
        assertEquals(listOf(SettingsCats.CONN), SettingsCats.search("tailscale").map { it.first.id })
    }

    // Jumps: a result or a route that Simple can't show opens Advanced for the visit; the rest keep the saved view.
    @Test fun routesLandOnTheirSetting() {
        assertTrue(SettingsCats.needsAdvanced(SettingsCats.MODULES, "Forward one-time codes"))
        assertFalse(SettingsCats.needsAdvanced(SettingsCats.MODULES, "Notifications"))
        assertFalse(SettingsCats.needsAdvanced(SettingsCats.LOOK, null))
        assertTrue(SettingsCats.needsAdvanced(SettingsCats.CONN, null)) // Home's connection card
        assertTrue(SettingsCats.needsAdvanced(SettingsCats.CALENDAR, null))
        // Every palette entry that opens Settings at a category still resolves to one.
        val handledElsewhere = setOf("quick", "permissions", "pair", "add")
        SettingsEntries.filter { it.id !in handledElsewhere }.forEach { assertNotNull(it.id, SettingsCats.catOf(it.id)) }
        assertEquals(SettingsCats.CONN, SettingsCats.catOf("connections"))
    }
}
