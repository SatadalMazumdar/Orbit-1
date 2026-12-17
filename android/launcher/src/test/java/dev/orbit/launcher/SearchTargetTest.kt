// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher

import dev.orbit.launcher.home.SearchLaunch
import dev.orbit.launcher.home.SearchTarget
import dev.orbit.launcher.home.SearchTargets
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/** Where the search bar sends what isn't an app on the phone. */
class SearchTargetTest {
    private val claude = "com.anthropic.claude"

    @Test fun storedValuesReadBackAndAnythingElseIsGoogle() {
        listOf(SearchTarget.Google, SearchTarget.Assistant, SearchTarget.App(claude)).forEach { assertEquals(it, SearchTarget.of(it.id)) }
        assertEquals(SearchTarget.Google, SearchTarget.of(null))
        assertEquals(SearchTarget.Google, SearchTarget.of("bing"))
        assertEquals(SearchTarget.Google, SearchTarget.of("app:"))
        assertEquals(SearchTarget.Google, SearchTarget.of("app:not a package; rm -rf"))
    }

    @Test fun googleUsesTheGoogleAppThenTheWeb() {
        assertEquals(listOf(SearchLaunch.WebSearch("cats"), SearchLaunch.Browse("https://www.google.com/search?q=cats")), SearchTargets.plan(SearchTarget.Google, " cats ", emptySet()))
        // no words: the Google app itself, where it is installed
        assertEquals(SearchLaunch.OpenApp(SearchTargets.GOOGLE_PKG), SearchTargets.plan(SearchTarget.Google, "", setOf(SearchTargets.GOOGLE_PKG)).first())
        assertEquals(SearchLaunch.WebSearch(""), SearchTargets.plan(SearchTarget.Google, "", emptySet()).first())
        assertEquals("https://www.google.com/search?q=a+%26+b", (SearchTargets.plan(SearchTarget.Google, "a & b", emptySet())[1] as SearchLaunch.Browse).url)
    }

    @Test fun thePhonesAssistantTakesNoWords() {
        assertEquals(listOf(SearchLaunch.Assist, SearchLaunch.Voice), SearchTargets.plan(SearchTarget.Assistant, "", emptySet()).take(2))
        assertEquals(SearchLaunch.WebSearch("weather"), SearchTargets.plan(SearchTarget.Assistant, "weather", emptySet()).first())
    }

    @Test fun anInstalledAssistantGetsTheWordsThenItsWebsite() {
        val t = SearchTarget.App(claude)
        assertEquals(
            listOf(SearchLaunch.Share(claude, "hi"), SearchLaunch.OpenApp(claude), SearchLaunch.Browse("https://claude.ai/new?q=hi")),
            SearchTargets.plan(t, "hi", setOf(claude)),
        )
        assertEquals(listOf(SearchLaunch.OpenApp(claude), SearchLaunch.Browse("https://claude.ai/new")), SearchTargets.plan(t, "", setOf(claude)))
        // not installed: its website
        assertEquals(listOf(SearchLaunch.Browse("https://claude.ai/new?q=hi")), SearchTargets.plan(t, "hi", emptySet()))
        // Gemini's page takes no words in its address
        assertEquals(listOf(SearchLaunch.Browse("https://gemini.google.com/app")), SearchTargets.plan(SearchTarget.App("com.google.android.apps.bard"), "hi", emptySet()))
    }

    @Test fun anUnknownAppFallsBackToGoogle() {
        val plan = SearchTargets.plan(SearchTarget.App("com.example.bot"), "hi", setOf("com.example.bot"))
        assertEquals(SearchLaunch.Share("com.example.bot", "hi"), plan.first())
        assertTrue(SearchLaunch.WebSearch("hi") in plan)
        assertEquals(listOf(SearchLaunch.WebSearch("hi"), SearchLaunch.Browse("https://www.google.com/search?q=hi")), SearchTargets.plan(SearchTarget.App("com.example.bot"), "hi", emptySet()))
    }

    @Test fun onlyInstalledAssistantsAreOfferedInTheirOrder() {
        val installed = setOf("ai.perplexity.app.android", claude, "com.whatsapp")
        assertEquals(listOf("Claude", "Perplexity"), SearchTargets.installed(installed).map { it.name })
    }

    @Test fun theRowSaysWhereTheWordsGo() {
        assertEquals("Search Google for “cats”", SearchTargets.action(SearchTarget.Google, "cats"))
        assertEquals("Search Google", SearchTargets.action(SearchTarget.Google, " "))
        assertEquals("Ask Claude “cats”", SearchTargets.action(SearchTarget.App(claude), "cats"))
        assertEquals("Open Claude", SearchTargets.action(SearchTarget.App(claude), ""))
        assertEquals("Ask Bot “x”", SearchTargets.action(SearchTarget.App("com.example.bot"), "x") { "Bot" })
        assertEquals("Ask Assistant “x”", SearchTargets.action(SearchTarget.Assistant, "x"))
        assertEquals("Open the assistant", SearchTargets.action(SearchTarget.Assistant, ""))
    }
}
