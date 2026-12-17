// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import androidx.compose.animation.core.FiniteAnimationSpec
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.lifecycle.compose.collectAsStateWithLifecycle

// The theme itself lives in :ui (dev.orbit.ui.Theme), shared with Orbit Launcher. These are its names as this app's
// screens have always used them, and the one part that is this app's own: which colours its Appearance settings pick.

typealias OrbitColors = dev.orbit.ui.OrbitColors
typealias Orbit = dev.orbit.ui.Orbit
typealias OrbitSprings = dev.orbit.ui.OrbitSprings
typealias MotionKind = dev.orbit.ui.MotionKind

val DarkColors: OrbitColors get() = dev.orbit.ui.DarkColors
val LightColors: OrbitColors get() = dev.orbit.ui.LightColors
val Geist: FontFamily get() = dev.orbit.ui.Geist
/** Tabular figures for battery %, latency, timers. */
val Tabular: TextStyle get() = dev.orbit.ui.Tabular

/** The spring for [kind], or a short tween with reduced motion. */
@Composable
@ReadOnlyComposable
fun <T> motion(kind: MotionKind): FiniteAnimationSpec<T> = dev.orbit.ui.motion(kind)

@Composable
fun SystemBarIcons(window: android.view.Window) = dev.orbit.ui.SystemBarIcons(window)

/**
 * Dark-first theme from the generated tokens. [dark] null = Appearance setting (system by default). Reduced motion
 * follows the system animator scale (observed live), Orbit's own Appearance switch or Orbit power saver.
 */
@Composable
fun OrbitTheme(dark: Boolean? = null, content: @Composable () -> Unit) {
    val context = LocalContext.current
    val prefs = remember { UiPrefs.get(context) }
    val theme by prefs.theme.collectAsStateWithLifecycle()
    val reduceOwn by prefs.reduceMotion.collectAsStateWithLifecycle()
    val saver by dev.orbit.shared.PhoneSaver.on.collectAsStateWithLifecycle() // Orbit power saver: no moving animations
    val layout by prefs.homeLayout.collectAsStateWithLifecycle()
    val system = isSystemInDarkTheme()
    val isDark = dark ?: when (theme) {
        UiPrefs.THEME_DARK -> true
        UiPrefs.THEME_LIGHT -> false
        else -> system
    }
    // The accent (Settings → Appearance → Home, Customise) replaces [OrbitColors.live] everywhere; ok / warn / bad /
    // danger keep their meaning.
    val accent = layout.accent
    val c = remember(isDark, accent) {
        val base = if (isDark) DarkColors else LightColors
        if (accent == HomeAccent.Mint) base else base.copy(live = Color(if (isDark) accent.dark else accent.light))
    }
    dev.orbit.ui.OrbitThemeBase(c, reduceOwn || saver, content)
}
