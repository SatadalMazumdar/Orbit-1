// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.control

import android.app.AppOpsManager
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.InstallSourceInfo
import android.database.ContentObserver
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.Process
import android.os.SystemClock
import android.provider.Settings
import android.util.Log
import dev.orbit.app.data.OrbitRepository
import dev.orbit.shared.Control
import dev.orbit.shared.ControlCaps
import dev.orbit.shared.ControlRules
import dev.orbit.shared.ControlRules.Service
import dev.orbit.shared.OrbitOff
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull

/**
 * "Control from your PC" (CTRL-CONTRACT): one truth for whether Orbit's Accessibility service is on, what the report
 * says about it, and the system pages that turn it on. The service itself is [ControlService]; the stream to the PC
 * [ControlLink]; the decisions [ControlRules].
 *
 * The truth: on = turned on in Android's settings AND an instance connected ([Service.ON]). Turned on but not connected
 * is [Service.STARTING] for a moment (Android binding or rebinding it: wait, never ask to turn it on), then
 * [Service.NOT_RUNNING] (turning it off and on again helps). Only the current instance connects or clears it
 * ([ControlService]), and a change of `on` reaches the PCs in a report that is tried again until one PC has it.
 */
object ControlState {
    private const val TAG = "OrbitControl"
    internal val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private val _status = MutableStateFlow(Service.OFF)
    /** The service as one truth ([refresh] keeps it current). */
    val status: StateFlow<Service> = _status.asStateFlow()

    private val lock = Any()
    private var unboundSince = 0L // elapsedRealtime: turned on without a connected instance since then (0: not so)
    @Volatile private var reportedOn = false // what the report says (ControlRules.reportOn)
    private var graceJob: Job? = null
    private var reportJob: Job? = null
    @Volatile private var watching = false

    /** `Report.control` (CTRL-CONTRACT 2), from the current truth. */
    fun caps(ctx: Context): ControlCaps {
        refresh(ctx)
        return ControlCaps(on = reportedOn && !OrbitOff.off, keys = Control.keysFor(Build.VERSION.SDK_INT))
    }

    /** Looks again (the service connected or went away, the setting changed, a PC wants the phone, a page opened). */
    fun refresh(ctx: Context): Service {
        val app = ctx.applicationContext
        watch(app)
        val enabled = enabledInSettings(app)
        val bound = ControlService.instance != null
        val now = SystemClock.elapsedRealtime()
        var changedOn: Boolean? = null
        val s: Service
        synchronized(lock) {
            if (enabled && !bound) { if (unboundSince == 0L) unboundSince = now } else unboundSince = 0L
            s = ControlRules.service(enabled, bound, if (unboundSince == 0L) 0L else now - unboundSince)
            val was = _status.value
            _status.value = s
            if (was != s) ControlLog.w("Control from your PC: ${was.name.lowercase()} -> ${s.name.lowercase()} (enabled $enabled, connected $bound)")
            val on = ControlRules.reportOn(s, reportedOn, orbitOff = false)
            if (on != reportedOn) { reportedOn = on; changedOn = on }
            graceJob?.cancel()
            graceJob = if (s == Service.STARTING) scope.launch {
                delay(ControlRules.BIND_GRACE_MS - (now - unboundSince) + 50)
                refresh(app) // still not connected: not running
            } else null
        }
        changedOn?.let { report(app, it) }
        return s
    }

    /**
     * Waits up to [ms] for the service to connect (it is turned on and Android is binding it), then looks again: ON,
     * or what it is after the wait.
     */
    suspend fun awaitConnected(ctx: Context, ms: Long): Service {
        if (refresh(ctx) == Service.ON) return Service.ON
        withTimeoutOrNull(ms) { status.first { it == Service.ON || it == Service.OFF } }
        return refresh(ctx)
    }

    /** The service connected ([ControlService.onServiceConnected], the current instance). */
    internal fun connected(ctx: Context) {
        refresh(ctx)
    }

    /** The current instance went away ([ControlService] only calls this for itself while it is the current one). */
    internal fun disconnected(ctx: Context) {
        refresh(ctx)
    }

