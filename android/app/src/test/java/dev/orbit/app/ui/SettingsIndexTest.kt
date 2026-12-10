// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SettingsIndexTest {
    private fun labels(q: String) = SettingsCats.search(q).flatMap { (k, items) -> items.map { k.id to it.label } }

    private val others = SettingsCats.page(dev.orbit.shared.Features.OTHER_NOTIFICATIONS)

    @Test fun findsNotificationsFromOtherDevices() {
        assertEquals(listOf(others to "Notifications from other devices"), labels("in orbit only"))
        assertEquals(listOf(others to "Allowed to pop up"), labels("allowlist"))
        assertEquals(listOf(others to "Notifications in Orbit"), labels("inbox"))
    }

    @Test fun everyCategoryIsInAGroupAndEveryItemInACategory() {
        SettingsCats.ALL.forEach { assertTrue(it.id, it.group in SettingsCats.GROUPS) }
        SettingsCats.ITEMS.forEach { assertTrue(it.label, SettingsCats.cat(it.cat) != null) }
        assertEquals(SettingsCats.ITEMS.size, SettingsCats.ITEMS.map { it.cat to it.label }.toSet().size)
    }

    @Test fun groupsFollowTheDesktop() {
        val order = SettingsCats.GROUPS.flatMap { g -> SettingsCats.ALL.filter { it.group == g }.map { it.id } }
        assertEquals(SettingsCats.ALL.map { it.id }, order)
        assertEquals(SettingsCats.GROUPS.indexOf("Privacy & security"), SettingsCats.GROUPS.indexOf(SettingsCats.cat(SettingsCats.LOCK)!!.group))
        assertEquals("Advanced", SettingsCats.cat(SettingsCats.CONN)!!.group)
    }

    @Test fun oldIdsStillOpenTheirCategory() {
        // Follow-up: "Use this phone from your PC" moved to Connections; the old ids open it there, at that row.
        assertEquals(SettingsCats.CONN, SettingsCats.catOf("labs"))
        assertEquals(SettingsCats.CONN, SettingsCats.catOf("screen"))
        assertEquals("Use this phone from your PC", SettingsCats.rowOf("screen"))
        assertEquals("Use this phone from your PC", SettingsCats.rowOf("labs"))
        assertEquals(null, SettingsCats.rowOf("alerts"))
        assertEquals(SettingsCats.GENERAL, SettingsCats.catOf("phone"))
        assertEquals(SettingsCats.PAIRED, SettingsCats.catOf("pcs"))
        assertEquals(SettingsCats.page(dev.orbit.shared.Features.ALERTS), SettingsCats.catOf("alerts"))
        // FEATPAGES: a section that's gone opens the one page that took its rows, or Features when several did.
        assertEquals(SettingsCats.FEATURES, SettingsCats.catOf("modules"))
        assertEquals(SettingsCats.FEATURES, SettingsCats.catOf("sync"))
        assertEquals(SettingsCats.FEATURES, SettingsCats.catOf("clips"))
        assertEquals(SettingsCats.FEATURES, SettingsCats.catOf("media"))
        assertEquals(SettingsCats.page(dev.orbit.shared.Features.CALENDAR), SettingsCats.catOf("calendar"))
        assertEquals(SettingsCats.page(dev.orbit.shared.Features.AGENTS), SettingsCats.catOf("agent-calls"))
        SettingsCats.GONE.forEach { assertTrue(it, SettingsCats.cat(SettingsCats.catOf(it)) != null) }
        SettingsCats.FEATURE_PAGES.forEach { assertEquals(it.id, SettingsCats.catOf(it.id)) }
        assertEquals(null, SettingsCats.catOf("nowhere"))
    }

    @Test fun synonymsFindMovedSettings() {
        assertEquals(listOf(SettingsCats.CONN to "Use this phone from your PC"), labels("adb"))
        assertEquals(listOf(SettingsCats.page(dev.orbit.shared.Features.SYNC) to "Home Wi-Fi"), labels("smart triggers"))
        assertEquals(listOf(SettingsCats.page(dev.orbit.shared.Features.REMOTE) to "Remote control"), labels("trackpad"))
    }

    // A feature's page is found by its name, also one with nothing to set.
    @Test fun findsAFeaturePageByName() {
        assertTrue(SettingsCats.search("find my").any { it.first.id == SettingsCats.page(dev.orbit.shared.Features.FIND) })
    }

    // Home's notice says "Allow Nearby devices"; searching its words must lead to the permission.
    @Test fun nearbyDevicesFindsPermissions() {
        assertEquals(listOf(SettingsCats.PERMS to "Permissions"), labels("nearby"))
    }

    // Features: search still finds a setting of a feature turned off (Settings shows it as "Turned off in Features").
    @Test fun searchFindsSettingsOfAFeatureTurnedOff() {
        val hit = SettingsCats.search("calendar").flatMap { it.second }.firstOrNull { it.id == "calendar" }
        assertEquals(dev.orbit.shared.Features.CALENDAR, hit?.feature)
        assertFalse(SettingsCats.itemOn(hit!!, setOf(dev.orbit.shared.Features.CALENDAR)))
    }
}
