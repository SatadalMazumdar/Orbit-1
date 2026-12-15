// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.data

import android.content.Context
import android.content.SharedPreferences
import dev.orbit.shared.ApiResult
import dev.orbit.shared.CommandRun
import dev.orbit.shared.OrbitOff
import dev.orbit.shared.PhoneCommand
import dev.orbit.shared.RunCommands
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * The commands saved on the paired PCs (PROTOCOL 57), as far as a phone may know them: each PC's list (names, icons,
 * how the last run ended) and the runs this phone started. All it can ask a PC is "run command <id>", "how is run
 * <id>" and "stop run <id>": it holds no command text and sends none.
 *
 * The lists are asked for only while something shows them ([follow]: Home, the deck while a launcher watches), and
 * only from online PCs whose live config says Commands is on there. A PC that refuses (this phone isn't allowed, or
 * the feature went off) has its list dropped; one that doesn't answer keeps what it said last.
 */
class PcCommands private constructor(private val repo: OrbitRepository, private val prefs: SharedPreferences) {
    /** One PC's commands. [ask]: that PC asks at its own screen before each run this phone starts. */
    data class Pc(val commands: List<PhoneCommand> = emptyList(), val ask: Boolean = false)

    /** A command's sheet: which command, and the run to show ([run]: one this phone started; [problem]: why not). */
    data class Open(val pcId: String, val commandId: String, val run: CommandRun? = null, val starting: Boolean = false, val problem: String? = null)

    private val _state = MutableStateFlow<Map<String, Pc>>(RunCommands.unpack(prefs.getString(KEPT, null)).mapValues { Pc(it.value) })
    /** PC id → its commands, in the PCs' own order. Only PCs that have some. */
    val state: StateFlow<Map<String, Pc>> = _state.asStateFlow()

    private val _open = MutableStateFlow<Open?>(null)
    /** The command sheet Home shows; null = none. */
    val open: StateFlow<Open?> = _open.asStateFlow()

    private val lock = Mutex()

    private fun publish(next: Map<String, Pc>) {
        _state.value = next
        RunCommands.known = next.mapValues { it.value.commands }
        val kept = RunCommands.pack(RunCommands.known)
        if (kept != prefs.getString(KEPT, null)) prefs.edit().putString(KEPT, kept).apply()
    }

    /** Asks every PC that offers Commands for its list. */
    suspend fun refresh() = lock.withLock {
        if (OrbitOff.off) return@withLock // nothing is asked, and nothing shown: the names wait for Orbit to be back on
        val paired = repo.settings.snapshot().agents.map { it.id }
        val off = repo.pcFeaturesOff.value
        val online = repo.state.value.devices.filter { it.agent && it.online }.map { it.id }.toSet()
        val demo = if (dev.orbit.app.BuildConfig.DEBUG) repo.demo else null
        val ask = paired.filter { it in online && (RunCommands.offered(off[it]) || demo != null) }
        val got = coroutineScope {
            ask.map { id -> async { id to (demo?.commands(id)?.let { ApiResult.Ok(it, 0) } ?: repo.agentClient(id, TIMEOUT_MS)?.runCommands()) } }.awaitAll()
        }.toMap()
        val next = LinkedHashMap<String, Pc>()
        for (id in paired) {
            val kept = _state.value[id]
            when (val r = got[id]) {
                // not asked: gone offline keeps what it said (drawn as not available), Commands off there drops it
                null -> if (id !in ask && !RunCommands.offered(off[id]) && off[id] != null) Unit else kept?.let { next[id] = it }
                is ApiResult.Ok -> if (r.value.commands.isNotEmpty()) next[id] = Pc(r.value.commands.take(MAX_COMMANDS), r.value.ask)
                is ApiResult.Err -> if (r.code == 0 || r.code >= 500) kept?.let { next[id] = it } // 403 / 404: nothing to offer
            }
        }
        publish(next)
    }

    /** Keeps the lists fresh for as long as the caller runs: often while something runs, seldom otherwise. */
    suspend fun follow(): Nothing {
        while (true) {
            runCatching { refresh() }.onFailure { if (it is kotlinx.coroutines.CancellationException) throw it }
            delay(if (_state.value.values.any { pc -> pc.commands.any(RunCommands::running) }) RunCommands.RUN_POLL_MS * 2 else RunCommands.IDLE_POLL_MS)
        }
    }

    fun command(pcId: String, commandId: String): PhoneCommand? = _state.value[pcId]?.commands?.firstOrNull { it.id == commandId }

    private fun pcName(pcId: String): String? = repo.state.value.device(pcId)?.name

    private fun explain(r: ApiResult.Err, pcId: String) = RunCommands.explain(r.code, r.message, pcName(pcId))

    /**
     * Starts command [commandId] on PC [pcId]: the run, or why it didn't start. Confirmation (the hold) and the app
     * lock are the caller's. The list shows it running at once.
     */
    suspend fun start(pcId: String, commandId: String): Pair<CommandRun?, String?> {
        if (OrbitOff.off) return null to "${OrbitOff.MESSAGE}."
        val demo = if (dev.orbit.app.BuildConfig.DEBUG) repo.demo else null
        val r = demo?.commandRun(pcId, commandId)?.let { ApiResult.Ok(it, 0) }
            ?: repo.agentClient(pcId, TIMEOUT_MS)?.runCommand(commandId)
            ?: return null to "${pcName(pcId) ?: "That PC"} isn't paired or in reach."
        return when (r) {
            is ApiResult.Ok -> {
                _state.update { all ->
                    val pc = all[pcId] ?: return@update all
                    all + (pcId to pc.copy(commands = pc.commands.map { if (it.id == commandId) it.copy(running = r.value.state == RunCommands.RUNNING) else it }))
                }
                RunCommands.known = _state.value.mapValues { it.value.commands }
                r.value to null
            }
            is ApiResult.Err -> {
                if (r.code == 403 || r.code == 404) runCatching { refresh() }
                null to explain(r, pcId)
            }
        }
    }

