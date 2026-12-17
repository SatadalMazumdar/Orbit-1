// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.home

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import dev.orbit.launcher.ui.Gap
import dev.orbit.launcher.ui.QuietButton
import dev.orbit.launcher.ui.glass
import dev.orbit.launcher.ui.pressable
import dev.orbit.shared.DeckGlance
import dev.orbit.shared.DeckSnapshot
import dev.orbit.ui.Orbit
import dev.orbit.ui.Tabular

/** One number of the glance page: [value] over [caption]; [warn] draws it in the warning colour. */
data class GlanceTile(val value: String, val caption: String, val description: String, val warn: Boolean = false)

object GlanceNumbers {
    /** Orbit's own "At a glance" numbers, or, from an Orbit older than them, what the snapshot can tell. */
    fun of(s: DeckSnapshot): DeckGlance = s.glance ?: DeckGlance(
        online = s.devices.online, total = s.devices.total, needs = s.agentsWaiting + s.needs.size, unread = s.reportsUnread,
    )

    /** The four tiles, in Orbit's order: devices online, the lowest battery, what needs you, unread agent messages. */
    fun tiles(g: DeckGlance): List<GlanceTile> = listOf(
        GlanceTile("${g.online}/${g.total}", "online", "${g.online} of ${g.total} devices online", warn = g.total > 0 && g.online == 0),
        g.lowestLevel?.let { GlanceTile("$it%", g.lowestName.ifBlank { "Lowest battery" }, "Lowest battery: ${g.lowestName} at $it percent", warn = it <= 15) }
            ?: GlanceTile("–", "battery", "No battery to report"),
        GlanceTile("${g.needs}", "need you", if (g.needs == 1) "1 thing needs you" else "${g.needs} things need you", warn = g.needs > 0),
        GlanceTile("${g.unread}", "unread", if (g.unread == 1) "1 unread agent message" else "${g.unread} unread agent messages"),
    )
}

/**
 * The page beside home: Orbit's "At a glance" (devices online, the lowest battery, what needs you, unread messages)
 * as four tiles, what plays and who is online, all in the lower half where the thumb is. A tile opens Orbit. While
 * Orbit can't be asked, its one line says why, with its button.
 */
@Composable
fun GlancePage(link: OrbitLink, s: DeckSnapshot?, hand: Hand, onOrbit: () -> Unit, onGetOrbit: () -> Unit, modifier: Modifier = Modifier) {
    val c = Orbit.colors
    val left = ThumbLayout.onLeft(hand)
    BoxWithConstraints(modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing)) {
        val wide = maxWidth > maxHeight
        Column(
            Modifier.fillMaxSize().padding(horizontal = if (wide) 48.dp else 24.dp),
            horizontalAlignment = if (left) Alignment.Start else Alignment.End,
        ) {
            Spacer(Modifier.weight(1f))
            Text("At a glance", style = onWallpaper(MaterialTheme.typography.headlineSmall), color = c.text,
                modifier = Modifier.padding(horizontal = 4.dp).semantics { heading() })
            Gap(h = 14.dp)
            if (link != OrbitLink.Ready || s == null || !s.ok) {
                val l = Glance.line(link, s)
                Text(l.text.ifBlank { "Waiting for Orbit…" }, style = onWallpaper(MaterialTheme.typography.bodyLarge), color = c.muted,
                    textAlign = if (left) TextAlign.Start else TextAlign.End, modifier = Modifier.padding(horizontal = 4.dp))
                if (l.button != null) {
                    Gap(h = 12.dp)
                    QuietButton(l.button, if (l.tap == GlanceTap.GetOrbit) onGetOrbit else onOrbit)
                }
            } else {
                val tiles = GlanceNumbers.tiles(GlanceNumbers.of(s))
                Column(Modifier.widthIn(max = 520.dp).fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    tiles.chunked(2).forEach { row ->
                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            row.forEach { t -> Tile(t, Modifier.weight(1f), onOrbit) }
                        }
                    }
                }
                Gap(h = 16.dp)
                val playing = s.media.firstOrNull { it.playing }
                val lines = listOfNotNull(
                    playing?.let { m -> listOf(m.title, m.artist).filter { it.isNotBlank() }.joinToString(" · ").ifBlank { m.app } + if (m.device.isBlank()) "" else ", on ${m.device}" },
                    Glance.online(s),
                    s.working.takeIf { it.isNotEmpty() }?.let { "Coding mode on ${it.joinToString(", ")}" },
                )
                lines.forEach { Text(it, style = onWallpaper(MaterialTheme.typography.bodyMedium), color = c.muted, maxLines = 1, overflow = TextOverflow.Ellipsis,
                    textAlign = if (left) TextAlign.Start else TextAlign.End, modifier = Modifier.padding(horizontal = 4.dp, vertical = 2.dp)) }
            }
            Gap(h = 18.dp)
            Row(Modifier.fillMaxWidth(), horizontalArrangement = if (left) Arrangement.Start else Arrangement.End) {
                if (link.installed) QuietButton("Open Orbit", onOrbit)
            }
            Gap(h = 28.dp)
        }
    }
}

@Composable
private fun Tile(t: GlanceTile, modifier: Modifier, onTap: () -> Unit) {
    val c = Orbit.colors
    Column(
        modifier.defaultMinSize(minHeight = 96.dp).pressable(onClick = onTap).glass(RoundedCornerShape(20.dp)).padding(16.dp)
            .semantics(mergeDescendants = true) { role = Role.Button; contentDescription = t.description },
    ) {
        Text(t.value, style = MaterialTheme.typography.headlineMedium.merge(Tabular), color = if (t.warn) c.warn else c.text, maxLines = 1)
        Gap(h = 4.dp)
        Text(t.caption, style = MaterialTheme.typography.bodySmall, color = c.muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}
