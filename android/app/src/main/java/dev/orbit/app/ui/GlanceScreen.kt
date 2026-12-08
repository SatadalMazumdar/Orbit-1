// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import androidx.compose.foundation.background
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.AnimationVector1D
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.Velocity
import kotlinx.coroutines.launch
import kotlin.math.roundToInt
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.windowInsetsTopHeight
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyItemScope
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.animation.core.tween
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.orbit.app.R
import dev.orbit.app.agent.AgentInbox
import dev.orbit.app.tags.FindHub
import dev.orbit.app.tags.OwnTags
import dev.orbit.shared.Actions
import dev.orbit.shared.AgentItem
import dev.orbit.shared.AgentMsgs
import dev.orbit.shared.Device
import dev.orbit.shared.Format
import dev.orbit.shared.Kinds
import dev.orbit.shared.QuickAction
import dev.orbit.shared.Tags
import java.time.LocalTime

/** Key of the "Devices" label: the status line, "+N" and the Rings "+N" scroll to it. */
internal const val GLANCE_DEVICES = "devices-label"

/** What Home works out from [HomeData] (and the agent inbox), shared by the top view and the sections below it. */
@Stable
internal class GlanceState(
    val noPcs: Boolean,
    val loading: Boolean,
    val problem: Problem?,
    val unread: Int,
    val waiting: List<AgentItem>,
    val hero: Device?,
    val others: List<Device>,
    val leftBehind: Set<String>,
    val attention: List<HomeGlance.Attention>,
    val status: HomeGlance.Status,
    val greeting: String,
)

@Composable
internal fun rememberGlanceState(data: HomeData): GlanceState {
    val state = data.state
    val settings = data.settings
    val context = LocalContext.current
    val noPcs = settings?.agents?.isEmpty() == true
    val loading = !noPcs && state.lastSyncAt == null && state.visible.none { it.agent }
    val appContext = context.applicationContext
    val problem = remember(state.lastSyncAt, state.agentErrors, settings?.lanEnabled, settings?.agents) {
        connectionProblem(appContext, state, settings)
    }
    val inbox by AgentInbox.get(context).state.collectAsStateWithLifecycle()
    val waiting = remember(inbox.items) { AgentMsgs.waiting(inbox.items) }
    val visible = state.visible
    val hero = remember(visible) { HomeGlance.hero(visible) }
    val others = remember(visible, hero?.id) { HomeGlance.others(visible, hero?.id) }
    val leftBehind = remember(visible, settings) { visible.filter { HomeGlance.isLeftBehind(it, state.selfId, settings) }.map { it.id }.toSet() }
    val attention = remember(visible, waiting, leftBehind) { HomeGlance.attention(visible, state.selfId, waiting, leftBehind) }
    val status = HomeGlance.status(visible, state.selfId, noPcs, loading)
    // Read once per sync: the greeting follows the day without a ticking clock.
    val greeting = remember(state.lastSyncAt) { HomeGlance.greeting(LocalTime.now().hour) }
    return GlanceState(noPcs, loading, problem, inbox.unread, waiting, hero, others, leftBehind, attention, status, greeting)
}

/**
 * What Home keeps while another screen is open (MainActivity holds it): the scroll position, so Back from a device
 * lands where the user left, and whether the opening motion already played (once per app start, not on every return).
 */
@Stable
class HomeMemory(val list: LazyListState) {
    var settled by mutableStateOf(false)
}

@Composable
fun rememberHomeMemory(): HomeMemory {
    val list = rememberLazyListState()
    return remember { HomeMemory(list) }
}

/**
 * Home (REDESIGN 4.2), what Orbit opens on: a calm screen-high top view (HomeTop: the greeting, one status line and the
 * devices as Simple cards or Rings, Settings → Appearance → Home style), then one scroll down what needs the user, the
 * main PC with its most used actions as big buttons, Shortcuts, every device as a one-line row and Agents / Notes. The
 * player floats at the bottom while any device has a media session. Pull down past the top opens the palette.
 */
