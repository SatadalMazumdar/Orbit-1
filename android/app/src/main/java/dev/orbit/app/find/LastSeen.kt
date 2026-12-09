// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.find

import android.Manifest
import android.annotation.SuppressLint
import android.app.ActivityManager
import android.app.PendingIntent
import android.bluetooth.BluetoothDevice
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.location.LocationManager
import android.location.LocationRequest
import android.net.Uri
import android.os.Build
import androidx.core.content.edit
import androidx.work.CoroutineWorker
import androidx.work.ExistingWorkPolicy
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.Worker
import androidx.work.WorkerParameters
import androidx.work.workDataOf
import dev.orbit.app.data.OrbitRepository
import dev.orbit.app.data.OrbitSettings
import dev.orbit.app.data.SettingsData
import dev.orbit.app.notify.Notifier
import dev.orbit.app.rules.HomeAway
import dev.orbit.app.service.OrbitService
import dev.orbit.app.sync.BluetoothCollector
import dev.orbit.app.tags.OwnTags
import dev.orbit.app.tags.TagStore
import dev.orbit.app.sync.NetworkCollector
import dev.orbit.app.sync.SyncWorker
import dev.orbit.app.sync.granted
import dev.orbit.shared.Alerts
import dev.orbit.shared.Format
import dev.orbit.shared.Geo
import dev.orbit.shared.Kinds
import dev.orbit.shared.LeftBehindSignals
import dev.orbit.shared.Location
import dev.orbit.shared.Times
import dev.orbit.shared.WifiPrint
import java.time.Instant
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

/**
 * Last seen + left-behind (PROTOCOL 12). On a disconnect of a tracked accessory the phone stores its own position
 * (source "disconnect"), the time and the Wi-Fi it is on (access point, fingerprint, name). With the left-behind alert
 * on, [LeftBehindWatch] (exit 200 m + accuracy, 2 h) watches that spot with a balanced-power fix about every 2 min
 * from Android's own location service, never GPS. Without background location the [LeftBehindWorker] fallback polls
 * instead, and a network change ([onNetworkChanged], from OrbitService) checks at once. [LeftBehindSignals] weighs
 * the free signals before any fix: the Bluetooth link back, or the accessory now on another Orbit device (a laptop,
 * the other phone) = not left; still on that Wi-Fi = not now; off that Wi-Fi = a fix decides (without one, 15 min).
 * As no fix can raise the alert while the phone is still on that Wi-Fi, the watch waits until it leaves it when Orbit
 * hears network changes (its background service runs: [OrbitService.hearsNetworkChanges]) and pauses again when the
 * phone is back on it ([LeftBehindSignals.watchNow]); when the service stops, waiting watches start ([resumeWatches];
 * [LeftBehindResume] checks every 15 min in case Android ended the service without a word).
 */
object LastSeen {
    /** Kinds whose last-seen spot is recorded even when they are not shown in the list. */
    private val TRACKED = Alerts.LEFT_BEHIND_KINDS + Kinds.SPEAKER + Kinds.TAG

    suspend fun onDisconnected(context: Context, accessoryId: String, name: String, kind: String) {
        val settings = OrbitSettings.get(context)
        val s = settings.snapshot()
        val id = accessoryId
        // ---- Smart triggers (PROTOCOL 26) ---- the "Left-behind alerts" master switch gates arming
        val leftBehind = s.leftBehindActive(id, kind)
        // ---- end Smart triggers ----
        if (kind !in TRACKED && id !in s.shownBluetooth && !leftBehind) return
        val now = System.currentTimeMillis()
        val loc = Locator.current(context, "disconnect", timeoutMs = 8000)
        val wifi = WifiHere.now(context)
        settings.editMemo(id) {
            it.copy(name = name, kind = kind, location = loc ?: it.location, lastConnected = Times.formatMillis(now),
                disconnectedAt = now, wifi = wifi.bssid, wifiPrint = wifi.print, ssid = wifi.ssid, alertedAt = null)
        }
        if (!leftBehind || loc == null && !wifi.known) return
        // On a known Wi-Fi with network changes heard: the watch starts when the phone leaves it ([onNetworkChanged]).
        val onWifi = if (wifi.known) LeftBehindSignals.Wifi.SAME else LeftBehindSignals.Wifi.UNKNOWN
        if (loc != null && !LeftBehindSignals.watchNow(onWifi, OrbitService.hearsNetworkChanges)) {
            LeftBehindResume.schedule(context)
            return
        }
        // No fix: the Wi-Fi alone watches (network changes + the short poll). Also polled when the watch can't run or
        // Android would hold its fixes back.
        if (loc == null || !LeftBehindWatch.add(context, id, loc, until = now + Alerts.LEFT_BEHIND_WINDOW_MS)) {
            LeftBehindWorker.schedule(context, id, Alerts.LEFT_BEHIND_STEP_MS, until = now + Alerts.LEFT_BEHIND_POLL_MS)
        }
    }

