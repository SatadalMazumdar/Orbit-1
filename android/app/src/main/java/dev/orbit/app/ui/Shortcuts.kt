// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.ripple
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import dev.orbit.app.R
import dev.orbit.app.data.OrbitState
import dev.orbit.app.timers.PhoneFocus
import dev.orbit.shared.Quick
import dev.orbit.shared.QuickAction
import dev.orbit.shared.QuickInfo
import dev.orbit.shared.Scene

/** One Shortcut chip: a pinned action / scene, or an unpinned scene (REDESIGN 3: Quick + Scenes merged). */
private class ShortcutItem(val key: String, val pin: QuickAction?, val scene: Scene?, val info: QuickInfo?)

class ShortcutCallbacks(
    val runQuick: (QuickAction) -> Unit,
    val runScene: (Scene) -> Unit,
    val remove: (QuickAction) -> Unit,
    val move: (QuickAction, Int) -> Unit,
    val add: () -> Unit,
    val toggleFocus: (Boolean) -> Unit,
)

/** How Home draws the shortcuts: [Chip] a scrolling row of pills, [Tile] a grid of tiles, [Row] a list. */
internal enum class ShortcutForm { Chip, Tile, Row }

/** Pins first, then scenes that aren't pinned (Focus leads, "+" ends). */
private fun shortcutItems(pins: List<QuickAction>, state: OrbitState): List<ShortcutItem> {
    val pinnedScenes = pins.filterIsInstance<QuickAction.RunScene>().map { it.sceneId }.toSet()
    return pins.map { q -> ShortcutItem("pin:" + q.id, q, null, Quick.describe(q, state.devices, state.scenes)) } +
        state.scenes.filter { it.id !in pinnedScenes }.map { s -> ShortcutItem("scene:" + s.id, null, s, null) }
}

