// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.sync

import android.app.AlarmManager
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.media.AudioManager
import android.os.Build
import dev.orbit.app.phonelink.PhoneControls

/**
 * Focus and timers are gone. Before, a PC's focus session changed this phone itself: Do Not Disturb to
 * priority with the session's call rules, the ringer to vibrate, its media paused, kept in the "orbit_focus" prefs so
 * it could be put back. Nothing starts a session any more and nothing would end one, so a session still on when Orbit
 * was updated is put back at the first start ([cleanUp], from OrbitApp): Do Not Disturb and its rules, the ringer,
 * each only while it is still as focus left it. Paused media stays paused (it could be days later). Then the prefs,
 * the leftover alarms of the timers and of focus' end go. Plain Do Not Disturb sync (DeviceSync) is untouched.
 */
object RetiredFocus {
    private const val PREFS = "orbit_focus"
    private const val ACTIVE = "active"
    private const val DND = "dnd"
    private const val RINGER = "ringer"
    private const val POLICY = "policy" // "categories,callSenders,messageSenders,visualEffects,conversationSenders"

    // What 5.0's timers.TimerReceiver alarms were (request code, action): cancelled by name, the class is gone.
    private const val RECEIVER = "dev.orbit.app.timers.TimerReceiver"
    private val ALARMS = listOf(0x74696d to "dev.orbit.TIMER_ALARM", 0x666f63 to "dev.orbit.FOCUS_END")

    fun cleanUp(context: Context) {
        val app = context.applicationContext
        val p = app.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        if (p.all.isEmpty()) return
        if (p.getBoolean(ACTIVE, false)) runCatching { putBack(app, p.getBoolean(DND, false), p.getInt(RINGER, -1), p.getString(POLICY, null)) }
        p.edit().clear().commit()
        runCatching { app.deleteSharedPreferences(PREFS) }
        val am = app.getSystemService(AlarmManager::class.java)
        for ((code, action) in ALARMS) runCatching {
            val i = Intent(action).setClassName(app.packageName, RECEIVER)
            PendingIntent.getBroadcast(app, code, i, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_NO_CREATE)?.let { am?.cancel(it); it.cancel() }
        }
    }

    private fun putBack(app: Context, dnd: Boolean, ringer: Int, policy: String?) {
        val nm = app.getSystemService(NotificationManager::class.java)
        if (nm != null && PhoneControls.dndAccess(app)) {
            if (dnd && runCatching { nm.currentInterruptionFilter }.getOrNull() == NotificationManager.INTERRUPTION_FILTER_PRIORITY) {
                DeviceSync.markRemoteDnd() // not the user's own change: no dnd_sync echo
                runCatching { nm.setInterruptionFilter(NotificationManager.INTERRUPTION_FILTER_ALL) }
            }
            decode(policy)?.let { prev -> runCatching { nm.notificationPolicy = prev } }
        }
        val am = app.getSystemService(AudioManager::class.java)
        if (ringer >= 0 && am != null && am.ringerMode == AudioManager.RINGER_MODE_VIBRATE) {
            DeviceSync.markRemoteDnd()
            runCatching { am.ringerMode = ringer }
        }
    }

    private fun decode(s: String?): NotificationManager.Policy? {
        val v = s?.split(',')?.mapNotNull { it.toIntOrNull() }?.takeIf { it.size == 5 } ?: return null
        return runCatching {
            when {
                Build.VERSION.SDK_INT >= 30 && v[4] >= 0 -> NotificationManager.Policy(v[0], v[1], v[2], v[3], v[4])
                Build.VERSION.SDK_INT >= 28 -> NotificationManager.Policy(v[0], v[1], v[2], v[3])
                else -> @Suppress("DEPRECATION") NotificationManager.Policy(v[0], v[1], v[2])
            }
        }.getOrNull()
    }
}