    /** Back in range: clears the disconnect, un-mutes ("until next connect"), drops pending checks and the alert. */
    suspend fun onConnected(context: Context, accessoryId: String, name: String?, kind: String?) {
        val settings = OrbitSettings.get(context)
        val s = settings.snapshot()
        val id = accessoryId
        if (id !in s.memos) return // never disconnected while tracked: nothing to clear
        settings.editMemo(id) { m ->
            if (m.disconnectedAt == null && !m.muted) m
            else m.copy(name = name ?: m.name, kind = kind ?: m.kind, disconnectedAt = null, muted = false,
                lastConnected = Times.now(), wifi = null, wifiPrint = null, ssid = null)
        }
        stopWatching(context, id)
    }

    /** "They're with me": no left-behind alert until the next connect. */
    suspend fun mute(context: Context, accessoryId: String) {
        OrbitSettings.get(context).editMemo(accessoryId) { it.copy(muted = true) }
        stopWatching(context, accessoryId)
    }

    /** Drops the watch, pending checks and the alert of [accessoryId] (reconnected, muted, alert turned off). */
    suspend fun stopWatching(context: Context, accessoryId: String) {
        LeftBehindWatch.remove(context, accessoryId)
        LeftBehindWorker.cancel(context, accessoryId)
        Notifier.cancel(context, LeftBehindWorker.tag(accessoryId), Notifier.ID_ITEM)
    }

    enum class Verdict { ALERTED, CLEARED, WAIT }

    /**
     * One left-behind decision for [id]. [here] is a fix already at hand (the watch's exit fix); otherwise one is
     * taken, but only once the free signals could not settle it. Once it alerted for a disconnect it stays CLEARED
     * until the next one (a later network change or poll must not raise it on every device again). Each check that
     * got as far as the signals is recorded for Settings ([LeftBehindHealth.recordCheck]).
     */
    suspend fun evaluate(ctx: Context, id: String, here: Location? = null): Verdict {
        val s = OrbitSettings.get(ctx).snapshot()
        val memo = s.memos[id] ?: return Verdict.CLEARED
        val since = memo.disconnectedAt ?: return Verdict.CLEARED // reconnected
        if (memo.alertedAt != null && memo.alertedAt >= since) return Verdict.CLEARED // already alerted this time
        val spot = memo.location
        if (spot == null && memo.wifi == null && memo.wifiPrint == null) return Verdict.CLEARED // nothing to compare with
        // ---- Smart triggers (PROTOCOL 26) ---- master switch off: no alert
        if (memo.muted || !s.leftBehindActive(id, memo.kind)) return Verdict.CLEARED
        // ---- end Smart triggers ----
        val now = System.currentTimeMillis()
        if (now - since > Alerts.LEFT_BEHIND_WINDOW_MS) return Verdict.CLEARED
        val linked = id.startsWith("bt:") && BluetoothCollector.bonded(ctx).any { it.id == id && it.connected } ||
            TagStore.get(ctx, id)?.connected == true // a plain tag back on its link (PHONE-LINK 5)
        val wifiNow = WifiHere.now(ctx)
        val name = memo.name.ifBlank { "Accessory" }
        fun signals(fix: Location?) = LeftBehindSignals.Signals(
            what = name, linked = linked,
            wifi = LeftBehindSignals.wifi(memo.wifi, memo.wifiPrint, wifiNow.bssid, wifiNow.print),
            wifiLabel = WifiHere.label(s, memo.wifiPrint, memo.ssid),
            distanceM = if (spot != null && fix != null) Geo.distanceM(spot, fix) else null,
            accuracyM = fix?.accuracyM, sinceMs = now - since,
        )
        fun record(a: LeftBehindSignals.Assessment) = LeftBehindHealth.recordCheck(ctx, name, LeftBehindHealth.outcomeOf(a.decision), a.reason)
        var a = LeftBehindSignals.decide(signals(here))
        if (a.decision == LeftBehindSignals.Decision.TOGETHER) record(a)
        if (a.definite) return Verdict.CLEARED
        if (a.decision == LeftBehindSignals.Decision.TOGETHER) return Verdict.WAIT // still on that Wi-Fi / close by

        val repo = OrbitRepository.get(ctx)
        val st = runCatching { repo.refresh() }.getOrElse { repo.state.value }
        Alerts.heldElsewhere(st.devices, id, st.selfId)?.let { by -> // with the laptop / other phone
            LeftBehindHealth.recordCheck(ctx, name, LeftBehindHealth.Outcome.TOGETHER, "Connected to ${by.name}")
            return Verdict.CLEARED
        }

        var fix = here
        if (a.needsFix && spot != null) {
            fix = Locator.current(ctx)
            if (fix != null) a = LeftBehindSignals.decide(signals(fix))
        }
        record(a)
        if (a.decision != LeftBehindSignals.Decision.LEFT_BEHIND) return Verdict.WAIT
        OrbitSettings.get(ctx).editMemo(id) { it.copy(alertedAt = now) }
        notify(ctx, id, name, since, a.reason, if (spot != null && fix != null) Geo.distanceM(spot, fix) else null, spot)
        return Verdict.ALERTED
    }

