// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import android.content.Context
import android.content.SharedPreferences
import androidx.core.content.edit
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** UI-only preferences (Appearance): kept out of OrbitSettings because nothing but the screens reads them. */
class UiPrefs private constructor(private val prefs: SharedPreferences) {
    private val _theme = MutableStateFlow(prefs.getString(THEME, THEME_SYSTEM) ?: THEME_SYSTEM)
    val theme: StateFlow<String> = _theme.asStateFlow()
    private val _reduceMotion = MutableStateFlow(prefs.getBoolean(REDUCE, false))
    val reduceMotion: StateFlow<Boolean> = _reduceMotion.asStateFlow()
    private val _homeLayout = MutableStateFlow(HomeLayout.read(prefs.getString(HOME_LAYOUT, null), prefs.getString(HOME_STYLE, null)))
    /** Home's look, its sections and the accent (HomeLayout); the accent colours the whole app (OrbitTheme). */
    val homeLayout: StateFlow<HomeLayout> = _homeLayout.asStateFlow()

    fun setTheme(value: String) {
        prefs.edit { putString(THEME, value) }
        _theme.value = value
    }

    fun setReduceMotion(on: Boolean) {
        prefs.edit { putBoolean(REDUCE, on) }
        _reduceMotion.value = on
    }

    private val _settingsSimple = MutableStateFlow(!prefs.getBoolean(SETTINGS_ADVANCED, false))
    /** Settings shows the Simple view (what a new install shows) or Advanced: this phone's own choice, never synced. */
    val settingsSimple: StateFlow<Boolean> = _settingsSimple.asStateFlow()

    fun setSettingsSimple(simple: Boolean) {
        prefs.edit { putBoolean(SETTINGS_ADVANCED, !simple) }
        _settingsSimple.value = simple
    }

    /** Saves [layout] at once: Home and the theme follow it. The old "Home style" key goes with the first save. */
    fun setHomeLayout(layout: HomeLayout) {
        prefs.edit { putString(HOME_LAYOUT, layout.toJson()); remove(HOME_STYLE) }
        _homeLayout.value = layout
    }

    /** One-time flags (permission asked, hints shown). */
    fun flag(key: String): Boolean = prefs.getBoolean(key, false)
    fun setFlag(key: String) = prefs.edit { putBoolean(key, true) }
    fun clearFlag(key: String) = prefs.edit { remove(key) }

    /** The app version the guide last showed "New in" for (onboarding records it too); "" = never recorded. */
    fun seenVersion(): String = prefs.getString(SEEN_VERSION, "") ?: ""
    fun setSeenVersion(v: String) { if (v.isNotBlank()) prefs.edit { putString(SEEN_VERSION, v) } }

    companion object {
        const val THEME_SYSTEM = "system"
        const val THEME_DARK = "dark"
        const val THEME_LIGHT = "light"
        private const val THEME = "theme"
        /** Before 5.0's looks: "simple" or "ring" (read once, to start a ring user on the Rings look). */
        private const val HOME_STYLE = "home_style"
        private const val HOME_LAYOUT = "home_layout"
        private const val REDUCE = "reduce_motion"
        private const val SEEN_VERSION = "seen_version"
        private const val SETTINGS_ADVANCED = "settings_advanced"

        @Volatile private var instance: UiPrefs? = null
        fun get(context: Context): UiPrefs = instance ?: synchronized(this) {
            instance ?: UiPrefs(context.applicationContext.getSharedPreferences("orbit_ui", Context.MODE_PRIVATE)).also { instance = it }
        }
    }
}