/** Horizontal Shortcuts row: pins first, then scenes that aren't pinned, then "+". Long-press a pin: remove / move. */
@Composable
fun ShortcutsRow(pins: List<QuickAction>, state: OrbitState, busy: Set<String>, feedback: Map<String, Feedback>, cb: ShortcutCallbacks) {
    val items = shortcutItems(pins, state)
    LazyRow(
        Modifier.fillMaxWidth(), contentPadding = PaddingValues(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        if (dev.orbit.shared.Features.isOn(dev.orbit.shared.Features.FOCUS)) item(key = "focus") { FocusCell(ShortcutForm.Chip, busy, feedback, cb, Modifier) }
        items(items, key = { it.key }) { item -> ItemCell(ShortcutForm.Chip, item, busy, feedback, cb, Modifier) }
        item(key = "add") {
            val interaction = remember { MutableInteractionSource() }
            Box(
                Modifier.size(48.dp).pressScale(interaction).clip(PillShape).background(Orbit.colors.raised)
                    .clickable(interaction, null, role = Role.Button, onClickLabel = "Add a shortcut", onClick = cb.add),
                contentAlignment = Alignment.Center,
            ) { Glyph(R.drawable.ic_plus, Orbit.colors.text, 20.dp, description = "Add a shortcut") }
        }
    }
}

/**
 * The same shortcuts as a grid of tiles ([cols] across, icon over the name) or a list (one row each, with what it
 * does), drawn the way Home's look says (LocalHomeSkin). Same taps, holds and long-press menus as the chips.
 */
@Composable
internal fun ShortcutsBlock(
    form: ShortcutForm, cols: Int, pins: List<QuickAction>, state: OrbitState, busy: Set<String>, feedback: Map<String, Feedback>,
    cb: ShortcutCallbacks,
) {
    val items = shortcutItems(pins, state)
    val c = Orbit.colors
    val skin = LocalHomeSkin.current
    when (form) {
        ShortcutForm.Row -> Column(Modifier.panel()) {
            val focus = dev.orbit.shared.Features.isOn(dev.orbit.shared.Features.FOCUS) // Features: Focus and timers off leaves no Focus cell
            if (focus) FocusCell(form, busy, feedback, cb, Modifier.fillMaxWidth())
            items.forEachIndexed { i, item ->
                if (focus || i > 0) Box(Modifier.fillMaxWidth().padding(start = 50.dp).height(1.dp).background(c.line))
                ItemCell(form, item, busy, feedback, cb, Modifier.fillMaxWidth())
            }
            Box(Modifier.fillMaxWidth().padding(start = 50.dp).height(1.dp).background(c.line))
            Row(
                Modifier.fillMaxWidth().heightIn(min = 52.dp).clickable(role = Role.Button, onClick = cb.add).padding(horizontal = 16.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Glyph(R.drawable.ic_plus, c.muted, 18.dp)
                Spacer(Modifier.width(16.dp))
                Text("Add a shortcut", style = MaterialTheme.typography.labelLarge, color = c.muted)
            }
        }
        else -> {
            // Focus, the shortcuts, then "+" as the last tile.
            val cells: List<ShortcutItem?> = (if (dev.orbit.shared.Features.isOn(dev.orbit.shared.Features.FOCUS)) listOf(null) else emptyList()) + items + listOf(ADD)
            // One height for every tile (two lines of name at this font size), or square on a board.
            val tall = (52 + 34 * LocalDensity.current.fontScale).dp
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                cells.chunked(cols).forEach { row ->
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        row.forEach { item ->
                            val m = Modifier.weight(1f).then(if (skin.board) Modifier.aspectRatio(1f).heightIn(min = tall) else Modifier.height(tall))
                                .tile()
                            when {
                                item == null -> FocusCell(form, busy, feedback, cb, m)
                                item === ADD -> {
                                    val interaction = remember { MutableInteractionSource() }
                                    Column(
                                        m.pressScale(interaction).clickable(interaction, ripple(), role = Role.Button, onClickLabel = "Add a shortcut", onClick = cb.add)
                                            .padding(12.dp),
                                        verticalArrangement = Arrangement.Center, horizontalAlignment = Alignment.CenterHorizontally,
                                    ) {
                                        Glyph(R.drawable.ic_plus, c.muted, 20.dp, description = "Add a shortcut")
                                    }
                                }
                                else -> ItemCell(form, item, busy, feedback, cb, m)
                            }
                        }
                        repeat(cols - row.size) { Spacer(Modifier.weight(1f)) }
                    }
                }
            }
        }
    }
}

/** The "+" tile's place in the grid. */
private val ADD = ShortcutItem("add", null, null, null)

@Composable
private fun FocusCell(form: ShortcutForm, busy: Set<String>, feedback: Map<String, Feedback>, cb: ShortcutCallbacks, modifier: Modifier) {
    // PROTOCOL 25.3: focus on every device (DND, media paused), from any PC
    val focusOn by PhoneFocus.on(LocalContext.current).collectAsState()
    val on = focusOn == true
    Chip(form, if (on) "End focus" else "Focus", if (on) "On for every device" else "Silence every device", R.drawable.ic_sleep,
        MainViewModel.FOCUS_KEY in busy, feedback[MainViewModel.FOCUS_KEY], hold = false, danger = false, dimmed = false,
        onClick = { cb.toggleFocus(!on) }, onLongClick = null, a11y = emptyList(), modifier = modifier)
}

@Composable
private fun ItemCell(form: ShortcutForm, item: ShortcutItem, busy: Set<String>, feedback: Map<String, Feedback>, cb: ShortcutCallbacks, modifier: Modifier) {
    val pin = item.pin
    if (pin != null) {
        val key = MainViewModel.quickKey(pin)
        PinChip(form, item.info!!, key in busy, feedback[key], pin, cb, modifier)
    } else {
        val s = item.scene!!
        val key = MainViewModel.sceneKey(s.id)
        Chip(form, s.label, if (s.steps.size == 1) "Scene · 1 step" else "Scene · ${s.steps.size} steps", R.drawable.ic_play, key in busy,
            feedback[key], hold = s.destructive, danger = s.destructive, dimmed = false, onClick = { cb.runScene(s) }, onLongClick = null,
            a11y = emptyList(), modifier = modifier)
    }
}

