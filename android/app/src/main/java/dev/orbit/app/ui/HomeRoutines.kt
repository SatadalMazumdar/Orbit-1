// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import dev.orbit.app.R
import dev.orbit.shared.Device
import dev.orbit.shared.PcRun
import dev.orbit.shared.RoutineRuns
import java.time.Instant

// Home's Routines block (RoutineLog): this phone's home / away line, the runs of the last day across the PCs, newest
// first, and the routine coming up next. A run opens its routine in that PC's Home screen when it can be edited there.

/** What the Routines block shows; [recent] already cut to the last day ([RoutineRuns.recent]). */
internal class RoutinesView(val presence: String?, val recent: List<PcRun>, val next: Device?)

/** [open]: what tapping a run does (null: nothing, its routine can't be opened on this phone). */
@Composable
internal fun RoutinesPanel(v: RoutinesView, open: (PcRun) -> (() -> Unit)?) {
    val c = Orbit.colors
    val skin = LocalHomeSkin.current
    // Relative times move on while Home stays open; a minute is fine enough for "4 min ago".
    val now by produceState(Instant.now()) {
        while (true) {
            kotlinx.coroutines.delay(30_000)
            value = Instant.now()
        }
    }
    Column(Modifier.fillMaxWidth().panel()) {
        var rows = 0
        fun line(): Boolean = (rows++ > 0)
        v.presence?.let { p ->
            line()
            Row(
                Modifier.fillMaxWidth().heightIn(min = 48.dp).padding(horizontal = skin.pad, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Glyph(R.drawable.ic_map_pin, c.muted, 18.dp)
                Spacer(Modifier.width(14.dp))
                Text(p, style = MaterialTheme.typography.titleSmall.merge(Tabular), color = c.text, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        if (v.recent.isEmpty()) {
            if (line()) RowLine(skin.pad + 32.dp)
            Text(
                "No routine ran in the last day", style = MaterialTheme.typography.bodySmall, color = c.muted,
                modifier = Modifier.padding(horizontal = skin.pad, vertical = 12.dp),
            )
        }
        v.recent.forEach { r ->
            if (line()) RowLine(skin.pad + 32.dp)
            RunRow(r, now, open(r))
        }
        v.next?.let { d ->
            if (line()) RowLine(skin.pad + 32.dp)
            Row(
                Modifier.fillMaxWidth().heightIn(min = 48.dp).padding(horizontal = skin.pad, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Glyph(R.drawable.ic_sparkles, c.live, 18.dp)
                Spacer(Modifier.width(14.dp))
                Column(Modifier.weight(1f)) {
                    Text("Coming up", style = MaterialTheme.typography.bodySmall, color = c.muted)
                    UpcomingLine(d)
                }
            }
        }
    }
}

@Composable
private fun RunRow(p: PcRun, now: Instant, open: (() -> Unit)?) {
    val c = Orbit.colors
    val skin = LocalHomeSkin.current
    val r = p.run
    val failure = RoutineRuns.failure(r)
    val click = open?.let { Modifier.clickable(role = Role.Button, onClickLabel = "Open routine", onClick = it) } ?: Modifier
    Row(
        Modifier.fillMaxWidth().heightIn(min = if (skin.compact) 48.dp else 56.dp).then(click).padding(horizontal = skin.pad, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(18.dp), contentAlignment = Alignment.Center) {
            Glyph(if (failure != null) R.drawable.ic_alert else R.drawable.ic_bolt, if (failure != null) c.bad else c.muted, 18.dp)
        }
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f)) {
            Text(RoutineRuns.title(r), style = MaterialTheme.typography.titleSmall, color = c.text, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(
                RoutineRuns.line(r, now), style = MaterialTheme.typography.bodySmall.merge(Tabular), color = c.muted,
                maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
            failure?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = c.bad, maxLines = 2, overflow = TextOverflow.Ellipsis) }
        }
        if (open != null) Glyph(R.drawable.ic_chevron_right, c.faint, 16.dp)
    }
}
