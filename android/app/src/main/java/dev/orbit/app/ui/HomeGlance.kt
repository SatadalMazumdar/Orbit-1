// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import dev.orbit.shared.Away
import dev.orbit.app.data.SettingsData
import dev.orbit.shared.Actions
import dev.orbit.shared.AgentItem
import dev.orbit.shared.Device
import dev.orbit.shared.Format
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.sin

/**
 * What Home (GlanceScreen) shows, as plain functions so the choices are testable: the status line, the hero PC and
 * its big buttons, "At a glance", what needs the user and the devices section's styles (the arrangement itself is
 * HomeLayout). Every input is data Home
 * already has (HomeData, the agent inbox); nothing here asks a PC for more.
 */
object HomeGlance {
    /** Pseudo-action of the hero card: send this phone's clipboard (the Shortcut / device screen action, to all PCs). */
    const val CLIPBOARD = "clipboard"

    /** A battery at or under this (and not charging) is worth a line under "Needs you". */
    const val LOW_BATTERY = 15

    enum class Tone { Good, Warn, Quiet }

    class Status(val text: String, val tone: Tone)

    /** One card under "Needs you", newest kind of trouble first. [key] is stable for the list. */
    sealed interface Attention {
        val key: String

        /** Agents on the PCs asked something; [first] runs out first. */
        class Questions(val count: Int, val first: AgentItem) : Attention { override val key = "questions" }

        /** A delayed shutdown / restart / sleep runs on [device] soon (Cancel). */
        class Pending(val device: Device) : Attention { override val key = "pending:" + device.id }

        /** An accessory dropped off this phone while the user moved on (With me). */
        class LeftBehind(val device: Device) : Attention { override val key = "left:" + device.id }

        class LowBattery(val device: Device, val level: Int) : Attention { override val key = "battery:" + device.id }
    }

    /** Morning until noon, afternoon until six, evening after (a 2 a.m. "Good night" reads like a goodbye). */
    fun greeting(hour: Int): String = when (hour) {
        in 5..11 -> "Good morning"
        in 12..17 -> "Good afternoon"
        else -> "Good evening"
    }

    /**
     * The one line under the greeting. Accessories don't count (earbuds in their case are not "offline" news), nor
     * does this phone (it is always here).
     */
    fun status(visible: List<Device>, selfId: String, noPcs: Boolean, loading: Boolean): Status {
        if (noPcs) return Status("Pair a PC to get started", Tone.Quiet)
        if (loading) return Status("Checking your devices…", Tone.Quiet)
        val others = visible.filter { !it.hidden && !it.isAccessory && it.id != selfId }
        if (others.isEmpty()) return Status("No other devices yet", Tone.Quiet)
        val offline = others.filter { !it.online }
        return when {
            offline.isEmpty() && others.size == 1 -> Status("${others[0].name} is connected", Tone.Good)
            offline.isEmpty() -> Status("All ${others.size} devices connected", Tone.Good)
            offline.size == others.size && others.size > 1 -> Status("None of your devices answer", Tone.Warn)
            offline.size == 1 -> Status("${offline[0].name} is offline", Tone.Warn)
            offline.size == 2 -> Status("${offline[0].name} and ${offline[1].name} are offline", Tone.Warn)
            else -> Status("${offline.size} devices are offline", Tone.Warn)
        }
    }

    /** The PC the hero card is about: the first online one (list order is the user's), else the first PC. */
    fun hero(visible: List<Device>): Device? {
        val pcs = visible.filter { it.agent && !it.hidden && !it.isAccessory }
        return pcs.firstOrNull { it.online } ?: pcs.firstOrNull()
    }

    /**
     * The hero's big buttons, at most 4: offline → Wake (if it can); online → what people use most on a PC that it
     * can run now (lock, sleep, screen off, remote screen, ring), with Send clipboard last when it takes files/text.
     */
    fun heroActions(d: Device): List<String> {
        if (!d.online) return listOfNotNull(Actions.WAKE.takeIf { d.canWake })
        val clip = CLIPBOARD.takeIf { DeviceUi.hasCap(d, Caps.SEND) }
        val power = listOf(Actions.LOCK, Actions.SLEEP, Actions.SCREEN_OFF, Actions.SCREEN, Actions.RING).filter { DeviceUi.canRun(d, it) }
        return power.take(if (clip != null) 3 else 4) + listOfNotNull(clip)
    }

