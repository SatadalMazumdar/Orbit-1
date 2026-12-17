// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import dev.orbit.shared.Actions
import dev.orbit.shared.AgentItem
import dev.orbit.shared.AgentMsg
import dev.orbit.shared.Battery
import dev.orbit.shared.Device
import dev.orbit.shared.PendingAction
import dev.orbit.shared.WakeInfo
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Home's choices (HomeGlance): status line, hero PC and buttons, "Needs you", "At a glance", the devices' styles. */
class HomeGlanceTest {
    private val self = Device("android-me", "Pixel", "phone", source = "self", online = true)
    private fun pc(id: String, name: String, online: Boolean = true, actions: List<String> = listOf(Actions.LOCK, Actions.SLEEP), caps: List<String> = emptyList()) =
        Device(id, name, "pc", agent = true, online = online, actions = actions, caps = caps)

    @Test fun greetingFollowsTheDay() {
        assertEquals("Good morning", HomeGlance.greeting(7))
        assertEquals("Good afternoon", HomeGlance.greeting(13))
        assertEquals("Good evening", HomeGlance.greeting(20))
        assertEquals("Good evening", HomeGlance.greeting(2))
    }

    @Test fun statusSaysWhatIsOffline() {
        val r = pc("r", "R")
        val desk = pc("d", "Desk")
        val tv = Device("tv", "TV", "tv", online = true)
        assertEquals("Pair a PC to get started", HomeGlance.status(listOf(self), self.id, noPcs = true, loading = false).text)
        assertEquals("Checking your devices…", HomeGlance.status(listOf(self), self.id, noPcs = false, loading = true).text)
        assertEquals("No other devices yet", HomeGlance.status(listOf(self), self.id, false, false).text)
        HomeGlance.status(listOf(self, r), self.id, false, false).let {
            assertEquals("R is connected", it.text); assertEquals(HomeGlance.Tone.Good, it.tone)
        }
        assertEquals("All 3 devices connected", HomeGlance.status(listOf(self, r, desk, tv), self.id, false, false).text)
        HomeGlance.status(listOf(self, r.copy(online = false), desk, tv), self.id, false, false).let {
            assertEquals("R is offline", it.text); assertEquals(HomeGlance.Tone.Warn, it.tone)
        }
        assertEquals("R and Desk are offline", HomeGlance.status(listOf(r.copy(online = false), desk.copy(online = false), tv), self.id, false, false).text)
        assertEquals("None of your devices answer", HomeGlance.status(listOf(r.copy(online = false), desk.copy(online = false)), self.id, false, false).text)
        val four = listOf("a", "b", "c").map { pc(it, it.uppercase(), online = false) } + tv
        assertEquals("3 devices are offline", HomeGlance.status(four, self.id, false, false).text)
    }

    @Test fun accessoriesAndHiddenDevicesDontMakeTheStatusWarn() {
        val buds = Device("acc:buds", "Buds", "earbuds", parentId = self.id, online = false)
        val hidden = pc("h", "Old", online = false).copy(hidden = true)
        assertEquals(HomeGlance.Tone.Good, HomeGlance.status(listOf(self, pc("r", "R"), buds, hidden), self.id, false, false).tone)
    }

    @Test fun heroIsTheFirstOnlinePcElseTheFirstPc() {
        val a = pc("a", "A", online = false)
        val b = pc("b", "B")
        assertEquals("b", HomeGlance.hero(listOf(self, a, b))?.id)
        assertEquals("a", HomeGlance.hero(listOf(self, a))?.id)
        assertNull(HomeGlance.hero(listOf(self)))
        assertNull(HomeGlance.hero(listOf(b.copy(hidden = true))))
        assertEquals(listOf(self.id, "a"), HomeGlance.others(listOf(self, a, b), "b").map { it.id })
    }

    @Test fun heroActionsAreWhatThePcCanRunNow() {
        // A PC that can't take files / text (caps without "send"): four power / screen buttons.
        val full = pc("r", "R", actions = listOf(Actions.SHUTDOWN, Actions.LOCK, Actions.SLEEP, Actions.SCREEN_OFF, Actions.SCREEN), caps = listOf(Caps.POWER, Caps.SCREEN))
        assertEquals(listOf(Actions.LOCK, Actions.SLEEP, Actions.SCREEN_OFF, Actions.SCREEN), HomeGlance.heroActions(full))
        val sends = full.copy(caps = listOf(Caps.POWER, Caps.SEND, Caps.SCREEN))
        assertEquals(listOf(Actions.LOCK, Actions.SLEEP, Actions.SCREEN_OFF, HomeGlance.CLIPBOARD), HomeGlance.heroActions(sends))
        assertEquals(listOf(Actions.WAKE), HomeGlance.heroActions(full.copy(online = false, wake = WakeInfo(mac = "aa:bb:cc:dd:ee:ff"))))
        assertEquals(emptyList<String>(), HomeGlance.heroActions(full.copy(online = false)))
    }

