// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import kotlinx.serialization.Serializable
import java.time.Duration
import java.time.Instant
import java.time.ZoneId

// Home's Routines block: what the paired PCs' routines did lately (PROTOCOL 26.1, GET /api/rules/log, newest first,
// the last 20 per PC, in memory only), the phone's own home / away state and the routine coming up next (26.6). Each
// PC runs only its own rules, so the runs of every PC that answered are merged here.

/** One run of a routine as a PC logged it: [trigger] in words ("Pixel 8 left home"), [message] "done" or the failure. */
@Serializable
data class RuleRun(
    val time: String = "",
    val ruleId: String = "",
    val name: String = "",
    val trigger: String = "",
    val ok: Boolean = true,
    val message: String = "",
) {
    val at: Instant? get() = Times.parse(time)
}

/** The GET /api/rules/log answer: [routines] is how many routines are on there (absent from older PCs: 0). */
@Serializable
data class RuleRunsResponse(val runs: List<RuleRun> = emptyList(), val routines: Int = 0)

/** A run and the PC that ran it (the routine lives there). */
data class PcRun(val pcId: String, val run: RuleRun)

object RoutineRuns {
    /** Runs older than this are not "just ran" any more. */
    val WINDOW: Duration = Duration.ofHours(24)

    /** Most runs the block lists. */
    const val MAX = 4

    /** A PC clock a little ahead of the phone's still counts; further ahead is a broken time. */
    private val SKEW: Duration = Duration.ofMinutes(5)

    /** The answer of GET /api/rules/log; anything unreadable is no runs and no routines. */
    fun parseLog(json: String?): RuleRunsResponse =
        if (json.isNullOrBlank()) RuleRunsResponse()
        else runCatching { OrbitJson.decodeFromString(RuleRunsResponse.serializer(), json) }.getOrDefault(RuleRunsResponse())

    /** The runs of a GET /api/rules/log answer ([parseLog]). */
    fun parse(json: String?): List<RuleRun> = parseLog(json).runs

    /**
     * Every PC's runs ([byPc]: PC id → its log) as one list, newest first. The same run (time and routine) reported twice
     * is listed once; runs without a readable time are left out.
     */
    fun merge(byPc: Map<String, List<RuleRun>>): List<PcRun> =
        byPc.flatMap { (pc, runs) -> runs.map { PcRun(pc, it) } }
            .filter { it.run.at != null }
            .sortedByDescending { it.run.at }
            .distinctBy { it.run.at to it.run.ruleId }

    /** The runs of the last [WINDOW] up to [now], newest first, at most [max]. */
    fun recent(runs: List<PcRun>, now: Instant, max: Int = MAX): List<PcRun> {
        val from = now.minus(WINDOW)
        return runs.filter { r -> r.run.at?.let { it.isAfter(from) && !it.isAfter(now.plus(SKEW)) } == true }.take(max)
    }

    /** The routine's name as shown. */
    fun title(r: RuleRun): String = r.name.trim().ifEmpty { "Routine" }

    /** The line under the name: "Pixel 8 left home · 4 min ago" (a time ahead of the phone's reads "just now"). */
    fun line(r: RuleRun, now: Instant): String {
        val at = r.at ?: return r.trigger
        val ago = Format.relativeTime(if (at.isAfter(now)) now else at, now)
        return listOf(r.trigger.trim(), ago).filter { it.isNotEmpty() }.joinToString(" · ")
    }

    /** What went wrong ("1 of 3 done · Desk lamp is offline"), or null for a run that went fine. */
    fun failure(r: RuleRun): String? = if (r.ok) null else r.message.trim().ifEmpty { "Didn’t finish" }

    /**
     * The phone's own home / away line, "Away since 18:04": only once it decided ([HomePresence.home] set, home Wi-Fi
     * known), with the time it decided that, which is the time the PCs' leave / arrive routines got. Null otherwise.
     */
    fun presenceLine(p: HomePresence, hasHomeWifi: Boolean, now: Instant, zone: ZoneId = ZoneId.systemDefault()): String? {
        val home = p.home ?: return null
        if (!hasHomeWifi || p.since <= 0) return null
        val at = Instant.ofEpochMilli(p.since)
        if (at.isAfter(now.plus(SKEW))) return null
        return (if (home) "Home" else "Away") + " since " + Format.clock(if (at.isAfter(now)) now else at, now, zone)
    }

    /** The PC whose routine runs next ([ComingUp.nearest]), or null when none is coming up. */
    fun soonest(devices: List<Device>, now: Instant): Device? =
        devices.filter { it.agent }.mapNotNull { d -> ComingUp.nearest(d, now)?.atInstant?.let { d to it } }.minByOrNull { it.second }?.first

    /**
     * Home shows the block while the feature is on and there is something to say: a PC holds routines that are on
     * ([routines]), one ran lately, or one is coming up.
     */
    fun shown(featureOn: Boolean, routines: Int, recent: Int, comingUp: Boolean): Boolean =
        featureOn && (routines > 0 || recent > 0 || comingUp)

    /**
     * A PC that answered [code] is not asked again while the app runs: not paired (401) or too old to have a log (404).
     * Other errors keep what it said before; a 403 (scenes not "allow" there, or the feature off) can change on the PC
     * at any time, so it is [forbidden] and asked again later.
     */
    fun refused(code: Int): Boolean = code == 401 || code == 404

    /** The PC said no for now (403): its runs are dropped and it is asked again later. */
    fun forbidden(code: Int): Boolean = code == 403
}
