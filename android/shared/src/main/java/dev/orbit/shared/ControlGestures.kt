// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import kotlin.math.abs
import kotlin.math.max
import kotlin.math.min

/**
 * The finger an Accessibility service puts on the screen for a PC's mouse (CTRL-CONTRACT 4), as pure state so it is
 * unit-tested; `dev.orbit.app.control.ControlService` turns each [Segment] into one `dispatchGesture`.
 *
 * Android runs one dispatched gesture at a time (a new one cancels the one in flight), and a continued stroke must start
 * where the stroke it continues ended. So exactly one segment is in flight; what the PC asks meanwhile is kept and merged
 * ([target] is the latest pointer, wheel notches add up), and [done] hands out the next segment.
 *
 * - A left press is one stroke that follows the pointer: down at the press, continued (`continueStroke`, API 26) with
 *   each move, lifted at the release. Android's own timing makes a short press a tap and a long one a long press.
 * - A wheel notch is a short swipe at the pointer (about three lines a notch, plus the touch slop), then the finger
 *   holds still a moment before lifting, so the list stops where the swipe ends instead of flinging on. Swipes stay
 *   inside a margin so they never start a system gesture (the notification shade, Home, Back).
 */
class ControlGestures(private var geo: Geometry) {
    /** The screen as it is turned now, in px, its density (px per dp) and the touch slop (px). */
    data class Geometry(val w: Int, val h: Int, val density: Float, val slop: Float) {
        val notch: Float get() = NOTCH_DP * density
        val marginX: Float get() = min(EDGE_X_DP * density, w / 4f)
        val marginY: Float get() = min(EDGE_Y_DP * density, h / 4f)
    }

    data class Pt(val x: Float, val y: Float)

    enum class Kind { FINGER, SWIPE, HOLD }

    /**
     * One gesture to dispatch: a path through [points] over [durationMs]; [start] = a new stroke (else it continues the
     * last one, from where it ended); [willContinue] = the finger stays down after it.
     */
    data class Segment(val kind: Kind, val points: List<Pt>, val durationMs: Long, val start: Boolean, val willContinue: Boolean)

    private var inFlight = false
    /** A stroke is on the screen (started and not lifted): the next finger segment continues it. */
    private var stroking = false
    /** End of the last dispatched segment. */
    private var last = Pt(0f, 0f)
    private var lastAt = 0L

    // what the PC wants
    private var fingerWanted = false
    private var downAt = 0L
    private var upWanted = false
    private var upAt = 0L
    private var target: Pt? = null
    private var wheelX = 0f // px the finger should still move for the wheel
    private var wheelY = 0f
    private var wheelAt: Pt? = null
    private var holdAfterSwipe = false
    /** The stroke on the screen is a wheel swipe (not the PC's finger): more notches still add up meanwhile. */
    private var wheelStroking = false

    /** The finger is down (or about to be): the PC holds the left button or the viewer's finger. */
    val down: Boolean get() = fingerWanted || stroking

    fun geometry(g: Geometry) { geo = g }

    /** The finger goes down at [p]. */
    fun press(p: Pt, now: Long): Segment? {
        if (fingerWanted) return move(p, now)
        fingerWanted = true
        upWanted = false
        downAt = now
        target = clamp(p)
        wheelX = 0f; wheelY = 0f
        return next(now)
    }

    /** The pointer moved to [p]; only matters while the finger is down. */
    fun move(p: Pt, now: Long): Segment? {
        if (!fingerWanted || upWanted) return null
        target = clamp(p)
        return next(now)
    }

    /** The finger lifts at [p] (null: where it is). */
    fun release(p: Pt?, now: Long): Segment? {
        if (!fingerWanted) return null
        if (p != null && !upWanted) target = clamp(p)
        upWanted = true
        upAt = now
        return next(now)
    }

    /** [dx], [dy] wheel notches at [at] (+dy = wheel up: the content moves down, +dx = right). Ignored while the finger is down. */
    fun wheel(at: Pt, dx: Float, dy: Float, now: Long): Segment? {
        if (fingerWanted || (stroking && !wheelStroking)) return null
        // the finger moves the content: wheel up = content down = finger down; wheel right = content left = finger left
        wheelX += -dx * geo.notch
        wheelY += dy * geo.notch
        wheelAt = clamp(at)
        return next(now)
    }

    /** The segment in flight ended as planned. */
    fun done(now: Long): Segment? {
        inFlight = false
        return next(now)
    }

    /** Android cancelled the segment in flight (another gesture, a touch on the screen): the finger is up. */
    fun cancelled(now: Long): Segment? {
        inFlight = false
        stroking = false
        holdAfterSwipe = false
        wheelStroking = false
        if (fingerWanted) { fingerWanted = false; upWanted = false; target = null }
        return next(now)
    }

    /** Everything let go (the mouse left, the stream ended): the finger lifts where it is, pending wheel dropped. */
    fun releaseAll(now: Long): Segment? {
        wheelX = 0f; wheelY = 0f
        return if (fingerWanted) release(null, now) else null
    }