    /**
     * The phone's networks changed (OrbitService, debounced; also once when it starts): accessories that disconnected on
     * a Wi-Fi are checked now instead of at the next watch exit or poll; off that Wi-Fi and still unsure, the short
     * poll follows and the location watch starts for the rest of the window; back on it, the watch pauses.
     */
    suspend fun onNetworkChanged(ctx: Context) {
        val s = OrbitSettings.get(ctx).snapshot()
        val now = System.currentTimeMillis()
        val wifiNow = WifiHere.now(ctx)
        for ((id, m) in s.memos) {
            val since = m.disconnectedAt ?: continue
            if (m.wifi == null && m.wifiPrint == null) continue
            if (m.muted || !s.leftBehindActive(id, m.kind) || now - since > Alerts.LEFT_BEHIND_WINDOW_MS) continue
            runCatching {
                val wifi = LeftBehindSignals.wifi(m.wifi, m.wifiPrint, wifiNow.bssid, wifiNow.print)
                when (evaluate(ctx, id)) {
                    Verdict.WAIT -> {
                        val spot = m.location
                        if (spot != null) { // no fix at the disconnect: the Wi-Fi and the poll watch alone
                            if (!LeftBehindSignals.watchNow(wifi, hearsNetworkChanges = true)) {
                                LeftBehindWatch.remove(ctx, id)
                                LeftBehindResume.schedule(ctx)
                            } else if (!LeftBehindWatch.watching(ctx, id)) LeftBehindWatch.add(ctx, id, spot, until = since + Alerts.LEFT_BEHIND_WINDOW_MS)
                        }
                        if (wifi == LeftBehindSignals.Wifi.LEFT) LeftBehindWorker.schedule(ctx, id, Alerts.LEFT_BEHIND_STEP_MS, until = now + Alerts.LEFT_BEHIND_POLL_MS)
                    }
                    else -> LeftBehindWatch.remove(ctx, id) // decided: no more fixes for it
                }
            }
        }
    }

    /**
     * OrbitService stopped, so leaving a Wi-Fi is no longer heard: watches waiting for the phone to leave the Wi-Fi of
     * a disconnect start now for the rest of the window, with the poll when Android would hold their fixes back (as
     * on a disconnect without the service).
     */
    suspend fun resumeWatches(ctx: Context) {
        val now = System.currentTimeMillis()
        for ((id, spot, since) in waiting(ctx, OrbitSettings.get(ctx).snapshot(), now)) {
            runCatching {
                if (!LeftBehindWatch.add(ctx, id, spot, until = since + Alerts.LEFT_BEHIND_WINDOW_MS)) {
                    LeftBehindWorker.schedule(ctx, id, Alerts.LEFT_BEHIND_STEP_MS, until = now + Alerts.LEFT_BEHIND_POLL_MS)
                }
            }
        }
    }

