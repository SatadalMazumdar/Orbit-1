// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject

// PROTOCOL 50: the phone confirms it really rang, or really set its clipboard, for the PC that sent the `ring` or
// `clipboard`. Sent once per message, straight to that PC (never "*", never through another PC), only after the ring
// started or the clipboard was written, and dropped after [Acks.TTL_MS]: by then the person has answered on the PC.
// The agent's checks (agent internal/server/msg.go, case model.MsgAck) are mirrored here, so an ack it would drop is
// never sent: `to` = the PC's id, not relayed, `of` ring | clipboard, `id` empty or ≤ 64 chars without blanks
// (validID), body ≤ 256 bytes.

/** `ack` body: [of] = "ring" | "clipboard"; [id] = the id of the Msg it answers. */
@Serializable
data class AckBody(val of: String, val id: String? = null)

object Acks {
    const val TYPE = "ack"
    /** A late ack is worthless: the PC's practice asked the person by then. */
    const val TTL_MS = 30_000L
    const val MAX_BODY = 256
    const val MAX_ID = 64

    /** A message id the agent accepts in an ack (its validID, and at most [MAX_ID] characters). */
    fun idOk(id: String): Boolean = id.isNotEmpty() && id.length <= MAX_ID && id.none { it == ' ' || it == '\t' || it == '\r' || it == '\n' }

    fun bodyBytes(body: JsonObject): Int = OrbitJson.encodeToString(JsonObject.serializer(), body).toByteArray().size

    /**
     * The ack for [answered], a `ring` or `clipboard` this phone acted on, from this phone ([selfId], [selfName]); null
     * when none may go: another type, [answered] not from a PC this phone is paired with ([fromPairedPc]), relayed by
     * another PC, sent to everyone by nobody, from this phone itself, or with an id the agent would refuse.
     */
    fun build(answered: Msg, selfId: String, selfName: String, fromPairedPc: Boolean): Msg? {
        val of = answered.type
        if (of != Msgs.RING && of != Msgs.CLIPBOARD) return null
        if (!fromPairedPc || answered.isRelayed) return null
        if (answered.from.isBlank() || answered.from == Msgs.ALL || answered.from == selfId) return null
        if (!idOk(answered.id)) return null
        val m = Msgs.create(TYPE, selfId, selfName, answered.from, AckBody(of, answered.id))
        return m.takeIf { bodyBytes(it.body) <= MAX_BODY }
    }

    /** Still worth sending at [nowMs] for something that happened at [atMs]. */
    fun fresh(atMs: Long, nowMs: Long): Boolean = nowMs >= atMs && nowMs - atMs <= TTL_MS

    /** Remembers which messages were answered, so each one gets a single ack (a ring re-sent by two PCs, a retry). */
    class Once(private val cap: Int = 200) {
        private val ids = LinkedHashSet<String>()

        /** True the first time [type] / [id] is seen. */
        @Synchronized
        fun first(type: String, id: String): Boolean {
            val k = "$type:$id"
            if (!ids.add(k)) return false
            while (ids.size > cap) ids.remove(ids.first())
            return true
        }
    }

    /**
     * Delivers [ack] straight to its PC with [post] (pc id, message), until it arrives, the PC answers (any HTTP
     * status: the agent answers {"ok":true} even to an ack it drops, so nothing is retried on an answer), or [TTL_MS]
     * after [atMs] have passed. Only "couldn't reach it" is tried again, after [gapMs]. True when the PC took it.
     */
    suspend fun deliver(
        ack: Msg, atMs: Long, post: suspend (String, Msg) -> ApiResult<Unit>, now: () -> Long, sleep: suspend (Long) -> Unit,
        gapMs: Long = 3000,
    ): Boolean {
        if (ack.type != TYPE || ack.to.isBlank() || ack.to == Msgs.ALL) return false
        while (fresh(atMs, now())) {
            when (val r = post(ack.to, ack)) {
                is ApiResult.Ok -> return true
                is ApiResult.Err -> if (!r.isNetwork) return false
            }
            if (!fresh(atMs, now() + gapMs)) return false
            sleep(gapMs)
        }
        return false
    }
}
