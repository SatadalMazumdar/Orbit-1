// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.sp
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.currentStateAsState
import dev.orbit.app.R
import dev.orbit.shared.Device
import dev.orbit.shared.Kinds
import dev.orbit.shared.ui.Motion
import dev.orbit.shared.ui.RingTokens
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlin.math.cos
import kotlin.math.min
import kotlin.math.sin

// REDESIGN 4.1: one ring per device. The arc is the battery (colored by level), lit online / dim on a dashed track
// offline, a dot orbits while charging (Home: one lap and a bolt chip), and one-shot pulses explain what just happened
// (sweep while an action is in flight, flash on done, shake on failure, ignite on wake, drain on shutdown). The widget
// draws the same [RingModel] statically.

enum class RingTone { Live, Warn, Bad, Offline }

/** What the ring shows for a device, independent of drawing (shared by Compose and the widget bitmap). */
@Immutable
data class RingModel(val fraction: Float, val thin: Boolean, val tone: RingTone, val online: Boolean, val charging: Boolean)

fun ringModel(d: Device): RingModel {
    val online = if (d.isAccessory) d.online && d.connected != false else d.online
    val b = d.battery ?: return RingModel(1f, thin = true, tone = if (online) RingTone.Live else RingTone.Offline, online, false)
    val level = b.level.coerceIn(0, 100)
    val charging = b.charging && online
    val tone = when {
        !online -> RingTone.Offline
        charging -> RingTone.Live
        level <= RingTokens.lowBad -> RingTone.Bad
        level <= RingTokens.lowWarn -> RingTone.Warn
        else -> RingTone.Live
    }
    return RingModel((level / 100f).coerceAtLeast(0.02f), thin = false, tone = tone, online = online, charging = charging)
}

enum class RingPulse { Pending, Done, Failed, Wake, Drain }

/** A one-shot (or, for [RingPulse.Pending], ongoing) ring state; [seq] re-triggers the same pulse. */
@Immutable
data class RingSignal(val pulse: RingPulse, val seq: Long)

@Composable
fun ringColor(tone: RingTone): Color {
    val c = Orbit.colors
    return when (tone) {
        RingTone.Live -> c.live
        RingTone.Warn -> c.warn
        RingTone.Bad -> c.bad
        RingTone.Offline -> c.offline
    }
}

/** The ring of [d] with its kind glyph in the middle. [hero]: the big ring of the device screen. */
@Composable
fun OrbitRing(d: Device, size: Dp, modifier: Modifier = Modifier, signal: RingSignal? = null, hero: Boolean = false) =
    OrbitRing(ringModel(d), Kinds.icon(d.kind), size, modifier, signal, hero)

/**
 * The ring for a [RingModel]. [ambient] = false (Home): no endless charging orbit; the dot runs one lap when charging
 * starts and the caller shows a bolt ([DeviceRing]). [drawInMs] >= 0: the arc draws in from empty after that delay
 * (Home's open), then follows the level.
 */
