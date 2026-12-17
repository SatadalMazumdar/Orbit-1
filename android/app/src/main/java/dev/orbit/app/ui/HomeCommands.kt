// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import android.content.ClipData
import android.content.ClipboardManager
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.fragment.app.FragmentActivity
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.orbit.app.R
import dev.orbit.app.data.PcCommands
import dev.orbit.app.data.SettingsData
import dev.orbit.app.lock.AppLock
import dev.orbit.shared.CommandRun
import dev.orbit.shared.Device
import dev.orbit.shared.PhoneCommand
import dev.orbit.shared.QuickAction
import dev.orbit.shared.RunCommands
import dev.orbit.shared.RunTone
import java.time.Instant

// Home's Commands section (PROTOCOL 57): the commands a person saved on their PCs and let phones run. A row says how
// the last run ended; touching it opens the command's sheet, where it is started (after a hold, unless the PC marked
// it safe for one tap), watched, stopped and its output read. The phone never has the command's text.

/** One row of the section: a command on a PC. */
internal class CommandRow(val pc: Device, val cmd: PhoneCommand)

/** Every PC's commands in the PCs' order, for PCs this phone still lists. */
internal fun commandRows(all: Map<String, PcCommands.Pc>, devices: List<Device>): List<CommandRow> =
    all.flatMap { (pcId, pc) -> devices.firstOrNull { it.id == pcId }?.let { d -> pc.commands.map { CommandRow(d, it) } }.orEmpty() }

@Composable
internal fun toneColor(tone: RunTone): Color {
    val c = Orbit.colors
    return when (tone) {
        RunTone.Running, RunTone.Ok -> c.live
        RunTone.Failed -> c.bad
        RunTone.Warn -> c.warn
        RunTone.None -> c.muted
    }
}

/** The commands as rows of one panel; [several]: more than one PC has some, so each row names its PC. */
@Composable
internal fun CommandsPanel(rows: List<CommandRow>, several: Boolean, open: (CommandRow) -> Unit) {
    val skin = LocalHomeSkin.current
    val now = Instant.now()
    Column(Modifier.fillMaxWidth().panel()) {
        rows.forEachIndexed { i, r ->
            if (i > 0) RowLine(skin.pad + 44.dp)
            CommandLine(r, several, now) { open(r) }
        }
    }
}

@Composable
private fun CommandLine(r: CommandRow, several: Boolean, now: Instant, onClick: () -> Unit) {
    val c = Orbit.colors
    val skin = LocalHomeSkin.current
    val running = RunCommands.running(r.cmd)
    val tone = if (running) RunTone.Running else RunCommands.tone(r.cmd.last?.state)
    val line = when {
        !r.pc.online -> "${r.pc.name} is offline"
        running -> r.cmd.last?.let { RunCommands.line(it, now) } ?: "Running"
        else -> RunCommands.line(r.cmd.last, now)
    }
    Row(
        Modifier.fillMaxWidth().heightIn(min = skin.rowMin).clickable(role = Role.Button, onClickLabel = "Open ${r.cmd.name}", onClick = onClick)
            .padding(horizontal = skin.pad, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(32.dp).clip(skin.inner).background(c.raised), contentAlignment = Alignment.Center) {
            if (running) CircularProgressIndicator(Modifier.size(16.dp), color = c.live, strokeWidth = 1.5.dp)
            else Glyph(RunCommands.iconRes(r.cmd.icon), if (r.pc.online) c.text else c.muted, 18.dp)
        }
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(r.cmd.name.ifBlank { "Command" }, style = MaterialTheme.typography.titleSmall, color = if (r.pc.online) c.text else c.muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (tone != RunTone.None && r.pc.online) {
                    Box(Modifier.size(6.dp).clip(CircleShape).background(toneColor(tone)))
                    Spacer(Modifier.width(6.dp))
                }
                Text(
                    if (several && r.pc.online) "$line · ${r.pc.name}" else line,
                    style = MaterialTheme.typography.bodySmall.merge(Tabular), color = if (tone == RunTone.Failed && r.pc.online) c.text else c.muted,
                    maxLines = 1, overflow = TextOverflow.Ellipsis,
                )
            }
        }
        Glyph(R.drawable.ic_chevron_right, c.muted, 16.dp)
    }
}