    /** Whether a watch waits for the phone to leave the Wi-Fi of a disconnect. */
    suspend fun anyWaiting(ctx: Context): Boolean =
        waiting(ctx, OrbitSettings.get(ctx).snapshot(), System.currentTimeMillis()).isNotEmpty()

    /** Open left-behind checks with a spot and a Wi-Fi but no watch running: (id, spot, disconnect time). */
    private fun waiting(ctx: Context, s: SettingsData, now: Long): List<Triple<String, Location, Long>> =
        s.memos.mapNotNull { (id, m) ->
            val since = m.disconnectedAt ?: return@mapNotNull null
            val spot = m.location ?: return@mapNotNull null
            when {
                m.wifi == null && m.wifiPrint == null -> null // never waited
                m.muted || !s.leftBehindActive(id, m.kind) || now - since > Alerts.LEFT_BEHIND_WINDOW_MS -> null
                m.alertedAt != null && m.alertedAt >= since -> null // decided
                LeftBehindWatch.watching(ctx, id) -> null
                else -> Triple(id, spot, since)
            }
        }

    private fun notify(ctx: Context, id: String, name: String, since: Long, why: String, meters: Double?, spot: Location?) {
        val at = Format.clock(Instant.ofEpochMilli(since))
        // PROTOCOL 32: full screen with a beep on every device, answered on any one ("It's with me" mutes it here)
        LeftBehindAlert.raise(ctx, dev.orbit.shared.LeftBehindAlertBody(
            id = "acc:$id", on = true, item = name, kind = dev.orbit.shared.LeftBehindAlerts.KIND_ACCESSORY,
            place = "where it disconnected at $at" + (meters?.let { ", ${LeftBehindSignals.away(it)} away" } ?: ""),
            lat = spot?.lat, lon = spot?.lon, at = Times.now(), why = why), local = true)
    }
}

/**
 * The phone's Wi-Fi as the left-behind signals see it: the network's fingerprint (no permission needed), the access
 * point and the name (both only with location).
 */
data class WifiHere(val print: WifiPrint?, val bssid: String?, val ssid: String?) {
    val known: Boolean get() = print != null || bssid != null

    companion object {
        fun now(ctx: Context) = WifiHere(HomeAway.currentPrint(ctx), NetworkCollector.bssid(ctx), NetworkCollector.ssid(ctx))

        /** "home Wi-Fi" for one of the home networks (Settings → Home Wi-Fi), else its name; null = unnamed. */
        fun label(s: SettingsData, print: WifiPrint?, ssid: String?): String? = when {
            print != null && s.homeWifi.entries.any { it.print.matches(print) } -> "home Wi-Fi"
            !ssid.isNullOrBlank() -> ssid
            else -> null
        }
    }
}

/**
 * Left-behind watching around disconnect spots, one watch per accessory, on Android's own LocationManager (no Google
 * library; this replaced a Play services geofence). Location updates to a PendingIntent from the system's fused
 * provider (Android 12+) or the network provider (Wi-Fi/cell; never GPS): one balanced-power fix about every 2 min,
 * handed over only after the phone moved 50 m, for the rest of the 2 h window. A fix outside the circle (200 m + the
 * spot's accuracy + the fix's own, each capped at 100 m: [Alerts.outsideFence]) is an exit, decided once by
 * [LastSeen.evaluate] with that fix, as the geofence's trigger was; coming back inside re-arms it. Android hands these
 * fixes over every 2 min only while Orbit counts as in the foreground (its background service running, or the app
 * open); otherwise at most every 30 min, and [add] then asks for the poll too. Each watch is its own PendingIntent
 * (data = the accessory id), removed on its own: reconnect, mute, alert off, decided, or the end of the window
 * ([LeftBehindWatchEnd]; before Android 12 updates have no end time of their own).
 */