    @Test fun attentionListsWhatNeedsTheUserInOrder() {
        val q = AgentItem("r", "R", AgentMsg("1", kind = AgentMsg.QUESTION, title = "Deploy?", state = AgentMsg.OPEN))
        val shutting = pc("r", "R").copy(pending = PendingAction(Actions.SHUTDOWN, "2026-11-28T22:00:00Z"))
        val buds = Device("acc:buds", "Buds", "earbuds", parentId = self.id, online = false)
        val watch = Device("watch", "Watch", "watch", online = true, battery = Battery(9))
        val charging = Device("tab", "Tab", "tablet", online = true, battery = Battery(5, charging = true))
        val selfLow = self.copy(battery = Battery(4))
        val items = HomeGlance.attention(listOf(selfLow, shutting, buds, watch, charging), self.id, listOf(q, q), setOf(buds.id))
        assertEquals(listOf("questions", "pending:r", "left:acc:buds", "battery:watch"), items.map { it.key })
        assertEquals(2, (items[0] as HomeGlance.Attention.Questions).count)
        assertTrue(HomeGlance.attention(listOf(self, pc("r", "R")), self.id, emptyList(), emptySet()).isEmpty())
    }

    @Test fun theLaunchersNeedsAreHomesCardsButTheQuestions() {
        val q = AgentItem("r", "R", AgentMsg("1", kind = AgentMsg.QUESTION, title = "Deploy?", state = AgentMsg.OPEN))
        val shutting = pc("r", "R").copy(pending = PendingAction(Actions.SHUTDOWN, "2026-11-28T22:00:00Z"))
        val buds = Device("acc:buds", "Buds", "earbuds", parentId = self.id, online = false)
        val watch = Device("watch", "Watch", "watch", online = true, battery = Battery(9))
        val items = HomeGlance.attention(listOf(self, shutting, buds, watch), self.id, listOf(q), setOf(buds.id))
        val needs = HomeGlance.deckNeeds(items) { "23:00" }
        assertEquals(listOf("pending", "left", "battery"), needs.map { it.kind })
        assertEquals(listOf("R: shutting down at 23:00", "Buds left behind?", "Watch is at 9%"), needs.map { it.text })
        assertEquals("R: shutting down", HomeGlance.deckNeeds(HomeGlance.attention(listOf(pc("r", "R").copy(pending = PendingAction(Actions.SHUTDOWN))), self.id, emptyList(), emptySet())) { "x" }.single().text)
    }

    @Test fun aPendingActionOnAnOfflinePcIsNotShown() {
        val gone = pc("r", "R", online = false).copy(pending = PendingAction(Actions.SHUTDOWN))
        assertTrue(HomeGlance.attention(listOf(gone), self.id, emptyList(), emptySet()).isEmpty())
    }

    @Test fun needsYouCountsWhatNeedsTheUser() {
        val watch = Device("watch", "Watch", "watch", online = true, battery = Battery(9))
        assertNull(HomeGlance.needsYou(emptyList()))
        val one = HomeGlance.attention(listOf(self, watch), self.id, emptyList(), emptySet())
        assertEquals("1 thing needs you", HomeGlance.needsYou(one))
        val shutting = pc("r", "R").copy(pending = PendingAction(Actions.SHUTDOWN))
        assertEquals("2 things need you", HomeGlance.needsYou(HomeGlance.attention(listOf(self, watch, shutting), self.id, emptyList(), emptySet())))
    }

    // ---- At a glance, batteries, one line ----

    @Test fun glanceCountsOnlineAndFindsTheLowestBattery() {
        val buds = Device("acc:buds", "Buds", "earbuds", parentId = self.id, online = true, connected = true, battery = Battery(12))
        val watch = Device("acc:watch", "Watch", "watch", parentId = self.id, online = true, connected = true, battery = Battery(5, charging = true))
        val laptop = pc("l", "Laptop").copy(battery = Battery(64))
        val gone = pc("g", "Gaming", online = false).copy(battery = Battery(3))
        val g = HomeGlance.glance(listOf(self.copy(battery = Battery(2)), laptop, gone, buds, watch), self.id, needs = 1, unread = 4)
        assertEquals(1, g.online); assertEquals(2, g.count) // accessories and this phone don't count
        assertEquals("acc:buds", g.lowest?.id) // not this phone, not charging, not offline
        assertEquals(12, g.lowestLevel)
        assertEquals(1, g.needs); assertEquals(4, g.unread)
        HomeGlance.glance(listOf(self, pc("d", "Desk")), self.id, 0, 0).let { assertNull(it.lowest); assertNull(it.lowestLevel) }
    }

