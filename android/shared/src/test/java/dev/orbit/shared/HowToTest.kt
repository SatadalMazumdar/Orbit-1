// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class HowToTest {
    private val sample = """{"pc":{"name":{"how":"PC.","eg":"PC."}},"phone":{
        "a":{"how":"Names {here} on {os}.","eg":"Press {mod} K."},
        "b":{"how":"Android only.","eg":"Try it.","only":"android"},
        "c":{"how":"Base.","eg":"Base.","ios":{"eg":"Mine."}},
        "d":{"how":"iPhone only.","eg":"Try it.","only":"ios","extra":1}}}"""

    @Test fun fillsPlaceholdersPerPhone() {
        val a = HowTos.parse(sample)
        assertEquals(HowToText("Names this phone on Android.", "Press Ctrl K."), a["a"])
        val i = HowTos.parse(sample, HowTos.IOS)
        assertEquals(HowToText("Names this iPhone on iOS.", "Press Ctrl K."), i["a"])
    }

    @Test fun onlyHidesTheOtherPhonesAndIosHasItsOwnWords() {
        val a = HowTos.parse(sample)
        val i = HowTos.parse(sample, HowTos.IOS)
        assertNotNull(a["b"]); assertNull(i["b"])
        assertNull(a["d"]); assertNotNull(i["d"])
        assertEquals(HowToText("Base.", "Base."), a["c"])
        assertEquals(HowToText("Base.", "Mine."), i["c"])
        assertNull(a["name"]) // the dashboard's half is never read
    }

    @Test fun badFileShowsNothing() {
        assertTrue(HowTos.parse(null).isEmpty())
        assertTrue(HowTos.parse("not json").isEmpty())
        assertTrue(HowTos.parse("{}").isEmpty())
        assertTrue(HowTos.parse("""{"phone":{"x":{"eg":"no how"}}}""").isEmpty())
    }

    // The real file the app bundles (app/build.gradle.kts): one short line and one short example, plain words.
    private val real by lazy {
        val f = File("../../agent/web/ui/src/lib/shared/howto.json")
        assertTrue(f.exists(), "howto.json not found at ${f.absolutePath}")
        HowTos.entries(f.readText())
    }

    @Test fun bundledHowTosAreShortOnBothPhones() {
        assertTrue(real.size > 40)
        for (p in listOf(HowTos.ANDROID, HowTos.IOS)) {
            real.forEach { (k, e) ->
                val t = HowTos.of(e, p) ?: return@forEach
                assertTrue(t.how.length <= HowTos.MAX_HOW, "$k ($p) how: ${t.how.length}")
                assertTrue(t.eg.length <= HowTos.MAX_EG, "$k ($p) example: ${t.eg.length}")
                assertTrue(t.eg.isNotBlank(), k)
                assertTrue(Regex("^[A-Z“]").containsMatchIn(t.how), k)
                assertTrue(Regex("[.!?”]$").containsMatchIn(t.how), k)
                assertFalse(Regex("""\{\w+\}""").containsMatchIn(t.how + t.eg), k)
            }
        }
    }

    @Test fun bundledHowTosUsePlainWords() {
        real.forEach { (k, e) ->
            listOfNotNull(e.how, e.eg, e.ios?.how, e.ios?.eg).filter { it.isNotEmpty() }.forEach { s ->
                assertFalse(Regex("dynamic island|pomodoro|\\bthe app\\b", RegexOption.IGNORE_CASE).containsMatchIn(s), "$k: $s")
                assertFalse(s.contains('"') || s.contains('\''), "$k: straight quote in “$s”")
                Regex("""\{\w+\}""").findAll(s).forEach { assertTrue(it.value in HowTos.PLACEHOLDERS, "$k: ${it.value}") }
            }
            assertTrue(e.only == null || e.only == HowTos.ANDROID || e.only == HowTos.IOS, k)
        }
    }
}