object LeftBehindWatch {
    private const val INTERVAL_MS = 2 * 60_000L
    private const val MIN_MOVE_M = 50f
    /** accessory id → its last fix was outside the circle (an exit already decided). */
    private const val PREFS = "orbit_left_behind_watch"

    private fun intent(ctx: Context, id: String, flags: Int): PendingIntent? = PendingIntent.getBroadcast(
        ctx, 0,
        Intent(ctx, LeftBehindWatchReceiver::class.java).setData(Uri.fromParts(SCHEME, id, null)),
        // Mutable: Android adds each fix to it. Explicit component, receiver not exported.
        flags or (if (Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_MUTABLE else 0),
    )

    private const val SCHEME = "orbit-left-behind"

    /** The accessory a watch broadcast is for. */
    fun idOf(intent: Intent): String? = intent.data?.takeIf { it.scheme == SCHEME }?.schemeSpecificPart?.takeIf { it.isNotEmpty() }

    /**
     * Starts watching [id] around [spot] until [until] (wall clock). True when the watch alone is enough; false when
     * there is none (no fine + background location, no fused or network provider on) or Android would hold its fixes
     * back (Orbit in the background): the caller polls then ([LeftBehindWorker]).
     */
    @SuppressLint("MissingPermission") // checked below
    fun add(ctx: Context, id: String, spot: Location, until: Long): Boolean {
        if (!granted(ctx, Manifest.permission.ACCESS_FINE_LOCATION) || !Locator.hasBackground(ctx)) return false
        val left = until - System.currentTimeMillis()
        val lm = ctx.getSystemService(LocationManager::class.java) ?: return false
        val provider = Locator.providers(lm, gpsLast = false).firstOrNull() ?: return false
        if (left <= 0) return false
        val pi = intent(ctx, id, PendingIntent.FLAG_UPDATE_CURRENT) ?: return false
        val ok = runCatching {
            if (Build.VERSION.SDK_INT >= 31) {
                lm.requestLocationUpdates(provider, LocationRequest.Builder(INTERVAL_MS)
                    .setQuality(LocationRequest.QUALITY_BALANCED_POWER_ACCURACY)
                    .setMinUpdateDistanceMeters(MIN_MOVE_M)
                    .setDurationMillis(left)
                    .build(), pi)
            } else {
                lm.requestLocationUpdates(provider, INTERVAL_MS, MIN_MOVE_M, pi)
            }
        }.isSuccess
        if (!ok) {
            pi.cancel() // no watch: [watching] must not see one
            return false
        }
        prefs(ctx).edit { remove(id) }
        LeftBehindWatchEnd.schedule(ctx, id, left)
        return unthrottled()
    }

    /** Whether a watch of [id] is running. */
    fun watching(ctx: Context, id: String): Boolean = intent(ctx, id, PendingIntent.FLAG_NO_CREATE) != null

    /** Stops the watch of [id], if any. */
    fun remove(ctx: Context, id: String) {
        intent(ctx, id, PendingIntent.FLAG_NO_CREATE)?.let { pi ->
            runCatching { ctx.getSystemService(LocationManager::class.java)?.removeUpdates(pi) }
            pi.cancel()
        }
        prefs(ctx).edit { remove(id) }
        LeftBehindWatchEnd.cancel(ctx, id)
    }

    /** A fix for the watch of [id] ([fix] null and [providerOff]: its provider was turned off). */
    suspend fun onUpdate(ctx: Context, id: String, fix: android.location.Location?, providerOff: Boolean) {
        val s = OrbitSettings.get(ctx).snapshot()
        val memo = s.memos[id]
        val since = memo?.disconnectedAt
        val spot = memo?.location
        val now = System.currentTimeMillis()
        // Nothing left to watch (reconnected, muted, alert off, already alerted, window over): stop.
        if (memo == null || since == null || spot == null || memo.muted || !s.leftBehindActive(id, memo.kind) ||
            now - since > Alerts.LEFT_BEHIND_WINDOW_MS || (memo.alertedAt != null && memo.alertedAt >= since)) {
            remove(ctx, id)
            return
        }
        // No more fixes from it (location or that provider turned off): the poll takes over; fixes resume if it is back.
        if (providerOff) {
            LeftBehindWorker.schedule(ctx, id, Alerts.LEFT_BEHIND_STEP_MS, until = now + Alerts.LEFT_BEHIND_POLL_MS)
            return
        }
        val here = Locator.from(fix ?: return, null)
        val outside = Alerts.outsideFence(spot, here)
        val prefs = prefs(ctx)
        val wasOutside = prefs.getBoolean(id, false)
        if (outside != wasOutside) prefs.edit { putBoolean(id, outside) }
        if (!outside || wasOutside) return // inside, or this exit was decided already
        when (LastSeen.evaluate(ctx, id, here)) {
            // Outside but undecided (still on that Wi-Fi, a link may come back): a short poll catches the real walk
            // away; the watch stays for a later exit.
            LastSeen.Verdict.WAIT -> LeftBehindWorker.schedule(ctx, id, Alerts.LEFT_BEHIND_STEP_MS,
                until = now + Alerts.LEFT_BEHIND_POLL_MS)
            else -> remove(ctx, id)
        }
    }

    private fun prefs(ctx: Context) = ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    /**
     * Whether Android hands Orbit its location updates at the asked rate now: only while Orbit's process counts as in
     * the foreground (a foreground service or a visible screen); background apps get them at most every 30 min.
     */
    private fun unthrottled(): Boolean {
        val info = ActivityManager.RunningAppProcessInfo()
        ActivityManager.getMyMemoryState(info)
        return info.importance <= ActivityManager.RunningAppProcessInfo.IMPORTANCE_FOREGROUND_SERVICE
    }
}

/** Fixes of the left-behind watch (LeftBehindWatch). Not exported: only Android's location service, through Orbit's own PendingIntent. */
class LeftBehindWatchReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (dev.orbit.shared.OrbitOff.off) return // Turn Orbit off: does nothing
        val id = LeftBehindWatch.idOf(intent) ?: return
        val fix: android.location.Location? = if (Build.VERSION.SDK_INT >= 33) {
            intent.getParcelableExtra(LocationManager.KEY_LOCATION_CHANGED, android.location.Location::class.java)
        } else {
            @Suppress("DEPRECATION") intent.getParcelableExtra(LocationManager.KEY_LOCATION_CHANGED)
        }
        val providerOff = intent.hasExtra(LocationManager.KEY_PROVIDER_ENABLED) &&
            !intent.getBooleanExtra(LocationManager.KEY_PROVIDER_ENABLED, true)
        if (fix == null && !providerOff) return
        val app = context.applicationContext
        val pending = goAsync()
        scope.launch {
            try {
                LeftBehindWatch.onUpdate(app, id, fix, providerOff)
            } finally {
                pending.finish()
            }
        }
    }

    private companion object {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    }
}

