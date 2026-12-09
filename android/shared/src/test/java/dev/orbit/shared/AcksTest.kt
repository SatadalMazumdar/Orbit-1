// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

// PROTOCOL 50 on the phone: the ack goes to the PC that sent the ring or clipboard, with that message's id, once,
// and only what the agent's checks (msg.go, case model.MsgAck) accept. Fakes only: nothing is posted anywhere.
class AcksTest {
    private fun msg(type: String = Msgs.RING, from: String = "pc1", id: String = "1a2b3c4d5e6f7081", relayedBy: String? = null) =
        Msg(id = id, type = type, from = from, fromName = "Desk", to = "phone1", relayedBy = relayedBy)

    @Test fun ackGoesToTheSenderWithItsId() {
        val a = assertNotNull(Acks.build(msg(), "phone1", "Pixel", fromPairedPc = true))
        assertEquals(Acks.TYPE, a.type)
        assertEquals("pc1", a.to)
        assertEquals("phone1", a.from)
        assertEquals("ring", a.body["of"]!!.jsonPrimitive.content)
        assertEquals("1a2b3c4d5e6f7081", a.body["id"]!!.jsonPrimitive.content)
        assertEquals(setOf("of", "id"), a.body.keys)
        assertTrue(Regex("[0-9a-f]{16}").matches(a.id))
        assertNotEquals("1a2b3c4d5e6f7081", a.id)
        assertTrue(Acks.bodyBytes(a.body) <= Acks.MAX_BODY)
        assertEquals("clipboard", Acks.build(msg(Msgs.CLIPBOARD), "phone1", "Pixel", true)!!.body["of"]!!.jsonPrimitive.content)
    }

    @Test fun neverWhatTheAgentWouldDrop() {
        assertNull(Acks.build(msg(Msgs.SHARE), "phone1", "Pixel", true))
        assertNull(Acks.build(msg(Msgs.RING_STOP), "phone1", "Pixel", true))
        assertNull(Acks.build(msg(), "phone1", "Pixel", fromPairedPc = false)) // a phone, or a PC this phone isn't paired with
        assertNull(Acks.build(msg(relayedBy = "pc9"), "phone1", "Pixel", true)) // another PC relayed it
        assertNotNull(Acks.build(msg(relayedBy = "pc1"), "phone1", "Pixel", true))
        assertNull(Acks.build(msg(from = Msgs.ALL), "phone1", "Pixel", true))
        assertNull(Acks.build(msg(from = ""), "phone1", "Pixel", true))
        assertNull(Acks.build(msg(from = "phone1"), "phone1", "Pixel", true))
        assertNull(Acks.build(msg(id = "a".repeat(65)), "phone1", "Pixel", true))
        assertNull(Acks.build(msg(id = "a b"), "phone1", "Pixel", true))
        assertNotNull(Acks.build(msg(id = "a".repeat(64)), "phone1", "Pixel", true))
    }

    @Test fun onceAndOnlyWhileFresh() {
        val once = Acks.Once(cap = 2)
        assertTrue(once.first("ring", "m1"))
        assertFalse(once.first("ring", "m1"))
        assertTrue(once.first("clipboard", "m1"))
        assertTrue(once.first("ring", "m2")) // m1 ring falls out of the cap of 2
        assertTrue(once.first("ring", "m1"))
        assertTrue(Acks.fresh(0, 30_000))
        assertFalse(Acks.fresh(0, 30_001))
        assertFalse(Acks.fresh(1000, 0))
    }

    private class Fake(val answers: MutableList<ApiResult<Unit>>) {
        var clock = 0L
        val posts = mutableListOf<Pair<String, Msg>>()
        suspend fun post(pc: String, m: Msg): ApiResult<Unit> {
            posts += pc to m
            return answers.removeFirstOrNull() ?: ApiResult.Err(0, "unreachable")
        }
    }

    private fun deliver(f: Fake, ack: Msg, at: Long = 0) = runBlocking {
        Acks.deliver(ack, at, post = f::post, now = { f.clock }, sleep = { f.clock += it })
    }

    @Test fun deliverRetriesOnlyWhenUnreachableAndGivesUpAt30s() {
        val ack = Acks.build(msg(), "phone1", "Pixel", true)!!
        val ok = Fake(mutableListOf(ApiResult.Err(0, "down"), ApiResult.Ok(Unit, 5)))
        assertTrue(deliver(ok, ack))
        assertEquals(listOf("pc1", "pc1"), ok.posts.map { it.first })
        // the PC answered (any status): never again
        val refused = Fake(mutableListOf(ApiResult.Err(403, "no")))
        assertFalse(deliver(refused, ack))
        assertEquals(1, refused.posts.size)
        // never reachable: tried at 0, 3 … 30 s, then dropped
        val down = Fake(mutableListOf())
        assertFalse(deliver(down, ack))
        assertEquals(11, down.posts.size)
        assertTrue(down.clock <= Acks.TTL_MS)
        // too late already: nothing sent
        val late = Fake(mutableListOf()).also { it.clock = 40_000 }
        assertFalse(deliver(late, ack))
        assertTrue(late.posts.isEmpty())
        // never to everyone
        assertFalse(deliver(Fake(mutableListOf()), ack.copy(to = Msgs.ALL)))
    }
}