    /** Every visible device but the hero, in the user's order (the hero already has its card). */
    fun others(visible: List<Device>, heroId: String?): List<Device> = visible.filter { !it.hidden && it.id != heroId }

    /** An accessory of this phone that dropped off while the left-behind alert is on for it (same rule as the tiles). */
    fun isLeftBehind(d: Device, selfId: String, settings: SettingsData?): Boolean {
        val own = d.parentId != null && d.parentId == selfId
        if (!own || settings == null) return false
        val accId = d.id.removePrefix("acc:")
        val memo = settings.memos[accId]
        // ---- Smart triggers (PROTOCOL 26) ---- leftBehindActive: also the master switch
        return settings.leftBehindActive(accId, d.kind) &&
        // ---- end Smart triggers ----
            memo?.disconnectedAt != null && !memo.muted && d.connected != true
    }

    /**
     * What needs the user, most pressing first: agent questions, a power action about to run, an accessory left
     * behind, a low battery elsewhere (this phone's own battery is in the status bar already). Empty = no section.
     */
    fun attention(visible: List<Device>, selfId: String, waiting: List<AgentItem>, leftBehind: Set<String>): List<Attention> {
        val shown = visible.filter { !it.hidden }
        val out = mutableListOf<Attention>()
        waiting.firstOrNull()?.let { out += Attention.Questions(waiting.size, it) }
        shown.filter { d -> d.online && d.pending?.action?.isNotBlank() == true }.forEach { out += Attention.Pending(it) }
        shown.filter { it.id in leftBehind }.forEach { out += Attention.LeftBehind(it) }
        shown.forEach { d -> lowBattery(d, selfId, leftBehind)?.let { out += Attention.LowBattery(d, it) } }
        return out
    }

    /** [d]'s battery level when it is low enough to mention, else null (not this phone, not charging, not left behind). */
    fun lowBattery(d: Device, selfId: String, leftBehind: Set<String>): Int? {
        val b = d.battery ?: return null
        val here = d.online && d.connected != false
        return b.level.takeIf { d.id != selfId && here && !b.charging && it in 1..LOW_BATTERY && d.id !in leftBehind }
    }

    /**
     * "Needs you" for Orbit Launcher's deck link (PROTOCOL 56.3): everything but the agents' questions (the snapshot
     * carries those itself), in the words of Home's own cards. [clock] writes a time of day.
     */
    fun deckNeeds(attention: List<Attention>, clock: (java.time.Instant) -> String): List<dev.orbit.shared.DeckNeed> = attention.mapNotNull { a ->
        when (a) {
            is Attention.Questions -> null
            is Attention.Pending -> a.device.pending?.let { p ->
                dev.orbit.shared.DeckNeed("pending", "${a.device.name}: ${Actions.pendingVerb(p.action).lowercase()}" + (p.atInstant?.let { " at " + clock(it) } ?: ""))
            }
            is Attention.LeftBehind -> dev.orbit.shared.DeckNeed("left", "${a.device.name} left behind?")
            is Attention.LowBattery -> dev.orbit.shared.DeckNeed("battery", "${a.device.name} is at ${a.level}%")
        }
    }

    /** The line under the status when something needs the user (tap scrolls to "Needs you"); null = nothing does. */
    fun needsYou(attention: List<Attention>): String? = when (val n = attention.size) {
        0 -> null
        1 -> "1 thing needs you"
        else -> "$n things need you"
    }

    // ---- "At a glance" and the devices section's compact styles ----

    /**
     * The four numbers of "At a glance": [online] of [count] devices (the status line's rule: no accessories, not this
     * phone), the [lowest] battery among the devices that are here and not charging (accessories too, not this
     * phone) at [lowestLevel], the [needs] count and the [unread] agent messages.
     */
    class Glance(val online: Int, val count: Int, val lowest: Device?, val lowestLevel: Int?, val needs: Int, val unread: Int)

    fun glance(visible: List<Device>, selfId: String, needs: Int, unread: Int): Glance {
        val top = topDevices(visible, selfId)
        val main = top.filter { !it.isAccessory }
        val low = lowestBattery(top)
        return Glance(main.count { it.online }, main.size, low, low?.battery?.level?.coerceIn(0, 100), needs, unread)
    }