@Composable
fun OrbitRing(
    m: RingModel, icon: Int?, size: Dp, modifier: Modifier = Modifier, signal: RingSignal? = null, hero: Boolean = false,
    ambient: Boolean = true, drawInMs: Int = -1,
) {
    val c = Orbit.colors
    val reduced = Orbit.reducedMotion
    val density = LocalDensity.current
    val strokePx = with(density) { (if (hero) RingTokens.strokeHero else RingTokens.stroke).dp.toPx() * (if (m.thin) 0.6f else 1f) }

    val failedNow = signal?.pulse == RingPulse.Failed
    val color by animateColorAsState(if (failedNow) c.danger else ringColor(m.tone), motion(MotionKind.Smooth), label = "ringColor")
    val lit by animateFloatAsState(if (m.online) 1f else 0.45f, motion(MotionKind.Smooth), label = "lit")
    // The battery arc: draws in from empty on Home's open, then follows the level with the smooth spring.
    val drawIn = drawInMs >= 0 && !reduced
    val fraction = remember { Animatable(if (drawIn) 0f else m.fraction) }
    var drawn by remember { mutableStateOf(!drawIn) }
    val follow = motion<Float>(MotionKind.Smooth)
    LaunchedEffect(m.fraction) {
        if (!drawn) {
            delay(drawInMs.toLong())
            drawn = true
            fraction.animateTo(m.fraction, tween(DRAW_IN_MS, easing = FastOutSlowInEasing))
        } else fraction.animateTo(m.fraction, follow)
    }

    val flash = remember { Animatable(0f) }
    val scale = remember { Animatable(1f) }
    val shake = remember { Animatable(0f) }
    val tick = remember { Animatable(0f) }
    val ignite = remember { Animatable(0f) }
    val igniteAlpha = remember { Animatable(0f) }
    val drain = remember { Animatable(1f) }
    val lap = remember { Animatable(0f) }
    val shakePx = with(density) { 6.dp.toPx() }

    suspend fun igniteNow() = kotlinx.coroutines.coroutineScope {
        if (reduced) return@coroutineScope
        ignite.snapTo(0f); igniteAlpha.snapTo(1f)
        ignite.animateTo(1f, tween(650))
        igniteAlpha.animateTo(0f, tween(350))
    }
    suspend fun drainNow() {
        if (reduced) return
        drain.snapTo(1f)
        drain.animateTo(0f, tween(700))
        drain.animateTo(1f, tween(400))
    }

    LaunchedEffect(signal) {
        when (signal?.pulse) {
            RingPulse.Done -> {
                if (reduced) { flash.snapTo(1f); delay(500); flash.snapTo(0f); return@LaunchedEffect }
                launch { scale.snapTo(1.08f); scale.animateTo(1f, OrbitSprings.bouncy()) }
                flash.snapTo(1f)
                flash.animateTo(0f, tween(800))
            }
            RingPulse.Failed -> {
                tick.snapTo(1f)
                if (!reduced) shake.animateTo(0f, keyframes {
                    durationMillis = 420
                    -shakePx at 50; shakePx at 120; -shakePx * 0.7f at 190; shakePx * 0.7f at 260; -shakePx * 0.3f at 330; 0f at 420
                })
                delay(1200)
                tick.animateTo(0f, tween(Motion.reducedMs))
            }
            RingPulse.Wake -> igniteNow()
            RingPulse.Drain -> drainNow()
            RingPulse.Pending, null -> {}
        }
    }
    // Live state changes are moments too: a device coming online ignites, one going away drains.
    var prevOnline by remember { mutableStateOf<Boolean?>(null) }
    LaunchedEffect(m.online) {
        val before = prevOnline
        prevOnline = m.online
        if (before == false && m.online) igniteNow()
        if (before == true && !m.online) drainNow()
    }
    // Home: charging starts with one lap of the dot (after the arc drew in), then rests; the bolt chip stays.
    LaunchedEffect(m.charging) {
        lap.snapTo(0f)
        if (ambient || !m.charging || reduced) return@LaunchedEffect
        if (!drawn) delay(drawInMs.toLong() + DRAW_IN_MS / 2)
        lap.animateTo(1f, tween(LAP_MS, easing = FastOutSlowInEasing))
    }

    // Loops only while the screen is visible (idle CPU ~0 when hidden) and never with reduced motion.
    val visible by LocalLifecycleOwner.current.lifecycle.currentStateAsState()
    val looping = !reduced && visible.isAtLeast(Lifecycle.State.STARTED)
    val pending = signal?.pulse == RingPulse.Pending
    val orbitAngle = if (ambient && m.charging && looping) {
        val t = rememberInfiniteTransition(label = "orbit")
        t.animateFloat(0f, 360f, infiniteRepeatable(tween(RingTokens.orbitPeriodMs, easing = LinearEasing), RepeatMode.Restart), label = "orbitAngle").value
    } else 0f
    val sweepAngle = if (pending && looping) {
        val t = rememberInfiniteTransition(label = "sweep")
        t.animateFloat(0f, 360f, infiniteRepeatable(tween(900, easing = LinearEasing), RepeatMode.Restart), label = "sweepAngle").value
    } else 0f

    val track = c.line
    val glyphTint = if (m.online) c.text else c.faint
    // Strokes built once per size, not per frame.
    val trackWidth = strokePx * if (m.thin) 1f else 0.9f
    val trackStroke = remember(trackWidth) { Stroke(trackWidth) }
    val dashStroke = remember(trackWidth, strokePx) {
        Stroke(trackWidth, pathEffect = PathEffect.dashPathEffect(floatArrayOf(strokePx * 1.4f, strokePx * 1.8f)))
    }
    val arcStroke = remember(strokePx) { Stroke(strokePx, cap = StrokeCap.Round) }
    val glowStroke = remember(strokePx) { Stroke(strokePx * 3.2f, cap = StrokeCap.Round) }
    Box(
        modifier.size(size).graphicsLayer {
            translationX = shake.value
            scaleX = scale.value
            scaleY = scale.value
        },
        contentAlignment = Alignment.Center,
    ) {
        Canvas(Modifier.matchParentSize()) {
            val inset = strokePx * 2.2f
            val d = min(this.size.width, this.size.height) - inset * 2
            val topLeft = Offset((this.size.width - d) / 2, (this.size.height - d) / 2)
            val arcSize = Size(d, d)
            val radius = d / 2
            val center = Offset(this.size.width / 2, this.size.height / 2)
            fun arc(col: Color, start: Float, sweep: Float, width: Float = strokePx, alpha: Float = 1f) = drawArc(
                col, start, sweep, false, topLeft, arcSize, alpha = alpha.coerceIn(0f, 1f), style = Stroke(width, cap = StrokeCap.Round),
            )
            // track: solid while online, dashed while offline, so offline reads without colour; they cross-fade
            val on = ((lit - 0.45f) / 0.55f).coerceIn(0f, 1f)
            if (on > 0f) drawCircle(track, radius, center, alpha = 0.9f * on, style = trackStroke)
            if (on < 1f) drawCircle(track, radius, center, alpha = 0.9f * (1f - on), style = dashStroke)
            val sweep = 360f * fraction.value * drain.value
            // soft glow while lit
            if (m.online && !m.thin) drawArc(color, -90f, sweep, false, topLeft, arcSize, alpha = (0.10f * lit).coerceIn(0f, 1f), style = glowStroke)
            // battery arc (or the thin AC / unknown ring, which an offline device leaves to the dashed track)
            val arcAlpha = if (m.thin) lit * on else lit
            if (arcAlpha > 0f) drawArc(color, -90f, sweep, false, topLeft, arcSize, alpha = arcAlpha.coerceIn(0f, 1f), style = arcStroke)
            // ignite: brightness grows from the bottom around both sides
            if (igniteAlpha.value > 0f) {
                val s = 360f * ignite.value
                arc(c.live, 90f - s / 2, s, strokePx * 1.6f, igniteAlpha.value)
            }
            // done flash
            if (flash.value > 0f) arc(c.ok, -90f, 360f, strokePx * (1f + 1.8f * flash.value), flash.value * 0.85f)
            // in flight
            if (pending) {
                if (looping) arc(c.text, sweepAngle - 90f, 80f, strokePx * 1.2f, 0.95f)
                else arc(c.muted, -90f, 270f, strokePx * 1.2f, 0.9f)
            }
            // error tick at the top
            if (tick.value > 0f) arc(c.danger, -110f, 40f, strokePx * 1.8f, tick.value)
            // charging orbit dot: endless on the device screen, one lap on Home
            if (ambient && m.charging) orbitDot(center, radius, if (looping) orbitAngle else 0f, strokePx, c.live, 1f)
            val l = lap.value
            if (!ambient && l > 0f && l < 1f) orbitDot(center, radius, 360f * l, strokePx, c.live, if (l < 0.8f) 1f else (1f - l) / 0.2f)
        }
        if (icon != null) Glyph(icon, glyphTint, size * 0.36f)
        if (ambient && m.charging && !looping) {
            Box(Modifier.size(size), contentAlignment = Alignment.BottomCenter) {
                Glyph(R.drawable.ic_battery_charging, c.live, size * 0.2f)
            }
        }
    }
}