/** Why the command can't be started now, or null when it can. */
internal fun commandBlocked(pc: Device?, cmd: PhoneCommand?, orbitOff: Boolean): String? = when {
    orbitOff -> "${dev.orbit.shared.OrbitOff.MESSAGE}."
    pc == null -> "That PC isn't paired with this phone any more."
    !pc.online -> "${pc.name} is offline."
    cmd == null -> "This command isn't on ${pc.name} any more, or phones may no longer run it."
    else -> null
}

/** What the sheet says under the name. */
internal fun sheetStatus(open: PcCommands.Open, cmd: PhoneCommand?, pcName: String, asks: Boolean, now: Instant = Instant.now()): Pair<RunTone, String> {
    val run = open.run
    return when {
        open.starting -> RunTone.Running to if (asks) "Waiting for someone at $pcName to allow it…" else "Starting on $pcName…"
        run != null -> RunCommands.tone(run.state) to RunCommands.line(run)
        cmd != null && RunCommands.running(cmd) -> RunTone.Running to "Running on $pcName"
        else -> RunCommands.tone(cmd?.last?.state) to RunCommands.line(cmd?.last, now)
    }
}

/**
 * The command's sheet: its state, what its run printed (for runs this phone started), and Run, Stop and Copy.
 * [settings]: for the app lock, which covers starting a command like it covers the power actions.
 */
@Composable
internal fun CommandSheet(open: PcCommands.Open, devices: List<Device>, settings: SettingsData?, cmds: PcCommands) {
    val c = Orbit.colors
    val context = LocalContext.current
    val all by cmds.state.collectAsStateWithLifecycle()
    val pc = devices.firstOrNull { it.id == open.pcId }
    val list = all[open.pcId]
    val cmd = list?.commands?.firstOrNull { it.id == open.commandId }
    val run = open.run
    val running = open.starting || run?.state == RunCommands.RUNNING || (run == null && cmd != null && RunCommands.running(cmd))
    val blocked = commandBlocked(pc, cmd, dev.orbit.shared.OrbitOff.off)
    val (tone, status) = sheetStatus(open, cmd, pc?.name ?: "the PC", list?.ask == true)
    val name = cmd?.name?.ifBlank { null } ?: run?.name?.ifBlank { null } ?: "Command"
    val start = {
        val go = { cmds.startAndShow(open.pcId, open.commandId) }
        val fa = context as? FragmentActivity
        if (fa != null && AppLock.needsQuickAuth(context, settings, QuickAction.SavedCommand(open.pcId, open.commandId), emptyList())) {
            AppLock.authenticate(fa, "Run $name?", "Confirm it's you") { ok -> if (ok) go() }
        } else go()
    }
    OrbitSheet(onDismiss = cmds::close, toast = null) {
        Column(Modifier.fillMaxWidth().navigationBarsPadding().padding(start = 20.dp, end = 20.dp, bottom = 20.dp), verticalArrangement = Arrangement.spacedBy(14.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.size(44.dp).clip(RoundedCornerShape(14.dp)).background(c.raised), contentAlignment = Alignment.Center) {
                    Glyph(RunCommands.iconRes(cmd?.icon), c.text, 22.dp)
                }
                Spacer(Modifier.width(14.dp))
                Column(Modifier.weight(1f)) {
                    Text(name, style = MaterialTheme.typography.titleMedium, color = c.text, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.semantics { heading() })
                    Text("Saved on ${pc?.name ?: "a PC"}. It runs there, as its user.", style = MaterialTheme.typography.bodySmall, color = c.muted)
                }
            }
            Row(Modifier.semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite }, verticalAlignment = Alignment.CenterVertically) {
                if (running) CircularProgressIndicator(Modifier.size(14.dp), color = c.live, strokeWidth = 1.5.dp)
                else Box(Modifier.size(8.dp).clip(CircleShape).background(toneColor(tone)))
                Spacer(Modifier.width(10.dp))
                Text(status, style = MaterialTheme.typography.bodyMedium.merge(Tabular), color = if (tone == RunTone.Failed) c.bad else c.text)
            }
            (open.problem ?: blocked)?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = c.warn) }
            if (run != null) Output(run)
            else if (cmd?.last != null && !cmd.last!!.mine) {
                Text("Another device started that run. What it printed is shown only where it was started.", style = MaterialTheme.typography.bodySmall, color = c.muted)
            }
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                if (run != null && run.output.isNotEmpty()) GhostButton("Copy", {
                    context.getSystemService(ClipboardManager::class.java)?.let { cm -> runCatching { cm.setPrimaryClip(ClipData.newPlainText(name, run.output)) } }
                }, icon = R.drawable.ic_copy)
                Spacer(Modifier.weight(1f))
                when {
                    open.starting -> Unit
                    run?.state == RunCommands.RUNNING -> GhostButton("Stop", cmds::stopShown, icon = R.drawable.ic_close, danger = true)
                    running -> Unit // another device's run: it ends by itself or is stopped there
                    blocked != null -> Unit
                    cmd?.oneTap == true -> PrimaryButton(if (run != null || cmd.last != null) "Run again" else "Run", start, icon = R.drawable.ic_play)
                    else -> HoldToRun(if (run != null || cmd?.last != null) "Hold to run again" else "Hold to run", start)
                }
            }
        }
    }
}

