// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.apps

import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import dev.orbit.launcher.ui.AppIcon
import dev.orbit.launcher.ui.Gap
import dev.orbit.launcher.ui.Glyph
import dev.orbit.launcher.ui.IconButton48
import dev.orbit.launcher.ui.glass
import dev.orbit.launcher.ui.pressable
import dev.orbit.launcher.ui.rememberHaptics
import dev.orbit.shared.R
import dev.orbit.ui.Orbit
import kotlinx.coroutines.launch

/**
 * All apps: a search field and the list in the alphabet's order, with a letter strip to jump along it. Typing ranks
 * the list ([AppSearch]) and the keyboard's Go opens the first one. The keyboard comes only when the field is tapped,
 * so pulling the list up to look for an app by eye isn't interrupted. A long press on an app: pin it to home, its
 * App info, or uninstall.
 */
@Composable
fun AppsPage(
    apps: List<AppEntry>, usage: Map<String, AppUse>, favourites: List<String>, query: String, onQuery: (String) -> Unit,
    listState: LazyListState, onLaunch: (AppEntry) -> Unit, onPin: (AppEntry) -> Unit, onInfo: (AppEntry) -> Unit, onUninstall: (AppEntry) -> Unit,
    onSettings: () -> Unit, focus: FocusRequester, modifier: Modifier = Modifier,
) {
    val c = Orbit.colors
    val today = remember { System.currentTimeMillis() / 86_400_000L }
    val shown = remember(apps, query, usage) { if (query.isBlank()) apps else AppSearch.rank(query, apps, today, { it.label }, { usage[it.key] }) }
    val sections = remember(shown, query) { if (query.isBlank()) AppSearch.sections(shown.map { it.label }) else emptyList() }
    val scope = rememberCoroutineScope()

    Column(modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing).imePadding()) {
        Row(Modifier.fillMaxWidth().padding(start = 20.dp, end = 8.dp, top = 10.dp, bottom = 6.dp), verticalAlignment = Alignment.CenterVertically) {
            Row(Modifier.weight(1f).widthIn(max = 560.dp).height(52.dp).glass(RoundedCornerShape(999.dp)).padding(horizontal = 18.dp), verticalAlignment = Alignment.CenterVertically) {
                Glyph(R.drawable.ic_search, c.muted, 18.dp)
                Gap(w = 12.dp)
                Box(Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                    if (query.isEmpty()) Text("Search apps", style = MaterialTheme.typography.bodyLarge, color = c.faint)
                    BasicTextField(
                        query, onQuery, singleLine = true, textStyle = MaterialTheme.typography.bodyLarge.copy(color = c.text), cursorBrush = SolidColor(c.live),
                        keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.None, autoCorrectEnabled = false, imeAction = ImeAction.Go),
                        keyboardActions = KeyboardActions(onGo = { shown.firstOrNull()?.let(onLaunch) }),
                        modifier = Modifier.fillMaxWidth().focusRequester(focus).semantics { contentDescription = "Search apps" },
                    )
                }
                if (query.isNotEmpty()) IconButton48(R.drawable.ic_close, "Clear search", { onQuery("") }, tint = c.muted, size = 16.dp)
            }
            IconButton48(R.drawable.ic_settings, "Launcher settings", onSettings, tint = c.muted)
        }
        Box(Modifier.weight(1f).fillMaxWidth()) {
            if (shown.isEmpty()) {
                Text(if (apps.isEmpty()) "" else "No app is called that.", style = MaterialTheme.typography.bodyLarge, color = c.muted, modifier = Modifier.padding(horizontal = 32.dp, vertical = 24.dp))
            }
            LazyColumn(state = listState, contentPadding = PaddingValues(top = 6.dp, bottom = 24.dp), modifier = Modifier.fillMaxSize().padding(end = if (sections.isEmpty()) 0.dp else 36.dp)) {
                items(shown, key = { it.key }, contentType = { "app" }) { app ->
                    AppRow(app, pinned = app.key in favourites, top = query.isNotBlank() && app === shown.first(),
                        onLaunch = { onLaunch(app) }, onPin = { onPin(app) }, onInfo = { onInfo(app) }, onUninstall = { onUninstall(app) })
                }
            }
            if (sections.size > 1) LetterStrip(sections, Modifier.align(Alignment.CenterEnd)) { index -> scope.launch { listState.scrollToItem(index) } }
        }
    }
}

