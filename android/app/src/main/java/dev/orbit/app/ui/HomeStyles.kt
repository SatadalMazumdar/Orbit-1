// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.AnimationVector1D
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGesturesAfterLongPress
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.ripple
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.isTraversalGroup
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.onLongClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.traversalIndex
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.orbit.app.R
import dev.orbit.app.tags.OwnTags
import dev.orbit.shared.Device
import dev.orbit.shared.Kinds
import dev.orbit.shared.Tags
import dev.orbit.shared.ui.Motion
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

// Home's top view (Settings → Appearance → Home style, or the switch in Home's bar): Simple or Rings, one screen high,
// with the detailed sections one scroll down (GlanceScreen). The choices (what counts, where the bubbles go, what a
// badge counts) are pure functions in HomeGlance so they're unit-tested.

/** Room the pinned player takes (bar + its bottom gap), kept free at the end of the list and under the top view. */
internal val PLAYER_ROOM = 80.dp

/** Gap between two steps of Home's opening stagger; the arcs start drawing [ARC_LAG_MS] after their card appears. */
private const val STAGGER_MS = 40
private const val ARC_LAG_MS = 120

/** UiPrefs flag: the "tap / hold" tip was closed or the user long-pressed a device once. */
private const val HOLD_HINT = "home_hold_hint"

/**
 * The top view, exactly one screen high: icon bar, the greeting with one status line (and what needs the user), what
 * matters more than calm (calls, banners, pairing, a connection problem), the devices in the chosen view, then "More"
 * to scroll to the detailed sections. [play]: run the opening stagger (once per app start, never with reduced motion).
 */
@Composable
internal fun HomeTop(
    style: String, g: GlanceState, data: HomeData, cb: HomeCallbacks, banner: (@Composable () -> Unit)?,
    list: LazyListState, play: Boolean, playerShown: Boolean, modifier: Modifier = Modifier,
) {
    val state = data.state
    val reduced = Orbit.reducedMotion
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val prefs = remember { UiPrefs.get(context) }
    val devices = remember(state.visible, state.selfId) { HomeGlance.topDevices(state.visible, state.selfId) }
    val summary = HomeGlance.summary(state.visible, state.selfId, g.noPcs, g.loading)
    val badges = remember(devices, g.waiting, g.leftBehind) {
        devices.associate { it.id to HomeGlance.badge(it, state.selfId, g.waiting, g.leftBehind) }
    }
    val scrollTo: (Any) -> Unit = { key -> scope.launch { list.scrollToKey(key, reduced) } }
    val more: () -> Unit = { scope.launch { if (reduced) list.scrollToItem(1) else list.animateScrollToItem(1) } }
    // A tip under the devices until the first long-press (or ✕): what a tap and a hold do.
    var holdHint by remember { mutableStateOf(!prefs.flag(HOLD_HINT)) }
    val hideHint = {
        if (holdHint) {
            holdHint = false
            prefs.setFlag(HOLD_HINT)
        }
    }
    val tiles = remember(cb.tiles) {
        TileCallbacks(
            open = cb.tiles.open, run = cb.tiles.run,
            radialOpen = { d, at -> hideHint(); cb.tiles.radialOpen(d, at) },
            radialDrag = cb.tiles.radialDrag, radialRelease = cb.tiles.radialRelease,
        )
    }
    // The status line leads to the devices it talks about (the main PC first); with no PC the pairing card is right below.
    val onStatus: (() -> Unit)? = when {
        g.noPcs || g.loading -> null
        g.hero != null -> { { scrollTo("hero") } }
        g.others.isNotEmpty() -> { { scrollTo(GLANCE_DEVICES) } }
        else -> null
    }

    Column(modifier.fillMaxWidth().navigationBarsPadding().padding(bottom = if (playerShown) PLAYER_ROOM else 0.dp)) {
        HomeBar(g.unread, showPlaces = !g.noPcs, style, onStyle = prefs::setHomeStyle, cb)
        Greeting(g, play, onStatus, onNeeds = { scrollTo("attention-label") })
        Column(Modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            IslandStack(data.calls, data.ringing, data.consents, cb.island)
            banner?.invoke()
            if (g.noPcs) PairCard(cb.scan, cb.address)
            g.problem?.let { ProblemCard(it, data.retrying, cb.refresh, cb.connections) }
        }
        BoxWithConstraints(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
            val fontScale = LocalDensity.current.fontScale
            val slots = HomeGlance.overflow(devices.size).slots
            val ringFits = devices.isNotEmpty() && HomeGlance.ringFits(maxWidth.value, maxHeight.value, fontScale, slots)
            val ringSize = minOf(maxWidth - 32.dp, maxHeight)
            val narrow = maxWidth < 360.dp || fontScale > 1.3f
            AnimatedContent(
                style, Modifier.fillMaxSize(),
                transitionSpec = {
                    if (reduced) fadeIn(tween(Motion.reducedMs)) togetherWith fadeOut(tween(Motion.reducedMs))
                    else (fadeIn(tween(220, delayMillis = 60)) + scaleIn(OrbitSprings.smooth(), initialScale = 0.92f)) togetherWith
                        (fadeOut(tween(140)) + scaleOut(tween(180), targetScale = 1.04f))
                },
                contentAlignment = Alignment.Center, label = "homeView",
            ) { view ->
                when {
                    devices.isEmpty() -> EmptyBody(g, cb)
                    view == UiPrefs.HOME_RING && ringFits ->
                        RingView(summary, devices, badges, data, tiles, { scrollTo(GLANCE_DEVICES) }, ringSize, fontScale, play)
                    else -> SimpleView(devices, badges, data, tiles, { scrollTo(GLANCE_DEVICES) }, narrow, play)
                }
            }
        }
        val last = 4 + minOf(devices.size, HomeGlance.TOP_MAX)
        if (holdHint && devices.isNotEmpty()) HoldHint(hideHint, Modifier.settleIn(play, last))
        // Nothing below yet (no PC, no shortcuts, no devices): no "More" that leads nowhere.
        if (!g.noPcs || data.pins.isNotEmpty() || g.others.isNotEmpty() || g.attention.isNotEmpty()) MoreHint(more, play, order = last)
    }
}