    /**
     * `on` changed: the PCs hear it in a fresh report within about a second (contract: 2 s), tried again while no PC
     * took it (the phone between networks, the PC asleep) until one has it ([ControlRules.reportRetryMs]).
     */
    private fun report(app: Context, on: Boolean) {
        ControlLog.w("Control from your PC: reporting on=$on")
        synchronized(lock) {
            reportJob?.cancel()
            reportJob = scope.launch {
                delay(300) // a quick off-and-on is one report
                val started = SystemClock.elapsedRealtime()
                var attempt = 0
                while (true) {
                    if (OrbitOff.off) return@launch // nothing is reported while Orbit is off; turning it on reports
                    val repo = OrbitRepository.get(app)
                    val reached = runCatching { repo.reportReachedPc(repo.reportSoon()) }.getOrDefault(false)
                    if (reached) {
                        if (attempt > 0) ControlLog.w("Control from your PC: on=$on reached a PC after ${attempt + 1} tries")
                        return@launch
                    }
                    val wait = ControlRules.reportRetryMs(attempt, SystemClock.elapsedRealtime() - started) ?: run {
                        ControlLog.w("Control from your PC: on=$on reached no PC; the regular reports carry it")
                        return@launch
                    }
                    if (attempt == 0) ControlLog.w("Control from your PC: on=$on reached no PC yet; trying again")
                    attempt++
                    delay(wait)
                }
            }
        }
    }

    /** Android's setting changes reach [refresh] at once (turned on or off while Orbit runs, by the person or the OEM). */
    private fun watch(app: Context) {
        if (watching) return
        synchronized(this) {
            if (watching) return
            watching = true
        }
        runCatching {
            app.contentResolver.registerContentObserver(
                Settings.Secure.getUriFor(Settings.Secure.ENABLED_ACCESSIBILITY_SERVICES), false,
                object : ContentObserver(Handler(Looper.getMainLooper())) {
                    override fun onChange(selfChange: Boolean) {
                        refresh(app)
                    }
                },
            )
        }.onFailure { Log.w(TAG, "can't watch the Accessibility setting: ${it.javaClass.simpleName}") }
    }

    fun component(ctx: Context) = ComponentName(ctx, ControlService::class.java)

    /** Turned on in Android's Accessibility settings (bound or not yet). */
    fun enabledInSettings(ctx: Context): Boolean {
        val list = Settings.Secure.getString(ctx.contentResolver, Settings.Secure.ENABLED_ACCESSIBILITY_SERVICES) ?: return false
        val me = component(ctx)
        return list.split(':').any { ComponentName.unflattenFromString(it.trim()) == me }
    }

    /** The person has turned it on (connected or not yet): never ask them to turn it on then. */
    fun isOn(ctx: Context): Boolean = ControlService.instance != null || enabledInSettings(ctx)

    /**
     * Android's page for Orbit's service where the phone has one (Android 13+ on most phones), else the Accessibility
     * list with Orbit's row picked out where Settings supports that (AOSP's ":settings:fragment_args_key").
     */
    fun openSettings(ctx: Context): Boolean {
        val flat = component(ctx).flattenToString()
        fun open(i: Intent) = runCatching { ctx.startActivity(i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }.isSuccess
        if (Build.VERSION.SDK_INT >= 33 && open(Intent(ACTION_DETAILS).putExtra(Intent.EXTRA_COMPONENT_NAME, flat))) return true
        val list = Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS)
            .putExtra(":settings:fragment_args_key", flat)
            .putExtra(":settings:show_fragment_args", Bundle().apply { putString(":settings:fragment_args_key", flat) })
        return open(list)
    }

    /**
     * Android 13+ may hold the service back as a "restricted setting" for an app installed outside an app store until
     * the person allows it in App info. True when that may be so (not from a store, and not known to be allowed).
     */
    fun mayBeRestricted(ctx: Context): Boolean {
        if (Build.VERSION.SDK_INT < 33) return false
        val fromStore = runCatching {
            val info: InstallSourceInfo = ctx.packageManager.getInstallSourceInfo(ctx.packageName)
            info.packageSource == android.content.pm.PackageInstaller.PACKAGE_SOURCE_STORE
        }.getOrDefault(false)
        if (fromStore) return false
        // The app op behind "Allow restricted settings" (Android 13–14); a phone that doesn't know it just shows the help.
        val allowed = runCatching {
            ctx.getSystemService(AppOpsManager::class.java)
                ?.unsafeCheckOpNoThrow(OP_RESTRICTED_SETTINGS, Process.myUid(), ctx.packageName) == AppOpsManager.MODE_ALLOWED
        }.getOrDefault(false)
        return !allowed
    }

    private const val ACTION_DETAILS = "android.settings.ACCESSIBILITY_DETAILS_SETTINGS"
    private const val OP_RESTRICTED_SETTINGS = "android:access_restricted_settings"
}

/**
 * What "Control from your PC" logs: its state changes, the streams and the reason for every `busy`, never a key, text,
 * clipboard or screen. At warning level, because phones like ColorOS drop an app's info lines from logcat in release
 * builds (R8 keeps these: nothing strips android.util.Log, see proguard-rules.pro).
 */
object ControlLog {
    private const val TAG = "OrbitControl"
    fun w(msg: String) {
        Log.w(TAG, msg)
    }
}