/** How long Home's arcs take to draw in, and the one charging lap. */
private const val DRAW_IN_MS = 700
private const val LAP_MS = 1400

/**
 * Home's device ring, the same in both views and the list below them: [OrbitRing] without the endless charging loop, a bolt chip while
 * charging and a count badge when something needs the user (both scale in and out). [backdrop]: a filled disc inside
 * the ring so it reads as a button on the page background.
 */
@Composable
fun DeviceRing(
    m: RingModel, icon: Int?, size: Dp, badge: Int, modifier: Modifier = Modifier, signal: RingSignal? = null,
    drawInMs: Int = -1, backdrop: Boolean = false, hero: Boolean = false,
) {
    val c = Orbit.colors
    val reduced = Orbit.reducedMotion
    val enter = if (reduced) fadeIn(tween(Motion.reducedMs)) else scaleIn(OrbitSprings.bouncy()) + fadeIn(tween(120))
    val exit = if (reduced) fadeOut(tween(Motion.reducedMs)) else scaleOut(tween(150)) + fadeOut(tween(150))
    Box(modifier.size(size)) {
        if (backdrop) Box(Modifier.fillMaxSize().padding(size * 0.09f).clip(CircleShape).background(c.surface))
        OrbitRing(m, icon, size, signal = signal, hero = hero, ambient = false, drawInMs = drawInMs)
        val chip = (size * 0.36f).coerceAtLeast(18.dp)
        AnimatedVisibility(m.charging, Modifier.align(Alignment.BottomEnd), enter = enter, exit = exit) {
            Box(
                Modifier.size(chip).clip(CircleShape).background(c.bg).padding(2.dp).clip(CircleShape).background(c.live),
                contentAlignment = Alignment.Center,
            ) { Glyph(R.drawable.ic_bolt, c.bg, chip * 0.55f) }
        }
        AnimatedVisibility(badge > 0, Modifier.align(Alignment.TopEnd), enter = enter, exit = exit) {
            Text(
                if (badge > 9) "9+" else badge.toString(),
                style = MaterialTheme.typography.labelSmall.merge(Tabular).copy(letterSpacing = 0.sp), color = c.bg, textAlign = TextAlign.Center,
                modifier = Modifier.clip(CircleShape).background(c.bg).padding(2.dp).clip(CircleShape).background(c.warn)
                    .widthIn(min = 16.dp).padding(horizontal = 4.dp).clearAndSetSemantics {},
            )
        }
    }
}

private fun DrawScope.orbitDot(center: Offset, radius: Float, angleDeg: Float, stroke: Float, color: Color, alpha: Float) {
    val a = Math.toRadians((angleDeg - 90f).toDouble())
    val p = Offset(center.x + radius * cos(a).toFloat(), center.y + radius * sin(a).toFloat())
    drawCircle(color, stroke * 2.6f, p, alpha = 0.25f * alpha)
    drawCircle(color, stroke * 1.3f, p, alpha = alpha)
}
