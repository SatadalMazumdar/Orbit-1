// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

/**
 * What one paired PC may do with this phone's texts, calls and notifications (PROTOCOL 19.6), decided on the phone.
 * A Msg's `origin` is the PC's own word, so it never skips the phone's "Allow?" screen by itself:
 *
 * - Sending a text, placing or answering a call and replying to a notification run without asking only for a PC the
 *   user granted that on this phone ("Always allow from <PC>"; off by default, also for PCs paired before 5.1.1).
 * - Reading the SMS inbox, contacts and call log is per PC too. Before 5.1.1 there was no list: every paired PC
 *   could, as the global "Share calls & SMS" switch said, and keeps that ([readPcs] null). From the first PC paired
 *   after the update the list is stored, and a new PC gets in only when the user leaves that on while pairing.
 */
object PcGrants {
    /**
     * The PC named in the Msg's `from` delivered it itself: it came out of that PC's own inbox ([deliveredBy], the PC
     * this phone polled) and no other PC relayed it. A PC writes any `from` it likes into its own inbox, so what one PC
     * was allowed never counts for a Msg another PC delivered (it may name a PC that has a grant).
     */
    fun ownDelivery(from: String, deliveredBy: String?, relayed: Boolean): Boolean =
        !relayed && deliveredBy != null && deliveredBy == from

    /**
     * Texting, calling or replying runs without the phone asking: a granted paired PC, for a Msg it delivered itself
     * ([ownDelivery]). A relayed request always asks (or is dropped); one another PC delivered asks.
     */
    fun withoutAsking(paired: Boolean, granted: Boolean, relayed: Boolean, from: String, deliveredBy: String?): Boolean =
        paired && granted && ownDelivery(from, deliveredBy, relayed)

    /** The confirm may offer "Always allow from <PC>": a paired PC asking itself, delivered by itself. */
    fun canGrant(paired: Boolean, relayed: Boolean, from: String, deliveredBy: String?): Boolean =
        paired && ownDelivery(from, deliveredBy, relayed)

    /**
     * The answer to a read request (`sms_request`, `contacts_request`) goes only straight to the PC that asked, never
     * through another PC, unless that PC delivered the request itself: a PC may put a request in another PC's name into
     * its own inbox, and the answer must not come back through it.
     */
    fun answerStraightOnly(from: String, deliveredBy: String?, relayed: Boolean): Boolean = !ownDelivery(from, deliveredBy, relayed)

    /**
     * Who gets this phone's new texts, call state and recent calls. No read list yet (paired before 5.1.1): every
     * device ([Msgs.ALL]), as before. Else one Msg per PC in the list (none when it is empty) and per other phone in
     * [phones] (the phones that showed this phone's calls before; only the call state goes to them).
     */
    fun pushTargets(readPcs: Set<String>?, phones: Collection<String> = emptyList()): List<String> =
        if (readPcs == null) listOf(Msgs.ALL) else (readPcs.sorted() + phones).distinct()

    /** [pcId] may read texts, contacts and call log: sharing is on, it is paired and it is in the list (no list yet: every PC). */
    fun canRead(shareOn: Boolean, paired: Boolean, readPcs: Set<String>?, pcId: String): Boolean =
        shareOn && paired && (readPcs == null || pcId in readPcs)

    /**
     * The read list once [pcId] was paired: without a stored list yet, the PCs paired before keep reading
     * ([pairedBefore]); [pcId] is in it only when the user left [allow] on.
     */
    fun readPcsAfterPairing(stored: Set<String>?, pairedBefore: Collection<String>, pcId: String, allow: Boolean): Set<String> {
        val base = stored ?: pairedBefore.toSet()
        return if (allow) base + pcId else base - pcId
    }

    /** The list with one PC turned on or off (no list yet: it starts from every paired PC). */
    fun toggle(stored: Set<String>?, paired: Collection<String>, pcId: String, on: Boolean): Set<String> {
        val base = stored ?: paired.toSet()
        return if (on) base + pcId else base - pcId
    }

    /**
     * The pairing confirmation's plain words: what [name] will be able to do with this phone. Texts, contacts and call
     * log only when [reads] is left on; notifications only while this phone sends them ([notifications]).
     */
    fun pairingText(name: String, reads: Boolean, notifications: Boolean): String {
        val can = listOfNotNull(
            "send this phone files and messages",
            "read your texts, contacts and call log".takeIf { reads },
            "see this phone's notifications".takeIf { notifications },
        )
        val list = if (can.size == 1) can[0] else can.dropLast(1).joinToString(", ") + " and " + can.last()
        return "$name will be able to $list."
    }
}