@Composable
fun GlanceScreen(data: HomeData, cb: HomeCallbacks, radial: RadialState, banner: (@Composable () -> Unit)?, memory: HomeMemory) {
    val c = Orbit.colors
    val reduced = Orbit.reducedMotion
    val context = LocalContext.current
    val style by remember { UiPrefs.get(context) }.homeStyle.collectAsStateWithLifecycle()
    val g = rememberGlanceState(data)
    val list = memory.list
    val players = remember(data.state) { mediaDevices(data.state) }
    // The opening stagger plays once; read at the first composition so it is not cut off when [settled] flips.
    val play = remember { !memory.settled && !reduced }
    LaunchedEffect(Unit) { memory.settled = true }
    val pull = rememberPullToSearch(cb.palette)

    Box(Modifier.fillMaxSize().background(c.bg)) {
        PullHint(pull.offset.value, pull.threshold)
        LazyColumn(
            Modifier.fillMaxSize().nestedScroll(pull.connection).graphicsLayer { translationY = pull.offset.value * 0.6f },
            list, verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item("top") {
                HomeTop(style, g, data, cb, banner, list, play, playerShown = players.isNotEmpty(), Modifier.fillParentMaxHeight())
            }
            glanceSections(g, data, cb, reduced)
            // Room so the pinned player never covers the last row.
            item("end") { Spacer(Modifier.navigationBarsPadding().height(if (players.isNotEmpty()) PLAYER_ROOM else 16.dp)) }
        }
        // Scrolled content goes under the status bar, not through its icons.
        Box(Modifier.fillMaxWidth().windowInsetsTopHeight(WindowInsets.statusBars).background(c.bg))
        Column(Modifier.align(Alignment.BottomCenter).fillMaxWidth().navigationBarsPadding().padding(bottom = 8.dp)) {
            UndoSnackbar(data.undo, cb.undo)
            ToastHost(data.toast, Modifier.align(Alignment.CenterHorizontally))
            if (players.isNotEmpty()) FloatingPlayer(players, data.state.selfId, data.busy, cb.media)
        }
        RadialMenuOverlay(radial, radial.device?.let { data.signals[it.id] }, cb.radialPick)
    }
}

/** Pull-to-search: overscroll at the top accumulates in [offset]; past [threshold] the palette opens on release. */
private class PullToSearch(val offset: Animatable<Float, AnimationVector1D>, val threshold: Float, val connection: NestedScrollConnection)

@Composable
private fun rememberPullToSearch(onOpen: () -> Unit): PullToSearch {
    val reduced = Orbit.reducedMotion
    val threshold = with(LocalDensity.current) { 88.dp.toPx() }
    val pull = remember { Animatable(0f) }
    val scope = rememberCoroutineScope()
    val open by rememberUpdatedState(onOpen)
    val haptics = rememberHaptics()
    return remember(threshold, reduced) {
        PullToSearch(pull, threshold, object : NestedScrollConnection {
            var armed = false
            override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
                if (pull.value > 0f && available.y < 0f) {
                    val used = maxOf(available.y, -pull.value)
                    scope.launch { pull.snapTo(pull.value + used) }
                    return Offset(0f, used)
                }
                return Offset.Zero
            }

            override fun onPostScroll(consumed: Offset, available: Offset, source: NestedScrollSource): Offset {
                if (source == NestedScrollSource.UserInput && available.y > 0f) {
                    val next = pull.value + available.y * 0.5f
                    scope.launch { pull.snapTo(next) }
                    val nowArmed = next >= threshold
                    if (nowArmed && !armed) haptics.tick()
                    armed = nowArmed
                    return Offset(0f, available.y)
                }
                return Offset.Zero
            }

            override suspend fun onPreFling(available: Velocity): Velocity {
                if (pull.value <= 0f) return Velocity.Zero
                val go = pull.value >= threshold
                armed = false
                if (go) open()
                pull.animateTo(0f, if (reduced) tween(120) else OrbitSprings.smooth())
                return available
            }
        })
    }
}

