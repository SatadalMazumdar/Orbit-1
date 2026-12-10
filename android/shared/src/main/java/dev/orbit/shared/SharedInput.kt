// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import android.view.KeyEvent
import android.view.MotionEvent

/**
 * Shared mouse and keyboard, phone side (PROTOCOL 24, `pointer` / `keydown` / `keyup`): which events a PC's mouse and
 * keyboard become on the phone. Pure state machines (the MotionEvent and KeyEvent values are compile-time
 * constants), so the sequences are unit-tested; `dev.orbit.app.mirror.Injector` turns each step into one event.
 */
object SharedInput {
    enum class Kind(val action: Int) {
        HOVER_ENTER(MotionEvent.ACTION_HOVER_ENTER),
        HOVER_MOVE(MotionEvent.ACTION_HOVER_MOVE),
        HOVER_EXIT(MotionEvent.ACTION_HOVER_EXIT),
        DOWN(MotionEvent.ACTION_DOWN),
        MOVE(MotionEvent.ACTION_MOVE),
        UP(MotionEvent.ACTION_UP),
        BUTTON_PRESS(MotionEvent.ACTION_BUTTON_PRESS),
        BUTTON_RELEASE(MotionEvent.ACTION_BUTTON_RELEASE),
    }

    /**
     * One mouse event: [kind] at ([x], [y]) with [buttonState] held after it and, for a button press or release, the
     * [actionButton] that changed. [touching] = part of a pressed gesture (pressure 1, the gesture's down time).
     */
    data class Step(val kind: Kind, val x: Float, val y: Float, val buttonState: Int, val actionButton: Int = 0) {
        val touching: Boolean get() = kind == Kind.DOWN || kind == Kind.MOVE || kind == Kind.BUTTON_PRESS || kind == Kind.BUTTON_RELEASE
    }

    /** The bits of [mask], lowest first (left, right, middle). */
    private fun bits(mask: Int): List<Int> = (0 until 3).map { 1 shl it }.filter { mask and it != 0 }

    /**
     * The mouse as the phone has seen it, and the events each `pointer` line becomes. Follows what Android's own
     * mouse driver sends (CursorInputMapper): buttons released before the motion, pressed after it, one
     * BUTTON_PRESS / BUTTON_RELEASE per button with the action button set; plus an explicit hover enter before the
     * first hover move and a hover exit before a press (hover and press never overlap), and a hover enter again after
     * the last button is let go.
     */
    class Mouse {
        /** The buttons held, as the phone was told. */
        var buttons = 0
            private set
        /** A hover was entered and not exited. */
        var hovering = false
            private set
        private var lastX = 0f
        private var lastY = 0f
        private var placed = false

        fun next(x: Float, y: Float, newButtons: Int): List<Step> {
            val b = newButtons and BUTTONS
            val prev = buttons
            val moved = !placed || x != lastX || y != lastY
            val out = ArrayList<Step>(4)
            when {
                prev == 0 && b == 0 -> when {
                    !hovering -> { out += Step(Kind.HOVER_ENTER, x, y, 0); hovering = true }
                    moved -> out += Step(Kind.HOVER_MOVE, x, y, 0)
                }
                prev == 0 -> { // press from hovering
                    if (hovering) { out += Step(Kind.HOVER_EXIT, x, y, 0); hovering = false }
                    out += Step(Kind.DOWN, x, y, b)
                    var state = 0
                    for (bit in bits(b)) { state = state or bit; out += Step(Kind.BUTTON_PRESS, x, y, state, bit) }
                }
                b == 0 -> { // last button let go
                    var state = prev
                    for (bit in bits(prev)) { state = state and bit.inv(); out += Step(Kind.BUTTON_RELEASE, x, y, state, bit) }
                    out += Step(Kind.UP, x, y, 0)
                    out += Step(Kind.HOVER_ENTER, x, y, 0)
                    hovering = true
                }
                else -> { // drag, maybe with buttons changing
                    var state = prev
                    for (bit in bits(prev and b.inv())) { state = state and bit.inv(); out += Step(Kind.BUTTON_RELEASE, x, y, state, bit) }
                    if (moved || b != prev) out += Step(Kind.MOVE, x, y, b)
                    for (bit in bits(b and prev.inv())) { state = state or bit; out += Step(Kind.BUTTON_PRESS, x, y, state, bit) }
                }
            }
            buttons = b
            lastX = x
            lastY = y
            placed = true
            return out
        }

