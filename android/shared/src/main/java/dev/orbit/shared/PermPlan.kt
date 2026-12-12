// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

// One permission row's state and button (pure logic; the app's ui/Permissions.kt builds the items from the system,
// PermFeatures groups them by feature). Android's rules: background location is asked only on its own and only once
// foreground location is granted; a special access is a system page (or, for battery, a dialog of its own). A runtime
// permission Android no longer prompts for ("Don't ask again", or refused twice) is never requested again: its button
// opens Android's settings instead.

object PermPlan {
    enum class Kind { RUNTIME, SPECIAL }

    /**
     * One row. [perms]: the runtime permissions it asks for (empty for [Kind.SPECIAL]). [after]: the id of an item that
     * must be granted first (background location → location). [asked]: asked (or its page opened) before; [blocked]: a
     * runtime permission Android no longer prompts for. [dialog]: a special access Android asks with a dialog of its
     * own (battery), not a settings page.
     */
    data class Item(
        val id: String,
        val kind: Kind,
        val granted: Boolean,
        val perms: List<String> = emptyList(),
        val after: String? = null,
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

    /** A per-PC permission value (PROTOCOL 19.5: allow | ask | deny) in words. */
    fun pcPermLabel(value: String?): String = when (value) {
        "allow" -> "Allowed"
        "ask" -> "Asks first"
        "deny" -> "Not allowed"
        else -> "Unknown"
    }
}
