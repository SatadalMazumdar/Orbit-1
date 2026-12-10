// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import kotlinx.serialization.Serializable

// Features: one switch per thing Orbit does, on the Features page at the top of Settings. The names and lines are the
// dashboard's file agent/web/ui/src/lib/shared/features.json (bundled as an app asset); a phone reads
// the entries whose `on` lists it, with its own words where it has them. Off means the feature does nothing, asks for
// nothing and shows nothing; its settings are kept. A feature with a master switch already (calls, notifications,
// remote, clipboard, calendar, other devices' notifications) is that switch; the others get one here, per device and
// never synced. The app's table (app ui/FeatureTable.kt) says what each one reads, writes and hides.

/** The words a device shows for one feature; null = the common ones. */
@Serializable
data class FeatureText(val name: String? = null, val line: String? = null)

/** A raw features.json entry. [on] = the devices that have it: "win", "mac", "linux", "android", "ios". */
@Serializable
data class FeatureEntry(
    val id: String, val name: String, val line: String, val on: List<String> = emptyList(),
    val android: FeatureText? = null, val ios: FeatureText? = null,
)

@Serializable
private data class FeatureFile(val features: List<FeatureEntry> = emptyList())

/** One feature as a phone shows it. */
data class Feature(val id: String, val name: String, val line: String)

object Features {
    const val ANDROID = "android"
    const val IOS = "ios"
    const val MAX_NAME = 28
    const val MAX_LINE = 90

    const val CALLS = "calls"
    const val NOTIFICATIONS = "notifications"
    const val REMOTE = "remote"
    const val SCREEN = "screen"
    const val CLIPBOARD = "clipboard"
    const val SCREENSHOTS = "screenshots"
    const val FILES = "files"
    const val FIND = "find"
    const val MEDIA = "media"
    const val ALERTS = "alerts"
    const val FOCUS = "focus"
    const val SYNC = "sync"
    const val CALENDAR = "calendar"
    const val NOTES = "notes"
    /** Meetings (MEET): the meetings a PC recorded, read here from Orbit Notes; a screen, nothing in the background. */
    const val MEETINGS = "meetings"
    const val AGENTS = "agents"
    const val OTHER_NOTIFICATIONS = "other-notifications"
    const val PHONE_MIC = "phone-mic"
    const val PUSH = "push"

    /** Android's features that had no switch before: they get one of their own (on unless turned off). */
    val NEW_ON_ANDROID = setOf(SCREEN, SCREENSHOTS, FILES, FIND, MEDIA, ALERTS, FOCUS, SYNC, NOTES, MEETINGS, AGENTS, PHONE_MIC)

    /** What search says about a setting of a feature that is off, with a way to Features. */
    const val TURNED_OFF = "Turned off in Features"

    /**
     * The features turned off with a switch of their own ([NEW_ON_ANDROID]; the app keeps it current). Everything that
     * runs without a screen asks [isOn] before doing anything: a message, a receiver, a collector. A feature that is an
     * existing master switch isn't here: that switch keeps stopping exactly what it stopped before.
     */
    @Volatile var off: Set<String> = emptySet()

    fun isOn(id: String): Boolean = id !in off

    /** Every entry of features.json; empty on a missing or bad file (then there's no Features page, never a crash). */
    fun entries(json: String?): List<FeatureEntry> =
        if (json.isNullOrBlank()) emptyList()
        else runCatching { OrbitJson.decodeFromString<FeatureFile>(json).features }.getOrDefault(emptyList())

    /** The features of [platform], in the file's order, with its own words. */
    fun parse(json: String?, platform: String = ANDROID): List<Feature> =
        entries(json).filter { platform in it.on }.map { e ->
            val own = if (platform == IOS) e.ios else e.android
            Feature(e.id, own?.name ?: e.name, own?.line ?: e.line)
        }

    /** Why [s] breaks the words rules, or empty: no straight quotes, no names Orbit never uses. */
    fun wordProblems(s: String): List<String> = buildList {
        if ('\'' in s || '"' in s) add("straight quote")
        listOf("Dynamic Island", "Pomodoro", "the app").forEach { if (s.contains(it, ignoreCase = true)) add(it) }
        if (s.isNotEmpty() && !s.first().isUpperCase()) add("not sentence case")
    }

