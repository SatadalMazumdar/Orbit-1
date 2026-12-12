// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import dev.orbit.shared.PermPlan.Item
import dev.orbit.shared.PermPlan.Kind
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class PermPlanTest {
    private fun items(fine: Boolean = false, bg: Boolean = false, sms: Boolean = false) = listOf(
        Item("notifications", Kind.RUNTIME, false, listOf("POST_NOTIFICATIONS")),
        Item("battery", Kind.SPECIAL, false, dialog = true),
        Item("sms", Kind.RUNTIME, sms, listOf("RECEIVE_SMS", "READ_SMS", "SEND_SMS")),
        Item("listener", Kind.SPECIAL, false),
        Item("location", Kind.RUNTIME, fine, listOf("ACCESS_FINE_LOCATION", "ACCESS_COARSE_LOCATION")),
        Item("bg_location", Kind.RUNTIME, bg, listOf("ACCESS_BACKGROUND_LOCATION"), after = "location"),
    )

    @Test fun rowStates() {
        assertEquals(PermPlan.State.ALLOWED, PermPlan.state(Item("a", Kind.RUNTIME, true, listOf("A"), asked = true)))
        assertEquals(PermPlan.State.NOT_ASKED, PermPlan.state(Item("a", Kind.RUNTIME, false, listOf("A"))))
        assertEquals(PermPlan.State.NOT_ALLOWED, PermPlan.state(Item("a", Kind.RUNTIME, false, listOf("A"), asked = true)))
        assertEquals(PermPlan.State.NOT_ALLOWED, PermPlan.state(Item("a", Kind.RUNTIME, false, listOf("A"), blocked = true)))
        assertEquals(PermPlan.State.NOT_ASKED, PermPlan.state(Item("listener", Kind.SPECIAL, false)))
        assertEquals(PermPlan.State.NOT_ALLOWED, PermPlan.state(Item("listener", Kind.SPECIAL, false, asked = true)))
        assertEquals(listOf("Allowed", "Not allowed", "Not asked yet"), PermPlan.State.entries.map { it.label })
    }

    @Test fun rowButtons() {
        val list = items()
        fun action(id: String, l: List<Item> = list) = PermPlan.action(l.first { it.id == id }, l)
        assertEquals(PermPlan.Action.PROMPT, action("sms"))
        assertEquals(PermPlan.Action.OPEN_PAGE, action("listener"))
        assertEquals(PermPlan.Action.WAIT, action("bg_location")) // location first
        assertEquals(PermPlan.Action.PROMPT, action("bg_location", items(fine = true)))
        assertEquals(PermPlan.Action.NONE, action("sms", items(sms = true)))
        // Android stopped prompting: its settings, never the prompt again
        val blocked = list.map { if (it.id == "sms") it.copy(asked = true, blocked = true) else it }
        assertEquals(PermPlan.Action.OPEN_SETTINGS, action("sms", blocked))
        // battery: Android's own dialog
        assertEquals(PermPlan.Action.PROMPT, action("battery"))
        assertEquals("Allow", PermPlan.Action.PROMPT.label)
        assertEquals("Open Settings", PermPlan.Action.OPEN_SETTINGS.label)
        assertNull(PermPlan.Action.NONE.label)
    }

    @Test fun pcPermLabels() {
        assertEquals("Allowed", PermPlan.pcPermLabel("allow"))
        assertEquals("Asks first", PermPlan.pcPermLabel("ask"))
        assertEquals("Not allowed", PermPlan.pcPermLabel("deny"))
        assertEquals("Unknown", PermPlan.pcPermLabel(null))
    }
}
