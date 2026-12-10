// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.control

import android.app.AppOpsManager
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.InstallSourceInfo
import android.os.Build
import android.os.Bundle
import android.os.Process
import android.provider.Settings
import android.util.Log
import dev.orbit.app.data.OrbitRepository
import dev.orbit.shared.Control
import dev.orbit.shared.ControlCaps
import dev.orbit.shared.OrbitOff
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * "Control from your PC" (CTRL-CONTRACT): whether Orbit's Accessibility service is on, what the report says about it,
 * and the system pages that turn it on. The service itself is [ControlService]; the stream to the PC [ControlLink].
 */
object ControlState {
    private const val TAG = "OrbitControl"
    internal val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private val _connected = MutableStateFlow(false)
    /** The service is turned on in Android's settings and bound (what `Report.control.on` says, with Orbit on). */
    val connected: StateFlow<Boolean> = _connected.asStateFlow()

    /** `Report.control` (CTRL-CONTRACT 2). */
    fun caps(): ControlCaps = ControlCaps(on = _connected.value && !OrbitOff.off, keys = Control.keysFor(Build.VERSION.SDK_INT))

    private var reportJob: Job? = null

    /** The service connected or went away: the PCs hear it in a fresh report within about a second (contract: 2 s). */
    internal fun setConnected(ctx: Context, on: Boolean) {
        if (_connected.value == on) return
        _connected.value = on
        Log.i(TAG, "Control from your PC ${if (on) "on" else "off"}")
        val app = ctx.applicationContext
        synchronized(this) {
            reportJob?.cancel()
            reportJob = scope.launch {
                delay(300) // a quick off-and-on (Android rebinding) is one report
                runCatching { OrbitRepository.get(app).reportSoon() }
            }
        }
    }

    fun component(ctx: Context) = ComponentName(ctx, ControlService::class.java)

    /** Turned on in Android's Accessibility settings (bound or not yet). */
    fun enabledInSettings(ctx: Context): Boolean {
        val list = Settings.Secure.getString(ctx.contentResolver, Settings.Secure.ENABLED_ACCESSIBILITY_SERVICES) ?: return false
        val me = component(ctx)
        return list.split(':').any { ComponentName.unflattenFromString(it.trim()) == me }
    }

    fun isOn(ctx: Context): Boolean = _connected.value || enabledInSettings(ctx)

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
