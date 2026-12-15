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
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyItemScope
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.IntOffset
import dev.orbit.launcher.ui.SectionLabel
import dev.orbit.shared.ui.Motion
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
import androidx.compose.runtime.LaunchedEffect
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
 * App info, or uninstall. Until something is typed, the list starts with the six [suggested] apps; [scores] (the
 * suggestions' score per app key) orders equal matches of a search, and an app in [dots] (packages) has a notification
 * waiting.
 */
@Composable
fun AppsPage(
    apps: List<AppEntry>, suggested: List<AppEntry>, scores: Map<String, Double>, dots: Set<String>, favourites: List<String>, query: String, onQuery: (String) -> Unit,
    listState: LazyListState, onLaunch: (AppEntry) -> Unit, onPin: (AppEntry) -> Unit, onHide: (AppEntry) -> Unit, onInfo: (AppEntry) -> Unit, onUninstall: (AppEntry) -> Unit,
    onSettings: () -> Unit, focus: FocusRequester, modifier: Modifier = Modifier,
) {
    val c = Orbit.colors
    val shown = remember(apps, query, scores) { if (query.isBlank()) apps else AppSearch.rank(query, apps, { it.label }, { scores[it.key] ?: 0.0 }) }
    val suggesting = query.isBlank() && suggested.isNotEmpty()
    // A lazy list holds on to the row it shows first, so a row that arrives above it would stay out of sight.
    LaunchedEffect(suggesting) { if (suggesting && listState.firstVisibleItemIndex <= 1) listState.scrollToItem(0) }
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
                if (suggesting) item(key = SUGGESTED_KEY, contentType = "suggested") {
                    SuggestedRow(suggested, dots, favourites, onLaunch, onPin, onHide, onInfo)
                }
                items(shown, key = { it.key }, contentType = { "app" }) { app ->
                    AppRow(app, pinned = app.key in favourites, top = query.isNotBlank() && app === shown.first(), dot = app.packageName in dots,
                        onLaunch = { onLaunch(app) }, onPin = { onPin(app) }, onInfo = { onInfo(app) }, onUninstall = { onUninstall(app) })
                }
            }
            if (sections.size > 1) LetterStrip(sections, Modifier.align(Alignment.CenterEnd)) { index -> scope.launch { listState.scrollToItem(index + if (suggesting) 1 else 0) } }
        }
    }
}

/** No app's key looks like this (a key is a component name and a profile number). */
private const val SUGGESTED_KEY = "suggested row"

/**
 * The six apps most likely to be opened next, above the alphabet. They change only when the launcher comes back on
 * screen, and then each icon moves or fades to its new place. A long press: pin it, keep it out of the suggestions,
 * or its App info.
 */
