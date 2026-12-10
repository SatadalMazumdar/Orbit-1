// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import android.view.KeyEvent
import dev.orbit.shared.SharedInput.Kind
import dev.orbit.shared.SharedInput.Kind.BUTTON_PRESS
import dev.orbit.shared.SharedInput.Kind.BUTTON_RELEASE
import dev.orbit.shared.SharedInput.Kind.DOWN
import dev.orbit.shared.SharedInput.Kind.HOVER_ENTER
import dev.orbit.shared.SharedInput.Kind.HOVER_EXIT
import dev.orbit.shared.SharedInput.Kind.HOVER_MOVE
import dev.orbit.shared.SharedInput.Kind.MOVE
import dev.orbit.shared.SharedInput.Kind.UP
import dev.orbit.shared.SharedInput.Step
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class SharedInputTest {
    private fun SharedInput.Mouse.kinds(x: Float, y: Float, b: Int): List<Kind> = next(x, y, b).map { it.kind }

    @Test fun actionsAreAndroids() {
        assertEquals(listOf(9, 7, 10, 0, 2, 1, 11, 12), Kind.entries.map { it.action })
    }

    @Test fun hover() {
        val m = SharedInput.Mouse()
        assertEquals(listOf(Step(HOVER_ENTER, 10f, 20f, 0)), m.next(10f, 20f, 0)) // enter before any move
        assertEquals(listOf(Step(HOVER_MOVE, 11f, 20f, 0)), m.next(11f, 20f, 0))
        assertEquals(emptyList(), m.next(11f, 20f, 0)) // nothing changed: nothing sent
        assertTrue(m.hovering)
    }

    @Test fun click() {
        val m = SharedInput.Mouse()
        m.next(5f, 5f, 0)
        assertEquals(listOf(Step(HOVER_EXIT, 5f, 5f, 0), Step(DOWN, 5f, 5f, 1), Step(BUTTON_PRESS, 5f, 5f, 1, 1)), m.next(5f, 5f, 1))
        assertFalse(m.hovering)
        assertEquals(listOf(Step(BUTTON_RELEASE, 5f, 5f, 0, 1), Step(UP, 5f, 5f, 0), Step(HOVER_ENTER, 5f, 5f, 0)), m.next(5f, 5f, 0))
        assertTrue(m.hovering)
        assertEquals(0, m.buttons)
    }

    @Test fun firstLineAlreadyPressed() {
        val m = SharedInput.Mouse() // no hover yet: no exit
        assertEquals(listOf(DOWN, BUTTON_PRESS), m.kinds(1f, 1f, 1))
    }

    @Test fun drag() {
        val m = SharedInput.Mouse()
        m.next(0f, 0f, 0)
        m.next(0f, 0f, 1)
        assertEquals(listOf(Step(MOVE, 3f, 4f, 1)), m.next(3f, 4f, 1))
        assertEquals(emptyList(), m.next(3f, 4f, 1))
        assertEquals(listOf(Step(BUTTON_RELEASE, 9f, 9f, 0, 1), Step(UP, 9f, 9f, 0), Step(HOVER_ENTER, 9f, 9f, 0)), m.next(9f, 9f, 0))
    }

    @Test fun rightClick() {
        val m = SharedInput.Mouse()
        m.next(2f, 2f, 0)
        assertEquals(listOf(Step(HOVER_EXIT, 2f, 2f, 0), Step(DOWN, 2f, 2f, 2), Step(BUTTON_PRESS, 2f, 2f, 2, 2)), m.next(2f, 2f, 2))
        assertEquals(listOf(Step(BUTTON_RELEASE, 2f, 2f, 0, 2), Step(UP, 2f, 2f, 0), Step(HOVER_ENTER, 2f, 2f, 0)), m.next(2f, 2f, 0))
    }

    @Test fun middleAndChords() {
        val m = SharedInput.Mouse()
        m.next(0f, 0f, 0)
        // left and right in one line: one press each, lowest first, state building up
        assertEquals(listOf(Step(HOVER_EXIT, 0f, 0f, 0), Step(DOWN, 0f, 0f, 3), Step(BUTTON_PRESS, 0f, 0f, 1, 1), Step(BUTTON_PRESS, 0f, 0f, 3, 2)), m.next(0f, 0f, 3))
        // right let go while left stays: release, then a move with the new state
        assertEquals(listOf(Step(BUTTON_RELEASE, 1f, 0f, 1, 2), Step(MOVE, 1f, 0f, 1)), m.next(1f, 0f, 1))
        // middle added during the drag: move, then press
        assertEquals(listOf(Step(MOVE, 1f, 0f, 5), Step(BUTTON_PRESS, 1f, 0f, 5, 4)), m.next(1f, 0f, 5))
        assertEquals(listOf(BUTTON_RELEASE, BUTTON_RELEASE, UP, HOVER_ENTER), m.kinds(1f, 0f, 0))
    }

    @Test fun release() {
        val m = SharedInput.Mouse()
        assertEquals(emptyList(), m.release()) // never used
        m.next(4f, 4f, 0)
        assertEquals(listOf(Step(HOVER_EXIT, 4f, 4f, 0)), m.release())
        assertEquals(emptyList(), m.release())
        m.next(4f, 4f, 0)
        m.next(6f, 6f, 3)
        assertEquals(listOf(Step(BUTTON_RELEASE, 6f, 6f, 2, 1), Step(BUTTON_RELEASE, 6f, 6f, 0, 2), Step(UP, 6f, 6f, 0)), m.release())
        assertEquals(0, m.buttons)
        assertEquals(listOf(HOVER_ENTER), m.kinds(6f, 6f, 0)) // a fresh start afterwards
    }

    @Test fun touching() {
        assertTrue(Step(DOWN, 0f, 0f, 1).touching)
        assertTrue(Step(BUTTON_RELEASE, 0f, 0f, 0, 1).touching)
        assertFalse(Step(UP, 0f, 0f, 0).touching)
        assertFalse(Step(HOVER_MOVE, 0f, 0f, 0).touching)
    }

    private val lock = KeyEvent.META_NUM_LOCK_ON

    @Test fun keys() {
        val k = SharedInput.Keys()
        assertEquals(lock, k.meta)
        assertEquals(SharedInput.KeyStep(KeyEvent.KEYCODE_A, true, 100, 0, lock), k.down(KeyEvent.KEYCODE_A, 100))
        assertEquals(SharedInput.KeyStep(KeyEvent.KEYCODE_A, true, 100, 1, lock), k.down(KeyEvent.KEYCODE_A, 600)) // repeat
        assertEquals(SharedInput.KeyStep(KeyEvent.KEYCODE_A, true, 100, 2, lock), k.down(KeyEvent.KEYCODE_A, 650))
        assertEquals(SharedInput.KeyStep(KeyEvent.KEYCODE_A, false, 100, 0, lock), k.up(KeyEvent.KEYCODE_A))
        assertNull(k.up(KeyEvent.KEYCODE_A)) // never seen going down
        assertFalse(k.anyHeld)
    }

    @Test fun ctrlC() {
        val k = SharedInput.Keys()
        val ctrl = KeyEvent.META_CTRL_ON or KeyEvent.META_CTRL_LEFT_ON
        assertEquals(lock or ctrl, k.down(KeyEvent.KEYCODE_CTRL_LEFT, 1).meta) // the modifier's own down carries it
        assertEquals(lock or ctrl, k.down(KeyEvent.KEYCODE_C, 2).meta)
        assertEquals(lock or ctrl, k.up(KeyEvent.KEYCODE_C)!!.meta)
        assertEquals(lock, k.up(KeyEvent.KEYCODE_CTRL_LEFT)!!.meta) // and its up no longer does
    }

    @Test fun shortcuts() {
        val k = SharedInput.Keys()
        k.down(KeyEvent.KEYCODE_SHIFT_RIGHT, 1)
        k.down(KeyEvent.KEYCODE_ALT_LEFT, 2)
        k.down(KeyEvent.KEYCODE_META_LEFT, 3)
        val all = KeyEvent.META_SHIFT_ON or KeyEvent.META_SHIFT_RIGHT_ON or KeyEvent.META_ALT_ON or KeyEvent.META_ALT_LEFT_ON or
            KeyEvent.META_META_ON or KeyEvent.META_META_LEFT_ON
        assertEquals(lock or all, k.down(KeyEvent.KEYCODE_TAB, 4).meta)
        k.down(KeyEvent.KEYCODE_SHIFT_LEFT, 5)
        k.up(KeyEvent.KEYCODE_SHIFT_RIGHT)
        assertTrue(k.meta and KeyEvent.META_SHIFT_ON != 0) // the other Shift still holds it
        assertEquals(0, k.meta and KeyEvent.META_SHIFT_RIGHT_ON)
    }

    @Test fun capsLock() {
        val k = SharedInput.Keys()
        k.down(KeyEvent.KEYCODE_CAPS_LOCK, 1)
        k.down(KeyEvent.KEYCODE_CAPS_LOCK, 2) // a repeat doesn't toggle again
        k.up(KeyEvent.KEYCODE_CAPS_LOCK)
        assertEquals(lock or KeyEvent.META_CAPS_LOCK_ON, k.meta)
        k.down(KeyEvent.KEYCODE_CAPS_LOCK, 3)
        k.up(KeyEvent.KEYCODE_CAPS_LOCK)
        assertEquals(lock, k.meta)
    }

    @Test fun releaseAll() {
        val k = SharedInput.Keys()
        k.down(KeyEvent.KEYCODE_CTRL_LEFT, 1)
        k.down(KeyEvent.KEYCODE_SHIFT_LEFT, 2)
        k.down(KeyEvent.KEYCODE_DPAD_LEFT, 3)
        val ups = k.releaseAll()
        assertEquals(listOf(KeyEvent.KEYCODE_DPAD_LEFT, KeyEvent.KEYCODE_SHIFT_LEFT, KeyEvent.KEYCODE_CTRL_LEFT), ups.map { it.code })
        assertTrue(ups.none { it.down })
        assertEquals(listOf(1L, 2L, 3L).reversed(), ups.map { it.downTime })
        assertEquals(lock, ups.last().meta)
        assertFalse(k.anyHeld)
        assertEquals(emptyList(), k.releaseAll())
    }

    @Test fun modifiers() {
        assertEquals(0, SharedInput.Keys.modifier(KeyEvent.KEYCODE_A))
        assertEquals(KeyEvent.META_FUNCTION_ON, SharedInput.Keys.modifier(KeyEvent.KEYCODE_FUNCTION))
        assertEquals(KeyEvent.META_SYM_ON, SharedInput.Keys.modifier(KeyEvent.KEYCODE_SYM))
    }
}