@Composable
private fun PullHint(pull: Float, threshold: Float) {
    if (pull <= 0f) return
    val c = Orbit.colors
    val frac = (pull / threshold).coerceIn(0f, 1f)
    Row(
        Modifier.fillMaxWidth().statusBarsPadding().padding(top = 8.dp).offset { IntOffset(0, (pull * 0.2f).roundToInt()) }.graphicsLayer { alpha = frac },
        horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(
            Modifier.clip(PillShape).background(if (frac >= 1f) c.accent else c.surface).padding(horizontal = 14.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Glyph(R.drawable.ic_search, if (frac >= 1f) c.accentText else c.muted, 16.dp)
            Spacer(Modifier.width(8.dp))
            Text(if (frac >= 1f) "Release to search" else "Pull to search", style = MaterialTheme.typography.labelMedium,
                color = if (frac >= 1f) c.accentText else c.muted)
        }
    }
}

/**
 * The sections one scroll below the top view: what needs the user, the hero PC, Shortcuts, the devices list and
 * Agents / Notes.
 */
private fun LazyListScope.glanceSections(g: GlanceState, data: HomeData, cb: HomeCallbacks, reduced: Boolean) {
    val state = data.state
    val hero = g.hero
    if (g.attention.isNotEmpty()) {
        padded("attention-label", reduced) { SectionLabel("Needs you") }
        items(g.attention, key = { it.key }) { a ->
            Box(motion(reduced).padding(horizontal = 16.dp)) { AttentionCard(a, cb) }
        }
    }

    when {
        hero != null -> padded("hero", reduced) {
            HeroCard(hero, meta(hero, state), data, cb)
        }
        g.loading -> padded("hero-loading", reduced) { SkeletonTile() }
    }

    if (!g.noPcs || data.pins.isNotEmpty()) {
        padded("shortcuts-label", reduced) { SectionLabel("Shortcuts") }
        // ShortcutsRow pads itself so its chips scroll edge to edge.
        item("shortcuts") { ShortcutsRow(data.pins, state, data.busy, data.feedback, cb.shortcuts) }
    }

    if (g.others.isNotEmpty()) {
        padded(GLANCE_DEVICES, reduced) { SectionLabel(if (hero != null) "Other devices" else "Devices") }
        padded("devices", reduced) {
            val c = Orbit.colors
            Column(Modifier.fillMaxWidth().clip(TileShape).background(c.surface)) {
                g.others.forEachIndexed { i, d ->
                    if (i > 0) Box(Modifier.fillMaxWidth().padding(start = 74.dp).height(1.dp).background(c.line))
                    DeviceRow(
                        d, meta(d, state), data.signals[d.id],
                        tileNotice(d, d.id in g.leftBehind, onCancel = { cb.cancelPending(d) }, onWithMe = { cb.withMe(d) }),
                        isSelf = d.id == state.selfId, cb = cb.tiles,
                    )
                }
            }
        }
    }

    if (!g.noPcs) padded("places", reduced) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            GhostButton(if (g.unread > 0) "Agents · ${g.unread}" else "Agents", cb.agents, Modifier.weight(1f), icon = R.drawable.ic_sparkles)
            GhostButton("Notes", cb.notes, Modifier.weight(1f), icon = R.drawable.ic_notes)
        }
    }
}

/** A list item with the page's 16 dp side margin and the list's placement / fade motion. */
private fun LazyListScope.padded(key: String, reduced: Boolean, content: @Composable LazyItemScope.() -> Unit) =
    item(key) { Box(motion(reduced).padding(horizontal = 16.dp)) { content() } }

/** List motion (REDESIGN 4.4): placement spring + fade, none with reduced motion. */
private fun LazyItemScope.motion(reduced: Boolean): Modifier =
    if (reduced) Modifier.animateItem(fadeInSpec = null, placementSpec = null, fadeOutSpec = null)
    else Modifier.animateItem(fadeInSpec = tween(220), placementSpec = OrbitSprings.smooth(), fadeOutSpec = tween(150))

