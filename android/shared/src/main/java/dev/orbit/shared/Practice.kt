// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

// Practice on the phone (Quick start → Practice, Settings → About → Practice), like the dashboard's drill
// (agent/web/ui/src/lib/drill.ts): a short run a person starts with a button. Each step does one real, harmless thing,
// asks whether it worked, and puts back what it changed when the person goes on or stops. Only the steps this phone
// has are listed; one that can't run now says why and which setting fixes it. Pure: the steps, why one is blocked,
// the state machine, the undo and the words. The app makes the calls (app ui/Practice.kt).

object Practice {
    enum class Step { TEXT, VOLUME, NOTIFY, FIND }

    /** The text the first step puts on the PC's clipboard. */
    const val SAMPLE = "Hello from your phone"
    /** The notification the notification step shows (and the tag the listener lets through for it). */
    const val NOTIF_TITLE = "Orbit practice"
    const val NOTIF_TAG = "orbit-practice"

    /**
     * What practice knows about this phone now. [pc] = the name of the PC the steps use ("" = none paired),
     * [pcVolume] = that PC lists volume down and up. Android only: [notifAccess] notification access, [sendNotifs]
     * "Send my notifications", [canPost] this phone may show notifications.
     */
    data class Ctx(
        val android: Boolean,
        val pc: String = "",
        val pcOnline: Boolean = false,
        val pcVolume: Boolean = false,
        val notifAccess: Boolean = false,
        val sendNotifs: Boolean = false,
        val canPost: Boolean = false,
    )

    /** Why a step can't run now. */
    enum class Block { PAIR, OFFLINE, NO_VOLUME, ACCESS, SEND_OFF, POST }

    data class Plan(val step: Step, val block: Block?)

    /** Only what this phone has: the iPhone can't send its notifications to a PC, so it has no notification step. */
    fun shown(step: Step, c: Ctx): Boolean = step != Step.NOTIFY || c.android

    fun blockOf(step: Step, c: Ctx): Block? = when {
        c.pc.isEmpty() -> Block.PAIR
        step == Step.FIND -> null
        step == Step.NOTIFY -> when {
            !c.notifAccess -> Block.ACCESS
            !c.sendNotifs -> Block.SEND_OFF
            !c.canPost -> Block.POST
            else -> null
        }
        !c.pcOnline -> Block.OFFLINE
        step == Step.VOLUME && !c.pcVolume -> Block.NO_VOLUME
        else -> null
    }

    /** The steps to list on this phone, in order, each with what blocks it now. */
    fun steps(c: Ctx): List<Plan> = Step.entries.filter { shown(it, c) }.map { Plan(it, blockOf(it, c)) }

    // ---- the state machine ----

    enum class Status { TODO, DOING, ASKING, DONE, SKIPPED, FAILED }

    /** Asked “Did it work?” after the action; [Step.FIND] only shows where Ring is. */
    fun asks(step: Step): Boolean = step != Step.FIND

    data class State(
        val steps: List<Step>,
        val i: Int = 0,
        val cur: Status = Status.TODO,
        val results: Map<Step, Status> = emptyMap(),
        val over: Boolean = steps.isEmpty(),
    ) {
        val step: Step? get() = if (over) null else steps.getOrNull(i)
        /** “2 of 4”. */
        val progress: String get() = "${minOf(i + 1, steps.size)} of ${steps.size}"
    }

    enum class Event { DO, ACTED, YES, NO, FAIL, SKIP, RETRY, NEXT, STOP }

    private fun final(s: Status) = s == Status.DONE || s == Status.SKIPPED || s == Status.FAILED

    private fun advance(s: State, r: Status): State {
        val i = s.i + 1
        return s.copy(results = s.results + (s.steps[s.i] to r), i = i, cur = Status.TODO, over = i >= s.steps.size)
    }

    /**
     * The state after [ev]. [blocked]: the step can't run now (Do is ignored). An event that doesn't fit the current
     * status changes nothing.
     */
    fun next(s: State, ev: Event, blocked: Boolean = false): State {
        val step = s.step ?: return s
        return when (ev) {
            Event.DO -> if (s.cur == Status.TODO && !blocked) s.copy(cur = if (asks(step)) Status.DOING else Status.DONE) else s
            Event.ACTED -> if (s.cur == Status.DOING) s.copy(cur = Status.ASKING) else s
            Event.YES -> if (s.cur == Status.ASKING) s.copy(cur = Status.DONE) else s
            Event.NO -> if (s.cur == Status.ASKING) s.copy(cur = Status.FAILED) else s
            Event.FAIL -> if (s.cur == Status.DOING || s.cur == Status.ASKING) s.copy(cur = Status.FAILED) else s
            Event.RETRY -> if (s.cur == Status.FAILED) s.copy(cur = Status.TODO) else s
            Event.SKIP -> if (final(s.cur)) s else advance(s, Status.SKIPPED)
            Event.NEXT -> if (s.cur == Status.DONE || s.cur == Status.FAILED) advance(s, s.cur) else s
            Event.STOP -> s.copy(results = s.results + (step to if (final(s.cur)) s.cur else Status.SKIPPED), over = true)
        }
    }