/** Icons only: search, then the view switch, agents (unread badge), notes and settings. */
@Composable
private fun HomeBar(unread: Int, showPlaces: Boolean, style: String, onStyle: (String) -> Unit, cb: HomeCallbacks) {
    val c = Orbit.colors
    val rings = style == UiPrefs.HOME_RING
    Row(Modifier.fillMaxWidth().statusBarsPadding().padding(start = 8.dp, end = 8.dp, top = 4.dp), verticalAlignment = Alignment.CenterVertically) {
        IconBtn(R.drawable.ic_search, "Search and commands", cb.palette, tint = c.text)
        Spacer(Modifier.weight(1f))
        // The other view's icon: rings ↔ cards. Same choice as Settings → Appearance → Home style.
        IconBtn(
            if (rings) R.drawable.ic_table else R.drawable.ic_orbit, if (rings) "Show devices as cards" else "Show devices as rings",
            { onStyle(if (rings) UiPrefs.HOME_SIMPLE else UiPrefs.HOME_RING) }, tint = c.text,
        )
        if (showPlaces) {
            Box {
                IconBtn(
                    R.drawable.ic_sparkles, if (unread == 0) "Agent messages" else if (unread == 1) "Agent messages, 1 unread" else "Agent messages, $unread unread",
                    cb.agents, tint = c.text,
                )
                if (unread > 0) Text(
                    if (unread > 9) "9+" else unread.toString(), style = MaterialTheme.typography.labelSmall.merge(Tabular).copy(letterSpacing = 0.sp),
                    color = c.bg, textAlign = TextAlign.Center,
                    modifier = Modifier.align(Alignment.TopEnd).padding(top = 6.dp, end = 4.dp).clip(CircleShape).background(c.live)
                        .widthIn(min = 16.dp).padding(horizontal = 4.dp).clearAndSetSemantics {},
                )
            }
            IconBtn(R.drawable.ic_notes, "Notes", cb.notes, tint = c.text)
        }
        IconBtn(R.drawable.ic_settings, "Settings", cb.settings, tint = c.text)
    }
}

