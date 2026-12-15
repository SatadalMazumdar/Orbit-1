// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher

import dev.orbit.launcher.deck.TileEffect
import dev.orbit.launcher.deck.TileMachine
import dev.orbit.launcher.deck.TileState
import dev.orbit.shared.Actions
import dev.orbit.shared.DeckResult
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** The deck tile's hold and Undo rules, with the clock in the test's hand. */
class TileMachineTest {
    private val t0 = 10_000L

    @Test fun aPlainTileRunsOnTheTap() {
        val down = TileMachine.down(TileState.Idle, hold = false, now = t0)
        assertEquals(TileState.Idle, down.state)
        assertNull(down.effect)
        val up = TileMachine.up(down.state, hold = false, tap = true, now = t0 + 80)
        assertEquals(TileMachine.Step(TileState.Running, TileEffect.Run), up)
        // a finger that slid off does nothing
        assertEquals(TileMachine.Step(TileState.Idle), TileMachine.up(TileState.Idle, hold = false, tap = false, now = t0))
    }

    @Test fun aHoldTileNeedsTheWholeHold() {
        val held = TileMachine.down(TileState.Idle, hold = true, now = t0).state
        assertEquals(TileState.Holding(t0), held)
        assertEquals(0.5f, TileMachine.holdProgress(held, t0 + Actions.HOLD_MS / 2))
        assertNull(TileMachine.tick(held, t0 + Actions.HOLD_MS - 1).effect)
        // let go early: nothing runs, the tile explains itself, then rests
        val early = TileMachine.up(held, hold = true, tap = true, now = t0 + 200)
        assertEquals(TileState.Hint(t0 + 200 + TileMachine.HINT_MS), early.state)
        assertNull(early.effect)
        assertEquals(early.state, TileMachine.tick(early.state, t0 + 300).state)
        assertEquals(TileState.Idle, TileMachine.tick(early.state, t0 + 200 + TileMachine.HINT_MS).state)
        // held long enough: it runs by itself, once
        val fired = TileMachine.tick(held, t0 + Actions.HOLD_MS)
        assertEquals(TileMachine.Step(TileState.Running, TileEffect.Run), fired)
        assertNull(TileMachine.up(fired.state, hold = true, tap = true, now = t0 + Actions.HOLD_MS + 50).effect)
        assertNull(TileMachine.tick(fired.state, t0 + 5_000).effect)
        // a tap on a hold tile never runs it
        assertNull(TileMachine.up(TileState.Idle, hold = true, tap = true, now = t0).effect)
        assertEquals(1f, TileMachine.holdProgress(held, t0 + 99_999))
        assertEquals(0f, TileMachine.holdProgress(TileState.Idle, t0))
    }

    @Test fun aBusyTileIgnoresTouches() {
        assertEquals(TileMachine.Step(TileState.Running), TileMachine.down(TileState.Running, hold = false, now = t0))
        assertEquals(TileMachine.Step(TileState.Running), TileMachine.up(TileState.Running, hold = false, tap = true, now = t0))
        assertEquals(TileMachine.Step(TileState.Running), TileMachine.down(TileState.Running, hold = true, now = t0))
    }

    @Test fun resultsBecomeWordsOnTheTile() {
        val done = TileMachine.result(TileState.Running, DeckResult(ok = true, message = "Locked"), t0)
        assertEquals(TileState.Done("Locked", t0 + TileMachine.DONE_MS), done.state)
        assertEquals(TileState.Idle, TileMachine.tick(done.state, t0 + TileMachine.DONE_MS).state)

        val failed = TileMachine.result(TileState.Running, DeckResult(ok = false, message = "Desk PC isn't in reach"), t0)
        assertEquals(TileState.Failed("Desk PC isn't in reach", t0 + TileMachine.FAILED_MS), failed.state)
        assertTrue(TileMachine.tick(failed.state, t0 + 4_000).state is TileState.Failed)
        // never silent: no message and no answer still say something
        assertEquals("It didn't work.", (TileMachine.result(TileState.Running, DeckResult(ok = false), t0).state as TileState.Failed).message)
        assertEquals("Orbit didn't answer.", (TileMachine.result(TileState.Running, null, t0).state as TileState.Failed).message)

        val orbit = TileMachine.result(TileState.Running, DeckResult(ok = false, needsOrbit = true), t0)
        assertEquals(TileMachine.Step(TileState.Idle, TileEffect.OpenOrbit), orbit)
        // a late answer to a tile that moved on changes nothing
        assertEquals(TileState.Idle, TileMachine.result(TileState.Idle, DeckResult(ok = true), t0).state)
        // a failed tile can be tried again at once
        assertEquals(TileEffect.Run, TileMachine.up(failed.state, hold = false, tap = true, now = t0 + 100).effect)
    }

    @Test fun undoIsOfferedForItsWindowOnly() {
        val r = DeckResult(ok = true, message = "Shutting down in 10 s", undo = listOf("0123456789abcdef"), undoMs = Actions.UNDO_WINDOW_MS)
        val s = TileMachine.result(TileState.Running, r, t0).state
        assertEquals(TileState.Undo(r.undo, r.message, t0, t0 + Actions.UNDO_WINDOW_MS), s)
        assertEquals(1f, TileMachine.undoLeft(s, t0))
        assertEquals(0.5f, TileMachine.undoLeft(s, t0 + Actions.UNDO_WINDOW_MS / 2))
        // tapping the tile again doesn't send a second shutdown
        assertNull(TileMachine.up(s, hold = false, tap = true, now = t0 + 100).effect)
        assertNull(TileMachine.down(s, hold = false, now = t0 + 100).effect)
        // Undo within the window cancels on exactly those devices
        assertEquals(TileMachine.Step(TileState.Running, TileEffect.Cancel(r.undo)), TileMachine.undo(s))
        val cancelled = TileMachine.result(TileState.Running, DeckResult(ok = true, message = "Cancelled"), t0 + 2_000)
        assertEquals(TileState.Done("Cancelled", t0 + 2_000 + TileMachine.DONE_MS), cancelled.state)
        // after the window the offer is gone
        val after = TileMachine.tick(s, t0 + Actions.UNDO_WINDOW_MS).state
        assertEquals(TileState.Idle, after)
        assertNull(TileMachine.undo(after).effect)
        assertEquals(0f, TileMachine.undoLeft(after, t0))
        // an undoable result without handles is just done
        assertTrue(TileMachine.result(TileState.Running, DeckResult(ok = true, undoMs = 5_000), t0).state is TileState.Done)
    }
}
