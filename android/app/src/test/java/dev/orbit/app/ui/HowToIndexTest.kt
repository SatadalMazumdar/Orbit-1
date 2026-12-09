// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import dev.orbit.shared.HowTos
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

// Every setting in a phone's settings index has a how-to, and every how-to belongs to a setting on Android or the
// iPhone (the union, as the dashboard's test does with Windows and the Mac). howto.json is the file the app bundles.
class HowToIndexTest {
    private val file = File("../../agent/web/ui/src/lib/shared/howto.json")
    private val entries by lazy {
        assertTrue("howto.json not found at ${file.absolutePath}", file.exists())
        HowTos.entries(file.readText()).also { assertTrue("howto.json has no phone half", it.isNotEmpty()) }
    }
    private val texts by lazy { HowTos.parse(file.readText(), HowTos.ANDROID) }

    /** The iPhone's index ids, from its source (ios/Orbit/Core/SettingsIndex.swift): `Item(id: "…", …)`. */
    private val iosIds: Set<String> by lazy {
        val f = File("../../ios/Orbit/Core/SettingsIndex.swift")
        assertTrue(f.exists())
        Regex("""id: "([a-z0-9-]+)"""").findAll(f.readText()).map { it.groupValues[1] }.toSet()
    }
    private val androidIds = SettingsCats.ITEMS.map { it.id }

    @Test fun everyItemHasAStableUniqueId() {
        androidIds.forEach { assertTrue("“$it” isn't kebab-case", Regex("[a-z0-9]+(-[a-z0-9]+)*").matches(it)) }
        assertEquals(androidIds.size, androidIds.toSet().size)
        assertTrue(iosIds.size >= 5)
    }

    @Test fun everyAndroidSettingHasAHowTo() {
        SettingsCats.ITEMS.forEach { assertNotNull("${it.cat} “${it.label}” (${it.id}) has no how-to on Android", texts[it.id]) }
    }

    @Test fun everyHowToHasASettingOnSomePhone() {
        val all = androidIds.toSet() + iosIds
        entries.forEach { (k, e) ->
            assertTrue("“$k” is in no phone's settings index", k in all)
            when (e.only) {
                null -> Unit
                HowTos.ANDROID -> { assertTrue(k, k in androidIds); assertFalse("“$k” is Android's only, but the iPhone lists it", k in iosIds) }
                HowTos.IOS -> { assertTrue(k, k in iosIds); assertFalse("“$k” is the iPhone's only, but Android lists it", k in androidIds) }
                else -> throw AssertionError("“$k”: unknown only “${e.only}”")
            }
        }
        iosIds.forEach { assertNotNull("iPhone “$it” has no how-to", HowTos.of(entries[it], HowTos.IOS)) }
    }

    // The card lists what the page shows now: Simple only its Simple settings, in index order.
    @Test fun cardFollowsSimpleAndAdvanced() {
        val simple = SettingsCats.howToRows(SettingsCats.GENERAL, simple = true, texts).map { it.first.label }
        assertEquals(listOf("Name", "Run in background"), simple)
        val all = SettingsCats.howToRows(SettingsCats.GENERAL, simple = false, texts).map { it.first.label }
        assertEquals(SettingsCats.ITEMS.filter { it.cat == SettingsCats.GENERAL }.map { it.label }, all)
        assertTrue(SettingsCats.howToRows(SettingsCats.GENERAL, simple = false, emptyMap()).isEmpty()) // no file: no card
    }

    @Test fun practiceIsFoundBySearch() {
        assertEquals(SettingsCats.ABOUT, SettingsCats.search("practice").single().first.id)
    }

    // Features: the card leaves out the settings of a feature turned off, like the page does.
    @Test fun cardLeavesOutAFeatureTurnedOff() {
        val off = setOf(dev.orbit.shared.Features.ALERTS)
        val alerts = SettingsCats.page(dev.orbit.shared.Features.ALERTS)
        assertTrue(SettingsCats.howToRows(alerts, simple = false, texts, off).isEmpty())
        assertEquals(4, SettingsCats.howToRows(alerts, simple = false, texts).size)
        // Location stayed in its section, whatever Alerts is.
        assertEquals(listOf("location"), SettingsCats.howToRows(SettingsCats.ALERTS, simple = false, texts, off).map { it.first.id })
    }

    // FEATPAGES: "How to" on a feature's page lists that page's settings, its switch first, and nothing of another's.
    @Test fun aFeaturePageCardListsItsOwnSettings() {
        val calls = SettingsCats.page(dev.orbit.shared.Features.CALLS)
        assertEquals(listOf("m-calls", "share-calls", "pause-on-call"), SettingsCats.howToRows(calls, simple = false, texts).map { it.first.id })
        assertEquals(listOf("m-calls"), SettingsCats.howToRows(calls, simple = true, texts).map { it.first.id })
        SettingsCats.FEATURE_PAGES.forEach { p ->
            SettingsCats.howToRows(p.id, simple = false, texts).forEach { (i, _) -> assertEquals(i.id, SettingsCats.featureOf(p.id), i.feature) }
        }
    }
}
