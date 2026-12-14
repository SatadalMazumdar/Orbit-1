// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.data

import android.content.Context
import android.os.SystemClock
import dev.orbit.shared.ApiResult
import dev.orbit.shared.PcRun
import dev.orbit.shared.RoutineRuns
import dev.orbit.shared.RuleRun
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * Home's Routines block (PROTOCOL 26.1): how many routines each online paired PC has on and what they did lately
 * (GET /api/rules/log), asked for only while Home is on screen, at most once a [MIN_GAP_MS] (sooner after something
 * that runs routines: this phone's home / away changing, a PC's coming-up list changing). It needs the scenes
 * permission set to "allow" on that PC; the PC never asks its user about this read. A PC that can't have a log
 * ([RoutineRuns.refused]) isn't asked again while the app runs; one that says no for now (403) is asked again after
 * [QUIET_MS]. An online PC that doesn't answer keeps what it said
 * last and is left alone for [QUIET_MS].
 */
class RoutineLog private constructor(private val repo: OrbitRepository) {
    /** [runs]: every PC's runs, newest first; [routines]: how many routines are on across them. */
    data class State(val runs: List<PcRun> = emptyList(), val routines: Int = 0)

    private class Pc(val runs: List<RuleRun>, val routines: Int)

    private val _state = MutableStateFlow(State())
    val state: StateFlow<State> = _state.asStateFlow()

    private val lock = Mutex()
    private val byPc = mutableMapOf<String, Pc>()
    private val refused = mutableSetOf<String>()
    private val quietUntil = mutableMapOf<String, Long>()
    private var lastAt = 0L

    /** Asks the PCs again unless that happened less than [MIN_GAP_MS] ago ([soon]: [SOON_GAP_MS]). */
    suspend fun refresh(soon: Boolean = false) = lock.withLock {
        val now = SystemClock.elapsedRealtime()
        if (lastAt != 0L && now - lastAt < if (soon) SOON_GAP_MS else MIN_GAP_MS) return@withLock
        val paired = repo.settings.snapshot().agents.map { it.id }.toSet()
        val off = repo.pcFeaturesOff.value
        val online = repo.state.value.devices.filter { it.agent && it.online && it.id in paired }.map { it.id }
        if (online.isNotEmpty()) lastAt = now // none online yet (the first sync): the next call asks at once
        byPc.keys.retainAll(paired)
        // Smart triggers turned off on that PC (online or not): it has nothing to say.
        byPc.keys.removeAll { PC_FEATURE in off[it].orEmpty() }
        val ask = online.filter { it !in refused && PC_FEATURE !in off[it].orEmpty() && now >= (quietUntil[it] ?: 0L) }
        val answers = coroutineScope { ask.map { id -> async { id to fetch(id) } }.awaitAll() }
        answers.forEach { (id, a) ->
            when (a) {
                is Answer.Got -> { byPc[id] = a.pc; quietUntil.remove(id) }
                Answer.Refused -> { refused += id; byPc.remove(id) }
                Answer.Forbidden -> { byPc.remove(id); quietUntil[id] = now + QUIET_MS }
                Answer.None -> quietUntil[id] = now + QUIET_MS
            }
        }
        _state.value = State(RoutineRuns.merge(byPc.mapValues { it.value.runs }), byPc.values.sumOf { it.routines })
    }

    private sealed interface Answer {
        class Got(val pc: Pc) : Answer
        data object Refused : Answer
        data object Forbidden : Answer
        data object None : Answer
    }

    /** One PC's routines and log. */
    private suspend fun fetch(id: String): Answer {
        val api = repo.agentClient(id, TIMEOUT_MS) ?: return Answer.None
        return when (val r = api.rulesLog()) {
            is ApiResult.Ok -> Answer.Got(Pc(r.value.runs, r.value.routines))
            is ApiResult.Err -> when {
                RoutineRuns.refused(r.code) -> Answer.Refused
                RoutineRuns.forbidden(r.code) -> Answer.Forbidden
                else -> Answer.None
            }
        }
    }

    companion object {
        /** The PC feature (PROTOCOL 26, features.json "automation") its routines run under. */
        const val PC_FEATURE = "automation"
        const val MIN_GAP_MS = 60_000L
        const val SOON_GAP_MS = 5_000L
        const val QUIET_MS = 15 * 60_000L
        private const val TIMEOUT_MS = 8000

        @Volatile private var instance: RoutineLog? = null

        fun get(context: Context): RoutineLog = instance ?: synchronized(this) {
            instance ?: RoutineLog(OrbitRepository.get(context)).also { instance = it }
        }
    }
}