@Composable
private fun PinChip(form: ShortcutForm, info: QuickInfo, busy: Boolean, fb: Feedback?, q: QuickAction, cb: ShortcutCallbacks, modifier: Modifier) {
    var menu by remember { mutableStateOf(false) }
    val back = if (form == ShortcutForm.Chip) "left" else "back"
    val forward = if (form == ShortcutForm.Chip) "right" else "forward"
    Box(modifier) {
        Chip(
            form, info.title, info.subtitle, info.iconRes, busy, fb, hold = info.hold, danger = info.destructive, dimmed = !info.available,
            onClick = { cb.runQuick(q) }, onLongClick = { menu = true },
            a11y = listOf("Remove from Shortcuts" to { cb.remove(q) }, "Move $back" to { cb.move(q, -1) }, "Move $forward" to { cb.move(q, 1) }),
            modifier = when (form) {
                ShortcutForm.Chip -> Modifier
                ShortcutForm.Tile -> Modifier.fillMaxSize()
                ShortcutForm.Row -> Modifier.fillMaxWidth()
            },
        )
        OrbitMenu(menu, { menu = false }) {
            MenuItem("Remove", R.drawable.ic_close) { menu = false; cb.remove(q) }
            MenuItem("Move $back", R.drawable.ic_chevron_left) { menu = false; cb.move(q, -1) }
            MenuItem("Move $forward", R.drawable.ic_chevron_right) { menu = false; cb.move(q, 1) }
        }
    }
}

/**
 * One shortcut with its inline result (spinner → ✓ / ✕): a pill, a tile (icon over the name) or a list row (icon, name,
 * what it does). [hold]: hold to confirm (sign out, hibernate, destructive scenes).
 */
