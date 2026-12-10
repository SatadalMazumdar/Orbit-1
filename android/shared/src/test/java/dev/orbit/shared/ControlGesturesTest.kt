// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import dev.orbit.shared.ControlGestures.Kind
import dev.orbit.shared.ControlGestures.Pt
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** CTRL-CONTRACT 4: the finger an Accessibility service puts down for the PC's mouse, one gesture at a time. */
class ControlGesturesTest {
    // a 1080 × 2400 phone at 2.75 px/dp, slop 22 px
    private val geo = ControlGestures.Geometry(1080, 2400, 2.75f, 22f)
    private fun g() = ControlGestures(geo)

    @Test fun clickIsDownThenUpAtThePointer() {
        val g = g()
        val down = g.press(Pt(100f, 200f), 0)!!
        assertEquals(ControlGestures.Segment(Kind.FINGER, listOf(Pt(100f, 200f)), 1, start = true, willContinue = true), down)
        assertNull(g.release(Pt(100f, 200f), 80)) // waits for the down to finish
        val up = g.done(81)!!
        assertEquals(Kind.FINGER, up.kind)
        assertFalse(up.start)
        assertFalse(up.willContinue)
        assertEquals(listOf(Pt(100f, 200f)), up.points)
        assertNull(g.done(90))
        assertFalse(g.down)
    }

    @Test fun dragFollowsThePointerInOneStroke() {
        val g = g()
        g.press(Pt(100f, 100f), 0)
        assertNull(g.move(Pt(110f, 100f), 5)) // the down is still in flight
        assertNull(g.move(Pt(130f, 100f), 10)) // merged with the move before it
        val m1 = g.done(12)!!
        assertEquals(listOf(Pt(100f, 100f), Pt(130f, 100f)), m1.points)
        assertTrue(m1.willContinue)
        assertFalse(m1.start)
        assertNull(g.done(30)) // held still: the finger stays down, nothing to send
        val m2 = g.move(Pt(140f, 120f), 40)!!
        assertEquals(listOf(Pt(130f, 100f), Pt(140f, 120f)), m2.points) // continues from where the last one ended
        assertEquals(28, m2.durationMs) // as long as the move took (since the last segment), within 8..50 ms
        g.release(Pt(150f, 120f), 50)
        val up = g.done(55)!!
        assertEquals(listOf(Pt(140f, 120f), Pt(150f, 120f)), up.points) // moves there and lifts in one
        assertFalse(up.willContinue)
    }

    @Test fun pressAndReleaseWhileBusyIsOneTapOfThatLength() {
        val g = g()
        val swipe = g.wheel(Pt(500f, 1200f), 0f, -1f, 0)!!
        assertEquals(Kind.SWIPE, swipe.kind)
        assertNull(g.press(Pt(10f, 10f), 10))
        assertNull(g.release(Pt(10f, 10f), 700))
        assertEquals(Kind.HOLD, g.done(720)!!.kind) // the wheel's finger lifts first
        val tap = g.done(800)!!
        assertEquals(ControlGestures.Segment(Kind.FINGER, listOf(Pt(10f, 10f)), 690, start = true, willContinue = false), tap)
    }

    @Test fun wheelSwipesThreeLinesAndStopsWithoutAFling() {
        val g = g()
        // wheel down (dy -1): content up, the finger moves up by a notch plus the slop
        val s = g.wheel(Pt(540f, 1200f), 0f, -1f, 0)!!
        assertEquals(Kind.SWIPE, s.kind)
        assertTrue(s.start)
        assertTrue(s.willContinue)
        val (a, b) = s.points
        assertEquals(540f, a.x)
        assertEquals(1200f, a.y)
        assertEquals(1200f - (64f * 2.75f + 22f), b.y, 0.01f)
        val hold = g.done(150)!!
        assertEquals(ControlGestures.Segment(Kind.HOLD, listOf(b), ControlGestures.HOLD_MS, start = false, willContinue = false), hold)
        assertNull(g.done(220))
        // wheel up: the finger moves down
        val up = g.wheel(Pt(540f, 1200f), 0f, 1f, 300)!!
        assertTrue(up.points[1].y > up.points[0].y)
        g.done(400); g.done(470)
        // wheel right: the finger moves left
        val right = g.wheel(Pt(540f, 1200f), 1f, 0f, 500)!!
        assertTrue(right.points[1].x < right.points[0].x)
        assertEquals(right.points[0].y, right.points[1].y)
    }

    @Test fun fastNotchesAddUp() {
        val g = g()
        g.wheel(Pt(540f, 1200f), 0f, -1f, 0)!!
        assertNull(g.wheel(Pt(540f, 1200f), 0f, -1f, 10))
        assertNull(g.wheel(Pt(540f, 1200f), 0f, -1f, 20))
        g.done(100) // the hold
        val second = g.done(170)!!
        assertEquals(Kind.SWIPE, second.kind)
        assertEquals(2 * 64f * 2.75f + 22f, second.points[0].y - second.points[1].y, 0.01f)
        g.done(300)
        assertNull(g.done(370)) // nothing left
    }

    @Test fun wheelSwipesStayAwayFromTheEdges() {
        val g = g()
        // at the very bottom, wheel down would start Home: the swipe starts higher, inside the margin
        val s = g.wheel(Pt(1079f, 2399f), 0f, -1f, 0)!!
        val bottom = 2399f - geo.marginY
        val right = 1079f - geo.marginX
        s.points.forEach { p ->
            assertTrue(p.y <= bottom + 0.01f && p.y >= geo.marginY - 0.01f, "$p")
            assertTrue(p.x <= right + 0.01f && p.x >= geo.marginX - 0.01f, "$p")
        }
        // a huge wheel turn is split: at most what fits, the rest after
        val h = g()
        val big = h.wheel(Pt(540f, 1200f), 0f, -50f, 0)!!
        val len = big.points[0].y - big.points[1].y
        assertTrue(len <= 2400 - 2 * geo.marginY + 0.01f)
        h.done(300)
        assertNotNull(h.done(360)) // the next swipe of the same turn
    }

    @Test fun wheelWhileTheFingerIsDownIsIgnored() {
        val g = g()
        g.press(Pt(100f, 100f), 0)
        assertNull(g.wheel(Pt(100f, 100f), 0f, 1f, 5))
        g.done(6)
        assertNull(g.wheel(Pt(100f, 100f), 0f, 1f, 10))
    }

    @Test fun cancelledLiftsTheFingerAndReleaseAllLetsGo() {
        val g = g()
        g.press(Pt(100f, 100f), 0)
        g.move(Pt(120f, 100f), 5)
        assertNull(g.cancelled(6)) // Android cancelled it (the person touched the screen): nothing more for this press
        assertFalse(g.down)
        assertNull(g.move(Pt(130f, 100f), 10))
        assertNull(g.release(Pt(130f, 100f), 20))
        // the mouse leaves while a finger is down: it lifts where it is
        g.press(Pt(50f, 50f), 30)
        g.done(31)
        val up = g.releaseAll(40)!!
        assertFalse(up.willContinue)
        assertEquals(listOf(Pt(50f, 50f)), up.points)
    }

    @Test fun pointsStayOnTheScreen() {
        val g = g()
        val d = g.press(Pt(-5f, 5000f), 0)!!
        assertEquals(Pt(0f, 2399f), d.points[0])
    }
}