    @Test fun batteriesGoLowestFirstOfflineLast() {
        val a = pc("a", "A").copy(battery = Battery(80))
        val b = pc("b", "B").copy(battery = Battery(20))
        val off = pc("o", "O", online = false).copy(battery = Battery(5))
        val none = pc("n", "N")
        assertEquals(listOf("b", "a", "o"), HomeGlance.byBattery(listOf(a, off, none, b)).map { it.id })
    }

    @Test fun devicesLineNamesOfflineAndALowBattery() {
        val buds = Device("acc:buds", "Buds", "earbuds", parentId = self.id, online = true, connected = true, battery = Battery(12))
        assertEquals("No devices yet", HomeGlance.devicesLine(emptyList()))
        assertEquals("1 device", HomeGlance.devicesLine(listOf(pc("d", "Desk"))))
        assertEquals("3 devices · 1 offline · Buds at 12%", HomeGlance.devicesLine(listOf(pc("d", "Desk"), pc("g", "G", online = false), buds)))
        // Not low enough to mention.
        assertEquals("2 devices", HomeGlance.devicesLine(listOf(pc("d", "Desk"), buds.copy(battery = Battery(64)))))
    }

    // ---- The devices as cards and rings ----

    @Test fun deviceLineSaysTheOneThingThatMatters() {
        val tab = Device("tab", "Tab", "tablet", online = true, battery = Battery(62))
        assertEquals("62%", HomeGlance.deviceLine(tab))
        assertEquals("Charging · 62%", HomeGlance.deviceLine(tab.copy(battery = Battery(62, charging = true))))
        assertEquals("Offline", HomeGlance.deviceLine(tab.copy(online = false, battery = Battery(62, charging = true))))
        assertEquals("Online", HomeGlance.deviceLine(pc("r", "R")))
        assertEquals("Shutting down", HomeGlance.deviceLine(pc("r", "R").copy(pending = PendingAction(Actions.SHUTDOWN))))
        // An accessory that dropped off its phone is offline even when its host still lists it.
        val buds = Device("acc:buds", "Buds", "earbuds", parentId = self.id, online = true, connected = false, battery = Battery(40))
        assertEquals("Offline", HomeGlance.deviceLine(buds))
    }

    @Test fun topDevicesLeaveOutThisPhoneAndPutAccessoriesLast() {
        val buds = Device("acc:buds", "Buds", "earbuds", parentId = self.id, online = true)
        val hidden = pc("h", "Old").copy(hidden = true)
        val list = HomeGlance.topDevices(listOf(buds, self, pc("r", "R"), hidden, pc("d", "Desk")), self.id)
        assertEquals(listOf("r", "d", "acc:buds"), list.map { it.id })
    }

    @Test fun summaryCountsDevicesAndOnlineLikeTheStatusLine() {
        val buds = Device("acc:buds", "Buds", "earbuds", parentId = self.id, online = true)
        val tv = Device("tv", "TV", "tv", online = false)
        HomeGlance.summary(listOf(self, pc("r", "R"), pc("d", "Desk"), tv, buds), self.id, false, false).let {
            assertEquals(3, it.count); assertEquals(2, it.online); assertEquals(1, it.accessories)
            assertEquals("3 devices", it.headline)
            assertEquals("2 online · 1 accessory", it.detail)
            assertEquals("2 of 3 online", it.centre)
        }
        assertEquals("All online", HomeGlance.summary(listOf(self, pc("r", "R"), pc("d", "Desk")), self.id, false, false).detail)
        assertEquals("All offline", HomeGlance.summary(listOf(pc("r", "R", false), pc("d", "Desk", false)), self.id, false, false).detail)
        HomeGlance.summary(listOf(self, pc("r", "R")), self.id, false, false).let {
            assertEquals("1 device", it.headline); assertEquals("Online", it.detail)
        }
        HomeGlance.summary(listOf(self), self.id, noPcs = true, loading = false).let {
            assertEquals(0, it.count); assertEquals("Pair a PC to get started", it.centre)
        }
        assertEquals("Checking your devices…", HomeGlance.summary(listOf(self), self.id, false, loading = true).detail)
    }

