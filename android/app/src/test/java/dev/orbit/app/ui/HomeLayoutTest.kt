// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

/** Home's arrangement (HomeLayout): the looks, the stored JSON, reading it back whatever it holds, the edits. */
class HomeLayoutTest {
    private fun ids(l: HomeLayout) = l.blocks.map { it.block.id }

    @Test fun everyLookListsEverySectionOnceGreetingFirst() {
        HomeLook.entries.forEach { look ->
            assertEquals(look.id, HomeBlock.entries.toSet(), look.blocks.map { it.block }.toSet())
            assertEquals(look.id, HomeBlock.entries.size, look.blocks.size)
            assertEquals(look.id, HomeBlock.Header, look.blocks.first().block)
            assertTrue(look.id, look.blocks.first().on)
            look.blocks.forEach { assertTrue("${look.id} ${it.block.id}", it.style in it.block.styles) }
        }
    }

    @Test fun looksCanBeToldApart() {
        // No two looks share order, styles and drawing all at once.
        val keys = HomeLook.entries.map { l -> Triple(l.blocks.filter { it.on }, l.surface, l.radius) }
        assertEquals(keys.size, keys.toSet().size)
        assertEquals("overview", HomeLayout.DEFAULT.look.id)
    }

    @Test fun nothingStoredStartsOnOverviewOrRingsForRingUsers() {
        assertSame(HomeLook.Overview, HomeLayout.read(null).look)
        assertSame(HomeLook.Overview, HomeLayout.read("", "simple").look)
        assertSame(HomeLook.Overview, HomeLayout.read(null, "minimal").look)
        assertSame(HomeLook.Rings, HomeLayout.read(null, "ring").look)
        assertEquals(HomeLook.Rings.blocks, HomeLayout.read(null, "ring").blocks)
        // Once a layout is stored the old style no longer matters.
        assertSame(HomeLook.Focus, HomeLayout.read(HomeLayout.of(HomeLook.Focus).toJson(), "ring").look)
    }

    @Test fun jsonRoundTrips() {
        val l = HomeLayout.of(HomeLook.Console, HomeAccent.Violet)
            .move(HomeBlock.Notes, -3).toggle(HomeBlock.Summary, false).withStyle(HomeBlock.Devices, HomeStyle.BATTERIES)
        val json = l.toJson()
        assertTrue(json.startsWith("{\"v\":1,\"look\":\"console\",\"accent\":\"violet\",\"blocks\":[{\"id\":\"header\",\"on\":true,\"style\":\"compact\"}"))
        assertEquals(l, HomeLayout.read(json))
    }

    @Test fun brokenValuesGiveTheDefault() {
        listOf("{", "[]", "42", "{\"look\":\"spaceship\"}", "{\"v\":1}", "null").forEach { assertEquals(it, HomeLayout.DEFAULT, HomeLayout.read(it)) }
    }

    @Test fun unknownSectionsAndStylesAreDroppedMissingOnesComeBackInPlace() {
        val json = """{"v":7,"look":"overview","accent":"neon","blocks":[
            {"id":"header","on":false,"style":"huge"},
            {"id":"weather","on":true,"style":"card"},
            {"id":"devices","on":true,"style":"rings"},
            {"id":"pc","on":false,"style":"sideways"},
            {"id":"devices","on":false,"style":"list"},
            {"id":"needs","style":"cards"},
            {"id":"notes","on":"yes"}
        ]}"""
        val l = HomeLayout.read(json)
        assertSame(HomeAccent.Mint, l.accent) // unknown accent
        val header = l.setting(HomeBlock.Header)
        assertTrue(header.on); assertEquals(HomeStyle.TITLE, header.style) // always on; unknown style = the look's
        assertEquals(HomeStyle.RINGS, l.style(HomeBlock.Devices)) // the first copy wins
        assertFalse(l.on(HomeBlock.Pc)); assertEquals(HomeStyle.CARD, l.style(HomeBlock.Pc))
        assertTrue(l.on(HomeBlock.Needs)); assertTrue(l.on(HomeBlock.Notes)) // missing / unreadable switch = the look's
        // Each missing one goes after the nearest section before it in Overview: Summary after the greeting,
        // Shortcuts after Pc, Commands after Shortcuts, Routines after Devices, Agents after Routines.
        assertEquals(listOf("header", "summary", "devices", "routines", "agents", "pc", "shortcuts", "commands", "needs", "notes"), ids(l))
    }