@Composable
private fun SuggestedRow(
    suggested: List<AppEntry>, dots: Set<String>, favourites: List<String>,
    onLaunch: (AppEntry) -> Unit, onPin: (AppEntry) -> Unit, onHide: (AppEntry) -> Unit, onInfo: (AppEntry) -> Unit,
) {
    val c = Orbit.colors
    Column(Modifier.fillMaxWidth().padding(bottom = 10.dp)) {
        SectionLabel("Suggested", Modifier.padding(start = 24.dp, top = 6.dp, bottom = 8.dp))
        BoxWithConstraints(Modifier.fillMaxWidth().padding(horizontal = 12.dp)) {
            val cell = (maxWidth / Suggest.SIZE).coerceAtMost(96.dp)
            LazyRow(userScrollEnabled = false, modifier = Modifier.fillMaxWidth()) {
                items(suggested, key = { it.key }) { app ->
                    val pinned = app.key in favourites
                    val dot = app.packageName in dots
                    var menu by remember { mutableStateOf(false) }
                    Box(Modifier.width(cell).movingItem(this)) {
                        Column(
                            Modifier.fillMaxWidth().pressable(onLongClick = { menu = true }) { onLaunch(app) }
                                .semantics(mergeDescendants = true) {
                                    role = Role.Button
                                    contentDescription = app.label + ", suggested" + (if (dot) ", has a notification" else "")
                                    customActions = listOf(
                                        CustomAccessibilityAction(if (pinned) "Unpin from home" else "Pin to home") { onPin(app); true },
                                        CustomAccessibilityAction("Don't suggest this app") { onHide(app); true },
                                        CustomAccessibilityAction("App info") { onInfo(app); true },
                                    )
                                }
                                .padding(vertical = 6.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                        ) {
                            AppIcon(app.key, 44.dp, dot)
                            Gap(h = 6.dp)
                            Text(app.label, style = MaterialTheme.typography.labelSmall, color = c.muted, maxLines = 1, overflow = TextOverflow.Ellipsis,
                                textAlign = TextAlign.Center, modifier = Modifier.padding(horizontal = 2.dp))
                        }
                        AppMenu(menu, { menu = false }, listOf(
                            MenuItem(if (pinned) "Unpin from home" else "Pin to home") { onPin(app) },
                            MenuItem("Don't suggest this app") { onHide(app) },
                            MenuItem("App info") { onInfo(app) },
                        ))
                    }
                }
            }
        }
    }
}

/** An icon in a row of apps moves to its new place and fades in or out; with reduced motion it only fades, briefly. */
@Composable
fun Modifier.movingItem(scope: LazyItemScope): Modifier = with(scope) {
    if (Orbit.reducedMotion) animateItem(fadeInSpec = tween(Motion.reducedMs), placementSpec = null, fadeOutSpec = tween(Motion.reducedMs))
    else animateItem(
        fadeInSpec = tween(260), placementSpec = spring<IntOffset>(Motion.smoothDamping, Motion.smoothStiffness), fadeOutSpec = tween(180),
    )
}

class MenuItem(val label: String, val danger: Boolean = false, val run: () -> Unit)

/** The small menu a long press on an app opens. */
@Composable
fun AppMenu(open: Boolean, onClose: () -> Unit, items: List<MenuItem>, offset: androidx.compose.ui.unit.DpOffset = androidx.compose.ui.unit.DpOffset(0.dp, 0.dp)) {
    val c = Orbit.colors
    DropdownMenu(open, onClose, containerColor = c.raised, shape = RoundedCornerShape(20.dp), offset = offset) {
        items.forEach { item ->
            DropdownMenuItem({ Text(item.label, style = MaterialTheme.typography.bodyLarge, color = if (item.danger) c.danger else c.text) }, { onClose(); item.run() },
                contentPadding = PaddingValues(horizontal = 20.dp))
        }
    }
}

@Composable
private fun AppRow(app: AppEntry, pinned: Boolean, top: Boolean, dot: Boolean, onLaunch: () -> Unit, onPin: () -> Unit, onInfo: () -> Unit, onUninstall: () -> Unit) {
    val c = Orbit.colors
    var menu by remember { mutableStateOf(false) }
    Box {
        Row(
            Modifier.fillMaxWidth().height(60.dp).pressable(onLongClick = { menu = true }, onClick = onLaunch)
                .semantics(mergeDescendants = true) {
                    role = Role.Button
                    contentDescription = app.label + (if (app.work) ", work" else "") + (if (dot) ", has a notification" else "")
                    customActions = listOf(
                        CustomAccessibilityAction(if (pinned) "Unpin from home" else "Pin to home") { onPin(); true },
                        CustomAccessibilityAction("App info") { onInfo(); true },
                        CustomAccessibilityAction("Uninstall") { onUninstall(); true },
                    )
                }
                .padding(horizontal = 24.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            AppIcon(app.key, 40.dp, dot)
            Gap(w = 18.dp)
            Text(app.label, style = MaterialTheme.typography.titleMedium, color = c.text, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
            if (app.work) Text("Work", style = MaterialTheme.typography.labelMedium, color = c.faint)
            if (top) {
                Gap(w = 10.dp)
                Text("Go", style = MaterialTheme.typography.labelMedium, color = c.accentText,
                    modifier = Modifier.clip(RoundedCornerShape(999.dp)).background(c.accent).padding(horizontal = 10.dp, vertical = 4.dp))
            }
        }
        AppMenu(menu, { menu = false }, listOf(
            MenuItem(if (pinned) "Unpin from home" else "Pin to home", run = onPin),
            MenuItem("App info", run = onInfo),
            MenuItem("Uninstall", danger = true, run = onUninstall),
        ), offset = androidx.compose.ui.unit.DpOffset(24.dp, 0.dp))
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