/** The main PC: ring, name, how it's connected, and its most used actions as big buttons (no long-press needed). */
@Composable
private fun HeroCard(d: Device, meta: String, data: HomeData, cb: HomeCallbacks) {
    val c = Orbit.colors
    val haptics = rememberHaptics()
    val interaction = remember { MutableInteractionSource() }
    val actions = HomeGlance.heroActions(d)
    val pending = d.pending?.takeIf { d.online && it.action.isNotBlank() }
    Column(Modifier.fillMaxWidth().clip(TileShape).background(c.surface)) {
        Row(
            Modifier.fillMaxWidth().clickable(interaction, null, role = Role.Button, onClickLabel = "Open ${d.name}") { cb.tiles.open(d) }
                .semantics {
                    stateDescription = listOf(if (ringModel(d).online) "online" else "offline", Format.batteryLabel(d).replace("%", " percent"))
                        .filter { it.isNotBlank() }.joinToString(", ")
                }
                .padding(start = 16.dp, end = 8.dp, top = 16.dp, bottom = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            DeviceRing(ringModel(d), Kinds.icon(d.kind), 64.dp, 0, Modifier.shared("ring-${d.id}"), data.signals[d.id], hero = true)
            Spacer(Modifier.width(14.dp))
            Column(Modifier.weight(1f)) {
                Text(
                    d.name, style = MaterialTheme.typography.titleLarge, color = if (d.online) c.text else c.muted,
                    maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.shared("name-${d.id}"),
                )
                Text(
                    pending?.let { p -> Actions.pendingVerb(p.action) + (p.atInstant?.let { " " + Format.clock(it) } ?: "") } ?: meta,
                    style = MaterialTheme.typography.bodySmall.merge(Tabular), color = if (pending != null) c.warn else c.muted,
                    maxLines = 2, overflow = TextOverflow.Ellipsis,
                )
            }
            val battery = Format.batteryLabel(d)
            if (battery.isNotEmpty()) Text(
                battery, style = MaterialTheme.typography.labelMedium.merge(Tabular),
                color = if (!d.online) c.faint else if (d.battery?.charging == true) c.live else batteryColor(d.battery),
                modifier = Modifier.padding(horizontal = 4.dp),
            )
            Glyph(R.drawable.ic_chevron_right, c.faint, 18.dp)
        }
        Row(Modifier.fillMaxWidth().padding(start = 12.dp, end = 12.dp, bottom = 12.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            actions.forEach { a ->
                if (a == HomeGlance.CLIPBOARD) {
                    val key = MainViewModel.quickKey(QuickAction.SendClipboard)
                    val fb = data.feedback[key]
                    HeroButton(
                        "Clipboard", "Send clipboard to your PCs",
                        when (fb?.ok) { true -> R.drawable.ic_check; false -> R.drawable.ic_close; null -> R.drawable.ic_clipboard },
                        busy = key in data.busy, Modifier.weight(1f),
                    ) { haptics.press(); cb.shortcuts.runQuick(QuickAction.SendClipboard) }
                } else {
                    val label = DeviceUi.label(d, a)
                    HeroButton(label, "$label ${d.name}", DeviceUi.icon(d, a), busy = false, Modifier.weight(1f)) {
                        haptics.press(); cb.tiles.run(d, a)
                    }
                }
            }
            // Offline: Wake when it can, and always a way to look again (the card must never be a dead end).
            if (!d.online) HeroButton(
                if (data.retrying) "Trying…" else "Retry", "Check again whether ${d.name} is online", R.drawable.ic_refresh,
                busy = data.retrying, Modifier.weight(1f), onClick = cb.refresh,
            )
        }
    }
}

/** A big square-ish action: icon over a label, full 48 dp+ target, the label wraps to two lines with large fonts. */
@Composable
private fun HeroButton(label: String, description: String, icon: Int, busy: Boolean, modifier: Modifier, onClick: () -> Unit) {
    val c = Orbit.colors
    val interaction = remember { MutableInteractionSource() }
    Column(
        modifier.heightIn(min = 76.dp).pressScale(interaction).clip(ButtonShape).background(c.raised)
            .clickable(interaction, null, enabled = !busy, role = Role.Button, onClickLabel = label, onClick = onClick)
            .semantics(mergeDescendants = true) { contentDescription = description }
            .padding(horizontal = 4.dp, vertical = 12.dp),
        horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center,
    ) {
        Box(Modifier.size(24.dp), contentAlignment = Alignment.Center) {
            if (busy) CircularProgressIndicator(Modifier.size(18.dp), color = c.muted, strokeWidth = 2.dp)
            else Glyph(icon, c.text, 22.dp)
        }
        Spacer(Modifier.height(6.dp))
        Text(label, style = MaterialTheme.typography.labelMedium, color = c.text, maxLines = 2, textAlign = TextAlign.Center, overflow = TextOverflow.Ellipsis)
    }
}

/** One line of the devices list: tap opens it, long-press opens the radial menu (as on the cards above). */
@Composable
private fun DeviceRow(d: Device, meta: String, signal: RingSignal?, notice: TileNotice?, isSelf: Boolean, cb: TileCallbacks) {
    val c = Orbit.colors
    val haptics = rememberHaptics()
    val context = LocalContext.current
    var ringBox by remember { mutableStateOf<LayoutCoordinates?>(null) }
    val findHub = Tags.isFindHub(d)
    val tagIcon = remember(d.id) { OwnTags.iconOf(context, d) }
    val model = ringModel(d)
    val lit = model.online || findHub
    val primary = DeviceUi.primaryAction(d)

    Row(
        Modifier.fillMaxWidth().heightIn(min = 72.dp)
            .deviceGestures(d, cb) { ringBox?.takeIf { it.isAttached }?.boundsInRoot()?.center ?: Offset.Zero }
            .semantics {
                stateDescription = listOf(if (model.online) "online" else "offline", Format.batteryLabel(d).replace("%", " percent"))
                    .filter { it.isNotBlank() }.joinToString(", ")
            }
            .padding(start = 14.dp, end = 4.dp, top = 8.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        DeviceRing(
            if (findHub) FIND_HUB_RING else model,
            tagIcon ?: Kinds.icon(d.kind), 44.dp, 0, Modifier.onGloballyPositioned { ringBox = it }.shared("ring-${d.id}"), signal,
        )
        Spacer(Modifier.width(16.dp))
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    d.name, style = MaterialTheme.typography.titleSmall, color = if (lit) c.text else c.muted,
                    maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false).shared("name-${d.id}"),
                )
                if (isSelf) {
                    Spacer(Modifier.width(6.dp))
                    Glyph(R.drawable.ic_phone, c.faint, 12.dp, description = "This phone")
                }
            }
            Text(
                notice?.text ?: if (findHub) "In Find Hub" else meta, style = MaterialTheme.typography.bodySmall.merge(Tabular),
                color = if (notice?.warn == true) c.warn else c.muted, maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
        }
        val battery = Format.batteryLabel(d)
        if (battery.isNotEmpty()) Text(
            battery, style = MaterialTheme.typography.labelMedium.merge(Tabular),
            color = when {
                !model.online -> c.faint
                d.battery?.charging == true -> c.live
                d.battery == null -> c.muted
                else -> batteryColor(d.battery)
            },
            modifier = Modifier.padding(start = 8.dp),
        )
        val noticeAction = notice?.action
        when {
            noticeAction != null -> TextBtn(noticeAction.first, noticeAction.second, color = c.warn)
            findHub -> IconBtn(R.drawable.ic_radar, "Find ${d.name}", { haptics.press(); FindHub.open(context) }, tint = c.text)
            primary != null -> IconBtn(
                DeviceUi.icon(d, primary), "${DeviceUi.label(d, primary)} ${d.name}", { haptics.press(); cb.run(d, primary) },
                tint = if (signal?.pulse == RingPulse.Pending) c.muted else c.text,
            )
            else -> Spacer(Modifier.width(48.dp))
        }
    }
}