    @Test fun routinesComeToLayoutsStoredBeforeThem() {
        // A layout saved before Routines existed: it shows up on, near the devices, and the look isn't "customised".
        HomeLook.entries.forEach { look ->
            val old = HomeLayout.of(look).let { it.copy(blocks = it.blocks.filter { s -> s.block != HomeBlock.Routines }) }
            val read = HomeLayout.read(old.toJson())
            assertEquals(look.id, look.blocks, read.blocks)
            assertTrue(look.id, read.on(HomeBlock.Routines))
            assertFalse(look.id, read.customised)
        }
        // Moved by the user: the rest of their order stays, Routines right after their devices.
        val json = """{"v":1,"look":"overview","blocks":[{"id":"header","on":true,"style":"title"},{"id":"devices","on":true,"style":"list"},
            {"id":"summary","on":true,"style":"tiles"},{"id":"needs","on":true,"style":"cards"},{"id":"pc","on":true,"style":"card"},
            {"id":"shortcuts","on":true,"style":"grid"},{"id":"agents","on":true,"style":"card"},{"id":"notes","on":true,"style":"card"}]}"""
        assertEquals(listOf("header", "devices", "routines", "summary", "needs", "pc", "shortcuts", "commands", "agents", "notes"), ids(HomeLayout.read(json)))
    }

    @Test fun commandsComeToLayoutsStoredBeforeThem() {
        // A layout saved before Commands existed: it shows up on, right after the shortcuts, and the look isn't "customised".
        HomeLook.entries.forEach { look ->
            val old = HomeLayout.of(look).let { it.copy(blocks = it.blocks.filter { s -> s.block != HomeBlock.Commands }) }
            val read = HomeLayout.read(old.toJson())
            assertEquals(look.id, look.blocks, read.blocks)
            assertTrue(look.id, read.on(HomeBlock.Commands))
            assertFalse(look.id, read.customised)
            val at = read.blocks.indexOfFirst { it.block == HomeBlock.Commands }
            assertEquals(look.id, HomeBlock.Shortcuts, read.blocks[at - 1].block)
        }
    }

    @Test fun greetingStaysFirstAndOn() {
        val l = HomeLayout.DEFAULT
        assertEquals(l, l.toggle(HomeBlock.Header, false))
        assertEquals(l, l.move(HomeBlock.Header, 3))
        assertEquals("header", ids(l.move(HomeBlock.Summary, -1)).first())
        assertEquals(l, l.moveTo(0, 4))
        assertEquals("header", ids(l.moveTo(5, 0)).first())
        // A stored list with the greeting elsewhere is put back in order.
        val json = """{"v":1,"look":"focus","blocks":[{"id":"pc","on":true,"style":"card"},{"id":"header","on":true,"style":"compact"}]}"""
        HomeLayout.read(json).let { assertEquals("header", ids(it).first()); assertEquals(HomeStyle.COMPACT, it.style(HomeBlock.Header)) }
    }

    @Test fun editsMoveToggleAndRestyle() {
        val l = HomeLayout.DEFAULT
        assertEquals(listOf("header", "summary", "needs", "pc", "shortcuts", "commands", "devices", "routines", "agents", "notes"), ids(l))
        assertEquals(listOf("header", "summary", "needs", "pc", "shortcuts", "devices", "commands", "routines", "agents", "notes"), ids(l.move(HomeBlock.Devices, -1)))
        assertEquals(l, l.move(HomeBlock.Notes, 1)) // already last
        assertEquals(listOf("header", "devices", "summary", "needs", "pc", "shortcuts", "commands", "routines", "agents", "notes"), ids(l.moveTo(6, 1)))
        assertFalse(l.toggle(HomeBlock.Agents, false).on(HomeBlock.Agents))
        assertEquals(HomeStyle.CARDS, l.withStyle(HomeBlock.Devices, HomeStyle.CARDS).style(HomeBlock.Devices))
        assertEquals(l, l.withStyle(HomeBlock.Devices, HomeStyle.CHIPS)) // not one of its styles
    }

    @Test fun customisedAndPickingALook() {
        val l = HomeLayout.of(HomeLook.Board, HomeAccent.Pink)
        assertFalse(l.customised)
        assertFalse(l.withAccent(HomeAccent.Blue).customised) // the accent isn't the arrangement
        val changed = l.toggle(HomeBlock.Notes, false)
        assertTrue(changed.customised)
        assertEquals(l, changed.reset())
        changed.withLook(HomeLook.Focus).let {
            assertSame(HomeLook.Focus, it.look); assertSame(HomeAccent.Pink, it.accent); assertFalse(it.customised)
        }
    }

    @Test fun boardPutsAgentsAndNotesSideBySide() {
        val shown = listOf(HomeBlock.Summary, HomeBlock.Agents, HomeBlock.Notes, HomeBlock.Devices)
        assertEquals(listOf(1, 2, 1), HomeLayout.rows(shown, board = true).map { it.size })
        assertEquals(listOf(1, 1, 1, 1), HomeLayout.rows(shown, board = false).map { it.size })
        // Apart, or only one of them: full width.
        assertEquals(listOf(1, 1, 1), HomeLayout.rows(listOf(HomeBlock.Agents, HomeBlock.Pc, HomeBlock.Notes), board = true).map { it.size })
        assertEquals(listOf(1), HomeLayout.rows(listOf(HomeBlock.Notes), board = true).map { it.size })
    }
}
