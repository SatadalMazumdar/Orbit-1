// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.ripple
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import dev.orbit.app.R
import dev.orbit.app.notes.NotesVault
import dev.orbit.shared.AgentItem
import dev.orbit.shared.AgentMsgs
import dev.orbit.shared.Device
import dev.orbit.shared.Format
import dev.orbit.shared.Kinds
import dev.orbit.shared.VaultLocalNote
import java.time.Instant

// The pieces every Home section is made of, drawn the way the current look says (HomeSkin): the section's title row,
// its panel (filled, outlined or flat with hairlines), and the sections that live only here: "At a glance", the
// compact PC row, Agents and Notes.

/** How the current look draws (HomeLook): shapes, density, surface. Read with [LocalHomeSkin]. */
@Immutable
internal class HomeSkin(val look: HomeLook) {
    val surface: HomeSurface = look.surface
    val compact: Boolean = look.compact
    val board: Boolean = look.board
    /** A section's panel. */
    val shape: Shape = RoundedCornerShape(look.radius.dp)
    /** Tiles and buttons inside a section: 4 dp tighter than the panel, so nested corners stay concentric. */
    val inner: Shape = RoundedCornerShape((look.radius - 4).coerceAtLeast(6).dp)
    /** Space between two sections. Focus leaves the most air, Console the least. */
    val gap: Dp = when {
        compact -> 16.dp
        look == HomeLook.Focus -> 32.dp
        else -> 24.dp
    }
    val rowMin: Dp = if (compact) 52.dp else 64.dp
    val ring: Dp = if (compact) 36.dp else 44.dp
    /** Padding inside a panel. */
    val pad: Dp = if (compact) 12.dp else 16.dp
}

internal val LocalHomeSkin = staticCompositionLocalOf { HomeSkin(HomeLook.Overview) }

/** The current look's panel: a filled surface, a 1 dp outline, or (flat) hairlines above and below. */
@Composable
internal fun Modifier.panel(shape: Shape = LocalHomeSkin.current.shape): Modifier {
    val c = Orbit.colors
    return when (LocalHomeSkin.current.surface) {
        HomeSurface.Filled -> this.clip(shape).background(c.surface)
        HomeSurface.Outlined -> this.clip(shape).border(1.dp, c.line, shape)
        HomeSurface.Flat -> this.drawBehind {
            val w = 1.dp.toPx()
            drawRect(c.line, Offset.Zero, androidx.compose.ui.geometry.Size(size.width, w))
            drawRect(c.line, Offset(0f, size.height - w), androidx.compose.ui.geometry.Size(size.width, w))
        }
    }
}

/** A tile inside a section (glance numbers, shortcut tiles, device cards): flat looks outline it instead. */
@Composable
internal fun Modifier.tile(): Modifier {
    val skin = LocalHomeSkin.current
    val c = Orbit.colors
    return when (skin.surface) {
        HomeSurface.Filled -> this.clip(skin.inner).background(c.surface)
        else -> this.clip(skin.inner).border(1.dp, c.line, skin.inner)
    }
}

/** The hairline between two rows of a panel, from [inset] to the edge. */
@Composable
internal fun RowLine(inset: Dp = 0.dp) =
    Box(Modifier.fillMaxWidth().padding(start = inset).height(1.dp).background(Orbit.colors.line))

/**
 * A section: its title row (a heading for TalkBack; [meta] a number or a word after it; [action] a way to where it
 * leads) over [content], with the page's 16 dp side margin.
 */
@Composable
internal fun HomeSection(
    title: String?, modifier: Modifier = Modifier, meta: String? = null, action: String? = null, onAction: (() -> Unit)? = null,
    edgeToEdge: Boolean = false, content: @Composable () -> Unit,
) {
    Column(modifier.fillMaxWidth()) {
        if (title != null) SectionTitle(title, meta, action, onAction, Modifier.padding(horizontal = 16.dp))
        Box(if (edgeToEdge) Modifier.fillMaxWidth() else Modifier.fillMaxWidth().padding(horizontal = 16.dp)) { content() }
    }
}