    private fun next(now: Long): Segment? {
        if (inFlight) return null
        val seg = plan(now) ?: return null
        inFlight = true
        last = seg.points.last()
        lastAt = now
        return seg
    }

    private fun plan(now: Long): Segment? {
        if (holdAfterSwipe) { // the wheel's swipe ended: hold still, then lift (no fling)
            holdAfterSwipe = false
            stroking = false
            wheelStroking = false
            return Segment(Kind.HOLD, listOf(last), HOLD_MS, start = false, willContinue = false)
        }
        if (stroking) {
            val t = target ?: last
            val moved = t != last
            val dur = (now - lastAt).coerceIn(MOVE_MIN_MS, MOVE_MAX_MS)
            if (upWanted) {
                stroking = false; fingerWanted = false; upWanted = false; target = null
                return Segment(Kind.FINGER, if (moved) listOf(last, t) else listOf(last), if (moved) dur else 1, start = false, willContinue = false)
            }
            if (!moved) return null // held still: the finger stays down until the next move or the release
            return Segment(Kind.FINGER, listOf(last, t), dur, start = false, willContinue = true)
        }
        if (fingerWanted) {
            val t = target ?: return null
            if (upWanted) { // pressed and released while something else was in flight: one tap (or long press) of that length
                fingerWanted = false; upWanted = false; target = null
                return Segment(Kind.FINGER, listOf(t), (upAt - downAt).coerceIn(TAP_MIN_MS, MAX_HOLD_MS), start = true, willContinue = false)
            }
            stroking = true
            return Segment(Kind.FINGER, listOf(t), 1, start = true, willContinue = true)
        }
        if (wheelX != 0f || wheelY != 0f) return swipe()
        return null
    }

    /** A swipe for the wheel notches waiting, at most what fits inside the margins; the rest waits for the next one. */
    private fun swipe(): Segment? {
        val at = wheelAt ?: return null
        val left = geo.marginX
        val right = geo.w - 1 - geo.marginX
        val top = geo.marginY
        val bottom = geo.h - 1 - geo.marginY
        if (right <= left || bottom <= top) { wheelX = 0f; wheelY = 0f; return null }
        // the slop is crossed before a list moves: added once, along the swipe
        val lenX = abs(wheelX)
        val lenY = abs(wheelY)
        val total = max(lenX, lenY)
        if (total < 0.5f) { wheelX = 0f; wheelY = 0f; return null }
        val slopX = if (lenX > 0f) geo.slop * lenX / total else 0f
        val slopY = if (lenY > 0f) geo.slop * lenY / total else 0f
        val roomX = right - left
        val roomY = bottom - top
        val moveX = min(lenX + slopX, roomX)
        val moveY = min(lenY + slopY, roomY)
        val usedX = max(0f, moveX - slopX)
        val usedY = max(0f, moveY - slopY)
        val sx = Math.signum(wheelX)
        val sy = Math.signum(wheelY)
        wheelX -= sx * usedX
        wheelY -= sy * usedY
        if (abs(wheelX) < 1f) wheelX = 0f
        if (abs(wheelY) < 1f) wheelY = 0f
        // start at the pointer, moved just enough that the whole swipe stays inside
        val x0 = shift(at.x, sx * moveX, left, right)
        val y0 = shift(at.y, sy * moveY, top, bottom)
        val from = Pt(x0, y0)
        val to = Pt(x0 + sx * moveX, y0 + sy * moveY)
        val len = max(moveX, moveY)
        holdAfterSwipe = true
        stroking = true
        wheelStroking = true
        return Segment(Kind.SWIPE, listOf(from, to), (len / SWIPE_PX_PER_MS).toLong().coerceIn(SWIPE_MIN_MS, SWIPE_MAX_MS), start = true, willContinue = true)
    }

    /** Where a stroke of length [d] (signed) starts near [p] so start and end lie within [lo]..[hi]. */
    private fun shift(p: Float, d: Float, lo: Float, hi: Float): Float {
        var s = p.coerceIn(lo, hi)
        if (s + d > hi) s = hi - d
        if (s + d < lo) s = lo - d
        return s.coerceIn(lo, hi)
    }

    private fun clamp(p: Pt) = Pt(p.x.coerceIn(0f, max(0f, geo.w - 1f)), p.y.coerceIn(0f, max(0f, geo.h - 1f)))

    companion object {
        /** One wheel notch moves the finger about three lines of text. */
        const val NOTCH_DP = 64f
        /** Wheel swipes keep this far from the sides (Back gesture) and from the top and bottom (shade, Home). */
        const val EDGE_X_DP = 40f
        const val EDGE_Y_DP = 96f
        const val SWIPE_PX_PER_MS = 1.5f
        const val SWIPE_MIN_MS = 60L
        const val SWIPE_MAX_MS = 250L
        /** Held still this long after a wheel swipe: Android's fling sees a stopped finger. */
        const val HOLD_MS = 60L
        const val MOVE_MIN_MS = 8L
        const val MOVE_MAX_MS = 50L
        const val TAP_MIN_MS = 40L
        /** Android's longest dispatched gesture is 60 s. */
        const val MAX_HOLD_MS = 59_000L
    }
}
