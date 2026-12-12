// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import dev.orbit.shared.PermFeatures.BASICS
import dev.orbit.shared.PermPlan.Item
import dev.orbit.shared.PermPlan.Kind
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class PermFeaturesTest {
    private val p = "android.permission."

    /** The rows of Android [sdk] (phone service on), every one [granted] or not. */
    private fun items(sdk: Int = 36, granted: Set<String> = emptySet(), asked: Set<String> = emptySet()) =
        PermFeatures.MANIFEST.keys.filter { PermFeatures.applies(it, sdk, telephony = true) }.map { id ->
            val perms = PermFeatures.runtime(id, sdk)
            Item(id, if (perms.isEmpty()) Kind.SPECIAL else Kind.RUNTIME, id in granted, perms,
                after = if (id == PermFeatures.BG_LOCATION) PermFeatures.LOCATION else null, asked = id in asked)
        }

    @Test fun firstRunAsksOnlyTheBasics() {
        for (sdk in 26..32) assertEquals(listOf("battery"), PermFeatures.firstRun(sdk), "Android $sdk")
        for (sdk in 33..36) assertEquals(listOf("notifications", "battery"), PermFeatures.firstRun(sdk), "Android $sdk")
    }

    @Test fun everyRowHasAFeature() {
        PermFeatures.MANIFEST.keys.forEach { assertTrue(PermFeatures.ownersOf(it).isNotEmpty(), "$it has no feature") }
        // and every feature's rows (and what it asks for) are rows
        PermFeatures.OWNERS.forEach { o ->
            (o.rows + o.asks).forEach { assertTrue(it in PermFeatures.MANIFEST, "${o.id}: $it") }
            assertTrue(o.asks.all { it in o.rows || it in PermFeatures.owner(BASICS)!!.rows }, "${o.id} asks for another feature's row")
        }
        assertEquals(PermFeatures.OWNERS.size, PermFeatures.OWNERS.map { it.id }.distinct().size)
    }

    @Test fun callsAskOnlyForCallsAndTexts() {
        val calls = listOf(p + "READ_PHONE_STATE", p + "CALL_PHONE", p + "ANSWER_PHONE_CALLS", p + "READ_CALL_LOG",
            p + "RECEIVE_SMS", p + "READ_SMS", p + "SEND_SMS")
        assertEquals(calls + (p + "POST_NOTIFICATIONS"), PermFeatures.enablePermissions(PermFeatures.CALLS, 33))
        assertEquals(calls, PermFeatures.enablePermissions(PermFeatures.CALLS, 32)) // notifications need no prompt
        for (sdk in 26..36) {
            val asks = PermFeatures.enablePermissions(PermFeatures.CALLS, sdk)
            assertFalse(p + "READ_CONTACTS" in asks, "contacts: its own switch")
            assertFalse(p + "BLUETOOTH_CONNECT" in asks, "Bluetooth isn't a calls permission")
        }
        // contact names are still a calls row, asked by their own switch
        assertTrue(PermFeatures.CONTACTS in PermFeatures.owner(PermFeatures.CALLS)!!.rows)
        // the notification mirror: the prompt (13+) in this step, then its access page
        assertEquals(listOf(p + "POST_NOTIFICATIONS"), PermFeatures.enablePermissions(PermFeatures.NOTIFICATION_MIRROR, 33))
        assertEquals(emptyList(), PermFeatures.enablePermissions(PermFeatures.NOTIFICATION_MIRROR, 32))
        assertEquals(emptyList(), PermFeatures.enablePermissions("remote", 36))
    }

    @Test fun runtimePermissionsPerAndroidVersion() {
        assertEquals(emptyList(), PermFeatures.runtime("notifications", 32))
        assertEquals(listOf(p + "POST_NOTIFICATIONS"), PermFeatures.runtime("notifications", 33))
        assertEquals(listOf(p + "READ_EXTERNAL_STORAGE"), PermFeatures.runtime("photos", 32))
        assertEquals(listOf(p + "READ_MEDIA_IMAGES"), PermFeatures.runtime("photos", 33))
        assertEquals(listOf(p + "BLUETOOTH_CONNECT"), PermFeatures.runtime("bluetooth", 31))
        assertEquals(emptyList(), PermFeatures.runtime("battery", 36))
        assertFalse(PermFeatures.applies("bg_location", 28, true))
        assertFalse(PermFeatures.applies("full_screen", 33, true))
        assertFalse(PermFeatures.applies("sms", 36, telephony = false))
        assertTrue(PermFeatures.applies("contacts", 36, telephony = false))
    }

    @Test fun newInstallPageShowsBasicsAndWhatIsOnByDefault() {
        val page = PermFeatures.page(items(), on = setOf(PermFeatures.AGENTS, PermFeatures.PHONE_MIC))
        assertEquals(listOf(BASICS, PermFeatures.AGENTS, PermFeatures.PHONE_MIC), page.groups.map { it.owner.id })
        assertEquals(listOf("notifications", "battery"), page.groups[0].rows.map { it.id })
        assertTrue(page.groups.flatMap { it.rows }.all { it.state == PermPlan.State.NOT_ASKED })
        // everything else is listed as off, with what it would ask for, and no buttons (no rows to press)
        val off = page.off.associate { it.owner.id to it.asks }
        assertEquals(listOf("phone", "answer", "call_log", "sms", "contacts"), off[PermFeatures.CALLS])
        assertEquals(listOf("location"), off[PermFeatures.WIFI_NAME])
        assertFalse(BASICS in off)
        // the summary counts each row once (mic is AI agents' and Phone mic's)
        assertEquals(listOf("notifications", "battery", "full_screen", "dnd", "mic", "camera"), page.rows.map { it.id })
        assertEquals(0, page.allowed)
    }

    @Test fun featureOnShowsItsRowsWithStateAndButton() {
        val page = PermFeatures.page(
            items(granted = setOf("notifications", "phone", "answer", "call_log", "sms"), asked = setOf("contacts")),
            on = setOf(PermFeatures.CALLS, PermFeatures.LEFT_BEHIND),
        )
        val calls = page.groups.first { it.owner.id == PermFeatures.CALLS }.rows.associateBy { it.id }
        assertEquals(PermPlan.State.ALLOWED, calls.getValue("sms").state)
        assertEquals(PermPlan.Action.NONE, calls.getValue("sms").action)
        assertEquals(PermPlan.State.NOT_ALLOWED, calls.getValue("contacts").state)
        assertEquals(PermPlan.Action.PROMPT, calls.getValue("contacts").action)
        val left = page.groups.first { it.owner.id == PermFeatures.LEFT_BEHIND }.rows.associateBy { it.id }
        assertEquals(listOf("bluetooth", "location", "bg_location", "full_screen"), left.keys.toList())
        assertEquals(PermPlan.Action.WAIT, left.getValue("bg_location").action) // location first
        assertEquals(PermPlan.Action.OPEN_PAGE, left.getValue("full_screen").action)
        assertFalse(page.off.any { it.owner.id == PermFeatures.CALLS })
        assertEquals(1 + 4, page.allowed) // notifications + the four calls rows
    }

    @Test fun rowsThisPhoneLacksAreLeftOut() {
        // Android 12, no phone service: no calls rows, so Calls and texts asks only for contacts; no full-screen row
        val list = PermFeatures.MANIFEST.keys.filter { PermFeatures.applies(it, 31, telephony = false) }
            .map { Item(it, Kind.RUNTIME, false, PermFeatures.runtime(it, 31)) }
        val page = PermFeatures.page(list, on = setOf(PermFeatures.AGENTS))
        assertEquals(listOf("dnd", "mic"), page.groups.first { it.owner.id == PermFeatures.AGENTS }.rows.map { it.id })
        assertEquals(listOf("contacts"), page.off.first { it.owner.id == PermFeatures.CALLS }.asks)
        // before Android 13 notifications are a settings page, still a basic
        assertEquals(listOf("notifications", "battery"), page.groups[0].rows.map { it.id })
    }

    /** End to end test 5.1.1: Location was listed twice (Wi-Fi name, Share location) with the same text. */
    @Test fun aRowSeveralFeaturesUseIsListedOnce() {
        val page = PermFeatures.page(items(), on = setOf(PermFeatures.WIFI_NAME, PermFeatures.SHARE_LOCATION))
        assertEquals(1, page.groups.flatMap { it.rows }.count { it.id == "location" })
        assertEquals(listOf(BASICS, PermFeatures.WIFI_NAME), page.groups.map { it.owner.id })
        assertEquals(listOf("Wi-Fi name", "Share location with my phones"), page.groups[1].rows.single().usedBy)
        assertTrue(page.groups[0].rows.all { it.usedBy.isEmpty() })
    }

    @Test fun aRowOpenedFromElsewhereIsShownWithItsButton() {
        // "Control from your PC" opened from its notification while its feature is off: shown, with its button
        val page = PermFeatures.page(items(), on = emptySet(), focus = "control")
        val control = page.groups.first { it.owner.id == PermFeatures.CONTROL_FROM_PC }.rows.single()
        assertEquals(PermPlan.Action.OPEN_PAGE, control.action)
        assertFalse(page.off.any { it.owner.id == PermFeatures.CONTROL_FROM_PC })
        // only its first feature, not every one that uses it
        val loc = PermFeatures.page(items(), on = emptySet(), focus = "location")
        assertEquals(listOf(BASICS, PermFeatures.LEFT_BEHIND), loc.groups.map { it.owner.id })
        // already shown by a feature that is on: nothing extra
        val bt = PermFeatures.page(items(), on = setOf(PermFeatures.ACCESSORIES), focus = "bluetooth")
        assertEquals(listOf(BASICS, PermFeatures.ACCESSORIES), bt.groups.map { it.owner.id })
    }
}
