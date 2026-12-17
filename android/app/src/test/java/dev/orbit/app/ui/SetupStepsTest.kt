// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import dev.orbit.shared.FeatureGroup
import dev.orbit.shared.Features
import dev.orbit.shared.ShownFeature
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

// Set up Orbit on Home (SetupBar.kt): the steps follow the Features page, the count, where the bar goes next, the
// button each step shows, and a PC's count from its live config's feature lists.
class SetupStepsTest {
    private val file = File("../../agent/web/ui/src/lib/shared/features.json")
    private fun json() = file.also { assertTrue("features.json not found at ${it.absolutePath}", it.exists()) }.readText()

    private fun f(id: String, vararg parts: String, main: List<String> = parts.toList()) = ShownFeature(id, id.replaceFirstChar { it.uppercase() }, "Line", parts.toList(), main)
    private val a = f("a", "a")
    private val b = f("b", "b1", "b2", main = listOf("b1"))
    private val calls = f("calls", Features.CALLS)
    private val groups = listOf(FeatureGroup("g1", "One", null, listOf(a, b)), FeatureGroup("g2", "Two", null, listOf(calls, a)))

    @Test fun stepsFollowGroupOrderOnceEach() {
        assertEquals(listOf("a", "b", "calls"), SetupSteps.steps(groups).map { it.id })
    }

    @Test fun stepsAreTheFeaturesPagesShownFeatures() {
        val g = Features.groups(json())
        val steps = SetupSteps.steps(g)
        assertTrue("no steps from features.json", steps.isNotEmpty())
        assertEquals(g.flatMap { it.features }.map { it.id }.distinct(), steps.map { it.id })
    }

    @Test fun countIsShownFeaturesOn() {
        val steps = SetupSteps.steps(groups)
        assertEquals(3 to 3, SetupSteps.count(steps, emptySet()))
        // b stays on while one of its parts is on
        assertEquals(2 to 3, SetupSteps.count(steps, setOf("a", "b1")))
        assertEquals(1 to 3, SetupSteps.count(steps, setOf("a", "b1", "b2")))
        assertEquals("10 of 14 features on", SetupSteps.countLabel(10, 14))
        assertEquals("3 of 14", SetupSteps.progress(2, 14))
    }

    @Test fun eachStepsButton() {
        assertEquals(SetupSteps.Act.KEEP, SetupSteps.act(a, emptySet()))
        assertEquals(SetupSteps.Act.TURN_ON, SetupSteps.act(a, setOf("a")))
        assertEquals(SetupSteps.Act.SET_UP, SetupSteps.act(calls, setOf(Features.CALLS)))
        assertEquals(SetupSteps.Act.KEEP, SetupSteps.act(calls, emptySet()))
    }

    @Test fun nextSkipsDecidedThenWrapsThenFinishes() {
        val steps = SetupSteps.steps(groups)
        assertEquals(0, SetupSteps.firstUndecided(steps, emptySet()))
        assertEquals(1, SetupSteps.next(steps, setOf("a"), 0))
        assertEquals(2, SetupSteps.next(steps, setOf("a", "b"), 0))
        // went back to the first and decided it again: on to what's left
        assertEquals(1, SetupSteps.next(steps, setOf("a", "calls"), 2))
        assertNull(SetupSteps.next(steps, setOf("a", "b", "calls"), 2))
        assertNull(SetupSteps.chipTarget(steps, setOf("a", "b", "calls")))
        assertEquals(1, SetupSteps.chipTarget(steps, setOf("a")))
    }

    @Test fun showsByItselfUntilDoneOrLater() {
        val steps = SetupSteps.steps(groups)
        assertTrue(SetupSteps.showsByItself(done = false, later = false, steps = steps))
        assertFalse(SetupSteps.showsByItself(done = true, later = false, steps = steps))
        assertFalse(SetupSteps.showsByItself(done = false, later = true, steps = steps))
        assertFalse(SetupSteps.showsByItself(done = false, later = false, steps = emptyList()))
    }

    @Test fun footerKeepsTheWordsRules() {
        assertEquals(emptyList<String>(), Features.wordProblems(SetupSteps.FOOTER))
    }

    @Test fun pcCountFromItsFeatureLists() {
        val j = json()
        assertNull("a PC that didn't say", Features.pcCount(j, null, setOf("calls")))
        assertNull("a PC listing nothing", Features.pcCount(j, emptySet(), emptySet()))
        val (on, total) = Features.pcCount(j, setOf("calls", "notifications", "files"), setOf("remote", "find"))!!
        assertTrue("total $total", total in 1..5)
        assertTrue(on in 1 until total + 1)
        val (allOn, sameTotal) = Features.pcCount(j, setOf("calls", "notifications", "files", "remote", "find"), emptySet())!!
        assertEquals(total, sameTotal)
        assertEquals(total, allOn)
        assertTrue(on < allOn)
    }
}