    /** A run this phone started, with what it printed so far. */
    suspend fun run(pcId: String, runId: String): Pair<CommandRun?, String?> {
        val demo = if (dev.orbit.app.BuildConfig.DEBUG) repo.demo else null
        demo?.commandState(pcId, runId)?.let { return it to null }
        return when (val r = repo.agentClient(pcId, TIMEOUT_MS)?.commandRun(runId)) {
            null -> null to "${pcName(pcId) ?: "That PC"} isn't in reach."
            is ApiResult.Ok -> r.value to null
            is ApiResult.Err -> null to explain(r, pcId)
        }
    }

    /** Stops a run; null when it worked, else why not. */
    suspend fun stop(pcId: String, runId: String): String? {
        val demo = if (dev.orbit.app.BuildConfig.DEBUG) repo.demo else null
        if (demo?.commandStop(pcId, runId) == true) return null
        return when (val r = repo.agentClient(pcId, TIMEOUT_MS)?.stopCommandRun(runId)) {
            null -> "${pcName(pcId) ?: "That PC"} isn't in reach."
            is ApiResult.Ok -> null
            is ApiResult.Err -> if (r.code == 404) "It has ended already." else explain(r, pcId)
        }
    }

    // ---- the sheet ----

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    /** Opens [commandId]'s sheet; when this phone started its last run, that run and what it printed are shown. */
    fun show(pcId: String, commandId: String) {
        _open.value = Open(pcId, commandId)
        scope.launch {
            // opened from outside Home (the launcher), the lists may not have been asked for yet
            if (command(pcId, commandId) == null) runCatching { refresh() }
            val last = command(pcId, commandId)?.last?.takeIf { it.mine && it.id.isNotBlank() } ?: return@launch
            watch(pcId, commandId, last.id)
        }
    }

    /** Starts the command and shows its run in the sheet. The run outlives the screen that asked. */
    fun startAndShow(pcId: String, commandId: String) {
        if (_open.value?.let { it.pcId == pcId && it.commandId == commandId && (it.starting || it.run?.state == RunCommands.RUNNING) } == true) return
        scope.launch { startInSheet(pcId, commandId) }
    }

    /** Stops the run the sheet shows. */
    fun stopShown() {
        val o = _open.value ?: return
        val id = o.run?.takeIf { it.state == RunCommands.RUNNING }?.id ?: return
        scope.launch { stop(o.pcId, id)?.let { why -> sheet(o.pcId, o.commandId) { it.copy(problem = why) } } }
    }

    fun close() {
        _open.value = null
    }

    /** Changes the open sheet, if it is still [pcId]'s [commandId]. */
    private fun sheet(pcId: String, commandId: String, change: (Open) -> Open) {
        _open.update { o -> if (o != null && o.pcId == pcId && o.commandId == commandId) change(o) else o }
    }

    /** Starts the command from its sheet (or opens the sheet on it) and follows the run there until it ends. */
    private suspend fun startInSheet(pcId: String, commandId: String) {
        _open.value = Open(pcId, commandId, starting = true)
        val (run, problem) = start(pcId, commandId)
        sheet(pcId, commandId) { it.copy(run = run, starting = false, problem = problem) }
        if (run != null) watch(pcId, commandId, run.id)
    }

    /** Follows run [runId] in the sheet until it ends or the sheet is another one. */
    private suspend fun watch(pcId: String, commandId: String, runId: String) {
        var misses = 0
        while (_open.value?.let { it.pcId == pcId && it.commandId == commandId } == true) {
            val (run, problem) = run(pcId, runId)
            if (run != null) {
                misses = 0
                sheet(pcId, commandId) { it.copy(run = run, problem = null) }
                if (run.state != RunCommands.RUNNING) break
            } else if (++misses >= 3) {
                sheet(pcId, commandId) { it.copy(problem = problem) }
                break
            }
            delay(RunCommands.RUN_POLL_MS)
        }
        runCatching { refresh() }
    }

    companion object {
        private const val TIMEOUT_MS = 8000
        private const val PREFS = "orbit_pc_commands"
        private const val KEPT = "lists"
        /** The PC keeps 40 at most; a list is never drawn longer. */
        private const val MAX_COMMANDS = 40

        @Volatile private var instance: PcCommands? = null

        fun get(context: Context): PcCommands = instance ?: synchronized(this) {
            instance ?: PcCommands(OrbitRepository.get(context), prefs(context)).also { instance = it }
        }

        private fun prefs(context: Context) = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

        /** When the app starts: pinned commands (widgets, tiles, app shortcuts) have their names before any PC answers. */
        fun init(context: Context) {
            RunCommands.known = RunCommands.unpack(prefs(context).getString(KEPT, null))
        }
    }
}
