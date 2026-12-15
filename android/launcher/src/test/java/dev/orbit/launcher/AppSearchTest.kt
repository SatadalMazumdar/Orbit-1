// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher

import dev.orbit.launcher.apps.AppSearch
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class AppSearchTest {
    private val apps = listOf("Maps", "Gmail", "Google Play Music", "Camera", "Calendar", "Calculator", "Chrome", "YouTube Music",
        "Signal", "Settings", "Éclair Reader", "1Password", "Files by Google", "Spotify", "Amazon Music")
    private fun rank(q: String, score: Map<String, Double> = emptyMap()) = AppSearch.rank(q, apps, { it }, { score[it] ?: 0.0 })

    @Test fun emptyQueryIsTheAlphabet() {
        val all = rank("")
        assertEquals(apps.size, all.size)
        assertEquals(listOf("1Password", "Amazon Music", "Calculator", "Calendar", "Camera"), all.take(5))
        assertEquals("Éclair Reader", all[all.indexOf("Chrome") + 1]) // É files under E
        // use doesn't move the list
        assertEquals(all, rank("  ", mapOf("Spotify" to 2.0)))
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
        val busy = mapOf("YouTube Music" to 3.0)
        assertEquals("Maps", rank("m", busy)[0])
    }

    @Test fun amongEqualMatchesTheUsedOnesComeFirst() {
        assertEquals(listOf("Calculator", "Calendar", "Camera", "Chrome"), rank("c").take(4))
        // the suggestions' score breaks the tie
        val use = mapOf("Chrome" to 0.9, "Camera" to 0.4)
        assertEquals(listOf("Chrome", "Camera", "Calculator", "Calendar"), rank("c", use).take(4))
        assertEquals("Calendar", rank("cal", mapOf("Calendar" to 0.2, "Camera" to 1.4))[0])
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