/** Ends a left-behind watch when its 2 h window is over. */
class LeftBehindWatchEnd(context: Context, params: WorkerParameters) : Worker(context, params) {
    override fun doWork(): Result {
        inputData.getString(KEY_ID)?.let { LeftBehindWatch.remove(applicationContext, it) }
        return Result.success()
    }

    companion object {
        private const val KEY_ID = "id"
        private fun work(id: String) = "left-behind-watch-end-$id"

        fun schedule(context: Context, id: String, delayMs: Long) {
            val req = OneTimeWorkRequestBuilder<LeftBehindWatchEnd>()
                .setInitialDelay(delayMs, TimeUnit.MILLISECONDS)
                .setInputData(workDataOf(KEY_ID to id))
                .build()
            WorkManager.getInstance(context).enqueueUniqueWork(work(id), ExistingWorkPolicy.REPLACE, req)
        }

        fun cancel(context: Context, id: String) {
            WorkManager.getInstance(context).cancelUniqueWork(work(id))
        }
    }
}

/**
 * While a left-behind watch waits for the phone to leave a Wi-Fi ([LastSeen.onDisconnected]): every 15 min, checks
 * that OrbitService still hears network changes (Android may have ended it without a restart); if not, the waiting
 * watches start ([LastSeen.resumeWatches]).
 */
