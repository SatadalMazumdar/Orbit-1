// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import android.content.Context
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.orbit.app.agent.AgentCallCenter
import dev.orbit.app.data.FeatureSwitches
import dev.orbit.app.find.Ringer
import dev.orbit.app.medialink.LinkService
import dev.orbit.shared.MediaLinks
import dev.orbit.app.data.SettingsData
import dev.orbit.shared.Feature
import dev.orbit.shared.Features

// Settings → Features: one row per feature (name, what you get, a switch), the same in Simple and Advanced. A row whose
// feature was already a master switch reads and writes that switch, through the flow it always had (a module's
// disclosure and permissions, the calendar's permission); the others are FeatureSwitches. Off hides the feature's
// settings, its Home blocks and its Quick search results; its settings are kept for when it comes back.

/** features.json's Android half, read once (an app asset, like howto.json). */
fun loadFeatures(context: Context): List<Feature> =
    Features.parse(runCatching { context.assets.open("features.json").bufferedReader().use { it.readText() } }.getOrNull(), Features.ANDROID)

/** The features that are off now, for hiding: the new switches plus the existing ones (FeatureTable). */
@Composable
fun rememberFeaturesOff(settings: SettingsData?): Set<String> {
    val newOff by FeatureSwitches.off.collectAsStateWithLifecycle()
    return remember(settings, newOff) { FeatureTable.offIds(settings, newOff) }
}

/** The page's rows. Each switch writes where its feature lives; turning on asks only what that feature always asked. */
@Composable
fun FeaturesList(vm: MainViewModel, settings: SettingsData) {
    val c = Orbit.colors
    val context = LocalContext.current
    val features = remember { loadFeatures(context) }
    val newOff by FeatureSwitches.off.collectAsStateWithLifecycle()
    val calls = rememberModuleSetter(vm, ModuleIds.CALLS, "Calls & SMS")
    val notifications = rememberModuleSetter(vm, ModuleIds.NOTIFICATIONS, "Notifications")
    val remote = rememberModuleSetter(vm, ModuleIds.REMOTE, "Remote control")
    val calendar = rememberCalendarSetter()
    val set: (String, Boolean) -> Unit = { id, on ->
        when (id) {
            Features.CALLS -> calls(on)
            Features.NOTIFICATIONS -> notifications(on)
            Features.REMOTE -> remote(on)
            Features.CLIPBOARD -> vm.setClipboardSync(on)
            Features.CALENDAR -> calendar(on)
            Features.OTHER_NOTIFICATIONS -> vm.setShowOtherNotifications(on)
            else -> if (id in Features.NEW_ON_ANDROID) {
                FeatureSwitches.set(context, id, on)
                if (!on) stopNow(context, id)
            }
        }
    }
    Column {
        Text("Turn off what you don’t use. Its settings are kept for when you turn it back on.",
            style = MaterialTheme.typography.bodySmall, color = c.muted, modifier = Modifier.padding(start = 4.dp, bottom = 8.dp))
        Panel {
            features.filter { FeatureTable.row(it.id) != null }.forEachIndexed { i, f ->
                val on = FeatureTable.row(f.id)!!.isOn(settings, newOff)
                if (i > 0) Divider()
                SettingRow(f.name, f.line, { set(f.id, !on) }) { OrbitSwitch(on) { set(f.id, it) } }
            }
        }
    }
}

/** What a feature turned off stops at once (the rest stops at its next check: a watcher, a message, a receiver). */
private fun stopNow(context: Context, id: String) {
    val links = when (id) {
        Features.PHONE_MIC -> listOf(MediaLinks.MIC, MediaLinks.CAMERA)
        Features.MEDIA -> listOf(MediaLinks.LISTEN, MediaLinks.SPEAKERS)
        else -> emptyList()
    }
    links.forEach { k -> runCatching { LinkService.live[k]?.stopLink(tellPc = true) } }
    when (id) {
        Features.FIND -> runCatching { Ringer.stop(context) }
        Features.AGENTS -> runCatching { AgentCallCenter.silence(context) }
    }
}
