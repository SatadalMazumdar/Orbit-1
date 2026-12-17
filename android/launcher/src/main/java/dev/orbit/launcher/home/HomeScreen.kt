// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.home

import android.text.format.DateFormat
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.StrokeCap
import dev.orbit.launcher.apps.AppMenu
import dev.orbit.launcher.apps.MenuItem
import dev.orbit.launcher.apps.movingItem
import dev.orbit.launcher.settings.PrefsCodec
import androidx.compose.runtime.produceState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import dev.orbit.launcher.apps.AppEntry
import dev.orbit.launcher.settings.ClockStyle
import dev.orbit.launcher.ui.AppIcon
import dev.orbit.launcher.ui.Gap
import dev.orbit.launcher.ui.Glyph
import dev.orbit.launcher.ui.QuietButton
import dev.orbit.launcher.ui.glass
import dev.orbit.launcher.ui.pressable
import dev.orbit.shared.R
import dev.orbit.ui.Geist
import dev.orbit.ui.Orbit
import dev.orbit.ui.Tabular
import kotlinx.coroutines.delay
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter
import java.util.Locale

/** The time now, renewed on the minute (and at once when the screen comes back). */
@Composable
fun rememberNow(): LocalDateTime = produceState(LocalDateTime.now()) {
    while (true) {
        value = LocalDateTime.now()
        delay(60_000L - System.currentTimeMillis() % 60_000L + 20)
    }
}.value

/** "9:41" and, on a 12-hour clock, "AM" beside it. */
fun clockText(now: LocalDateTime, h24: Boolean): Pair<String, String> =
    if (h24) now.format(DateTimeFormatter.ofPattern("HH:mm", Locale.ENGLISH)) to ""
    else now.format(DateTimeFormatter.ofPattern("h:mm", Locale.ENGLISH)) to now.format(DateTimeFormatter.ofPattern("a", Locale.ENGLISH))

fun dateText(now: LocalDateTime): String = now.format(DateTimeFormatter.ofPattern("EEEE, d MMMM", Locale.ENGLISH))

/** On a wallpaper the type carries a faint shadow of the opposite tone, so it holds on a busy picture. */
@Composable
fun onWallpaper(style: TextStyle): TextStyle {
    val c = Orbit.colors
    return style.copy(shadow = Shadow(if (c.isDark) Color.Black.copy(alpha = 0.35f) else Color.White.copy(alpha = 0.5f), Offset(0f, 1f), 14f))
}

/**
 * Home: the time, the date, one line from Orbit, and a row of six apps: the ones you pinned first, then, in the places
 * left, the apps you are most likely to open next ([suggested]; a faint line parts the two). An app in [dots]
 * (packages) has a notification waiting. Everything else is one gesture away: up for all apps, sideways for the deck,
 * a long press for settings. Above the six, while a routine's moment is on, its row ([MomentRow]): left out, or
 * without its labels, where the window is too short to hold it beside a calm clock. [onOrbit] opens the Orbit app; null
 * while it isn't installed, and then its button isn't there.
 */