class LeftBehindResume(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val ctx = applicationContext
        if (dev.orbit.shared.OrbitOff.off) return Result.success() // Turn Orbit off: Turn on resumes nothing stale
        if (!OrbitService.hearsNetworkChanges) LastSeen.resumeWatches(ctx)
        else if (LastSeen.anyWaiting(ctx)) schedule(ctx)
        return Result.success()
    }

    companion object {
        private const val WORK = "left-behind-resume"
        private const val EVERY_MS = 15 * 60_000L

        fun schedule(context: Context) {
            val req = OneTimeWorkRequestBuilder<LeftBehindResume>().setInitialDelay(EVERY_MS, TimeUnit.MILLISECONDS).build()
            WorkManager.getInstance(context).enqueueUniqueWork(WORK, ExistingWorkPolicy.REPLACE, req)
        }
    }
}

/** Fallback / follow-up check: re-enqueues itself every 5 min until the `until` time while undecided. */
class LeftBehindWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val ctx = applicationContext
        if (dev.orbit.shared.OrbitOff.off || !dev.orbit.shared.Features.isOn(dev.orbit.shared.Features.ALERTS)) return Result.success() // Turn Orbit off, alerts off: no left-behind checks
        val id = inputData.getString(KEY_ID) ?: return Result.success()
        val until = inputData.getLong(KEY_UNTIL, 0L)
        if (LastSeen.evaluate(ctx, id) != LastSeen.Verdict.WAIT) LeftBehindWatch.remove(ctx, id) // decided
        else if (System.currentTimeMillis() + Alerts.LEFT_BEHIND_STEP_MS <= until) schedule(ctx, id, Alerts.LEFT_BEHIND_STEP_MS, until)
        return Result.success()
    }

    companion object {
        private const val KEY_ID = "id"
        private const val KEY_UNTIL = "until"
        private fun work(id: String) = "left-behind-$id"
        fun tag(id: String) = "left:$id"

        fun schedule(context: Context, id: String, delayMs: Long, until: Long) {
            val req = OneTimeWorkRequestBuilder<LeftBehindWorker>()
                .setInitialDelay(delayMs, TimeUnit.MILLISECONDS)
                .setInputData(workDataOf(KEY_ID to id, KEY_UNTIL to until))
                .build()
            WorkManager.getInstance(context).enqueueUniqueWork(work(id), ExistingWorkPolicy.REPLACE, req)
        }

        fun cancel(context: Context, id: String) {
            WorkManager.getInstance(context).cancelUniqueWork(work(id))
        }
    }
}

/** ACL_CONNECTED / ACL_DISCONNECTED of bonded devices (manifest receiver; both are exempt from implicit-broadcast limits). */
class BluetoothReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (dev.orbit.shared.OrbitOff.off) return // Turn Orbit off: does nothing
        val connected = when (intent.action) {
            BluetoothDevice.ACTION_ACL_CONNECTED -> true
            BluetoothDevice.ACTION_ACL_DISCONNECTED -> false
            else -> return
        }
        val device: BluetoothDevice = (if (Build.VERSION.SDK_INT >= 33) {
            intent.getParcelableExtra(BluetoothDevice.EXTRA_DEVICE, BluetoothDevice::class.java)
        } else {
            @Suppress("DEPRECATION") intent.getParcelableExtra(BluetoothDevice.EXTRA_DEVICE)
        }) ?: return
        if (!BluetoothCollector.hasPermission(context)) return
        val app = context.applicationContext
        val pending = goAsync()
        scope.launch {
            try {
                val id = BluetoothCollector.idOf(device)
                // this phone's plain tags: their GATT link (TagLink) reports connects and drops itself
                if (OwnTags.isPlainTag(app, id)) return@launch
                val name = BluetoothCollector.nameOf(device)
                val kind = BluetoothCollector.kindOf(device)
                // ---- Smart triggers (PROTOCOL 26) ---- accessory_state to the PCs, in parallel (fire-and-forget)
                launch { dev.orbit.app.rules.AccessoryEvents.onAcl(app, id, name, kind, connected) }
                // ---- end Smart triggers ----
                if (connected) LastSeen.onConnected(app, id, name, kind) else LastSeen.onDisconnected(app, id, name, kind)
                SyncWorker.refreshNow(app) // agents see the change soon (debounced by WorkManager KEEP)
            } finally {
                pending.finish()
            }
        }
    }

    private companion object {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    }
}
