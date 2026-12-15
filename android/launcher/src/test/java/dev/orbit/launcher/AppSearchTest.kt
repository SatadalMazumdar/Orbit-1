// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher

import dev.orbit.launcher.apps.AppSearch
import dev.orbit.launcher.apps.AppUse
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class AppSearchTest {
    private val apps = listOf("Maps", "Gmail", "Google Play Music", "Camera", "Calendar", "Calculator", "Chrome", "YouTube Music",
        "Signal", "Settings", "Éclair Reader", "1Password", "Files by Google", "Spotify", "Amazon Music")
    private val today = 20_000L
    private fun rank(q: String, use: Map<String, AppUse> = emptyMap()) = AppSearch.rank(q, apps, today, { it }, { use[it] })

    @Test fun emptyQueryIsTheAlphabet() {
        val all = rank("")
        assertEquals(apps.size, all.size)
        assertEquals(listOf("1Password", "Amazon Music", "Calculator", "Calendar", "Camera"), all.take(5))
        assertEquals("Éclair Reader", all[all.indexOf("Chrome") + 1]) // É files under E
        // use doesn't move the list
        assertEquals(all, rank("  ", mapOf("Spotify" to AppUse(500, today))))
    }

    @Test fun aBetterKindOfMatchWins() {
        // starts with > a word starts with > inside > letters in order
        assertEquals(listOf("Maps", "Amazon Music", "Gmail", "Camera"), rank("ma"))
        val mu = rank("mu")
        assertEquals(setOf("Google Play Music", "YouTube Music", "Amazon Music"), mu.take(3).toSet())
        assertEquals(AppSearch.PREFIX, AppSearch.tier("camera", "cam"))
        assertEquals(AppSearch.WORD, AppSearch.tier("google play music", "play"))
        assertEquals(AppSearch.INITIALS, AppSearch.tier("google play music", "gpm"))
        assertEquals(AppSearch.INSIDE, AppSearch.tier("spotify", "tif"))
        assertEquals(AppSearch.SCATTERED, AppSearch.tier("calculator", "cltr"))
        assertEquals(AppSearch.NONE, AppSearch.tier("camera", "xyz"))
        assertEquals(AppSearch.NONE, AppSearch.tier("camera", "z"))
        // a prefix beats a much-used word-start match
        val busy = mapOf("YouTube Music" to AppUse(999, today))
        assertEquals("Maps", rank("m", busy)[0])
    }

    @Test fun amongEqualMatchesTheUsedOnesComeFirst() {
        assertEquals(listOf("Calculator", "Calendar", "Camera", "Chrome"), rank("c").take(4))
        val use = mapOf("Chrome" to AppUse(40, today), "Camera" to AppUse(3, today - 1))
        assertEquals(listOf("Chrome", "Camera", "Calculator", "Calendar"), rank("c", use).take(4))
        // lately beats long ago
        val old = mapOf("Calendar" to AppUse(40, today - 120), "Calculator" to AppUse(4, today))
        assertEquals("Calculator", rank("cal", old)[0])
    }

    @Test fun typedLooselyStillFinds() {
        assertEquals("YouTube Music", rank("ytm")[0])       // its letters in order
        assertEquals("YouTube Music", rank("youtube")[0])
        assertEquals("Éclair Reader", rank("ecl")[0])
        assertEquals("Éclair Reader", rank("ÉCLAIR")[0])
        assertEquals("1Password", rank("1pass")[0])
        assertEquals("Files by Google", rank("files  by")[0])
        assertEquals("Google Play Music", rank("playmusic")[0])
        assertTrue(rank("qqq").isEmpty())
    }

    @Test fun frecencyFades() {
        assertEquals(0.0, AppSearch.frecency(null, today))
        assertEquals(0.0, AppSearch.frecency(AppUse(0, today), today))
        val now = AppSearch.frecency(AppUse(10, today), today)
        assertEquals(now / 2, AppSearch.frecency(AppUse(10, today - 7), today), 1e-9)
        assertTrue(AppSearch.frecency(AppUse(20, today), today) > now)
        assertEquals(now, AppSearch.frecency(AppUse(10, today + 3), today)) // a clock set back doesn't boost
        assertEquals(AppUse(1, today), AppSearch.used(null, today))
        assertEquals(AppUse(8, today), AppSearch.used(AppUse(7, today - 30), today))
    }

    @Test fun lettersForTheScrubber() {
        assertEquals('E', AppSearch.letter("Éclair Reader"))
        assertEquals('#', AppSearch.letter("1Password"))
        assertEquals('#', AppSearch.letter("  "))
        val list = rank("")
        val sections = AppSearch.sections(list)
        assertEquals(listOf('A', 'C', 'E', 'F', 'G', 'M', 'S', 'Y', '#'), sections.map { it.first })
        assertEquals(0, sections.last().second)            // 1Password is first in the list, # last on the scrubber
        assertEquals(list.indexOf("Calculator"), sections.first { it.first == 'C' }.second)
    }
}
