// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.settings

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import dev.orbit.launcher.apps.DrawerMode
import dev.orbit.launcher.apps.History
import dev.orbit.launcher.home.Hand
import dev.orbit.launcher.home.SearchTarget
import dev.orbit.launcher.apps.HistoryCodec
import dev.orbit.launcher.apps.Suggest
import dev.orbit.launcher.routine.RoutineCodec
import dev.orbit.launcher.routine.RoutineSettings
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
                suggest = p[SUGGEST] ?: true,
                suggestNotes = p[SUGGEST_NOTES] ?: false,
                hidden = PrefsCodec.hidden(p[HIDDEN]),
                history = HistoryCodec.decode(p[HISTORY], p[USAGE]),
                routine = RoutineCodec.decode(p[ROUTINE]),
                placeSalt = p[PLACE_SALT].orEmpty(),
                hand = Hand.of(p[HAND]),
                search = SearchTarget.of(p[SEARCH]),
                drawer = DrawerMode.of(p[DRAWER]),
                meeting = p[MEETING] ?: true,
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
    fun setHand(hand: Hand) = write { it[HAND] = hand.id }
    fun setSearch(target: SearchTarget) = write { it[SEARCH] = target.id }
    fun setDrawer(mode: DrawerMode) = write { it[DRAWER] = mode.id }
    fun setMeeting(on: Boolean) = write { it[MEETING] = on }

    fun setSuggest(on: Boolean) = write { it[SUGGEST] = on }
    fun setSuggestNotes(on: Boolean) = write { it[SUGGEST_NOTES] = on }
    fun setHidden(list: List<String>) = write { it[HIDDEN] = PrefsCodec.hidden(list) }

    /**
     * The app [key] was opened from the launcher, now. Kept only while suggestions are on. The first write also moves
     * what earlier versions kept (a count and a day per app) into the history and drops the old value.
     */
    fun recordLaunch(key: String) = history { p, h ->
        if (p[SUGGEST] == false) return@history h
        val minutes = System.currentTimeMillis() / 60_000L
        Suggest.launched(h, key, minutes, Suggest.slot(java.time.LocalDateTime.now()))
    }

    /** Forgets apps that are not installed any more ([installed] keys), and what is older than 60 days. Writes only when that changes something. */
    fun pruneHistory(installed: Set<String>) = history { _, h -> Suggest.recent(Suggest.prune(h, installed), System.currentTimeMillis() / 60_000L) }

    /** Changes the Routines settings, read and written in one step. */
    fun setRoutine(change: (RoutineSettings) -> RoutineSettings) = write { p -> p[ROUTINE] = RoutineCodec.encode(change(RoutineCodec.decode(p[ROUTINE]))) }

    /** Makes the salt for Wi-Fi ids, once: 32 random bytes from Android's secure generator. */
    fun ensurePlaceSalt() = write { p ->
        if (p[PLACE_SALT].isNullOrEmpty()) {
            val bytes = ByteArray(32).also { java.security.SecureRandom().nextBytes(it) }
            p[PLACE_SALT] = bytes.joinToString("") { "%02x".format(it) }
        }
    }

    /** "Clear suggestion history": every counter, habit and sequence. The apps kept out of suggestions stay kept out. */
    fun clearHistory() = write { it[HISTORY] = HistoryCodec.encode(History()); it.remove(USAGE) }

    private fun history(change: (Preferences, History) -> History) = write { p ->
        val old = HistoryCodec.decode(p[HISTORY], p[USAGE])
        val next = change(p, old)
        if (next != old || p[HISTORY] == null) { p[HISTORY] = HistoryCodec.encode(next); p.remove(USAGE) }
    }

    companion object {
        private val DECK_MODE = booleanPreferencesKey("deck_mode")
        private val SECTIONS = stringPreferencesKey("sections")
        private val FAVOURITES = stringPreferencesKey("favourites")
        private val CLOCK = stringPreferencesKey("clock")
        private val HOME_HINT = booleanPreferencesKey("home_hint_dismissed")
        /** Before suggestions: "count day key" per line. Read once into [HISTORY], then removed. */
        private val USAGE = stringPreferencesKey("usage")
        private val SUGGEST = booleanPreferencesKey("suggest")
        private val SUGGEST_NOTES = booleanPreferencesKey("suggest_notes")
        private val HIDDEN = stringPreferencesKey("hidden")
        private val HISTORY = stringPreferencesKey("history")
        private val ROUTINE = stringPreferencesKey("routine")
        private val PLACE_SALT = stringPreferencesKey("place_salt")
        private val HAND = stringPreferencesKey("hand")
        private val SEARCH = stringPreferencesKey("search")
        private val DRAWER = stringPreferencesKey("drawer")
        private val MEETING = booleanPreferencesKey("meeting")

        @Volatile private var instance: PrefsStore? = null
        fun get(context: Context): PrefsStore = instance ?: synchronized(this) {
            instance ?: PrefsStore(context.applicationContext).also { instance = it }
        }
    }
}