/** One "Needs you" card: what happened in a line, one button that deals with it. */
@Composable
private fun AttentionCard(a: HomeGlance.Attention, cb: HomeCallbacks) {
    when (a) {
        is HomeGlance.Attention.Questions -> {
            val m = a.first.msg
            val what = m.title.ifBlank { m.body.lineSequence().firstOrNull().orEmpty() }.take(80)
            Notice(
                R.drawable.ic_sparkles, if (a.count == 1) "An agent is asking" else "${a.count} agent questions are waiting",
                listOf(what, a.first.pcName).filter { it.isNotBlank() }.joinToString(" · "), "Answer", cb.agents, tint = Orbit.colors.accent,
            )
        }
        is HomeGlance.Attention.Pending -> {
            val p = a.device.pending ?: return
            val at = p.atInstant?.let { " at " + Format.clock(it) } ?: ""
            Notice(R.drawable.ic_power, "${a.device.name}: ${Actions.pendingVerb(p.action).lowercase()}$at", "Tap Cancel to keep it on",
                "Cancel", { cb.cancelPending(a.device) }, tint = Orbit.colors.warn)
        }
        is HomeGlance.Attention.LeftBehind -> Notice(
            R.drawable.ic_map_pin, "${a.device.name} left behind?", Format.lastSeen(a.device).ifEmpty { "Not connected" },
            "With me", { cb.withMe(a.device) }, tint = Orbit.colors.warn,
        )
        is HomeGlance.Attention.LowBattery -> Notice(
            R.drawable.ic_battery_low, "${a.device.name} is at ${a.level}%", "Charge it soon", "Open", { cb.tiles.open(a.device) },
            tint = Orbit.colors.warn,
        )
    }
}

@Composable
private fun Notice(icon: Int, title: String, text: String, action: String, onAction: () -> Unit, tint: Color) {
    val c = Orbit.colors
    Row(
        Modifier.fillMaxWidth().clip(TileShape).background(c.surface).padding(start = 16.dp, end = 8.dp, top = 12.dp, bottom = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Glyph(icon, tint, 20.dp)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f).semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite }) {
            Text(title, style = MaterialTheme.typography.titleSmall, color = c.text)
            if (text.isNotBlank()) Text(text, style = MaterialTheme.typography.bodySmall, color = c.muted, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        Spacer(Modifier.width(8.dp))
        GhostButton(action, onAction)
    }
}