/** "Good morning", the status line (tap: the devices it talks about) and, when something needs the user, a second line. */
@Composable
private fun Greeting(g: GlanceState, play: Boolean, onStatus: (() -> Unit)?, onNeeds: () -> Unit) {
    val c = Orbit.colors
    val needs = HomeGlance.needsYou(g.attention)
    Column(Modifier.fillMaxWidth().padding(start = 12.dp, end = 12.dp, top = 8.dp, bottom = 12.dp)) {
        Text(
            g.greeting, style = MaterialTheme.typography.headlineLarge, color = c.text,
            modifier = Modifier.settleIn(play, 0).padding(horizontal = 8.dp).semantics { heading() },
        )
        Spacer(Modifier.height(2.dp))
        val dot = when (g.status.tone) {
            HomeGlance.Tone.Good -> c.live
            HomeGlance.Tone.Warn -> c.warn
            HomeGlance.Tone.Quiet -> c.offline
        }
        HomeLine(g.status.text, onStatus, "Show devices", Modifier.settleIn(play, 1)) {
            Box(Modifier.size(8.dp).clip(CircleShape).background(dot))
        }
        if (needs != null) HomeLine(needs, onNeeds, "Show what needs you", Modifier.settleIn(play, 2)) {
            Glyph(R.drawable.ic_alert, c.warn, 16.dp)
        }
    }
}

/** One tappable line under the greeting: a lead (dot or icon), the text (fades when it changes) and a chevron. */
@Composable
private fun HomeLine(text: String, onClick: (() -> Unit)?, clickLabel: String, modifier: Modifier, lead: @Composable () -> Unit) {
    val c = Orbit.colors
    val interaction = remember { MutableInteractionSource() }
    Row(
        modifier.pressScale(interaction).heightIn(min = 40.dp).clip(PillShape)
            .then(if (onClick != null) Modifier.clickable(interaction, ripple(), role = Role.Button, onClickLabel = clickLabel, onClick = onClick) else Modifier)
            .semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite }
            .padding(horizontal = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(16.dp), contentAlignment = Alignment.Center) { lead() }
        Spacer(Modifier.width(6.dp))
        AnimatedContent(text, transitionSpec = { fadeIn(tween(160)) togetherWith fadeOut(tween(120)) }, label = "homeLine") { t ->
            Text(t, style = MaterialTheme.typography.bodyMedium, color = c.muted, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        if (onClick != null) {
            Spacer(Modifier.width(2.dp))
            Glyph(R.drawable.ic_chevron_right, c.faint, 16.dp)
        }
    }
}

/** No devices to draw: placeholder cards while the first sync runs, else a way to add one (pairing has its own card). */
@Composable
private fun EmptyBody(g: GlanceState, cb: HomeCallbacks) {
    val c = Orbit.colors
    Box(Modifier.fillMaxSize().padding(horizontal = 16.dp), contentAlignment = Alignment.Center) {
        when {
            g.loading -> Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                repeat(2) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        repeat(2) {
                            // Static placeholders: no shimmer loop.
                            Row(
                                Modifier.weight(1f).heightIn(min = 64.dp).clip(ButtonShape).background(c.surface).padding(horizontal = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                OrbitRing(RingModel(1f, thin = true, tone = RingTone.Offline, online = false, charging = false), null, 44.dp)
                                Spacer(Modifier.width(12.dp))
                                Box(Modifier.width(72.dp).height(12.dp).clip(PillShape).background(c.raised))
                            }
                        }
                    }
                }
            }
            !g.noPcs -> NoticeCard("No devices to show yet. Pair a PC or add a device.", "Add", cb.scan, icon = R.drawable.ic_plus)
        }
    }
}