    /** The device with the least battery that is here and not charging; null when none reports one. */
    fun lowestBattery(devices: List<Device>): Device? =
        devices.filter { it.battery != null && ringModel(it).online && !charging(it) }.minByOrNull { it.battery!!.level }

    /** "Batteries": every device that reports one, lowest first (offline ones after, they may be stale). */
    fun byBattery(devices: List<Device>): List<Device> =
        devices.filter { it.battery != null }.sortedWith(compareBy<Device> { if (ringModel(it).online) 0 else 1 }.thenBy { it.battery!!.level })

    /** "One line": "6 devices · 2 offline · Buds at 12%" (the battery only when it is low enough to warn about). */
    fun devicesLine(devices: List<Device>): String {
        val n = devices.size
        if (n == 0) return "No devices yet"
        val offline = devices.count { !ringModel(it).online && !dev.orbit.shared.Tags.isFindHub(it) }
        val low = lowestBattery(devices)?.takeIf { (it.battery?.level ?: 100) <= dev.orbit.shared.ui.RingTokens.lowWarn }
        return listOfNotNull(
            if (n == 1) "1 device" else "$n devices",
            if (offline > 0) "$offline offline" else null,
            low?.let { "${it.name} at ${it.battery!!.level.coerceIn(0, 100)}%" },
        ).joinToString(" · ")
    }

    // ---- The devices as cards or rings ----

    /** Most devices the cards or the rings draw; past it the rest share one "+N" that shows them all. */
    const val TOP_MAX = 10

    /** Past this font scale the ring's labels and centre don't fit: the rings style draws the cards instead. */
    const val RING_MAX_FONT_SCALE = 1.5f

    /** Narrower than this (dp, split screen, small phones) the rings fall back to the cards too. */
    const val RING_MIN_WIDTH = 320f

    const val BUBBLE_MIN = 52f
    const val BUBBLE_MAX = 76f
    const val CENTRE_MIN = 96f
    const val CENTRE_MAX = 152f

    /**
     * The devices the cards and the rings show: everything visible but this phone (its battery is in the status bar already),
     * accessories after the rest, the user's order kept within each group.
     */
    fun topDevices(visible: List<Device>, selfId: String): List<Device> =
        visible.filter { !it.hidden && it.id != selfId }.sortedBy { if (it.isAccessory) 1 else 0 }

    /**
     * The rings' summary. [count] / [online] follow [status]'s rule (no accessories, not this phone); accessories
     * get their own count in [detail]. [centre] is the ring's middle line.
     */
    class Summary(val count: Int, val online: Int, val accessories: Int, val headline: String, val detail: String, val centre: String)

    fun summary(visible: List<Device>, selfId: String, noPcs: Boolean, loading: Boolean): Summary {
        val top = topDevices(visible, selfId)
        val main = top.filter { !it.isAccessory }
        val online = main.count { it.online }
        val acc = top.size - main.size
        val accText = when (acc) { 0 -> null; 1 -> "1 accessory"; else -> "$acc accessories" }
        if (main.isEmpty()) {
            val text = status(visible, selfId, noPcs, loading).text
            return Summary(0, 0, acc, "No devices", listOfNotNull(text, accText).joinToString(" · "), text)
        }
        val onlineText = when {
            online == main.size && main.size > 1 -> "All online"
            online == 0 && main.size > 1 -> "All offline"
            main.size == 1 -> if (online == 1) "Online" else "Offline"
            else -> "$online online"
        }
        return Summary(
            main.size, online, acc, if (main.size == 1) "1 device" else "${main.size} devices",
            listOfNotNull(onlineText, accText).joinToString(" · "), "$online of ${main.size} online",
        )
    }

    /** [shown] devices, then one "+[more]" bubble when there are more than [max] ([slots] counts it). */
    class Overflow(val shown: Int, val more: Int) {
        val slots: Int get() = shown + if (more > 0) 1 else 0
    }

    fun overflow(n: Int, max: Int = TOP_MAX): Overflow = if (n <= max) Overflow(n, 0) else Overflow(max - 1, n - (max - 1))

    /** Unit offsets (x right, y down) of [slots] points evenly on a circle: the first at 12 o'clock, then clockwise. */
    fun ringPoints(slots: Int): List<Pair<Float, Float>> = List(slots) { i ->
        val a = -PI / 2 + 2 * PI * i / slots
        cos(a).toFloat() to sin(a).toFloat()
    }