@Composable
fun HomePage(
    clock: ClockStyle, line: GlanceLine, favourites: List<AppEntry>, suggested: List<AppEntry>, dots: Set<String>, showHomeHint: Boolean,
    onGlance: () -> Unit, onLaunch: (AppEntry) -> Unit, onPin: (AppEntry) -> Unit, onHide: (AppEntry) -> Unit, onInfo: (AppEntry) -> Unit, onApps: () -> Unit, onSettings: () -> Unit,
    onSetHome: () -> Unit, onDismissHint: () -> Unit, modifier: Modifier = Modifier,
    moment: MomentOnHome? = null, momentActions: MomentActions? = null, onOrbit: (() -> Unit)? = null,
) {
    val c = Orbit.colors
    val context = LocalContext.current
    val now = rememberNow()
    val (time, half) = clockText(now, clock.is24(DateFormat.is24HourFormat(context)))
    BoxWithConstraints(
        modifier.fillMaxSize()
            .pointerInput(Unit) { detectTapGestures(onLongPress = { onSettings() }) }
            .semantics { customActions = listOf(CustomAccessibilityAction("Launcher settings") { onSettings(); true }, CustomAccessibilityAction("All apps") { onApps(); true }) }
            .windowInsetsPadding(WindowInsets.safeDrawing),
    ) {
        val wide = maxWidth > maxHeight
        val tall = maxHeight
        // The clock is as large as the window lets it be, and no larger than is calm.
        val clockSize = (minOf(maxWidth.value * 0.25f, maxHeight.value * if (tall < 400.dp) 0.24f else if (wide) 0.30f else 0.16f)).coerceIn(56f, 132f)
        Column(Modifier.fillMaxSize().padding(horizontal = if (wide) 48.dp else 28.dp)) {
            Spacer(Modifier.weight(if (wide) 0.5f else 0.9f))
            Row(verticalAlignment = Alignment.Bottom, modifier = Modifier.clearAndSetSemantics { contentDescription = "$time $half, ${dateText(now)}"; heading() }) {
                Text(time, style = onWallpaper(TextStyle(fontFamily = Geist, fontWeight = FontWeight.Normal, fontSize = clockSize.sp,
                    lineHeight = clockSize.sp, letterSpacing = (-0.035).em).merge(Tabular)), color = c.text, maxLines = 1, softWrap = false)
                if (half.isNotEmpty()) {
                    Gap(w = 8.dp)
                    Text(half, style = onWallpaper(MaterialTheme.typography.titleMedium), color = c.muted, modifier = Modifier.padding(bottom = (clockSize * 0.16f).dp))
                }
            }
            Text(dateText(now), style = onWallpaper(MaterialTheme.typography.titleLarge.copy(fontWeight = FontWeight.Normal)), color = c.muted,
                modifier = Modifier.padding(start = 3.dp).clearAndSetSemantics { })
            Gap(h = if (tall < 400.dp) 8.dp else 22.dp)
            GlanceRow(line, onGlance)
            Spacer(Modifier.weight(if (wide) 0.6f else 2.2f))
            // Left out where the window is too short for it (a phone on its side); settings offers the same.
            if (showHomeHint && tall >= 400.dp) {
                Column(Modifier.widthIn(max = 520.dp).fillMaxWidth().glass(RoundedCornerShape(20.dp)).padding(start = 16.dp, end = 6.dp, top = 14.dp, bottom = 6.dp)) {
                    Text("Make Orbit Launcher your home screen?", style = MaterialTheme.typography.bodyMedium, color = c.text, modifier = Modifier.padding(end = 10.dp))
                    Gap(h = 8.dp)
                    Row(Modifier.align(Alignment.End)) {
                        QuietButton("Not now", onDismissHint, color = c.muted)
                        Gap(w = 6.dp)
                        QuietButton("Set as home app", onSetHome)
                    }
                }
                Gap(h = 14.dp)
            }
            // The moment row: dropped before the clock is squeezed, its labels first.
            val fontScale = androidx.compose.ui.platform.LocalDensity.current.fontScale
            val momentFits = tall >= (if (wide) 400.dp else 460.dp) * fontScale.coerceAtLeast(1f)
            val labels = !wide && tall >= 640.dp && fontScale <= 1.3f
            val reduced = Orbit.reducedMotion
            androidx.compose.animation.AnimatedVisibility(
                moment != null && momentActions != null && momentFits,
                enter = fadeIn(androidx.compose.animation.core.tween(if (reduced) dev.orbit.shared.ui.Motion.reducedMs else 260)),
                exit = fadeOut(androidx.compose.animation.core.tween(if (reduced) dev.orbit.shared.ui.Motion.reducedMs else 180)),
            ) {
                // Holds the last moment while it fades away.
                val last = remember { mutableStateOf(moment) }
                if (moment != null) last.value = moment
                val m = last.value
                if (m != null && momentActions != null) Column {
                    MomentRow(m, labels, wide, momentActions)
                    Gap(h = 6.dp)
                }
            }
            // No room for the moment row: its apps lead the free places of the six instead.
            val free = remember(favourites, suggested, moment, momentFits) { freePlaces(favourites, suggested, if (momentFits) emptyList() else moment?.apps.orEmpty()) { it.key } }
            if (favourites.isNotEmpty() || free.isNotEmpty()) {
                val cells = remember(favourites, free) { favourites.map { it to true } + free.map { it to false } }
                val firstSuggested = if (favourites.isEmpty()) null else free.firstOrNull()?.key
                BoxWithConstraints(Modifier.fillMaxWidth().widthIn(max = 520.dp)) {
                    val cell = if (wide) 76.dp else maxWidth / PrefsCodec.MAX_FAVOURITES
                    LazyRow(userScrollEnabled = false, modifier = Modifier.fillMaxWidth()) {
                        items(cells, key = { it.first.key }) { (app, pinned) ->
                            HomeIcon(app, pinned, dot = app.packageName in dots, parted = app.key == firstSuggested, onLaunch, onPin, onHide, onInfo,
                                Modifier.width(cell).movingItem(this))
                        }
                    }
                }
                Gap(h = 14.dp)
            }
            // The way to every app: tap it, or pull up from anywhere on this page.
            // Beside it, Orbit itself.
            Row(Modifier.widthIn(max = 520.dp).fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Row(
                    Modifier.weight(1f).height(52.dp).pressable(onClick = onApps).glass(RoundedCornerShape(999.dp))
                        .padding(horizontal = 18.dp).semantics(mergeDescendants = true) { role = Role.Button; contentDescription = "All apps and search" },
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Glyph(R.drawable.ic_search, c.muted, 18.dp)
                    Gap(w = 12.dp)
                    Text("Apps", style = MaterialTheme.typography.bodyLarge, color = c.muted, modifier = Modifier.weight(1f))
                    Box(Modifier.size(28.dp, 4.dp).clip(CircleShape).background(c.faint.copy(alpha = 0.55f)))
                }
                if (onOrbit != null) {
                    Gap(w = 10.dp)
                    Box(
                        Modifier.size(52.dp).pressable(onClick = onOrbit).glass(CircleShape).semantics { role = Role.Button; contentDescription = "Open Orbit" },
                        contentAlignment = Alignment.Center,
                    ) { Glyph(R.drawable.ic_orbit, c.text, 22.dp) }
                }
            }
            Gap(h = 18.dp)
        }
    }
}