@Composable
internal fun SectionTitle(title: String, meta: String?, action: String?, onAction: (() -> Unit)?, modifier: Modifier = Modifier) {
    val c = Orbit.colors
    val skin = LocalHomeSkin.current
    Row(modifier.fillMaxWidth().heightIn(min = if (skin.compact) 40.dp else 44.dp).padding(start = 4.dp), verticalAlignment = Alignment.CenterVertically) {
        Row(Modifier.weight(1f).semantics(mergeDescendants = true) { heading() }, verticalAlignment = Alignment.CenterVertically) {
            Text(
                title, style = if (skin.compact) MaterialTheme.typography.labelLarge else MaterialTheme.typography.titleSmall,
                color = if (skin.compact) c.muted else c.text, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false),
            )
            if (meta != null) {
                Spacer(Modifier.width(8.dp))
                Text(meta, style = MaterialTheme.typography.labelMedium.merge(Tabular), color = c.muted, maxLines = 1)
            }
        }
        if (action != null && onAction != null) {
            val interaction = remember { MutableInteractionSource() }
            Row(
                Modifier.heightIn(min = 44.dp).clip(PillShape).clickable(interaction, ripple(), role = Role.Button, onClick = onAction)
                    .padding(start = 10.dp, end = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(action, style = MaterialTheme.typography.labelMedium, color = c.muted)
                Glyph(R.drawable.ic_chevron_right, c.faint, 16.dp)
            }
        }
    }
}

// ---- At a glance ----

/** One number of "At a glance": [value] over [caption], an optional ring or glyph, tap goes to what it counts. */
private class GlanceCell(
    val value: String, val caption: String, val description: String, val color: Color, val onClick: (() -> Unit)?,
    val ring: RingModel? = null, val glyph: Int? = null, val glyphTint: Color = Color.Unspecified,
)

@Composable
private fun glanceCells(g: HomeGlance.Glance, loading: Boolean, toDevices: () -> Unit, toNeeds: () -> Unit, open: (Device) -> Unit, agents: () -> Unit): List<GlanceCell> {
    val c = Orbit.colors
    val dash = "–"
    val online = if (loading || g.count == 0) dash else "${g.online} of ${g.count}"
    val onlineRing = RingModel(
        if (g.count == 0) 1f else (g.online.toFloat() / g.count).coerceAtLeast(0.02f), thin = g.count == 0,
        tone = if (g.online > 0) RingTone.Live else RingTone.Offline, online = g.online > 0, charging = false,
    )
    val low = g.lowest
    val level = g.lowestLevel
    return listOf(
        GlanceCell(
            online, "Online", if (g.count == 0) "No devices online yet" else "${g.online} of ${g.count} devices online",
            c.text, toDevices.takeIf { g.count > 0 }, ring = onlineRing,
        ),
        GlanceCell(
            if (level == null) dash else "$level%", low?.name ?: "Lowest battery",
            if (low == null || level == null) "No battery to show" else "Lowest battery: ${low.name}, $level percent",
            if (low == null) c.text else batteryColor(low.battery).takeIf { it != c.text } ?: c.text,
            low?.let { { open(it) } }, ring = low?.let { ringModel(it) },
        ),
        GlanceCell(
            g.needs.toString(), "Needs you",
            if (g.needs == 0) "Nothing needs you" else if (g.needs == 1) "1 thing needs you" else "${g.needs} things need you",
            if (g.needs > 0) c.warn else c.text, toNeeds.takeIf { g.needs > 0 }, glyph = R.drawable.ic_alert, glyphTint = if (g.needs > 0) c.warn else c.faint,
        ),
        GlanceCell(
            g.unread.toString(), "Unread", if (g.unread == 1) "1 unread agent message" else "${g.unread} unread agent messages",
            c.text, agents, glyph = R.drawable.ic_sparkles, glyphTint = if (g.unread > 0) c.live else c.faint,
        ),
    )
}

/** "At a glance" as tiles: 2 × 2 with a ring or glyph each, or four small tiles across on a board look. */
@Composable
internal fun GlanceTiles(g: HomeGlance.Glance, loading: Boolean, toDevices: () -> Unit, toNeeds: () -> Unit, open: (Device) -> Unit, agents: () -> Unit) {
    val skin = LocalHomeSkin.current
    val cells = glanceCells(g, loading, toDevices, toNeeds, open, agents)
    val across = if (skin.board && LocalDensity.current.fontScale <= 1.3f) 4 else 2
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        cells.chunked(across).forEach { row ->
            Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                row.forEach { cell -> GlanceTile(cell, small = across == 4, Modifier.weight(1f).fillMaxHeight()) }
            }
        }
    }
}

