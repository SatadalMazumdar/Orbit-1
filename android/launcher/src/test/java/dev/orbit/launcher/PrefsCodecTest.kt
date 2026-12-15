// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher

import dev.orbit.launcher.apps.AppUse
import dev.orbit.launcher.settings.ClockStyle
import dev.orbit.launcher.settings.DeckSection
import dev.orbit.launcher.settings.LauncherPrefs
import dev.orbit.launcher.settings.PrefsCodec
import dev.orbit.launcher.settings.SectionSetting
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class PrefsCodecTest {
    @Test fun defaults() {
        val p = LauncherPrefs()
        assertFalse(p.deckMode)
        assertEquals(listOf(DeckSection.Agents, DeckSection.Shortcuts, DeckSection.Playing, DeckSection.Home), p.shownSections)
        assertEquals(ClockStyle.System, p.clock)
        assertTrue(p.favourites.isEmpty())
        assertEquals(PrefsCodec.DEFAULT_SECTIONS, PrefsCodec.sections(null))
        assertEquals(PrefsCodec.DEFAULT_SECTIONS, PrefsCodec.sections(""))
    }

    @Test fun sectionsKeepOrderAndHiddenOnes() {
        val s = PrefsCodec.sections("playing,-agents,home,shortcuts")
        assertEquals(listOf(DeckSection.Playing, DeckSection.Agents, DeckSection.Home, DeckSection.Shortcuts), s.map { it.section })
        assertEquals(listOf(true, false, true, true), s.map { it.on })
        assertEquals("playing,-agents,home,shortcuts", PrefsCodec.sections(s))
        assertEquals(s, PrefsCodec.sections(PrefsCodec.sections(s)))
    }

    @Test fun oldOrBrokenSectionValuesStillGiveEverySectionOnce() {
        // an unknown word is dropped, a repeat counts once, a section that didn't exist yet comes after, shown
        val s = PrefsCodec.sections(" home , weather,-home,,-playing,--agents")
        assertEquals(listOf(DeckSection.Home, DeckSection.Playing, DeckSection.Agents, DeckSection.Shortcuts), s.map { it.section })
        assertEquals(listOf(true, false, true, true), s.map { it.on })
        assertEquals(DeckSection.entries.toSet(), PrefsCodec.sections("\u0000garbage").map { it.section }.toSet())
    }

    @Test fun favourites() {
        assertEquals(emptyList(), PrefsCodec.favourites(null))
        assertEquals(listOf("a/b#0", "c/d#0"), PrefsCodec.favourites("a/b#0\n\n  c/d#0 \na/b#0\n"))
        val many = (1..9).map { "app$it" }
        assertEquals(many.take(PrefsCodec.MAX_FAVOURITES), PrefsCodec.favourites(many.joinToString("\n")))
        assertEquals(listOf("a", "b"), PrefsCodec.favourites(PrefsCodec.favourites(listOf("a", "b"))))
        // pin, unpin, and a full row says no
        assertEquals(listOf("a", "b"), PrefsCodec.toggleFavourite(listOf("a"), "b"))
        assertEquals(listOf("b"), PrefsCodec.toggleFavourite(listOf("a", "b"), "a"))
        assertNull(PrefsCodec.toggleFavourite(many.take(PrefsCodec.MAX_FAVOURITES), "new"))
        // an uninstalled favourite isn't drawn, the others keep their order
        assertEquals(listOf("c", "a"), PrefsCodec.present(listOf("c", "gone", "a"), setOf("a", "b", "c")))
    }

    @Test fun moving() {
        val l = listOf("a", "b", "c")
        assertEquals(listOf("b", "a", "c"), PrefsCodec.move(l, 1, -1))
        assertEquals(listOf("a", "c", "b"), PrefsCodec.move(l, 1, 1))
        assertEquals(l, PrefsCodec.move(l, 0, -1))
        assertEquals(l, PrefsCodec.move(l, 2, 1))
        assertEquals(l, PrefsCodec.move(l, 7, 1))
        val s = PrefsCodec.move(PrefsCodec.DEFAULT_SECTIONS, 2, -1)
        assertEquals(listOf(DeckSection.Agents, DeckSection.Playing, DeckSection.Shortcuts, DeckSection.Home), s.map(SectionSetting::section))
    }

    @Test fun clock() {
        assertEquals(ClockStyle.H24, PrefsCodec.clock("24"))
        assertEquals(ClockStyle.H12, PrefsCodec.clock("12"))
        assertEquals(ClockStyle.System, PrefsCodec.clock("13"))
        assertEquals(ClockStyle.System, PrefsCodec.clock(null))
        assertTrue(ClockStyle.System.is24(system = true))
        assertFalse(ClockStyle.System.is24(system = false))
        assertFalse(ClockStyle.H12.is24(system = true))
        assertTrue(ClockStyle.H24.is24(system = false))
    }

    @Test fun usage() {
        val map = mapOf("com.a/com.a.Main#0" to AppUse(3, 20_000), "odd key with spaces#10" to AppUse(1, 19_990))
        assertEquals(map, PrefsCodec.usage(PrefsCodec.usage(map)))
        // broken lines are skipped, the rest is kept
        assertEquals(mapOf("k" to AppUse(2, 5)), PrefsCodec.usage("x 5 k\n2 5 k\n-1 5 j\n3 -2 j\n4 4\n\n"))
        assertEquals(emptyMap(), PrefsCodec.usage(null))
        val many = (1..PrefsCodec.MAX_USAGE + 50).associate { "k$it" to AppUse(1, it.toLong()) }
        val kept = PrefsCodec.usage(PrefsCodec.usage(many))
        assertEquals(PrefsCodec.MAX_USAGE, kept.size)
        assertTrue("k${PrefsCodec.MAX_USAGE + 50}" in kept && "k1" !in kept) // the latest are the ones kept
    }
}