    /**
     * Ring sizes in dp: [bubble] diameter, [radius] of the circle the bubble centres sit on, [centre] circle diameter.
     * [fits] = neighbours don't touch even at the smallest bubble and the centre has room for its text.
     */
    class RingGeometry(val bubble: Float, val radius: Float, val centre: Float, val fits: Boolean)

    /**
     * Lays [slots] bubbles (each a bubble over a [label]-dp name) on a circle in a [size]-dp square. Bubbles shrink as
     * slots grow so neighbours keep a gap: the chord between two centres must hold one bubble plus its label.
     */
    fun ringGeometry(size: Float, slots: Int, label: Float): RingGeometry {
        fun chord(radius: Float) = if (slots <= 1) Float.MAX_VALUE else 2 * radius * sin(PI / slots).toFloat()
        var bubble = BUBBLE_MAX
        var room = Float.MAX_VALUE
        // Bubble size and radius depend on each other; a few rounds settle it.
        repeat(4) {
            room = chord((size - bubble - label) / 2) - label - 4f
            bubble = room.coerceIn(BUBBLE_MIN, BUBBLE_MAX)
        }
        val radius = (size - bubble - label) / 2
        val centre = (2 * radius - bubble - label - 12f).coerceAtMost(CENTRE_MAX)
        return RingGeometry(bubble, radius, centre, fits = room >= BUBBLE_MIN && centre >= CENTRE_MIN)
    }

    /** Whether the ring fits the space ([width] × [height] dp) at this font scale; false = draw the cards. */
    fun ringFits(width: Float, height: Float, fontScale: Float, slots: Int): Boolean =
        fontScale <= RING_MAX_FONT_SCALE && width >= RING_MIN_WIDTH && ringGeometry(minOf(width - 32f, height), slots, ringLabel(fontScale)).fits

    /** Height (dp) of the name under a ring bubble at this font scale. */
    fun ringLabel(fontScale: Float): Float = 18f * fontScale

    /** What's on one device for its ring badge: [count] items and [labels] for TalkBack ("1 agent question", …). */
    class Badge(val count: Int, val labels: List<String>)

    /**
     * Per-device version of [attention]: open agent questions from [d], a power action about to run, left behind,
     * low battery. Same rules, so the badges and "Needs you" never disagree.
     */
    fun badge(d: Device, selfId: String, waiting: List<AgentItem>, leftBehind: Set<String>): Badge {
        val labels = mutableListOf<String>()
        var n = 0
        val questions = waiting.count { it.pcId == d.id }
        if (questions > 0) {
            n += questions
            labels += if (questions == 1) "1 agent question" else "$questions agent questions"
        }
        d.pending?.takeIf { d.online && it.action.isNotBlank() }?.let { n++; labels += Actions.pendingVerb(it.action) }
        if (d.id in leftBehind) { n++; labels += "Left behind" }
        lowBattery(d, selfId, leftBehind)?.let { n++; labels += "Low battery" }
        return Badge(n, labels)
    }

    /** Charging counts only while the device is here: a stale "charging" from an offline device would be a lie. */
    fun charging(d: Device): Boolean = d.battery?.charging == true && ringModel(d).online

    /**
     * The short line under a device's name on a device card: a power action about to run, else offline, else
     * charging with its level, else the battery, else "Online". Its ring shows the same, so this is the exact number.
     */
    fun deviceLine(d: Device): String {
        val online = ringModel(d).online
        d.pending?.takeIf { d.online && it.action.isNotBlank() }?.let { return Actions.pendingVerb(it.action) }
        if (!online) return if (d.note == Away.NOT_HOME_NOTE) Away.NOT_HOME else "Offline" // HOMEFIRST
        val level = d.battery?.level?.coerceIn(0, 100)
        return when {
            level != null && charging(d) -> "Charging · $level%"
            level != null -> "$level%"
            else -> "Online"
        }
    }

    /** TalkBack line of a device card / ring bubble: name, online, battery, "Charging". */
    fun deviceDescription(d: Device): String {
        val battery = Format.batteryLabel(d).let { if (it == "AC") "plugged in" else it.replace("%", " percent") }
        return listOf(d.name, if (ringModel(d).online) "online" else "offline", battery, if (charging(d)) "Charging" else "")
            .filter { it.isNotBlank() }.joinToString(", ")
    }
}