    @Test fun overflowKeepsOneSlotForMore() {
        HomeGlance.overflow(3).let { assertEquals(3, it.shown); assertEquals(0, it.more); assertEquals(3, it.slots) }
        HomeGlance.overflow(10).let { assertEquals(10, it.shown); assertEquals(0, it.more) }
        HomeGlance.overflow(14).let { assertEquals(9, it.shown); assertEquals(5, it.more); assertEquals(10, it.slots) }
        assertEquals(0, HomeGlance.overflow(0).slots)
    }

    @Test fun ringPointsStartAtTheTopAndGoClockwise() {
        val four = HomeGlance.ringPoints(4)
        fun near(e: Pair<Float, Float>, a: Pair<Float, Float>) {
            assertEquals(e.first, a.first, 1e-4f); assertEquals(e.second, a.second, 1e-4f)
        }
        near(0f to -1f, four[0]) // 12 o'clock (y grows downward)
        near(1f to 0f, four[1]) // 3 o'clock
        near(0f to 1f, four[2])
        near(-1f to 0f, four[3])
        assertEquals(1, HomeGlance.ringPoints(1).size)
    }

    @Test fun ringBubblesShrinkWithMoreDevicesAndNeverTouch() {
        val one = HomeGlance.ringGeometry(340f, 1, 18f)
        val ten = HomeGlance.ringGeometry(340f, 10, 18f)
        assertEquals(HomeGlance.BUBBLE_MAX, one.bubble, 0.01f)
        assertTrue(ten.bubble < one.bubble && ten.bubble >= HomeGlance.BUBBLE_MIN)
        assertTrue(one.fits && ten.fits)
        // Neighbouring centres are at least one bubble + label apart.
        val chord = 2 * ten.radius * kotlin.math.sin(Math.PI / 10).toFloat()
        assertTrue(chord >= ten.bubble + 18f)
        // Everything stays inside the square.
        assertTrue(ten.radius + (ten.bubble + 18f) / 2 <= 170.01f)
        assertTrue(ten.centre <= HomeGlance.CENTRE_MAX)
    }

    @Test fun ringFallsBackWhenItCantFit() {
        assertTrue(HomeGlance.ringFits(392f, 520f, 1f, 6))
        assertFalse(HomeGlance.ringFits(392f, 520f, 1.6f, 6)) // big fonts
        assertFalse(HomeGlance.ringFits(300f, 520f, 1f, 6)) // narrow
        assertFalse(HomeGlance.ringFits(392f, 200f, 1f, 6)) // short (banners took the room)
        assertFalse(HomeGlance.ringFits(340f, 340f, 1.3f, 10)) // too many bubbles for the space
    }

    @Test fun badgeCountsWhatIsOnEachDevice() {
        val q = AgentItem("r", "R", AgentMsg("1", kind = AgentMsg.QUESTION, title = "Deploy?", state = AgentMsg.OPEN))
        val q2 = AgentItem("r", "R", AgentMsg("2", kind = AgentMsg.QUESTION, title = "Merge?", state = AgentMsg.OPEN))
        val other = AgentItem("d", "Desk", AgentMsg("3", kind = AgentMsg.QUESTION, title = "?", state = AgentMsg.OPEN))
        val r = pc("r", "R").copy(pending = PendingAction(Actions.SHUTDOWN), battery = Battery(9))
        HomeGlance.badge(r, self.id, listOf(q, q2, other), emptySet()).let {
            assertEquals(4, it.count)
            assertEquals(listOf("2 agent questions", "Shutting down", "Low battery"), it.labels)
        }
        val buds = Device("acc:buds", "Buds", "earbuds", parentId = self.id, online = false, battery = Battery(5))
        HomeGlance.badge(buds, self.id, emptyList(), setOf(buds.id)).let {
            assertEquals(1, it.count); assertEquals(listOf("Left behind"), it.labels)
        }
        assertEquals(0, HomeGlance.badge(pc("d", "Desk", online = false).copy(pending = PendingAction(Actions.SLEEP)), self.id, emptyList(), emptySet()).count)
        assertEquals(0, HomeGlance.badge(pc("t", "Tab").copy(battery = Battery(5, charging = true)), self.id, emptyList(), emptySet()).count)
    }

    @Test fun deviceDescriptionSaysChargingOnlyWhileHere() {
        val tab = Device("tab", "Tab", "tablet", online = true, battery = Battery(62, charging = true))
        assertEquals("Tab, online, 62 percent, Charging", HomeGlance.deviceDescription(tab))
        assertEquals("Tab, offline, 62 percent", HomeGlance.deviceDescription(tab.copy(online = false)))
        assertEquals("R, online, plugged in", HomeGlance.deviceDescription(pc("r", "R")))
    }
}