@Composable
private fun GlanceTile(cell: GlanceCell, small: Boolean, modifier: Modifier) {
    val c = Orbit.colors
    val interaction = remember { MutableInteractionSource() }
    Row(
        modifier.pressScale(interaction).tile()
            .then(if (cell.onClick != null) Modifier.clickable(interaction, ripple(), role = Role.Button, onClick = cell.onClick) else Modifier)
            .semantics(mergeDescendants = true) { contentDescription = cell.description }
            .padding(horizontal = if (small) 10.dp else 14.dp, vertical = if (small) 10.dp else 14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(
                cell.value, style = (if (small) MaterialTheme.typography.titleMedium else MaterialTheme.typography.headlineSmall).merge(Tabular),
                color = cell.color, maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
            Text(cell.caption, style = MaterialTheme.typography.bodySmall, color = c.muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        if (!small) {
            Spacer(Modifier.width(8.dp))
            when {
                cell.ring != null -> OrbitRing(cell.ring, null, 28.dp, ambient = false)
                cell.glyph != null -> Glyph(cell.glyph, cell.glyphTint, 20.dp)
            }
        }
    }
}

/** "At a glance" as one row: four values with their keys, split by hairlines (two rows of two with big fonts). */
@Composable
internal fun GlanceRow(g: HomeGlance.Glance, loading: Boolean, toDevices: () -> Unit, toNeeds: () -> Unit, open: (Device) -> Unit, agents: () -> Unit) {
    val c = Orbit.colors
    val cells = glanceCells(g, loading, toDevices, toNeeds, open, agents)
    val across = if (LocalDensity.current.fontScale > 1.3f) 2 else 4
    Column(Modifier.fillMaxWidth().panel()) {
        cells.chunked(across).forEachIndexed { r, row ->
            if (r > 0) RowLine()
            Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min)) {
                row.forEachIndexed { i, cell ->
                    if (i > 0) Box(Modifier.width(1.dp).fillMaxHeight().padding(vertical = 10.dp).background(c.line))
                    val interaction = remember { MutableInteractionSource() }
                    Column(
                        Modifier.weight(1f).fillMaxHeight()
                            .then(if (cell.onClick != null) Modifier.clickable(interaction, ripple(), role = Role.Button, onClick = cell.onClick) else Modifier)
                            .semantics(mergeDescendants = true) { contentDescription = cell.description }
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                    ) {
                        Text(cell.caption, style = MaterialTheme.typography.labelSmall, color = c.muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Spacer(Modifier.height(2.dp))
                        Text(cell.value, style = MaterialTheme.typography.titleMedium.merge(Tabular), color = cell.color, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                }
            }
        }
    }
}

// ---- Main PC, compact ----

/** The main PC on one row: ring, name and line, its actions as icons (offline: Wake and Retry). Tap opens it. */
@Composable
internal fun PcRow(d: Device, meta: String, data: HomeData, cb: HomeCallbacks) {
    val c = Orbit.colors
    val skin = LocalHomeSkin.current
    val haptics = rememberHaptics()
    val interaction = remember { MutableInteractionSource() }
    val actions = HomeGlance.heroActions(d).filter { it != HomeGlance.CLIPBOARD }.take(3)
    val pending = d.pending?.takeIf { d.online && it.action.isNotBlank() }
    Row(
        Modifier.fillMaxWidth().panel().heightIn(min = skin.rowMin)
            .clickable(interaction, ripple(), role = Role.Button, onClickLabel = "Open ${d.name}") { cb.tiles.open(d) }
            .semantics { contentDescription = HomeGlance.deviceDescription(d) }
            .padding(start = skin.pad, end = 4.dp, top = 8.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        DeviceRing(ringModel(d), Kinds.icon(d.kind), skin.ring, 0, Modifier.shared("ring-${d.id}"), data.signals[d.id])
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(
                d.name, style = MaterialTheme.typography.titleSmall, color = if (d.online) c.text else c.muted, maxLines = 1,
                overflow = TextOverflow.Ellipsis, modifier = Modifier.shared("name-${d.id}"),
            )
            Text(
                pending?.let { p -> dev.orbit.shared.Actions.pendingVerb(p.action) + (p.atInstant?.let { " " + Format.clock(it) } ?: "") } ?: meta,
                style = MaterialTheme.typography.bodySmall.merge(Tabular), color = if (pending != null) c.warn else c.muted,
                maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
            UpcomingLine(d)
        }
        actions.forEach { a ->
            val label = DeviceUi.label(d, a)
            IconBtn(DeviceUi.icon(d, a), "$label ${d.name}", { haptics.press(); cb.tiles.run(d, a) }, tint = c.text)
        }
        if (!d.online) {
            if (data.retrying) Box(Modifier.size(48.dp), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(Modifier.size(18.dp), color = c.muted, strokeWidth = 2.dp)
            } else IconBtn(R.drawable.ic_refresh, "Check again whether ${d.name} is online", cb.refresh, tint = c.text)
        }
    }
}

// ---- Agents ----

/** The newest agent messages (two at most), each opening itself; the title row opens the inbox. */
@Composable
internal fun AgentsPanel(items: List<AgentItem>, openOne: (String) -> Unit) {
    val skin = LocalHomeSkin.current
    val now = Instant.now()
    Column(Modifier.fillMaxWidth().panel()) {
        items.take(2).forEachIndexed { i, item ->
            if (i > 0) RowLine(skin.pad + 32.dp)
            AgentLine(item, now) { openOne(item.key) }
        }
    }
}

@Composable
private fun AgentLine(item: AgentItem, now: Instant, onClick: () -> Unit) {
    val c = Orbit.colors
    val skin = LocalHomeSkin.current
    val m = item.msg
    val open = AgentMsgs.isOpen(m, now)
    Row(
        Modifier.fillMaxWidth().heightIn(min = skin.rowMin).clickable(role = Role.Button, onClickLabel = "Open message", onClick = onClick)
            .padding(horizontal = skin.pad, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(20.dp), contentAlignment = Alignment.Center) {
            Glyph(if (open) R.drawable.ic_help else R.drawable.ic_sparkles, if (open) c.warn else if (!m.read) c.live else c.muted, 18.dp)
        }
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(
                m.title.ifBlank { m.body.lineSequence().firstOrNull().orEmpty() }.ifBlank { AgentMsgs.kindLabel(m) },
                style = MaterialTheme.typography.titleSmall, color = c.text, maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
            Text(
                listOfNotNull(AgentMsgs.kindLabel(m), item.pcName.takeIf { it.isNotBlank() }, m.createdAt?.let { Format.relativeTime(it, now) })
                    .joinToString(" · "),
                style = MaterialTheme.typography.bodySmall.merge(Tabular), color = c.muted, maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
        }
        if (!m.read) {
            Spacer(Modifier.width(8.dp))
            Box(Modifier.size(8.dp).clip(CircleShape).background(c.live).semantics { contentDescription = "Unread" })
        }
    }
}

// ---- Notes ----

/** The three notes changed last (when this phone holds them already); each opens itself. */
@Composable
internal fun NotesPanel(recent: List<VaultLocalNote>, openNote: (String) -> Unit, openNotes: () -> Unit) {
    val c = Orbit.colors
    val skin = LocalHomeSkin.current
    val now = Instant.now()
    Column(Modifier.fillMaxWidth().panel()) {
        if (recent.isEmpty()) {
            Row(
                Modifier.fillMaxWidth().heightIn(min = skin.rowMin).clickable(role = Role.Button, onClick = openNotes).padding(horizontal = skin.pad),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Glyph(R.drawable.ic_notes, c.muted, 18.dp)
                Spacer(Modifier.width(14.dp))
                Text("Open Notes", style = MaterialTheme.typography.titleSmall, color = c.text, modifier = Modifier.weight(1f))
                Glyph(R.drawable.ic_chevron_right, c.faint, 16.dp)
            }
        }
        recent.forEachIndexed { i, n ->
            if (i > 0) RowLine(skin.pad + 32.dp)
            Row(
                Modifier.fillMaxWidth().heightIn(min = if (skin.compact) 48.dp else 56.dp)
                    .clickable(role = Role.Button, onClickLabel = "Open note") { openNote(n.path) }.padding(horizontal = skin.pad, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Glyph(R.drawable.ic_file, c.muted, 18.dp)
                Spacer(Modifier.width(14.dp))
                Column(Modifier.weight(1f)) {
                    Text(n.label, style = MaterialTheme.typography.titleSmall, color = c.text, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Text(
                        listOfNotNull(n.parent.takeIf { it.isNotBlank() }, n.mtime.takeIf { it > 0 }?.let { Format.relativeTime(Instant.ofEpochMilli(it), now) })
                            .joinToString(" · "),
                        style = MaterialTheme.typography.bodySmall.merge(Tabular), color = c.muted, maxLines = 1, overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }
    }
}

/**
 * Meetings (MEET): one row with Notes that opens the meetings a PC recorded; under it the last one's title (from the
 * copy this phone holds: nothing is fetched for Home). Only while Home offers Meetings (Meetings.offered).
 */
@Composable
internal fun MeetingsPanel(last: String?, open: () -> Unit) {
    val c = Orbit.colors
    val skin = LocalHomeSkin.current
    Row(
        Modifier.fillMaxWidth().panel().heightIn(min = skin.rowMin).clickable(role = Role.Button, onClickLabel = "Open Meetings", onClick = open)
            .padding(horizontal = skin.pad, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Glyph(R.drawable.ic_meetings, c.muted, 18.dp)
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f)) {
            Text("Meetings", style = MaterialTheme.typography.titleSmall, color = c.text)
            Text(
                last?.let { "Last: $it" } ?: "Your meetings’ notes, from your PCs", style = MaterialTheme.typography.bodySmall, color = c.muted,
                maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
        }
        Glyph(R.drawable.ic_chevron_right, c.faint, 16.dp)
    }
}

/** The notes changed last that this phone already holds (nothing is fetched for Home); [gone]: expired checklists, never shown. */
internal fun recentNotes(state: NotesVault.State, n: Int = 3, gone: Set<String> = emptySet()): List<VaultLocalNote> =
    if (!state.loaded) emptyList() else state.notes.values.filter { it.path !in gone }.sortedByDescending { it.mtime }.take(n)

// ---- Half tiles (board looks: Agents and Notes side by side) ----

/** A half-width tile: glyph, title, one line, a count; tap goes there. */
@Composable
internal fun HalfTile(icon: Int, title: String, line: String, count: String?, tint: Color, onClick: () -> Unit, modifier: Modifier) {
    val c = Orbit.colors
    val interaction = remember { MutableInteractionSource() }
    Column(
        modifier.pressScale(interaction).tile().clickable(interaction, ripple(), role = Role.Button, onClickLabel = "Open $title", onClick = onClick)
            .semantics(mergeDescendants = true) {}
            .padding(14.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Glyph(icon, tint, 20.dp)
            Spacer(Modifier.weight(1f))
            if (count != null) Text(count, style = MaterialTheme.typography.titleMedium.merge(Tabular), color = c.text)
        }
        Spacer(Modifier.height(16.dp))
        Text(title, style = MaterialTheme.typography.titleSmall, color = c.text, maxLines = 1, modifier = Modifier.semantics { heading() })
        Text(line, style = MaterialTheme.typography.bodySmall, color = c.muted, maxLines = 2, overflow = TextOverflow.Ellipsis)
    }
}

/** What the Agents half tile says under its title. */
internal fun agentsLine(items: List<AgentItem>, unread: Int): String = when {
    items.isEmpty() -> "No messages"
    unread == 1 -> "1 unread"
    unread > 1 -> "$unread unread"
    else -> items.first().msg.let { m -> m.title.ifBlank { AgentMsgs.kindLabel(m) } }
}

/** Static placeholder rows while the first sync runs (no shimmer loop). */
@Composable
internal fun SkeletonRows(n: Int) {
    val c = Orbit.colors
    val skin = LocalHomeSkin.current
    Column(Modifier.fillMaxWidth().panel()) {
        repeat(n) { i ->
            if (i > 0) RowLine(skin.pad + skin.ring + 12.dp)
            Row(Modifier.fillMaxWidth().heightIn(min = skin.rowMin).padding(horizontal = skin.pad), verticalAlignment = Alignment.CenterVertically) {
                OrbitRing(RingModel(1f, thin = true, tone = RingTone.Offline, online = false, charging = false), null, skin.ring)
                Spacer(Modifier.width(12.dp))
                Column {
                    Box(Modifier.width(96.dp).height(12.dp).clip(PillShape).background(c.raised))
                    Spacer(Modifier.height(6.dp))
                    Box(Modifier.width(64.dp).height(10.dp).clip(PillShape).background(c.raised))
                }
            }
        }
    }
}

/** A thin battery bar ([level] 0–100) in [color] on the line colour. */
@Composable
internal fun BatteryBar(level: Int, color: Color, modifier: Modifier) {
    val c = Orbit.colors
    Box(modifier.height(4.dp).clip(PillShape).background(c.line)) {
        Box(Modifier.fillMaxHeight().fillMaxWidth((level.coerceIn(0, 100) / 100f).coerceAtLeast(0.03f)).clip(PillShape).background(color))
    }
}