/** The one-time tip under the devices. */
@Composable
private fun HoldHint(onClose: () -> Unit, modifier: Modifier) {
    val c = Orbit.colors
    Row(
        modifier.padding(horizontal = 16.dp).fillMaxWidth().clip(ButtonShape).background(c.surface).padding(start = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Glyph(R.drawable.ic_help, c.muted, 16.dp)
        Spacer(Modifier.width(10.dp))
        Text("Tap a device to open it. Hold it for quick actions.", style = MaterialTheme.typography.bodySmall, color = c.muted, modifier = Modifier.weight(1f))
        IconBtn(R.drawable.ic_close, "Hide tip", onClose, tint = c.muted)
    }
}

/** "More ⌄" at the bottom of the top view: tap scrolls to the detailed sections; on open the chevron nudges down twice. */
@Composable
private fun MoreHint(onClick: () -> Unit, play: Boolean, order: Int) {
    val c = Orbit.colors
    val interaction = remember { MutableInteractionSource() }
    val nudge = remember { Animatable(0f) }
    LaunchedEffect(Unit) {
        if (!play) return@LaunchedEffect
        delay(order * STAGGER_MS + 600L)
        repeat(2) {
            nudge.animateTo(1f, tween(200))
            nudge.animateTo(0f, OrbitSprings.bouncy())
        }
    }
    Box(Modifier.fillMaxWidth().padding(top = 8.dp, bottom = 8.dp), contentAlignment = Alignment.Center) {
        Row(
            Modifier.settleIn(play, order).pressScale(interaction).heightIn(min = 44.dp).clip(PillShape).background(c.surface)
                .clickable(interaction, ripple(), role = Role.Button, onClickLabel = "Show more", onClick = onClick)
                .semantics(mergeDescendants = true) { contentDescription = "More: what needs you, shortcuts and every device" }
                .padding(start = 18.dp, end = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text("More", style = MaterialTheme.typography.labelLarge, color = c.text)
            Spacer(Modifier.width(6.dp))
            Glyph(
                R.drawable.ic_chevron_right, c.muted, 16.dp,
                Modifier.graphicsLayer { translationY = nudge.value * 4.dp.toPx() }.graphicsLayer { rotationZ = 90f },
            )
        }
    }
}

// ---- Simple ----

/** One card per device (ring, name, one short line), two per row, "+N more" past [HomeGlance.TOP_MAX]. */
@Composable
private fun SimpleView(
    devices: List<Device>, badges: Map<String, HomeGlance.Badge>, data: HomeData, tiles: TileCallbacks, toList: () -> Unit,
    narrow: Boolean, play: Boolean,
) {
    val cut = HomeGlance.overflow(devices.size)
    // One device (or a narrow screen, big fonts): one card per row; else two.
    val cols = if (narrow || devices.size == 1) 1 else 2
    // Centred while it fits; scrolls on its own (inside the screen-high top view) when it doesn't (big fonts, banners).
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Column(
            Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            val cells: List<Device?> = devices.take(cut.shown) + if (cut.more > 0) listOf(null) else emptyList()
            cells.chunked(cols).forEachIndexed { r, row ->
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    row.forEachIndexed { i, d ->
                        val order = 3 + r * cols + i
                        val m = Modifier.weight(1f)
                        if (d == null) MoreCard(cut.more, toList, order, play, m)
                        else key(d.id) { DeviceCard(d, badges[d.id], data.signals[d.id], tiles, order, play, m) }
                    }
                    if (row.size < cols) Spacer(Modifier.weight(1f))
                }
            }
        }
    }
}

