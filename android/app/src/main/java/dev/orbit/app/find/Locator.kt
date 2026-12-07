// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.find

import android.Manifest
import android.annotation.SuppressLint
import android.content.Context
import android.location.LocationManager
import android.os.Build
import android.os.CancellationSignal
import android.os.SystemClock
import androidx.core.content.ContextCompat
import androidx.core.location.LocationManagerCompat
import dev.orbit.app.sync.granted
import dev.orbit.shared.Location
import dev.orbit.shared.Times
import kotlin.coroutines.resume
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull

/**
 * Phone location through Android's own LocationManager (PROTOCOL 9/12), no Google library. Everything returns null
 * without permission or when no provider has a fix. Battery: balanced-power fixes (the system's fused provider on
 * Android 12+, else the network provider: Wi-Fi/cell), GPS only when nothing else is on, never continuous updates, and
 * one fresh fix is shared by everything asking within a minute (watch + buds disconnecting together cost one fix, not
 * two). On phones with Google services the system's providers are Google's; Orbit only talks to Android.
 */
object Locator {
    private const val SHARE_MS = 60_000L
    /** A cached fix this recent counts as fresh ([current]). */
    private const val MAX_AGE_MS = 120_000L
    @Volatile private var recent: Pair<Long, Location>? = null
    private val fresh = Mutex()

    fun hasPermission(context: Context): Boolean =
        granted(context, Manifest.permission.ACCESS_FINE_LOCATION) || granted(context, Manifest.permission.ACCESS_COARSE_LOCATION)

    /** Needed for fixes while Orbit is in the background (left-behind checks, disconnect spots). */
    fun hasBackground(context: Context): Boolean =
        hasPermission(context) && (Build.VERSION.SDK_INT < 29 || granted(context, Manifest.permission.ACCESS_BACKGROUND_LOCATION))

    /**
     * The balanced-power providers to ask, best first, among those that exist and are on: the system's fused provider
     * (Android 12+; before that it is hidden from apps), then network. GPS only with [gpsLast] (and then last).
     */
    internal fun providers(lm: LocationManager, gpsLast: Boolean): List<String> = buildList {
        if (Build.VERSION.SDK_INT >= 31) add(LocationManager.FUSED_PROVIDER)
        add(LocationManager.NETWORK_PROVIDER)
        if (gpsLast) add(LocationManager.GPS_PROVIDER)
    }.filter { p -> LocationManagerCompat.hasProvider(lm, p) && runCatching { lm.isProviderEnabled(p) }.getOrDefault(false) }

    /** The best last known fix of every provider (cheap, no radio use; [FixChoice.best]). */
    @SuppressLint("MissingPermission") // checked by hasPermission
    fun last(context: Context, source: String? = null): Location? {
        if (!hasPermission(context)) return null
        val lm = context.getSystemService(LocationManager::class.java) ?: return null
        val fixes = runCatching { lm.allProviders }.getOrDefault(emptyList()).mapNotNull { p ->
            runCatching { lm.getLastKnownLocation(p) }.getOrNull() // a provider this permission can't use throws
        }
        return FixChoice.best(fixes, { it.elapsedRealtimeNanos / 1_000_000 }, { if (it.hasAccuracy()) it.accuracy else null })
            ?.let { from(it, source) }
    }

    /** A fresh fix (up to [timeoutMs], max age 2 min), falling back to [last]. */
    suspend fun current(context: Context, source: String? = null, timeoutMs: Long = 15_000): Location? {
        if (!hasPermission(context)) return null
        shared()?.let { return it.copy(source = source ?: it.source) }
        // One request at a time: whoever waited gets the fix the first one took.
        val fix = fresh.withLock { shared() ?: take(context, timeoutMs)?.also { recent = System.currentTimeMillis() to it } }
        return fix?.let { it.copy(source = source ?: it.source) } ?: last(context, source)
    }

    private fun shared(): Location? = recent?.let { (at, loc) -> loc.takeIf { System.currentTimeMillis() - at < SHARE_MS } }

    /** A cached fix younger than 2 min, else one new fix from the best balanced provider (GPS only if it is the only one on). */
    @SuppressLint("MissingPermission") // checked by the caller
    private suspend fun take(context: Context, timeoutMs: Long): Location? {
        val lm = context.getSystemService(LocationManager::class.java) ?: return null
        val nowMs = SystemClock.elapsedRealtime()
        val cached = runCatching { lm.allProviders }.getOrDefault(emptyList())
            .mapNotNull { p -> runCatching { lm.getLastKnownLocation(p) }.getOrNull() }
            .filter { nowMs - it.elapsedRealtimeNanos / 1_000_000 <= MAX_AGE_MS }
        FixChoice.best(cached, { it.elapsedRealtimeNanos / 1_000_000 }, { if (it.hasAccuracy()) it.accuracy else null })
            ?.let { return from(it, null) }
        val provider = providers(lm, gpsLast = true).firstOrNull() ?: return null
        val signal = CancellationSignal()
        val fix = withTimeoutOrNull(timeoutMs) {
            suspendCancellableCoroutine { cont ->
                cont.invokeOnCancellation { signal.cancel() }
                runCatching {
                    LocationManagerCompat.getCurrentLocation(lm, provider, signal, ContextCompat.getMainExecutor(context)) { l ->
                        if (cont.isActive) cont.resume(l)
                    }
                }.onFailure { if (cont.isActive) cont.resume(null) } // coarse only and GPS asked, provider gone…
            }
        }
        if (fix == null) signal.cancel()
        return fix?.let { from(it, null) }
    }

    /** A platform fix (a provider's, the left-behind watch's) as a wire [Location]. */
    fun from(l: android.location.Location, source: String?) = Location(
        lat = l.latitude,
        lon = l.longitude,
        accuracyM = if (l.hasAccuracy()) l.accuracy.toInt() else null,
        time = Times.formatMillis(l.time),
        source = source ?: if (l.hasAccuracy() && l.accuracy <= 50) "gps" else "network",
    )
}

/** Which of several fixes to trust (pure, tested in FixChoiceTest). */
object FixChoice {
    /** Fixes this much older than the newest one are out of date, however accurate. */
    const val NEWER_WINS_MS = 120_000L

    /**
     * The newest fix, unless another one from the same couple of minutes ([NEWER_WINS_MS]) is more accurate: then that
     * one (a GPS fix from a minute ago beats a cell fix from now). [timeMs] on one clock for all; [accuracyM] null =
     * unknown, trusted least. Ties go to the newer one.
     */
    fun <T> best(fixes: List<T>, timeMs: (T) -> Long, accuracyM: (T) -> Float?): T? {
        val newest = fixes.maxOfOrNull(timeMs) ?: return null
        return fixes.filter { newest - timeMs(it) <= NEWER_WINS_MS }
            .sortedWith(compareBy<T> { accuracyM(it) ?: Float.MAX_VALUE }.thenByDescending(timeMs))
            .first()
    }
}
