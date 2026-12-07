// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

// The Permissions page (first run and Settings → Permissions; pure logic, the app's ui/Permissions.kt builds the items
// from the system and runs the steps): each row's state and button, and "Allow all". Android's rules: runtime
// permissions can be asked together in one request, but background location only on its own and only once foreground
// location is granted; special-access pages (notification access, full-screen alerts, …) are separate system screens,
// so they go one at a time, after every runtime request. A runtime permission Android no longer prompts for ("Don't
// ask again", or refused twice) is never requested again: its button opens Android's settings instead.

object PermPlan {
    enum class Kind { RUNTIME, SPECIAL }

    /**
     * One row. [perms]: the runtime permissions it asks for (empty for [Kind.SPECIAL]). [after]: the id of an item that
     * must be granted first (background location → location); [alone]: asked in a request of its own. [asked]: asked
     * (or its page opened) before; [blocked]: a runtime permission Android no longer prompts for. [dialog]: a special
     * access Android asks with a dialog of its own (battery), not a settings page.
     */
    data class Item(
        val id: String,
        val kind: Kind,
        val granted: Boolean,
        val perms: List<String> = emptyList(),
        val after: String? = null,
        val alone: Boolean = false,
        val asked: Boolean = false,
        val blocked: Boolean = false,
        val dialog: Boolean = false,
    )

    /** A row's state, as the page says it. */
    enum class State(val label: String) { ALLOWED("Allowed"), NOT_ALLOWED("Not allowed"), NOT_ASKED("Not asked yet") }

    /** What a row's one button does. */
    enum class Action(val label: String?) {
        /** Allowed: no button. */
        NONE(null),
        /** Its prerequisite isn't allowed yet (background location before location): no button. */
        WAIT(null),
        /** Android's own prompt (or, for [Item.dialog], its own dialog). */
        PROMPT("Allow"),
        /** The special access's own system settings page. */
        OPEN_PAGE("Open Settings"),
        /** Android stopped prompting: its settings for Orbit, where the user can still allow it. */
        OPEN_SETTINGS("Open Settings"),
    }

    fun state(item: Item): State = when {
        item.granted -> State.ALLOWED
        item.asked || item.blocked -> State.NOT_ALLOWED
        else -> State.NOT_ASKED
    }

    fun action(item: Item, items: List<Item>): Action = when {
        item.granted -> Action.NONE
        item.after != null && items.none { it.id == item.after && it.granted } -> Action.WAIT
        item.kind == Kind.SPECIAL -> if (item.dialog) Action.PROMPT else Action.OPEN_PAGE
        item.blocked -> Action.OPEN_SETTINGS
        else -> Action.PROMPT
    }

    sealed interface Step {
        /** One system permission dialog for [ids], asking for [perms]. */
        data class Runtime(val ids: List<String>, val perms: List<String>) : Step
        /** Open the system page of special access [id]. */
        data class Special(val id: String) : Step
    }

    /** Items still missing whose prerequisite (if any) is granted. Blocked ones are left to their own row's button. */
    fun ready(items: List<Item>): List<Item> {
        val ok = items.filter { it.granted }.map { it.id }.toSet()
        return items.filter { !it.granted && !it.blocked && (it.after == null || it.after in ok) }
    }

    /**
     * The next step of Allow all, skipping [tried] (asked during this walk already: a refusal is not asked again, and
     * a prerequisite that was refused leaves its dependants out). Null when nothing is left.
     */
    fun next(items: List<Item>, tried: Set<String>): Step? {
        val todo = ready(items).filter { it.id !in tried }
        val runtime = todo.filter { it.kind == Kind.RUNTIME && it.perms.isNotEmpty() }
        val batch = runtime.filter { !it.alone }
        if (batch.isNotEmpty()) return Step.Runtime(batch.map { it.id }, batch.flatMap { it.perms }.distinct())
        runtime.firstOrNull()?.let { return Step.Runtime(listOf(it.id), it.perms.distinct()) }
        return todo.firstOrNull { it.kind == Kind.SPECIAL }?.let { Step.Special(it.id) }
    }

    /** Missing items of [items] ("3 to allow"). */
    fun missing(items: List<Item>): Int = items.count { !it.granted }

    /** Steps Allow all would take from here (0: nothing it can ask for or open, so no button). */
    fun askable(items: List<Item>): Int = remaining(items, emptySet())

    /** How many steps Allow all has left from here (an estimate for "Step 2 of 5": runtime batches + pages). */
    fun remaining(items: List<Item>, tried: Set<String>): Int {
        var n = 0
        val t = tried.toMutableSet()
        // Walk as if every request were granted: dependants become ready once their prerequisite is.
        var list = items
        while (true) {
            val s = next(list, t) ?: break
            n++
            val ids = when (s) { is Step.Runtime -> s.ids; is Step.Special -> listOf(s.id) }
            t += ids
            list = list.map { if (it.id in ids) it.copy(granted = true) else it }
            if (n > items.size) break
        }
        return n
    }

    /** A per-PC permission value (PROTOCOL 19.5: allow | ask | deny) in words. */
    fun pcPermLabel(value: String?): String = when (value) {
        "allow" -> "Allowed"
        "ask" -> "Asks first"
        "deny" -> "Not allowed"
        else -> "Unknown"
    }
}