/** Ring (battery arc, bolt while charging, badge), name and one line. Tap opens it, long-press = radial menu. */
@Composable
private fun DeviceCard(d: Device, badge: HomeGlance.Badge?, signal: RingSignal?, tiles: TileCallbacks, order: Int, play: Boolean, modifier: Modifier) {
    val c = Orbit.colors
    val context = LocalContext.current
    val interaction = remember { MutableInteractionSource() }
    var ringBox by remember { mutableStateOf<LayoutCoordinates?>(null) }
    val findHub = Tags.isFindHub(d)
    val model = ringModel(d)
    val icon = remember(d.id) { OwnTags.iconOf(context, d) } ?: Kinds.icon(d.kind)
    val lit = model.online || findHub
    val pending = d.pending?.takeIf { d.online && it.action.isNotBlank() } != null
    Row(
        modifier.settleIn(play, order).pressScale(interaction).heightIn(min = 64.dp).clip(ButtonShape).background(c.surface)
            .deviceGestures(d, tiles, interaction) { ringBox?.takeIf { it.isAttached }?.boundsInRoot()?.center ?: Offset.Zero }
            .semantics(mergeDescendants = true) {
                contentDescription = (listOf(HomeGlance.deviceDescription(d)) + badge?.labels.orEmpty()).joinToString(", ")
            }
            .padding(start = 10.dp, end = 12.dp, top = 10.dp, bottom = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        DeviceRing(
            if (findHub) FIND_HUB_RING else model, icon, 44.dp, badge?.count ?: 0, Modifier.onGloballyPositioned { ringBox = it }, signal,
            drawInMs = if (play) order * STAGGER_MS + ARC_LAG_MS else -1,
        )
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(d.name, style = MaterialTheme.typography.titleSmall, color = if (lit) c.text else c.muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(
                if (findHub) "In Find Hub" else HomeGlance.deviceLine(d), style = MaterialTheme.typography.bodySmall.merge(Tabular),
                color = when {
                    pending -> c.warn
                    !lit -> c.faint
                    HomeGlance.charging(d) -> c.live
                    d.battery != null -> batteryColor(d.battery).takeIf { it != c.text } ?: c.muted
                    else -> c.muted
                },
                maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

/** "+N more": the devices past [HomeGlance.TOP_MAX] are in the full list below. */
@Composable
private fun MoreCard(more: Int, onClick: () -> Unit, order: Int, play: Boolean, modifier: Modifier) {
    val c = Orbit.colors
    val interaction = remember { MutableInteractionSource() }
    Box(
        modifier.settleIn(play, order).pressScale(interaction).heightIn(min = 64.dp).clip(ButtonShape).background(c.raised)
            .clickable(interaction, ripple(), role = Role.Button, onClickLabel = "Show all devices", onClick = onClick)
            .semantics(mergeDescendants = true) { contentDescription = "$more more devices" },
        contentAlignment = Alignment.Center,
    ) { Text("+$more more", style = MaterialTheme.typography.titleSmall, color = c.text) }
}

// ---- Rings ----

/**
 * Orbit in the middle (a ring of how many devices are online), the devices evenly around it from 12 o'clock clockwise
 * (TalkBack reads them in that order after the centre). Each bubble is the device's ring with its badge. Callers check
 * [HomeGlance.ringFits] first.
 */
@Composable
private fun RingView(
    summary: HomeGlance.Summary, devices: List<Device>, badges: Map<String, HomeGlance.Badge>, data: HomeData,
    tiles: TileCallbacks, toList: () -> Unit, size: Dp, fontScale: Float, play: Boolean,
) {
    val c = Orbit.colors
    val cut = HomeGlance.overflow(devices.size)
    val label = HomeGlance.ringLabel(fontScale)
    val geo = HomeGlance.ringGeometry(size.value, cut.slots, label)
    val points = HomeGlance.ringPoints(cut.slots)
    val centre = rememberSettle(play, 0)
    val onlineRing = RingModel(
        if (summary.count == 0) 0f else (summary.online.toFloat() / summary.count).coerceAtLeast(0.02f), thin = false,
        tone = RingTone.Live, online = summary.online > 0, charging = false,
    )

    Box(Modifier.size(size).semantics { isTraversalGroup = true }, contentAlignment = Alignment.Center) {
        Box(
            Modifier.size(geo.centre.dp).settle(centre)
                .semantics(mergeDescendants = true) {
                    traversalIndex = -1f
                    heading()
                    contentDescription = "${summary.headline}, ${summary.detail}"
                    liveRegion = LiveRegionMode.Polite
                },
            contentAlignment = Alignment.Center,
        ) {
            Box(Modifier.fillMaxSize().padding(6.dp).clip(CircleShape).background(c.surface))
            OrbitRing(onlineRing, null, geo.centre.dp, ambient = false, drawInMs = if (play) ARC_LAG_MS else -1)
            Column(Modifier.padding(20.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                LogoTile(30.dp)
                Spacer(Modifier.height(8.dp))
                Text(
                    summary.centre, style = MaterialTheme.typography.labelLarge.merge(Tabular), color = c.text,
                    textAlign = TextAlign.Center, maxLines = 2, overflow = TextOverflow.Ellipsis,
                )
            }
        }
        devices.take(cut.shown).forEachIndexed { i, d ->
            val (x, y) = points[i]
            key(d.id) {
                val enter = rememberSettle(play, 1 + i)
                RingBubble(
                    d, badges[d.id], data.signals[d.id], tiles, geo.bubble.dp, label.dp, drawInMs = if (play) (1 + i) * STAGGER_MS + ARC_LAG_MS else -1,
                    Modifier.offset { ringOffset(x, y, geo.radius * (0.8f + 0.2f * enter.value)) }
                        .graphicsLayer { alpha = enter.value.coerceIn(0f, 1f) }.semantics { traversalIndex = i.toFloat() },
                )
            }
        }
        if (cut.more > 0) {
            val (x, y) = points[cut.shown]
            val enter = rememberSettle(play, 1 + cut.shown)
            MoreBubble(
                cut.more, geo.bubble.dp, label.dp, toList,
                Modifier.offset { ringOffset(x, y, geo.radius * (0.8f + 0.2f * enter.value)) }
                    .graphicsLayer { alpha = enter.value.coerceIn(0f, 1f) }.semantics { traversalIndex = cut.shown.toFloat() },
            )
        }
    }
}

/** Where a bubble's cell (bubble + name) sits: its centre on the circle of [radiusDp] at unit direction ([x], [y]). */
private fun androidx.compose.ui.unit.Density.ringOffset(x: Float, y: Float, radiusDp: Float) =
    androidx.compose.ui.unit.IntOffset((x * radiusDp).dp.roundToPx(), (y * radiusDp).dp.roundToPx())

@Composable
private fun RingBubble(
    d: Device, badge: HomeGlance.Badge?, signal: RingSignal?, tiles: TileCallbacks, size: Dp, label: Dp, drawInMs: Int, modifier: Modifier,
) {
    val c = Orbit.colors
    val context = LocalContext.current
    val interaction = remember { MutableInteractionSource() }
    var ringBox by remember { mutableStateOf<LayoutCoordinates?>(null) }
    val icon = remember(d.id) { OwnTags.iconOf(context, d) } ?: Kinds.icon(d.kind)
    val findHub = Tags.isFindHub(d)
    val model = ringModel(d)
    Column(
        modifier.width(size + 20.dp).pressScale(interaction)
            .deviceGestures(d, tiles, interaction) { ringBox?.takeIf { it.isAttached }?.boundsInRoot()?.center ?: Offset.Zero }
            .semantics(mergeDescendants = true) {
                contentDescription = (listOf(HomeGlance.deviceDescription(d)) + badge?.labels.orEmpty()).joinToString(", ")
            },
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        DeviceRing(
            if (findHub) FIND_HUB_RING else model, icon, size, badge?.count ?: 0, Modifier.onGloballyPositioned { ringBox = it }, signal,
            drawInMs = drawInMs, backdrop = true,
        )
        Text(
            d.name, style = MaterialTheme.typography.labelSmall, color = if (model.online || findHub) c.text else c.muted, textAlign = TextAlign.Center,
            maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.fillMaxWidth().height(label),
        )
    }
}

@Composable
private fun MoreBubble(more: Int, size: Dp, label: Dp, onClick: () -> Unit, modifier: Modifier) {
    val c = Orbit.colors
    val interaction = remember { MutableInteractionSource() }
    Column(
        modifier.width(size + 20.dp).pressScale(interaction)
            .clickable(interaction, null, role = Role.Button, onClickLabel = "Show all devices", onClick = onClick)
            .semantics(mergeDescendants = true) { contentDescription = "$more more devices" },
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(Modifier.size(size).padding(size * 0.09f).clip(CircleShape).background(c.raised), contentAlignment = Alignment.Center) {
            Text("+$more", style = MaterialTheme.typography.titleMedium.merge(Tabular), color = c.text)
        }
        Spacer(Modifier.height(label))
    }
}

// ---- shared ----

/**
 * The opening stagger's progress for the part at [order] (0 → 1 with the smooth spring after order × [STAGGER_MS]);
 * already 1 when [play] is false. Read only in layout / draw lambdas, so the stagger never recomposes the page.
 */
@Composable
private fun rememberSettle(play: Boolean, order: Int): Animatable<Float, AnimationVector1D> {
    val p = remember { Animatable(if (play) 0f else 1f) }
    LaunchedEffect(Unit) {
        if (p.value >= 1f) return@LaunchedEffect
        delay(order.toLong() * STAGGER_MS)
        p.animateTo(1f, OrbitSprings.smooth())
    }
    return p
}

/** Fades and lifts in with [p] (12 dp). */
private fun Modifier.settle(p: Animatable<Float, AnimationVector1D>): Modifier = graphicsLayer {
    alpha = p.value.coerceIn(0f, 1f)
    translationY = (1f - p.value) * 12.dp.toPx()
}

@Composable
private fun Modifier.settleIn(play: Boolean, order: Int): Modifier = settle(rememberSettle(play, order))

/**
 * Tap opens [d]; long-press opens the radial menu around [center] (root coordinates) and a drag picks an action. TalkBack
 * gets "Show actions" and one custom action per radial item instead of the drag. [interaction]: the caller's press scale
 * shares it (cards, bubbles); without one the press shows as a ripple (list rows).
 */
@Composable
internal fun Modifier.deviceGestures(d: Device, cb: TileCallbacks, interaction: MutableInteractionSource? = null, center: () -> Offset): Modifier {
    val haptics = rememberHaptics()
    val source = interaction ?: remember { MutableInteractionSource() }
    var box by remember { mutableStateOf<LayoutCoordinates?>(null) }
    val device by rememberUpdatedState(d)
    val callbacks by rememberUpdatedState(cb)
    val centre by rememberUpdatedState(center)
    val radialActions = DeviceUi.radialActions(d)
    return this.onGloballyPositioned { box = it }
        .clickable(source, if (interaction == null) ripple() else null, role = Role.Button, onClickLabel = "Open ${d.name}") { cb.open(d) }
        .pointerInput(d.id) {
            // After the long-press the drag is the menu's: it consumes every move, so the list doesn't scroll.
            detectDragGesturesAfterLongPress(
                onDragStart = { haptics.long(); callbacks.radialOpen(device, centre()) },
                onDrag = { change, _ ->
                    change.consume()
                    box?.takeIf { it.isAttached }?.let { callbacks.radialDrag(it.localToRoot(change.position)) }
                },
                onDragEnd = { callbacks.radialRelease() },
                onDragCancel = { callbacks.radialRelease() },
            )
        }
        .semantics {
            onLongClick("Show actions") { cb.radialOpen(d, center()); true }
            customActions = radialActions.map { a -> CustomAccessibilityAction("${DeviceUi.label(d, a)} ${d.name}") { cb.run(d, a); true } }
        }
}

/** Scrolls until the item with [key] is on screen, then puts it at the top (status line, "+N" → their section). */
private suspend fun LazyListState.scrollToKey(key: Any, reduced: Boolean) {
    repeat(30) {
        layoutInfo.visibleItemsInfo.firstOrNull { it.key == key }?.let { hit ->
            if (reduced) scrollToItem(hit.index) else animateScrollToItem(hit.index)
            return
        }
        if (!canScrollForward) return
        scrollBy(layoutInfo.viewportSize.height * 0.8f)
    }
}

/** Settings → Appearance: Home's top view. Lives here so the settings page only places it. */
@Composable
internal fun HomeStyleRow(prefs: UiPrefs) {
    val c = Orbit.colors
    val style by prefs.homeStyle.collectAsStateWithLifecycle()
    Column(Modifier.fillMaxWidth().then(settingHighlight("Home style")).padding(horizontal = 16.dp, vertical = 12.dp)) {
        Text("Home style", style = MaterialTheme.typography.titleSmall, color = c.text)
        Text(
            when (style) {
                UiPrefs.HOME_RING -> "Your devices around Orbit, with a badge when something needs you"
                else -> "Your devices as cards: battery, charging and what needs you"
            } + ". Scroll down on Home for shortcuts and every device.",
            style = MaterialTheme.typography.bodySmall, color = c.muted,
        )
        Spacer(Modifier.height(10.dp))
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            listOf(UiPrefs.HOME_SIMPLE to "Simple", UiPrefs.HOME_RING to "Rings").forEach { (id, label) ->
                Box(Modifier.weight(1f)) { TextChip(label, selected = style == id) { prefs.setHomeStyle(id) } }
            }
        }
    }
}

