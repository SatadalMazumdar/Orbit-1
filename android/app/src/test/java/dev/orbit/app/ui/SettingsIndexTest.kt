// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SettingsIndexTest {
    private fun labels(q: String) = SettingsCats.search(q).flatMap { (k, items) -> items.map { k.id to it.label } }

    @Test fun findsNotificationsFromOtherDevices() {
        assertEquals(listOf(SettingsCats.MODULES to "Notifications from other devices"), labels("in orbit only"))
        assertEquals(listOf(SettingsCats.MODULES to "Allowed to pop up"), labels("allowlist"))
        assertEquals(listOf(SettingsCats.MODULES to "Notifications in Orbit"), labels("inbox"))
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
        assertEquals(SettingsCats.SCREEN, SettingsCats.catOf("labs"))
        assertEquals(SettingsCats.GENERAL, SettingsCats.catOf("phone"))
        assertEquals(SettingsCats.PAIRED, SettingsCats.catOf("pcs"))
        assertEquals(SettingsCats.MODULES, SettingsCats.catOf("modules"))
    }

    @Test fun synonymsFindMovedSettings() {
        assertEquals(listOf(SettingsCats.SCREEN to "Use this phone from your PC"), labels("adb"))
        assertEquals(listOf(SettingsCats.SYNC to "Home Wi-Fi"), labels("smart triggers"))
        assertEquals(listOf(SettingsCats.MODULES to "Remote control"), labels("trackpad"))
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
