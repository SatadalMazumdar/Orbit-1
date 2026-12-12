// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.data

import android.content.Context
import androidx.core.content.edit
import dev.orbit.shared.Features
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * The Features switches that are new (Features.NEW_ON_ANDROID): the ids turned off, in their own preferences file on
 * this phone, never synced or backed up with the settings, read before anything starts ([init] from OrbitApp) so a
 * receiver woken in the background already knows. Nothing stored = everything on: an existing install changes nothing.
 * The features that are an existing switch (modules, clipboard sync, calendar…) stay in [OrbitSettings].
 */
object FeatureSwitches {
    private const val PREFS = "orbit_features"
    private const val OFF = "off"

    private val _off = MutableStateFlow<Set<String>>(emptySet())
    /** The new features turned off. */
    val off: StateFlow<Set<String>> = _off.asStateFlow()
    @Volatile private var loaded = false

    private fun prefs(context: Context) = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    fun init(context: Context) {
        if (loaded) return
        synchronized(this) {
            if (loaded) return
            // An id Orbit no longer has ("focus") is dropped here (Features.storedOff).
            val stored = Features.storedOff(prefs(context).getStringSet(OFF, null))
            _off.value = stored
            Features.off = stored
            loaded = true
        }
    }

    fun isOn(context: Context, id: String): Boolean { init(context); return id !in _off.value }

    /** Turns [id] on or off; only a new feature's switch lives here. */
    fun set(context: Context, id: String, on: Boolean) {
        require(id in Features.NEW_ON_ANDROID) { "$id has a switch of its own" }
        init(context)
        synchronized(this) {
            val next = if (on) _off.value - id else _off.value + id
            if (next == _off.value) return
            prefs(context).edit(commit = true) { putStringSet(OFF, next.toSet()) }
            _off.value = next
            Features.off = next
        }
    }
}