    data class Summary(val done: Int, val skipped: Int, val failed: Int, val total: Int)

    /** The closing counts; steps never reached count as skipped. */
    fun summary(s: State): Summary {
        val rs = s.steps.map { s.results[it] ?: Status.SKIPPED }
        return Summary(rs.count { it == Status.DONE }, rs.count { it == Status.SKIPPED }, rs.count { it == Status.FAILED }, s.steps.size)
    }

    fun summaryLine(r: Summary): String = when {
        r.total == 0 -> "Nothing to practise on this phone yet."
        r.done == r.total -> "All done. You’ve tried everything here."
        else -> "${r.done} of ${r.total} done. Try the rest any time: Settings → About → Practice."
    }

    // ---- undo ----

    enum class Undo { NONE, VOLUME_UP, CANCEL_NOTIFICATION }

    /**
     * What puts [step] back once its action went through ([acted]), run once when the person leaves the step (next,
     * skip, stop or close). The text stays on the PC: its clipboard history keeps it, and only the PC can delete it.
     */
    fun undoOf(step: Step, acted: Boolean): Undo = if (!acted) Undo.NONE else when (step) {
        Step.VOLUME -> Undo.VOLUME_UP
        Step.NOTIFY -> Undo.CANCEL_NOTIFICATION
        Step.TEXT, Step.FIND -> Undo.NONE
    }

    // ---- words ----

    /**
     * [how] = what happens, before it starts; [go] = the button; [wait] = while it runs; [ask] = “Did it work?” ("" when
     * the step doesn't ask); [done] = after it worked; [no] = what to check when it didn't.
     */
    data class Words(val title: String, val how: String, val go: String, val wait: String, val ask: String, val done: String, val no: String)

    fun words(step: Step, c: Ctx): Words {
        val pc = c.pc.ifEmpty { "your PC" }
        return when (step) {
            Step.TEXT -> Words(
                "Send text to your PC",
                "Orbit puts “$SAMPLE” on $pc’s clipboard.",
                "Send", "Sending…", "Did it arrive? Paste on $pc to check.",
                "To send text any time, share it to Orbit from any app. The sample stays in $pc’s clipboard history.",
                "Check that $pc is online and lets this phone use the clipboard (on the PC: Settings → Paired devices).",
            )
            Step.VOLUME -> Words(
                "Control your PC’s volume",
                "Orbit turns $pc’s volume down one step, and back up when you go on.",
                "Turn it down", "Turning it down…", "Did $pc’s volume go down?",
                if (c.android) "Long-press a PC on Home for volume and more. It goes back up when you go on."
                else "Open a PC on Home for volume and more. It goes back up when you go on.",
                "Check that $pc is online and lets this phone control media (on the PC: Settings → Paired devices).",
            )
            Step.NOTIFY -> Words(
                "Your notifications on the PC",
                "Orbit shows a notification called “$NOTIF_TITLE” on this phone. It goes to your PCs like any other.",
                "Show it", "Showing it…", "Do you see “$NOTIF_TITLE” on $pc?",
                "That’s how your texts and apps reach the PC. It goes away here and there when you go on.",
                "Check Settings → Features → Phone notifications: it should be on, and Send my notifications too.",
            )
            Step.FIND -> Words(
                "Find this phone",
                if (c.android) "Lost it? Open Orbit on $pc: this phone’s tile on Home has Ring. It rings loudly for 30 seconds."
                else "Lost it? Open Orbit on $pc: this iPhone’s tile on Home has Ring. It rings while Orbit is open here.",
                "Got it", "", "",
                "Try Ring from $pc next time you can’t find it.",
                "",
            )
        }
    }

    /** Why a step can't run now, and the fix button's label ("" = nothing here fixes it). */
    fun blockWords(b: Block, c: Ctx): Pair<String, String> {
        val pc = c.pc.ifEmpty { "Your PC" }
        return when (b) {
            Block.PAIR -> "Pair a PC first." to "Pair"
            Block.OFFLINE -> "$pc is offline. Open Orbit on it, or check Tailscale." to ""
            Block.NO_VOLUME -> "$pc can’t change its volume from Orbit." to ""
            Block.ACCESS -> "Orbit can’t read this phone’s notifications yet." to "Allow"
            Block.SEND_OFF -> "Sending notifications to your PCs is off." to "Open"
            Block.POST -> "Orbit isn’t allowed to show notifications." to "Allow"
        }
    }
}
