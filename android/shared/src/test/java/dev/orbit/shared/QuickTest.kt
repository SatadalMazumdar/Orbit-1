// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class QuickTest {
    private val desk = Device("a1", "Desk PC", "pc", source = "agent", agent = true, online = true, powerSaver = true,
        actions = listOf("shutdown", "restart", "lock", "ring", "power_saver_on", "power_saver_off", "custom:steam", "screen"),
        customActions = listOf(CustomAction("steam", "Steam")))
    private val laptop = Device("a2", "Laptop", "laptop", source = "agent", agent = true, online = true, powerSaver = false,
        actions = listOf("lock", "logoff", "power_saver_on", "power_saver_off"))
    private val off = Device("a3", "Media PC", "pc", source = "agent", agent = true, online = false, wake = WakeInfo("AA:BB:CC:DD:EE:FF"), actions = listOf("lock"))
    private val buds = Device("acc:bt:AA:BB", "Buds", "earbuds", source = "accessory", parentId = "android-1", online = true, actions = listOf("ring", "ring_stop"))
    private val night = Scene("s:9", "Good night", "moon", listOf(SceneStep("a1", "shutdown")))
    private val devices = listOf(desk, laptop, off, buds)

    @Test fun roundTrip() {
        val all = listOf(
            QuickAction.OnDevice("acc:bt:AA:BB", Actions.RING), QuickAction.OnDevice("a1", "custom:steam"),
            QuickAction.AllPcs(Actions.LOCK), QuickAction.RunScene("s:9"), QuickAction.SendClipboard,
        )
        all.forEach { assertEquals(it, Quick.parse(it.id), it.id) }
        assertEquals("dev:ring:acc:bt:AA:BB", all[0].id)
        assertNull(Quick.parse("dev:ring:"))
        assertNull(Quick.parse("dev::a1"))
        assertNull(Quick.parse("all:"))
        assertNull(Quick.parse("bogus"))
        assertNull(Quick.parse(""))
    }

    @Test fun defaultsRingMainPcAndSkipMissingScene() {
        assertEquals(listOf("dev:ring:a1", "all:lock", "scene:s:9", "all:power_saver", "clip"), Quick.defaults(listOf(night), "a1"))
        assertEquals(listOf("all:lock", "all:power_saver", "clip"), Quick.defaults(emptyList(), null))
        // The user's own list wins, de-duplicated, unknown entries dropped.
        assertEquals(listOf(QuickAction.SendClipboard), Quick.effective(listOf("clip", "clip", "nope"), emptyList(), "a1"))
        assertEquals(emptyList(), Quick.effective(emptyList(), listOf(night), "a1"))
    }

    @Test fun targetsAndPowerSaverToggle() {
        assertEquals(listOf("a1" to "lock", "a2" to "lock"), Quick.targets(QuickAction.AllPcs(Actions.LOCK), devices))
        // Mixed state → turn on everywhere; all on → turn off.
        assertEquals(listOf("a1" to "power_saver_on", "a2" to "power_saver_on"), Quick.targets(QuickAction.AllPcs(Actions.POWER_SAVER), devices))
        val allOn = devices.map { it.copy(powerSaver = true) }
        assertEquals(listOf("a1" to "power_saver_off", "a2" to "power_saver_off"), Quick.targets(QuickAction.AllPcs(Actions.POWER_SAVER), allOn))
        assertEquals(listOf("a1" to "power_saver_off"), Quick.targets(QuickAction.OnDevice("a1", Actions.POWER_SAVER), devices))
        assertEquals(emptyList(), Quick.targets(QuickAction.OnDevice("gone", Actions.LOCK), devices))
        assertEquals(emptyList(), Quick.targets(QuickAction.RunScene("s:9"), devices))
    }

    @Test fun describeFlags() {
        val sd = Quick.describe(QuickAction.OnDevice("a1", Actions.SHUTDOWN), devices, emptyList())
        assertTrue(sd.undoable); assertFalse(sd.hold); assertEquals("Shut down Desk PC", sd.name)
        val lo = Quick.describe(QuickAction.OnDevice("a2", Actions.LOGOFF), devices, emptyList())
        assertTrue(lo.hold); assertFalse(lo.undoable)
        val sc = Quick.describe(QuickAction.RunScene("s:9"), devices, listOf(night))
        assertTrue(sc.hold); assertEquals("Good night", sc.title)
        assertFalse(Quick.describe(QuickAction.RunScene("s:x"), devices, listOf(night)).available)
        assertEquals("Steam", Quick.describe(QuickAction.OnDevice("a1", "custom:steam"), devices, emptyList()).title)
        assertTrue(Quick.describe(QuickAction.OnDevice("a1", Actions.SCREEN), devices, emptyList()).needsUi)
        assertFalse(Quick.describe(QuickAction.OnDevice("a3", Actions.LOCK), devices, emptyList()).available, "offline")
        assertTrue(Quick.describe(QuickAction.OnDevice("a3", Actions.WAKE), devices, emptyList()).available)
        assertEquals("Lock all PCs", Quick.describe(QuickAction.AllPcs(Actions.LOCK), devices, emptyList()).title)
        assertEquals("2 PCs", Quick.describe(QuickAction.AllPcs(Actions.LOCK), devices, emptyList()).subtitle)
    }

    @Test fun aliases() {
        assertEquals(QuickAction.OnDevice("a1", Actions.LOCK), Quick.alias(Quick.ALIAS_LOCK_PC, emptyList(), "a1"))
        assertEquals(QuickAction.RunScene("s:9"), Quick.alias(Quick.ALIAS_GOODNIGHT, listOf(night), "a1"))
        assertNull(Quick.alias(Quick.ALIAS_GOODNIGHT, emptyList(), "a1"))
        assertNull(Quick.alias(Quick.ALIAS_RING_PC, emptyList(), null))
        val other = Scene("s:2", "Movie")
        assertEquals(QuickAction.RunScene("s:2"), Quick.alias(Quick.ALIAS_FAVOURITE_SCENE, listOf(night, other), "a1", listOf(QuickAction.RunScene("s:2"))))
        assertEquals(QuickAction.RunScene("s:9"), Quick.alias(Quick.ALIAS_FAVOURITE_SCENE, listOf(other, night), "a1"))
        assertEquals(QuickAction.SendClipboard, Quick.alias(Quick.ALIAS_CLIP, emptyList(), null))
        assertEquals(QuickAction.AllPcs("lock"), Quick.alias("all:lock", emptyList(), null))
    }

    @Test fun candidatesAndDeviceActions() {
        assertEquals(listOf("shutdown", "restart", "lock", "ring", "screen", "touchpad", "power_saver", "custom:steam"), Quick.deviceActions(desk))
        assertEquals(listOf("lock", "wake"), Quick.deviceActions(off))
        val groups = Quick.candidates(devices, listOf(night)).toMap()
        assertEquals(listOf("clip", "all:lock", "all:power_saver"), groups.getValue("General").map { it.id })
        assertEquals(listOf("scene:s:9"), groups.getValue("Multi-step").map { it.id })
        assertEquals(listOf("dev:ring:acc:bt:AA:BB"), groups.getValue("Buds").map { it.id })
    }

    /** Gaming mode (PROTOCOL 18.1): a per-PC toggle the "+" sheet offers where the PC lists gaming_on. */
    @Test fun gamingToggle() {
        val zone = java.time.ZoneOffset.UTC
        val now = java.time.Instant.parse("2026-12-08T10:00:00Z")
        val pc = laptop.copy(actions = laptop.actions + listOf(Actions.GAMING_ON, Actions.GAMING_OFF))
        val q = QuickAction.OnDevice("a2", Actions.GAMING)
        assertEquals(q, Quick.parse(q.id))
        assertEquals("dev:gaming:a2", q.id)
        assertTrue(Actions.GAMING in Quick.deviceActions(pc))
        assertFalse(Actions.GAMING in Quick.deviceActions(laptop))
        assertFalse(Actions.GAMING_ON in Actions.forDevice(pc).map { it.id }) // never a grid tile
        assertTrue(Quick.candidates(listOf(pc), emptyList()).toMap().getValue("Laptop").contains(q))
        // off → on; on by hand → off; on for a game → on by hand (it stays on after the game)
        assertEquals(listOf("a2" to "gaming_on"), Quick.targets(q, listOf(pc)))
        val byHand = pc.copy(gaming = true, gamingUntil = "2026-12-08T13:00:00Z")
        assertEquals(listOf("a2" to "gaming_off"), Quick.targets(q, listOf(byHand)))
        assertEquals(listOf("a2" to "gaming_on"), Quick.targets(q, listOf(pc.copy(gaming = true))))
        assertEquals("Laptop", Quick.gamingSubtitle(pc, now, zone))
        assertEquals("Laptop · on until 13:00", Quick.gamingSubtitle(byHand, now, zone))
        assertEquals("Laptop · on while a game runs", Quick.gamingSubtitle(pc.copy(gaming = true), now, zone))
        val info = Quick.describe(q, listOf(pc), emptyList())
        assertTrue(info.available); assertFalse(info.hold); assertFalse(info.destructive)
        assertEquals("Gaming mode · Laptop", info.name)
        assertEquals(R.drawable.ic_gamepad, info.iconRes)
        assertFalse(Quick.describe(q, listOf(laptop), emptyList()).available)
        assertFalse(Quick.describe(q, listOf(pc.copy(online = false)), emptyList()).available)
    }

    // ---- saved commands (PROTOCOL 57) ----

    private val deploy = PhoneCommand("d3pl0y", "Deploy the site", "globe")
    private val disk = PhoneCommand("fr33", "Free disk space", oneTap = true, last = PhoneRun("r1", RunCommands.DONE, ms = 400))
    private val cmds = mapOf("a1" to listOf(deploy, disk))

    @Test fun savedCommandRoundTrip() {
        val q = QuickAction.SavedCommand("acc:pc:7", "d3pl0y")
        assertEquals("cmd:d3pl0y:acc:pc:7", q.id)
        assertEquals(q, Quick.parse(q.id))
        // an id is the PC's own kind of id and nothing else: no text, path or argument can ride in one
        listOf("cmd:", "cmd:d3pl0y", "cmd:d3pl0y:", "cmd::a1", "cmd:rm -rf:a1", "cmd:../x:a1", "cmd:AB12:a1", "cmd:abc:a1", "cmd:" + "a".repeat(17) + ":a1")
            .forEach { assertNull(Quick.parse(it), it) }
    }

    @Test fun savedCommandAsksForAHoldUnlessMarkedSafe() {
        val held = Quick.describe(QuickAction.SavedCommand("a1", "d3pl0y"), devices, emptyList(), cmds)
        assertEquals(listOf("Deploy the site", "Desk PC"), listOf(held.title, held.subtitle))
        assertTrue(held.hold && held.available && !held.destructive && !held.undoable && !held.needsUi)
        assertEquals(R.drawable.ic_globe, held.iconRes)
        val tap = Quick.describe(QuickAction.SavedCommand("a1", "fr33"), devices, emptyList(), cmds)
        assertFalse(tap.hold)
        assertEquals(R.drawable.ic_terminal, tap.iconRes)
    }

    @Test fun savedCommandSaysWhyItCannotRun() {
        fun info(pc: String, id: String, all: Map<String, List<PhoneCommand>> = cmds) = Quick.describe(QuickAction.SavedCommand(pc, id), devices, emptyList(), all)
        // not heard of (yet): held, no guess about what it is, and the PC decides when it is tried
        val unknown = info("a2", "d3pl0y")
        assertEquals(listOf("Command", "Laptop"), listOf(unknown.title, unknown.subtitle))
        assertTrue(unknown.hold && unknown.available)
        assertEquals("Not on Desk PC any more", info("a1", "g0ne").subtitle)
        assertFalse(info("a1", "g0ne").available)
        assertEquals("Media PC · offline", info("a3", "d3pl0y", mapOf("a3" to listOf(deploy))).subtitle)
        assertFalse(info("a3", "d3pl0y", mapOf("a3" to listOf(deploy))).available)
        assertEquals("Removed device", info("zz", "d3pl0y").subtitle)
        val running = info("a1", "d3pl0y", mapOf("a1" to listOf(deploy.copy(running = true))))
        assertEquals("Desk PC · running", running.subtitle)
        assertTrue(running.available) // it may have ended since, or may run twice at once: the PC decides
    }
}
