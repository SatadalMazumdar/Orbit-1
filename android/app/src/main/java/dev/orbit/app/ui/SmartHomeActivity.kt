// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import android.content.Context
import android.content.Intent
import android.os.Bundle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.fragment.app.FragmentActivity
import dev.orbit.shared.Features

/**
 * Home (PROTOCOL 54) of one paired PC: its smart devices, scenes, cameras, clips and routines, all through that PC.
 * Opened from the PC's page, from a camera alert ([EXTRA_CAMERA]: that camera's live view opens at once) or from a
 * routine on the app's Home screen ([EXTRA_ROUTINE]: the routines are shown and that one opens). Behind
 * Lock Orbit like the rest of the app; with Home turned off in Features it opens nothing.
 */
class SmartHomeActivity : FragmentActivity() {
    private var target by mutableStateOf<Target?>(null)

    private data class Target(val pc: String, val camera: String?, val routine: String?)

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        if (!open(intent)) return
        setContent {
            OrbitTheme {
                SystemBarIcons(window)
                LockGate {
                    target?.let { t -> key(t) { SmartHomeScreen(t.pc, t.camera, onBack = ::finish, openRoutine = t.routine) } }
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        open(intent)
    }

    private fun open(i: Intent): Boolean {
        val pc = i.getStringExtra(EXTRA_PC)
        if (pc.isNullOrEmpty() || dev.orbit.shared.OrbitOff.off || !Features.isOn(Features.HOME)) {
            finish()
            return false
        }
        target = Target(pc, i.getStringExtra(EXTRA_CAMERA)?.takeIf { it.isNotEmpty() }, i.getStringExtra(EXTRA_ROUTINE)?.takeIf { it.isNotEmpty() })
        return true
    }

    companion object {
        private const val EXTRA_PC = "deviceId"
        private const val EXTRA_CAMERA = "camera"
        private const val EXTRA_ROUTINE = "routine"

        /** Home of the paired PC [pcId]; with [camera], that camera's live view on top; with [routine] (a rule id), that routine open. */
        fun intent(context: Context, pcId: String, camera: String? = null, routine: String? = null): Intent =
            Intent(context, SmartHomeActivity::class.java).putExtra(EXTRA_PC, pcId).putExtra(EXTRA_CAMERA, camera).putExtra(EXTRA_ROUTINE, routine)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
    }
}