@Composable
private fun Chip(
    form: ShortcutForm, label: String, sub: String, icon: Int, busy: Boolean, fb: Feedback?, hold: Boolean, danger: Boolean, dimmed: Boolean,
    onClick: () -> Unit, onLongClick: (() -> Unit)?, a11y: List<Pair<String, () -> Unit>>, modifier: Modifier = Modifier,
) {
    val c = Orbit.colors
    val interaction = remember { MutableInteractionSource() }
    val glyph: @Composable () -> Unit = {
        AnimatedContent(
            when { busy -> 1; fb?.ok == true -> 2; fb?.ok == false -> 3; else -> 0 },
            transitionSpec = { fadeIn(tween(120)) togetherWith fadeOut(tween(90)) }, label = "chipIcon",
        ) { s ->
            Box(Modifier.size(if (form == ShortcutForm.Tile) 22.dp else 18.dp), contentAlignment = Alignment.Center) {
                when (s) {
                    1 -> CircularProgressIndicator(Modifier.size(14.dp), color = c.muted, strokeWidth = 1.5.dp)
                    2 -> Glyph(R.drawable.ic_check, c.ok, 18.dp)
                    3 -> Glyph(R.drawable.ic_close, c.bad, 18.dp)
                    else -> Glyph(icon, if (danger) c.danger else c.text, if (form == ShortcutForm.Tile) 22.dp else 18.dp)
                }
            }
        }
    }
    val textColor: (Boolean) -> androidx.compose.ui.graphics.Color = { hint -> if (hint) c.danger else if (dimmed) c.muted else c.text }
    val inner: @Composable (Boolean) -> Unit = { hint ->
        when (form) {
            ShortcutForm.Chip -> Row(Modifier.heightIn(min = 48.dp).padding(horizontal = 16.dp), verticalAlignment = Alignment.CenterVertically) {
                glyph()
                Spacer(Modifier.width(8.dp))
                Text(if (hint) "Hold to confirm" else label, style = MaterialTheme.typography.labelLarge,
                    color = textColor(hint), maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            ShortcutForm.Tile -> Column(
                Modifier.fillMaxSize().padding(horizontal = 8.dp, vertical = 10.dp),
                verticalArrangement = Arrangement.Center, horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                glyph()
                Spacer(Modifier.height(8.dp))
                Text(if (hint) "Hold to confirm" else label, style = MaterialTheme.typography.labelMedium, color = textColor(hint),
                    maxLines = 2, overflow = TextOverflow.Ellipsis, textAlign = TextAlign.Center)
            }
            ShortcutForm.Row -> Row(Modifier.fillMaxWidth().heightIn(min = 52.dp).padding(horizontal = 16.dp, vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                glyph()
                Spacer(Modifier.width(16.dp))
                Column(Modifier.weight(1f)) {
                    Text(if (hint) "Hold to confirm" else label, style = MaterialTheme.typography.titleSmall, color = textColor(hint),
                        maxLines = 1, overflow = TextOverflow.Ellipsis)
                    if (sub.isNotBlank() && !hint) Text(sub, style = MaterialTheme.typography.bodySmall, color = c.muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
        }
    }
    val shape = if (form == ShortcutForm.Chip) PillShape else RectangleShape
    val base = modifier.pressScale(interaction).clip(shape).then(if (form == ShortcutForm.Chip) Modifier.background(c.raised) else Modifier)
        .semantics { customActions = a11y.map { (l, r) -> CustomAccessibilityAction(l) { r(); true } } }
    if (hold) HoldSurface(label, onClick, base, shape, enabled = !busy) { hint -> inner(hint) }
    else Box(base.combinedClickable(interaction, if (form == ShortcutForm.Chip) null else ripple(), enabled = !busy, role = Role.Button, onLongClick = onLongClick, onClick = onClick)) { inner(false) }
}

/** "+" on the Shortcuts row: every device action, scene and all-PC action to pin (a sheet, not a screen). */
@Composable
fun ShortcutPicker(pins: List<QuickAction>, state: OrbitState, toast: Toast?, onAdd: (QuickAction) -> Unit, onDismiss: () -> Unit) {
    val c = Orbit.colors
    val ids = pins.map { it.id }.toSet()
    val groups = Quick.candidates(state.devices, state.scenes)
    OrbitSheet(onDismiss, toast) {
        LazyColumn(Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, bottom = 16.dp)) {
            item {
                Text("Add a shortcut", style = MaterialTheme.typography.headlineSmall, color = c.text, modifier = Modifier.padding(horizontal = 4.dp))
                Text("One tap from Home, the widget and the launcher icon (${pins.size}/${Quick.MAX_PINS}).",
                    style = MaterialTheme.typography.bodySmall, color = c.muted, modifier = Modifier.padding(horizontal = 4.dp, vertical = 4.dp))
            }
            groups.forEach { (title, list) ->
                val addable = list.filter { it.id !in ids }
                if (addable.isEmpty()) return@forEach
                item { SectionLabel(title) }
                item {
                    Panel {
                        addable.forEachIndexed { i, q ->
                            if (i > 0) Divider()
                            val info = Quick.describe(q, state.devices, state.scenes)
                            val full = ids.size >= Quick.MAX_PINS
                            SettingRow(info.title, info.subtitle.ifBlank { null }, if (full) null else ({ onAdd(q) }), icon = info.iconRes) {
                                IconBtn(R.drawable.ic_plus, "Add ${info.title}", { onAdd(q) }, enabled = !full, tint = c.text)
                            }
                        }
                    }
                }
            }
            item { Spacer(Modifier.height(40.dp)) }
        }
    }
}
