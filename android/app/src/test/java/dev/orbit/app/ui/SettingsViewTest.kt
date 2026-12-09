// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import dev.orbit.shared.Features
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
    private fun page(f: String) = SettingsCats.page(f)

    // The table the report gives: Simple rows / all rows per category and per feature page. Change it together with the
    // flags. Feature pages (FEATPAGES): the same 24 Simple of 64, regrouped by feature.
    @Test fun simpleCountsPerCategory() {
        val counts = cats.associateWith { c -> SettingsCats.ITEMS.count { it.cat == c && it.simple } to SettingsCats.ITEMS.count { it.cat == c } }
        assertEquals(
            mapOf(
                SettingsCats.ORBIT_OFF to (1 to 1), SettingsCats.FEATURES to (1 to 1),
                SettingsCats.GENERAL to (2 to 7), SettingsCats.LOOK to (2 to 3), SettingsCats.LOCK to (1 to 2), SettingsCats.PERMS to (1 to 1),
                SettingsCats.PAIR to (2 to 3), SettingsCats.PAIRED to (2 to 4), SettingsCats.SCREEN to (0 to 1),
                SettingsCats.ALERTS to (0 to 1), SettingsCats.CONN to (0 to 2), SettingsCats.ABOUT to (2 to 6),
                page(Features.CALLS) to (1 to 3), page(Features.NOTIFICATIONS) to (1 to 5), page(Features.REMOTE) to (1 to 1),
                page(Features.SCREEN) to (1 to 1), page(Features.CLIPBOARD) to (1 to 1), page(Features.SCREENSHOTS) to (0 to 3),
                page(Features.FILES) to (0 to 0), page(Features.FIND) to (0 to 0), page(Features.MEDIA) to (1 to 2),
                page(Features.ALERTS) to (2 to 4), page(Features.FOCUS) to (0 to 0), page(Features.SYNC) to (1 to 2),
                page(Features.CALENDAR) to (0 to 1), page(Features.NOTES) to (0 to 0), page(Features.AGENTS) to (1 to 4),
                page(Features.OTHER_NOTIFICATIONS) to (0 to 4), page(Features.PHONE_MIC) to (0 to 1),
            ),
            counts,
        )
        assertEquals(24, SettingsCats.ITEMS.count { it.simple })
        assertEquals(64, SettingsCats.ITEMS.size)
        // "N more in Advanced" leaves out a feature's own switch: its page draws it at the top in both views.
        SettingsCats.ALL.forEach { k ->
            val switches = SettingsCats.ITEMS.count { it.cat == k.id && !it.simple && SettingsCats.isSwitch(it) }
            assertEquals(k.id, counts.getValue(k.id).second - counts.getValue(k.id).first - switches, SettingsCats.advancedCount(k.id))
        }
        assertEquals(1, SettingsCats.advancedCount(page(Features.CALENDAR)) + SettingsCats.advancedCount(page(Features.PHONE_MIC)))
    }

    @Test fun simpleKeepsEachBigFeatureSwitch() {
        assertEquals(listOf("Calls & SMS"), simpleLabels(page(Features.CALLS)))
        assertEquals(listOf("Notifications"), simpleLabels(page(Features.NOTIFICATIONS)))
        assertEquals(listOf("Remote control"), simpleLabels(page(Features.REMOTE)))
        assertEquals(listOf("Scan a pairing code", "Show this phone's code"), simpleLabels(SettingsCats.PAIR))
        assertEquals(listOf("Paired PCs", "Paired phones"), simpleLabels(SettingsCats.PAIRED))
        assertEquals(listOf("Lock Orbit"), simpleLabels(SettingsCats.LOCK))
        assertEquals(listOf("Clipboard sync"), simpleLabels(page(Features.CLIPBOARD)))
        assertEquals(listOf("Updates", "Tour and what's new"), simpleLabels(SettingsCats.ABOUT))
    }

    // Connections and the two leftovers have nothing Simple: the list leaves them out, and the "Advanced" and
    // "Notifications & calls" headings with them. A feature's page is never left out: it shows its switch.
    @Test fun categoriesWithNothingSimpleAreLeftOut() {
        listOf(SettingsCats.CONN, SettingsCats.SCREEN, SettingsCats.ALERTS).forEach { assertFalse(it, SettingsCats.hasSimple(it)) }
        val listed = SettingsCats.ALL.filter { it.group != SettingsCats.PAGES }
        val shownGroups = listed.filter { SettingsCats.hasSimple(it.id) }.map { it.group }.toSet()
        assertFalse("Advanced" in shownGroups)
        assertFalse("Notifications & calls" in shownGroups)
        assertEquals(9, listed.count { SettingsCats.hasSimple(it.id) })
        SettingsCats.FEATURE_PAGES.forEach { assertFalse(it.id, SettingsCats.onlyAdvanced(it.id)) }
        assertTrue(SettingsCats.onlyAdvanced(SettingsCats.CONN))
    }

    // The flag drives what is drawn: a title the code hides must be indexed (a typo would always show)…
    @Test fun everyHiddenTitleIsIndexed() {
        assertTrue(hiddenTitles.size >= 20)
        val indexed = SettingsCats.ITEMS.flatMap { listOf(it.label, it.target) }.toSet()
        hiddenTitles.forEach { assertTrue("“$it” is hidden by title but not in SettingsCats.ITEMS", it in indexed) }
    }

    // …and every Advanced setting on a page Simple draws must be hidden there by its title or its anchor.
    @Test fun everyAdvancedSettingIsHiddenInSimple() {
        SettingsCats.ITEMS.filter { !it.simple && !SettingsCats.onlyAdvanced(it.cat) && !SettingsCats.isSwitch(it) }.forEach { item ->
            val by = listOfNotNull(item.label, item.anchor).firstOrNull { it in hiddenTitles && !SettingsCats.simpleRow(item.cat, it) }
            assertNotNull("${item.cat} “${item.label}” is Advanced but nothing hides it in Simple", by)
        }
    }

    @Test fun simpleRowsAreNeverHidden() {
        SettingsCats.ITEMS.filter { it.simple }.forEach { assertTrue(it.label, SettingsCats.simpleRow(it.cat, it.label)) }
        // A row the index doesn't name (a permission under its switch) belongs to its neighbour and shows.
        assertTrue(SettingsCats.simpleRow(page(Features.NOTIFICATIONS), "Notification access"))
        // A module's switch stays although Advanced settings scroll to it.
        assertTrue(SettingsCats.simpleRow(page(Features.NOTIFICATIONS), "Notifications"))
        assertFalse(SettingsCats.simpleRow(page(Features.NOTIFICATIONS), "Forward one-time codes"))
        assertFalse(SettingsCats.simpleRow(page(Features.ALERTS), "Left-behind alerts"))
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
        assertTrue(SettingsCats.needsAdvanced(page(Features.NOTIFICATIONS), "Forward one-time codes"))
        assertFalse(SettingsCats.needsAdvanced(page(Features.NOTIFICATIONS), "Notifications"))
        assertFalse(SettingsCats.needsAdvanced(SettingsCats.LOOK, null))
        assertTrue(SettingsCats.needsAdvanced(SettingsCats.CONN, null)) // Home's connection card
        // A feature's page opens in the saved view: in Simple, its switch and "N more in Advanced".
        assertFalse(SettingsCats.needsAdvanced(page(Features.CALENDAR), null))
        assertTrue(SettingsCats.needsAdvanced(page(Features.CALENDAR), "Show my calendar on my PCs"))
        // Every palette entry that opens Settings at a category still resolves to one, a feature's own titled as its page.
        val handledElsewhere = setOf("quick", "permissions", "pair", "add")
        SettingsEntries.filter { it.id !in handledElsewhere }.forEach { e ->
            val to = SettingsCats.catOf(e.id)
            assertNotNull(e.id, to)
            if (SettingsCats.isPage(e.id)) assertEquals(e.id, SettingsCats.cat(e.id)!!.label, e.title)
        }
        assertEquals(SettingsCats.CONN, SettingsCats.catOf("connections"))
        // Practice's fix buttons open where the fix is now.
        assertEquals(page(Features.NOTIFICATIONS), fixCategory(dev.orbit.shared.Practice.Block.ACCESS))
        dev.orbit.shared.Practice.Block.entries.mapNotNull { fixCategory(it) }.forEach { assertNotNull(it, SettingsCats.cat(it)) }
    }

    // FEATPAGES: a setting is drawn on its index item's page (its feature's, or its category's) and nowhere else. A
    // block (SettingsBlocks.kt) draws its ids, except a row hidden by a title the index puts on another page.
    @Test fun everySettingIsDrawnOnItsOwnPageOnly() {
        fun drawnOn(item: dev.orbit.shared.SettingsSearch.Item): Set<String> {
            val hidingTitle = listOfNotNull(item.label, item.anchor).firstOrNull { it in hiddenTitles }
            val out = SettingsBlocks.ALL.filter { (cat, blocks) ->
                blocks.any { item.id in it.ids } && (hidingTitle == null || !SettingsCats.elsewhere(cat, hidingTitle))
            }.keys.toMutableSet()
            if (SettingsCats.isSwitch(item)) out += page(item.feature!!) // its page's switch
            if (item.cat in SettingsCats.TOP || item.cat == SettingsCats.PERMS) out += item.cat // the list; its own screen
            return out
        }
        SettingsCats.ITEMS.forEach { i -> assertEquals("${i.id}: drawn on ${drawnOn(i)}, the index says ${i.cat}", setOf(i.cat), drawnOn(i)) }
        // Each block names only settings that exist, and each page and category has its blocks.
        val ids = SettingsCats.ITEMS.map { it.id }.toSet()
        Block.entries.forEach { b -> b.ids.forEach { assertTrue("${b.name}: $it", it in ids) } }
        SettingsBlocks.ALL.keys.forEach { assertNotNull(it, SettingsCats.cat(it)) }
    }

    // A setting that names a feature is on that feature's page; the index alone decides.
    @Test fun theIndexDecidesThePage() {
        SettingsCats.ITEMS.forEach { i ->
            if (i.feature != null) assertEquals(i.id, page(i.feature!!), i.cat)
            else assertFalse(i.id, SettingsCats.isPage(i.cat))
        }
        // The sections all of whose rows moved are gone; the rest stay with what's left.
        SettingsCats.GONE.forEach { assertEquals(it, null, SettingsCats.cat(it)) }
        assertEquals(listOf("use-from-pc"), SettingsCats.ITEMS.filter { it.cat == SettingsCats.SCREEN }.map { it.id })
        assertEquals(listOf("location"), SettingsCats.ITEMS.filter { it.cat == SettingsCats.ALERTS }.map { it.id })
    }

    // Features: every setting of a feature hides when it is off, through the same titles (or its whole category goes).
    @Test fun everyFeatureSettingCanHide() {
        SettingsCats.ITEMS.filter { it.feature != null }.forEach { item ->
            val byRow = listOfNotNull(item.label, item.anchor).any { it in hiddenTitles }
            val byCat = !SettingsCats.catShown(item.cat, setOf(item.feature!!))
            assertTrue("“${item.label}” (${item.feature}) has no IndexedRow / settingShown and its category stays", byRow || byCat)
        }
    }

    // Features off on top of Simple: the counts above are what an install with every feature on sees.
    @Test fun nothingOffChangesNothing() {
        SettingsCats.ALL.forEach {
            assertEquals(it.id, SettingsCats.hasSimple(it.id), SettingsCats.hasSimple(it.id, emptySet()))
            assertEquals(it.id, SettingsCats.advancedCount(it.id), SettingsCats.advancedCount(it.id, emptySet()))
            assertTrue(it.id, SettingsCats.catShown(it.id))
        }
        SettingsCats.ITEMS.forEach { assertFalse(it.label, SettingsCats.featureOff(it.cat, it.label, emptySet())) }
    }
}
