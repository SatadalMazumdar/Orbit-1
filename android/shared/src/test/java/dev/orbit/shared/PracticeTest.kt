// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import dev.orbit.shared.Practice.Block
import dev.orbit.shared.Practice.Event
import dev.orbit.shared.Practice.Status
import dev.orbit.shared.Practice.Step
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class PracticeTest {
    private val ready = Practice.Ctx(android = true, pc = "Desk", pcOnline = true, pcVolume = true, notifAccess = true, sendNotifs = true, canPost = true)

    @Test fun eachPhoneListsOnlyWhatItHas() {
        assertEquals(listOf(Step.TEXT, Step.VOLUME, Step.NOTIFY, Step.FIND), Practice.steps(ready).map { it.step })
        assertEquals(listOf(Step.TEXT, Step.VOLUME, Step.FIND), Practice.steps(ready.copy(android = false)).map { it.step })
        assertTrue(Practice.steps(ready).all { it.block == null })
    }

    @Test fun blockedStepsSayWhy() {
        val none = Practice.Ctx(android = true)
        assertTrue(Practice.steps(none).all { it.block == Block.PAIR })
        val off = ready.copy(pcOnline = false)
        assertEquals(Block.OFFLINE, Practice.blockOf(Step.TEXT, off))
        assertEquals(Block.OFFLINE, Practice.blockOf(Step.VOLUME, off))
        assertNull(Practice.blockOf(Step.FIND, off))
        assertNull(Practice.blockOf(Step.NOTIFY, off)) // the notification waits for the PC
        assertEquals(Block.NO_VOLUME, Practice.blockOf(Step.VOLUME, ready.copy(pcVolume = false)))
        assertEquals(Block.ACCESS, Practice.blockOf(Step.NOTIFY, ready.copy(notifAccess = false)))
        assertEquals(Block.SEND_OFF, Practice.blockOf(Step.NOTIFY, ready.copy(sendNotifs = false)))
        assertEquals(Block.POST, Practice.blockOf(Step.NOTIFY, ready.copy(canPost = false)))
        Block.entries.forEach { assertTrue(Practice.blockWords(it, ready).first.isNotBlank()) }
    }

    @Test fun stateMachine() {
        var s = Practice.State(listOf(Step.TEXT, Step.VOLUME, Step.FIND))
        assertEquals("1 of 3", s.progress)
        assertEquals(s, Practice.next(s, Event.DO, blocked = true))
        assertEquals(s, Practice.next(s, Event.YES)) // nothing to answer yet
        s = Practice.next(s, Event.DO)
        assertEquals(Status.DOING, s.cur)
        s = Practice.next(s, Event.ACTED)
        assertEquals(Status.ASKING, s.cur)
        s = Practice.next(s, Event.NO)
        assertEquals(Status.FAILED, s.cur)
        s = Practice.next(s, Event.RETRY)
        assertEquals(Status.TODO, s.cur)
        s = Practice.next(Practice.next(Practice.next(s, Event.DO), Event.ACTED), Event.YES)
        s = Practice.next(s, Event.NEXT)
        assertEquals(Step.VOLUME, s.step)
        assertEquals("2 of 3", s.progress)
        s = Practice.next(s, Event.DO)
        s = Practice.next(s, Event.FAIL)
        s = Practice.next(s, Event.NEXT)
        assertEquals(Step.FIND, s.step)
        s = Practice.next(s, Event.DO)
        assertEquals(Status.DONE, s.cur) // only shows where Ring is
        s = Practice.next(s, Event.NEXT)
        assertTrue(s.over)
        assertNull(s.step)
        assertEquals(Practice.Summary(2, 0, 1, 3), Practice.summary(s))
        assertEquals("2 of 3 done. Try the rest any time: Settings → About → Practice.", Practice.summaryLine(Practice.summary(s)))
    }

    @Test fun skipAndStop() {
        var s = Practice.State(listOf(Step.TEXT, Step.VOLUME))
        s = Practice.next(s, Event.SKIP)
        assertEquals(Step.VOLUME, s.step)
        s = Practice.next(Practice.next(s, Event.DO), Event.STOP)
        assertTrue(s.over)
        assertEquals(mapOf(Step.TEXT to Status.SKIPPED, Step.VOLUME to Status.SKIPPED), s.results)
        assertEquals(s, Practice.next(s, Event.DO))
        assertEquals("Nothing to practise on this phone yet.", Practice.summaryLine(Practice.summary(Practice.State(emptyList()))))
        val all = Practice.next(Practice.State(listOf(Step.FIND)).let { Practice.next(it, Event.DO) }, Event.NEXT)
        assertEquals("All done. You’ve tried everything here.", Practice.summaryLine(Practice.summary(all)))
    }

    @Test fun whatIsPutBack() {
        assertEquals(Practice.Undo.VOLUME_UP, Practice.undoOf(Step.VOLUME, acted = true))
        assertEquals(Practice.Undo.NONE, Practice.undoOf(Step.VOLUME, acted = false)) // it never went down
        assertEquals(Practice.Undo.CANCEL_NOTIFICATION, Practice.undoOf(Step.NOTIFY, acted = true))
        assertEquals(Practice.Undo.NONE, Practice.undoOf(Step.TEXT, acted = true))
        assertEquals(Practice.Undo.NONE, Practice.undoOf(Step.FIND, acted = true))
    }

    @Test fun plainWords() {
        for (android in listOf(true, false)) {
            val c = ready.copy(android = android)
            Practice.steps(c).forEach { p ->
                val w = Practice.words(p.step, c)
                listOf(w.title, w.how, w.go, w.wait, w.ask, w.done, w.no).forEach { s ->
                    assertFalse(Regex("dynamic island|pomodoro|\\bthe app\\b", RegexOption.IGNORE_CASE).containsMatchIn(s), s)
                    assertFalse(s.contains('"') || s.contains('\''), s)
                }
                assertTrue(w.title.isNotBlank() && w.how.isNotBlank() && w.go.isNotBlank())
                assertEquals(Practice.asks(p.step), w.ask.isNotBlank())
            }
        }
        assertTrue("“Hello from your phone”" in Practice.words(Step.TEXT, ready).how)
        assertTrue("your PC" in Practice.words(Step.TEXT, Practice.Ctx(android = true)).how)
    }
}