/** The run's output: monospace, selectable, scrolling both ways, following the end while it runs. */
@Composable
private fun Output(run: CommandRun) {
    val c = Orbit.colors
    val down = rememberScrollState()
    val across = rememberScrollState()
    LaunchedEffect(run.output.length) { if (run.state == RunCommands.RUNNING) down.scrollTo(down.maxValue) }
    val text = run.output.trimEnd('\n')
    Box(Modifier.fillMaxWidth().heightIn(min = 56.dp, max = 300.dp).clip(RoundedCornerShape(14.dp)).background(c.bg).verticalScroll(down)) {
        when {
            run.error != null -> Text(run.error!!, Modifier.padding(14.dp), style = MaterialTheme.typography.bodySmall, color = c.bad)
            text.isEmpty() -> Text(
                if (run.state == RunCommands.RUNNING) "Nothing printed yet." else "It printed nothing.",
                Modifier.padding(14.dp), style = MaterialTheme.typography.bodySmall, color = c.muted,
            )
            else -> SelectionContainer {
                Text(
                    text, Modifier.horizontalScroll(across).padding(14.dp),
                    style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace, fontSize = 12.sp, lineHeight = 17.sp), color = c.text, softWrap = false,
                )
            }
        }
    }
}

/** The start button of a command not marked safe for one tap: it fills while held, and says so when let go early. */
@Composable
private fun HoldToRun(label: String, onConfirm: () -> Unit) {
    val c = Orbit.colors
    HoldSurface("run", onConfirm, Modifier.heightIn(min = 48.dp).clip(PillShape).background(c.accent), shape = PillShape) { hint ->
        Row(Modifier.align(Alignment.Center).padding(horizontal = 20.dp), verticalAlignment = Alignment.CenterVertically) {
            Glyph(R.drawable.ic_play, c.accentText, 16.dp)
            Spacer(Modifier.width(8.dp))
            Text(if (hint) "Keep holding" else label, style = MaterialTheme.typography.labelLarge, color = c.accentText, modifier = Modifier.semantics { contentDescription = label })
        }
    }
}
