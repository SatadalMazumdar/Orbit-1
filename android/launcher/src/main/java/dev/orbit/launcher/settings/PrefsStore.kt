// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.settings

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import dev.orbit.launcher.apps.AppSearch
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.catch
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

private val Context.store: DataStore<Preferences> by preferencesDataStore("launcher")

/** Orbit Launcher's settings in its own DataStore file. Nothing is synced, backed up to a server or sent anywhere. */
class PrefsStore private constructor(private val app: Context) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    val prefs: StateFlow<LauncherPrefs> = app.store.data
        .catch { emit(androidx.datastore.preferences.core.emptyPreferences()) } // an unreadable file starts over with the defaults
        .map { p ->
            LauncherPrefs(
                deckMode = p[DECK_MODE] ?: false,
                sections = PrefsCodec.sections(p[SECTIONS]),
                favourites = PrefsCodec.favourites(p[FAVOURITES]),
                clock = PrefsCodec.clock(p[CLOCK]),
                homeHintDismissed = p[HOME_HINT] ?: false,
                usage = PrefsCodec.usage(p[USAGE]),
                loaded = true,
            )
        }
        .stateIn(scope, SharingStarted.Eagerly, LauncherPrefs())

    private fun write(change: (androidx.datastore.preferences.core.MutablePreferences) -> Unit) {
        scope.launch { runCatching { app.store.edit(change) } }
    }

    fun setDeckMode(on: Boolean) = write { it[DECK_MODE] = on }
    fun setSections(list: List<SectionSetting>) = write { it[SECTIONS] = PrefsCodec.sections(list) }
    fun setFavourites(list: List<String>) = write { it[FAVOURITES] = PrefsCodec.favourites(list.take(PrefsCodec.MAX_FAVOURITES)) }
    fun setClock(style: ClockStyle) = write { it[CLOCK] = style.id }
    fun dismissHomeHint() = write { it[HOME_HINT] = true }

    /** One more launch of the app [key] today (for the search order). */
    fun recordUse(key: String) = write { p ->
        val today = System.currentTimeMillis() / 86_400_000L
        val usage = PrefsCodec.usage(p[USAGE])
        p[USAGE] = PrefsCodec.usage(usage + (key to AppSearch.used(usage[key], today)))
    }

    companion object {
        private val DECK_MODE = booleanPreferencesKey("deck_mode")
        private val SECTIONS = stringPreferencesKey("sections")
        private val FAVOURITES = stringPreferencesKey("favourites")
        private val CLOCK = stringPreferencesKey("clock")
        private val HOME_HINT = booleanPreferencesKey("home_hint_dismissed")
        private val USAGE = stringPreferencesKey("usage")

        @Volatile private var instance: PrefsStore? = null
        fun get(context: Context): PrefsStore = instance ?: synchronized(this) {
            instance ?: PrefsStore(context.applicationContext).also { instance = it }
        }
    }
}
