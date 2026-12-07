// SPDX-License-Identifier: GPL-3.0-or-later
// Portions adapted from scrcpy (https://github.com/Genymobile/scrcpy), Copyright (C) 2018 Genymobile, Copyright (C)
// 2018-2026 Romain Vimont, licensed under the Apache License, Version 2.0: the ActivityThread set-up in create()
// follows scrcpy's Workarounds.java and the shell-package Context follows its FakeContext.java, translated to Kotlin
// and changed for Orbit. See THIRD_PARTY_NOTICES.md.
package dev.orbit.app.mirror

import android.annotation.SuppressLint
import android.content.AttributionSource
import android.content.Context
import android.content.ContextWrapper
import android.content.pm.ApplicationInfo
import android.os.Build
import android.os.Looper

/**
 * A Context for code that adb starts with app_process as the shell user (the injector, the audio capture), which
 * has no app around it. Made from an ActivityThread built here, as scrcpy does.
 */
@SuppressLint("PrivateApi", "DiscouragedPrivateApi", "BlockedPrivateApi", "SoonBlockedPrivateApi")
internal object ShellContext {
    const val PACKAGE = "com.android.shell"
    private const val SHELL_UID = 2000

    /** The system context, or null when this Android doesn't allow building one. */
    val system: Context? by lazy { runCatching { create() }.getOrNull() }

    /** The system context speaking as the shell package, for APIs that check who's calling (audio capture). */
    val shell: Context? by lazy { system?.let { Shell(it) } }

    private class Shell(base: Context) : ContextWrapper(base) {
        override fun getPackageName() = PACKAGE
        override fun getOpPackageName() = PACKAGE
        override fun getApplicationContext(): Context = this

        @SuppressLint("NewApi")
        override fun getAttributionSource(): AttributionSource =
            AttributionSource.Builder(SHELL_UID).setPackageName(PACKAGE).build()
    }

    private fun create(): Context {
        if (Looper.getMainLooper() == null) runCatching { Looper.prepareMainLooper() }
        val at = Class.forName("android.app.ActivityThread")
        val thread = at.getDeclaredConstructor().apply { isAccessible = true }.newInstance()
        at.getDeclaredField("sCurrentActivityThread").apply { isAccessible = true }.set(null, thread)
        // Loading another app's resources (labels, icons) reads the thread's configuration, which on Android 12+
        // lives in a ConfigurationController a bare ActivityThread lacks: without one every label falls back to the
        // activity's class name and every icon fails.
        if (Build.VERSION.SDK_INT >= 31) runCatching {
            val cc = Class.forName("android.app.ConfigurationController")
                .getDeclaredConstructor(Class.forName("android.app.ActivityThreadInternal"))
                .apply { isAccessible = true }.newInstance(thread)
            at.getDeclaredField("mConfigurationController").apply { isAccessible = true }.set(thread, cc)
        }
        runCatching { // mBoundApplication with the shell's package, which some resource and audio paths read
            val bind = Class.forName("android.app.ActivityThread\$AppBindData").getDeclaredConstructor()
                .apply { isAccessible = true }.newInstance()
            val ai = ApplicationInfo().apply { packageName = PACKAGE }
            bind.javaClass.getDeclaredField("appInfo").apply { isAccessible = true }.set(bind, ai)
            at.getDeclaredField("mBoundApplication").apply { isAccessible = true }.set(thread, bind)
        }
        val ctx = at.getDeclaredMethod("getSystemContext").apply { isAccessible = true }.invoke(thread) as Context
        runCatching { // an Application on that context: some phones' icon theming (OPPO, realme) asks for it
            val app = android.app.Application()
            ContextWrapper::class.java.getDeclaredMethod("attachBaseContext", Context::class.java)
                .apply { isAccessible = true }.invoke(app, ctx)
            at.getDeclaredField("mInitialApplication").apply { isAccessible = true }.set(thread, app)
        }
        return ctx
    }
}