    /** Why a feature's words don't fit, or empty: too long or breaking [wordProblems]. */
    fun problems(f: Feature): List<String> = buildList {
        if (f.name.isBlank() || f.name.length > MAX_NAME) add("${f.id}: name ${f.name.length} characters")
        if (f.line.isBlank() || f.line.length > MAX_LINE) add("${f.id}: line ${f.line.length} characters")
        (wordProblems(f.name) + wordProblems(f.line)).forEach { add("${f.id}: $it") }
    }

    /**
     * The feature a received message belongs to, or null when it isn't one feature's (pairing, presence, alerts from
     * AI agents' notify go through as before). A file share a PC's screenshot claims is [SCREENSHOTS], decided where
     * it is claimed; a media link ([Msgs.MEDIA_LINK]) is [ofMediaLink] of its kind, decided where it's read.
     */
    fun ofMessage(type: String): String? = when (type) {
        Msgs.RING, Msgs.RING_STOP -> FIND
        AgentCalls.CALL, AgentCalls.CALL_END, PresenceProbeBody.TYPE -> AGENTS
        Msgs.MEDIA_CONTROL, SyncMsgs.MEDIA_SYNC -> MEDIA
        Msgs.PHOTOS_REQ, Msgs.PC_SHOT, Msgs.PHONE_SHOT -> SCREENSHOTS
        SyncMsgs.SYNC_SETTINGS, SyncMsgs.DND_SYNC, SyncMsgs.DND_SET -> SYNC
        Msgs.TIMER, Msgs.FOCUS -> FOCUS
        LeftBehindAlerts.TYPE, Msgs.LEFT_BEHIND_ALERTS -> ALERTS
        Msgs.CLIPBOARD -> CLIPBOARD
        Msgs.SHARE -> FILES
        Msgs.SMS_REQUEST, Msgs.SMS_SEND, Msgs.CALL_ACTION, Msgs.CALL, Msgs.CONTACTS_REQUEST -> CALLS
        Msgs.NOTIFICATION_DISMISS, Msgs.NOTIFICATION_ACTION -> NOTIFICATIONS
        Msgs.NOTIFICATION, Msgs.NOTIFICATION_REMOVED -> OTHER_NOTIFICATIONS
        else -> null
    }

    /** A media link's feature: this phone's mic or camera for a PC is [PHONE_MIC]; a PC's sound here or on its speakers is [MEDIA]. */
    fun ofMediaLink(kind: String): String = if (kind == MediaLinks.MIC || kind == MediaLinks.CAMERA) PHONE_MIC else MEDIA

    /** The feature a device action (a tile, a shortcut, a widget button) belongs to, or null (power, volume…). */
    fun ofAction(action: String): String? = when (action) {
        Actions.SCREEN -> SCREEN
        Actions.TOUCHPAD -> REMOTE
        Actions.RING, Actions.RING_STOP -> FIND
        Actions.PLAY_PAUSE, Actions.NEXT, Actions.PREVIOUS, Actions.PAUSE_MEDIA -> MEDIA
        else -> null
    }

    /** The feature of a shortcut or Quick search result, or null (a scene, a device, power…). */
    fun ofQuick(q: QuickAction): String? = when (q) {
        is QuickAction.OnDevice -> ofAction(q.action)
        is QuickAction.AllPcs -> ofAction(q.action)
        else -> null
    }

    /** The feature of a Quick search result: an action's or a settings page's ([ofSettings]); a call or text is the phone's own. */
    fun ofCommand(c: Command): String? = when (c) {
        is Command.Run -> ofQuick(c.action)
        is Command.Setting -> ofSettings(c.id)
        else -> null
    }

    /**
     * The feature a whole settings page belongs to (a deep link, a Quick search entry), or null when it's shared: a
     * feature's own page ("feature:calls"), or an old id that now opens one.
     */
    fun ofSettings(id: String): String? = when {
        id.startsWith("feature:") -> id.removePrefix("feature:")
        id == "calendar" -> CALENDAR
        id == "agent-calls" -> AGENTS
        id == "alerts" -> ALERTS
        else -> null
    }

    /**
     * [msgs] without the ones of a feature that is off: they're dropped unread, like everything while Orbit is off. A
     * share stays for [shareKept], which knows whether a PC's screenshot claimed it.
     */
    fun received(msgs: List<Msg>): List<Msg> =
        if (off.isEmpty()) msgs
        else msgs.filter { m -> m.type == Msgs.SHARE || ofMessage(m.type)?.let { it !in off } ?: true }

    /** Whether a received share is handled: a PC's screenshot ([shot]) with Screenshots on, anything else with Files on. */
    fun shareKept(shot: Boolean): Boolean = isOn(if (shot) SCREENSHOTS else FILES)
}