        /** Everything let go where the mouse last was: the buttons held (then up), then the hover exited. */
        fun release(): List<Step> {
            val out = ArrayList<Step>(4)
            if (buttons != 0) {
                var state = buttons
                for (bit in bits(buttons)) { state = state and bit.inv(); out += Step(Kind.BUTTON_RELEASE, lastX, lastY, state, bit) }
                out += Step(Kind.UP, lastX, lastY, 0)
                buttons = 0
            }
            if (hovering) { out += Step(Kind.HOVER_EXIT, lastX, lastY, 0); hovering = false }
            return out
        }

        private companion object {
            const val BUTTONS = MirrorCommands.BUTTONS_MASK
        }
    }

    /** One key event: [code] [down] or up, with its gesture's [downTime], [repeat] count and the [meta] state. */
    data class KeyStep(val code: Int, val down: Boolean, val downTime: Long, val repeat: Int, val meta: Int)

    /**
     * The keys held, as the phone was told, and the meta state they make: Shift, Ctrl, Alt, Meta (left and right),
     * Fn and Sym from the modifier keys held; Caps Lock toggled by its key; Num Lock always on (a PC sends numpad
     * key codes only while its Num Lock is on, else the arrows and Home / End they stand for).
     */
    class Keys {
        private class Held(val downTime: Long, var repeat: Int)

        private val held = LinkedHashMap<Int, Held>()
        private var capsLock = false

        /** The meta state now. */
        val meta: Int get() {
            var m = KeyEvent.META_NUM_LOCK_ON
            if (capsLock) m = m or KeyEvent.META_CAPS_LOCK_ON
            for (code in held.keys) m = m or modifier(code)
            return m
        }

        /** [code] went down at [now]: a new press, or a repeat while it is held. */
        fun down(code: Int, now: Long): KeyStep {
            val h = held[code]
            if (h != null) {
                h.repeat++
                return KeyStep(code, true, h.downTime, h.repeat, meta)
            }
            if (code == KeyEvent.KEYCODE_CAPS_LOCK) capsLock = !capsLock
            held[code] = Held(now, 0)
            return KeyStep(code, true, now, 0, meta) // a modifier's own down already carries its bit, as Android's
        }

        /** [code] went up; null when the phone never saw it go down (pressed before the mouse came). */
        fun up(code: Int): KeyStep? {
            val h = held.remove(code) ?: return null
            return KeyStep(code, false, h.downTime, 0, meta)
        }

        /** Every key still held let go, the last pressed first. */
        fun releaseAll(): List<KeyStep> = held.keys.toList().asReversed().mapNotNull { up(it) }

        val anyHeld: Boolean get() = held.isNotEmpty()

        companion object {
            /** The meta bits a held modifier key adds; 0 for any other key. */
            fun modifier(code: Int): Int = when (code) {
                KeyEvent.KEYCODE_SHIFT_LEFT -> KeyEvent.META_SHIFT_ON or KeyEvent.META_SHIFT_LEFT_ON
                KeyEvent.KEYCODE_SHIFT_RIGHT -> KeyEvent.META_SHIFT_ON or KeyEvent.META_SHIFT_RIGHT_ON
                KeyEvent.KEYCODE_CTRL_LEFT -> KeyEvent.META_CTRL_ON or KeyEvent.META_CTRL_LEFT_ON
                KeyEvent.KEYCODE_CTRL_RIGHT -> KeyEvent.META_CTRL_ON or KeyEvent.META_CTRL_RIGHT_ON
                KeyEvent.KEYCODE_ALT_LEFT -> KeyEvent.META_ALT_ON or KeyEvent.META_ALT_LEFT_ON
                KeyEvent.KEYCODE_ALT_RIGHT -> KeyEvent.META_ALT_ON or KeyEvent.META_ALT_RIGHT_ON
                KeyEvent.KEYCODE_META_LEFT -> KeyEvent.META_META_ON or KeyEvent.META_META_LEFT_ON
                KeyEvent.KEYCODE_META_RIGHT -> KeyEvent.META_META_ON or KeyEvent.META_META_RIGHT_ON
                KeyEvent.KEYCODE_FUNCTION -> KeyEvent.META_FUNCTION_ON
                KeyEvent.KEYCODE_SYM -> KeyEvent.META_SYM_ON
                else -> 0
            }
        }
    }
}