@Composable
private fun AppRow(app: AppEntry, pinned: Boolean, top: Boolean, onLaunch: () -> Unit, onPin: () -> Unit, onInfo: () -> Unit, onUninstall: () -> Unit) {
    val c = Orbit.colors
    var menu by remember { mutableStateOf(false) }
    Box {
        Row(
            Modifier.fillMaxWidth().height(60.dp).pressable(onLongClick = { menu = true }, onClick = onLaunch)
                .semantics(mergeDescendants = true) {
                    role = Role.Button
                    contentDescription = app.label + if (app.work) ", work" else ""
                    customActions = listOf(
                        CustomAccessibilityAction(if (pinned) "Unpin from home" else "Pin to home") { onPin(); true },
                        CustomAccessibilityAction("App info") { onInfo(); true },
                        CustomAccessibilityAction("Uninstall") { onUninstall(); true },
                    )
                }
                .padding(horizontal = 24.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            AppIcon(app.key, 40.dp)
            Gap(w = 18.dp)
            Text(app.label, style = MaterialTheme.typography.titleMedium, color = c.text, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
            if (app.work) Text("Work", style = MaterialTheme.typography.labelMedium, color = c.faint)
            if (top) {
                Gap(w = 10.dp)
                Text("Go", style = MaterialTheme.typography.labelMedium, color = c.accentText,
                    modifier = Modifier.clip(RoundedCornerShape(999.dp)).background(c.accent).padding(horizontal = 10.dp, vertical = 4.dp))
            }
        }
        DropdownMenu(menu, { menu = false }, containerColor = c.raised, shape = RoundedCornerShape(20.dp), offset = androidx.compose.ui.unit.DpOffset(24.dp, 0.dp)) {
            @Composable fun item(label: String, color: androidx.compose.ui.graphics.Color = c.text, run: () -> Unit) =
                DropdownMenuItem({ Text(label, style = MaterialTheme.typography.bodyLarge, color = color) }, { menu = false; run() }, contentPadding = PaddingValues(horizontal = 20.dp))
            item(if (pinned) "Unpin from home" else "Pin to home", run = onPin)
            item("App info", run = onInfo)
            item("Uninstall", c.danger, onUninstall)
        }
    }
}

/** The letters present, down the edge: slide a finger along it and the list follows, with a tick at each letter. */
@Composable
private fun LetterStrip(sections: List<Pair<Char, Int>>, modifier: Modifier = Modifier, onJump: (Int) -> Unit) {
    val c = Orbit.colors
    val haptics = rememberHaptics()
    var active by remember { mutableStateOf<Char?>(null) }
    fun at(y: Float, height: Int) {
        val i = ((y / height) * sections.size).toInt().coerceIn(0, sections.lastIndex)
        val (letter, index) = sections[i]
        if (letter != active) { active = letter; haptics.tick(); onJump(index) }
    }
    Row(modifier.fillMaxHeight().padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        active?.let {
            Box(Modifier.size(56.dp).clip(CircleShape).background(c.raised), contentAlignment = Alignment.Center) {
                Text(it.toString(), style = MaterialTheme.typography.headlineSmall, color = c.text)
            }
            Gap(w = 12.dp)
        }
        Column(
            Modifier.width(36.dp).fillMaxHeight()
                .semantics { contentDescription = "Jump to a letter" }
                .pointerInput(sections) {
                    detectVerticalDragGestures(onDragStart = { at(it.y, size.height) }, onDragEnd = { active = null }, onDragCancel = { active = null }) { ch, _ -> ch.consume(); at(ch.position.y, size.height) }
                }
                .pointerInput(sections) {
                    detectTapGestures(onPress = { at(it.y, size.height); tryAwaitRelease(); active = null })
                },
            verticalArrangement = Arrangement.SpaceEvenly, horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            sections.forEach { (letter, _) ->
                Text(letter.toString(), style = MaterialTheme.typography.labelSmall, color = if (letter == active) c.text else c.faint)
            }
        }
    }
}
