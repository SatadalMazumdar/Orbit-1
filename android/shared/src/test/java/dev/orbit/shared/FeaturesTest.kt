// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import java.io.File
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** Features (Features.kt): features.json read per phone, the words rules, and what a feature turned off drops. */
class FeaturesTest {
    private val file = File("../../agent/web/ui/src/lib/shared/features.json")
    private fun json() = file.also { assertTrue(it.exists(), "features.json not found at ${it.absolutePath}") }.readText()

    @AfterTest fun reset() { Features.off = emptySet() }

    @Test fun everyPhoneFeatureFitsAndKeepsTheWordsRules() {
        listOf(Features.ANDROID, Features.IOS).forEach { p ->
            val list = Features.parse(json(), p)
            assertTrue(list.isNotEmpty(), "$p has no features")
            assertEquals(list.size, list.map { it.id }.toSet().size, "$p: an id twice")
            list.forEach { assertEquals(emptyList(), Features.problems(it), "$p ${it.id}") }
        }
    }

    @Test fun thePhonesOwnWordsWin() {
        val android = Features.parse(json(), Features.ANDROID).associateBy { it.id }
        val ios = Features.parse(json(), Features.IOS).associateBy { it.id }
        assertEquals("Clipboard sync", android.getValue(Features.CLIPBOARD).name)
        assertEquals("Phone microphone and camera", ios.getValue(Features.PHONE_MIC).name)
        assertNull(ios[Features.CALLS], "calls aren't an iPhone feature")
        assertNull(android[Features.PUSH], "push is the iPhone's")
    }

    @Test fun aBadFileGivesNoFeaturesNotACrash() {
        assertEquals(emptyList(), Features.parse(null))
        assertEquals(emptyList(), Features.parse("{"))
    }

    @Test fun theWordsRulesCatchWhatTheyShould() {
        assertTrue(Features.wordProblems("Don't").isNotEmpty())
        assertTrue(Features.wordProblems("Like the Dynamic Island").isNotEmpty())
        assertTrue(Features.wordProblems("A Pomodoro timer").isNotEmpty())
        assertTrue(Features.wordProblems("Open the app").isNotEmpty())
        assertTrue(Features.wordProblems("lower case").isNotEmpty())
        assertEquals(emptyList(), Features.wordProblems("Don’t miss a call"))
        val long = Feature("x", "N".repeat(Features.MAX_NAME + 1), "L".repeat(Features.MAX_LINE + 1))
        assertEquals(2, Features.problems(long).size)
    }

    @Test fun everyNewAndroidSwitchIsAnAndroidFeature() {
        val ids = Features.parse(json(), Features.ANDROID).map { it.id }.toSet()
        assertTrue(ids.containsAll(Features.NEW_ON_ANDROID), "${Features.NEW_ON_ANDROID - ids}")
    }

    @Test fun messagesOfAFeatureTurnedOffAreDropped() {
        val ring = Msg(id = "m", type = Msgs.RING, from = "pc")
        val clip = Msg(id = "m", type = Msgs.CLIPBOARD, from = "pc")
        val share = Msg(id = "m", type = Msgs.SHARE, from = "pc")
        val other = Msg(id = "m", type = "hello", from = "pc")
        assertEquals(listOf(ring, clip, share, other), Features.received(listOf(ring, clip, share, other)))
        Features.off = setOf(Features.FIND, Features.FILES)
        // The share stays for the handler, which knows whether a PC's screenshot claims it.
        assertEquals(listOf(clip, share, other), Features.received(listOf(ring, clip, share, other)))
        assertFalse(Features.shareKept(shot = false))
        assertTrue(Features.shareKept(shot = true))
    }

    @Test fun actionsOfAFeatureTurnedOffCantRun() {
        val pc = Device(id = "pc", name = "PC", online = true, actions = listOf(Actions.RING, Actions.SCREEN, Actions.LOCK))
        assertTrue(Quick.canRun(pc, Actions.RING))
        Features.off = setOf(Features.FIND, Features.SCREEN)
        assertFalse(Quick.canRun(pc, Actions.RING))
        assertFalse(Quick.canRun(pc, Actions.SCREEN))
        assertTrue(Quick.canRun(pc, Actions.LOCK), "power isn't a feature")
        assertEquals(Features.FIND, Features.ofCommand(Command.Run(QuickAction.OnDevice("pc", Actions.RING))))
        assertNull(Features.ofCommand(Command.Call("Mum", "1")), "a call from the phone is the phone's own")
    }

    @Test fun mediaLinksBelongToTheirKind() {
        assertEquals(Features.PHONE_MIC, Features.ofMediaLink(MediaLinks.MIC))
        assertEquals(Features.PHONE_MIC, Features.ofMediaLink(MediaLinks.CAMERA))
        assertEquals(Features.MEDIA, Features.ofMediaLink(MediaLinks.LISTEN))
        assertEquals(Features.MEDIA, Features.ofMediaLink(MediaLinks.SPEAKERS))
    }
}