/** What fills the six after the [pinned] apps: [moment]'s apps first (empty while they have a row of their own), then the [suggested]. */
internal fun <T> freePlaces(pinned: List<T>, suggested: List<T>, moment: List<T>, key: (T) -> String): List<T> {
    val taken = pinned.map(key).toSet()
    return (moment + suggested).distinctBy(key).filter { key(it) !in taken }.take((PrefsCodec.MAX_FAVOURITES - pinned.size).coerceAtLeast(0))
}

/**
 * One app in the home row. A suggestion looks like a pinned app; the first of them carries a faint line at its left,
 * where the pinned ones end. A long press: unpin a pinned app; pin a suggestion or keep it out of the suggestions.
 */
@Composable
private fun HomeIcon(
    app: AppEntry, pinned: Boolean, dot: Boolean, parted: Boolean,
    onLaunch: (AppEntry) -> Unit, onPin: (AppEntry) -> Unit, onHide: (AppEntry) -> Unit, onInfo: (AppEntry) -> Unit, modifier: Modifier = Modifier,
) {
    val c = Orbit.colors
    var menu by remember { mutableStateOf(false) }
    val actions = if (pinned) listOf(MenuItem("Unpin from home") { onPin(app) }, MenuItem("App info") { onInfo(app) })
    else listOf(MenuItem("Pin to home") { onPin(app) }, MenuItem("Don't suggest this app") { onHide(app) }, MenuItem("App info") { onInfo(app) })
    Box(
        modifier.defaultMinSize(minHeight = 64.dp)
            .drawBehind {
                if (parted) drawLine(c.faint.copy(alpha = 0.45f), Offset(0f, size.height / 2 - 11.dp.toPx()), Offset(0f, size.height / 2 + 11.dp.toPx()), 1.dp.toPx(), StrokeCap.Round)
            }
            .pressable(onLongClick = { menu = true }) { onLaunch(app) }
            .semantics {
                role = Role.Button
                contentDescription = app.label + (if (pinned) "" else ", suggested") + (if (dot) ", has a notification" else "")
                onClick("Open") { onLaunch(app); true }
                customActions = actions.map { a -> CustomAccessibilityAction(a.label) { a.run(); true } }
            },
        contentAlignment = Alignment.Center,
    ) {
        AppIcon(app.key, 52.dp, dot)
        AppMenu(menu, { menu = false }, actions)
    }
}

/** The one line from Orbit. A dot in the accent when something is live; its button only when Orbit needs a hand. */
@Composable
private fun GlanceRow(line: GlanceLine, onTap: () -> Unit) {
    val c = Orbit.colors
    AnimatedContent(line, transitionSpec = { fadeIn() togetherWith fadeOut() }, label = "glance") { l ->
        if (l.text.isBlank()) { Box(Modifier.height(48.dp)); return@AnimatedContent }
        Row(
            Modifier.defaultMinSize(minHeight = 48.dp).then(if (l.tap != GlanceTap.None) Modifier.pressable(onClick = onTap) else Modifier)
                .semantics(mergeDescendants = true) { if (l.tap != GlanceTap.None) role = Role.Button },
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(Modifier.padding(start = 4.dp).size(8.dp).clip(CircleShape).background(if (l.live) c.live else c.faint.copy(alpha = 0.7f)))
            Gap(w = 12.dp)
            Text(l.text, style = onWallpaper(MaterialTheme.typography.bodyLarge), color = c.text, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false))
            if (l.button != null) {
                Gap(w = 14.dp)
                Text(l.button, style = MaterialTheme.typography.labelLarge, color = c.accentText,
                    modifier = Modifier.clip(RoundedCornerShape(999.dp)).background(c.accent).padding(horizontal = 14.dp, vertical = 8.dp))
            }
        }
    }
}
