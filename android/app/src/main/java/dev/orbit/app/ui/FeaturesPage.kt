// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import android.content.Context
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.orbit.app.R
import dev.orbit.app.agent.AgentCallCenter
import dev.orbit.app.data.FeatureSwitches
import dev.orbit.app.find.Ringer
import dev.orbit.app.medialink.LinkService
import dev.orbit.shared.MediaLinks
import dev.orbit.app.data.SettingsData
import dev.orbit.shared.Feature
import dev.orbit.shared.Features

// Settings → Features: one row per feature (icon, name, what you get, a switch, an arrow), the same in Simple and
// Advanced. The row opens the feature's page (SettingsScreen): its switch, its line, and every setting whose index item
// names it (SettingsBlocks.kt). A feature that was already a master switch reads and writes that switch, through the
// flow it always had (a module's disclosure and permissions, the calendar's permission); the others are
// FeatureSwitches. Off hides the feature's settings (its page shows only the switch), its Home blocks and its Quick
// search results; its settings are kept for when it comes back.

/** features.json's Android half, read once (an app asset, like howto.json). */
fun loadFeatures(context: Context): List<Feature> =
    Features.parse(runCatching { context.assets.open("features.json").bufferedReader().use { it.readText() } }.getOrNull(), Features.ANDROID)

/** The features that are off now, for hiding: the new switches plus the existing ones (FeatureTable). */
@Composable
fun rememberFeaturesOff(settings: SettingsData?): Set<String> {
    val newOff by FeatureSwitches.off.collectAsStateWithLifecycle()
    return remember(settings, newOff) { FeatureTable.offIds(settings, newOff) }
}

/**
 * Turns feature [id] on or off where it lives; turning on asks only what that feature always asked (a module's
 * disclosure and permissions, the calendar's permission). Remembered once by SettingsScreen, for the list and the pages.
 */
@Composable
fun rememberFeatureSetter(vm: MainViewModel): (String, Boolean) -> Unit {
    val context = LocalContext.current
    val calls = rememberModuleSetter(vm, ModuleIds.CALLS, "Calls & SMS")
    val notifications = rememberModuleSetter(vm, ModuleIds.NOTIFICATIONS, "Notifications")
    val remote = rememberModuleSetter(vm, ModuleIds.REMOTE, "Remote control")
    val calendar = rememberCalendarSetter()
    return { id, on ->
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
}

/** The words of a feature's page. */
object FeatureText {
    const val TURN_ON = "Turn it on to see its settings."
    const val NOTHING_TO_SET = "Nothing to set here: it works by itself while it’s on."
    const val INTRO = "Turn off what you don’t use. Its settings are kept for when you turn it back on."
}

/**
 * The page's rows: icon, name, what you get, the switch, an arrow. The switch turns the feature on or off where it
 * lives ([set]); the rest of the row opens its page ([onOpen]). Turning on a feature that leads into a setup (a
 * disclosure, a permission) does that, then opens its page.
 */
@Composable
fun FeaturesList(vm: MainViewModel, settings: SettingsData, set: (String, Boolean) -> Unit, onOpen: (String) -> Unit) {
    val c = Orbit.colors
    val context = LocalContext.current
    val features = remember { loadFeatures(context) }
    val newOff by FeatureSwitches.off.collectAsStateWithLifecycle()
    Column {
        Text(FeatureText.INTRO, style = MaterialTheme.typography.bodySmall, color = c.muted, modifier = Modifier.padding(start = 4.dp, bottom = 8.dp))
        Panel {
            features.filter { FeatureTable.row(it.id) != null }.forEachIndexed { i, f ->
                val on = FeatureTable.row(f.id)!!.isOn(settings, newOff)
                if (i > 0) Divider()
                FeatureRow(f, SettingsCats.cat(SettingsCats.page(f.id))?.icon, on, onOpen = { onOpen(f.id) }) { want ->
                    set(f.id, want)
                    if (want && f.id in FeatureTable.SETUP) onOpen(f.id)
                }
            }
        }
    }
}

/** One feature in the list: the row opens its page, the switch is its own control; TalkBack names both. */
@Composable
private fun FeatureRow(f: Feature, icon: Int?, on: Boolean, onOpen: () -> Unit, onSwitch: (Boolean) -> Unit) {
    val c = Orbit.colors
    Row(
        Modifier.fillMaxWidth().clickable(onClickLabel = "Open ${f.name}", role = Role.Button, onClick = onOpen)
            .heightIn(min = 64.dp).padding(start = 16.dp, end = 8.dp, top = 8.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (icon != null) {
            Glyph(icon, if (on) c.text else c.muted, 20.dp)
            Spacer(Modifier.width(14.dp))
        }
        Column(Modifier.weight(1f)) {
            Text(f.name, style = MaterialTheme.typography.titleSmall, color = c.text)
            Text(f.line, style = MaterialTheme.typography.bodySmall, color = c.muted)
        }
        Spacer(Modifier.width(8.dp))
        NamedSwitch(on, f.name, onSwitch)
        Spacer(Modifier.width(4.dp))
        Glyph(R.drawable.ic_chevron_right, c.muted, 16.dp)
    }
}

/**
 * The top of a feature's page: what you get and its switch (the same switch as its row in Features). A feature whose
 * switch was a setting before (Calls & SMS, Notifications, Calendar…) is that setting: its search result lands here.
 */
@Composable
fun FeatureTop(id: String, page: SettingsCat, line: String?, on: Boolean, onSwitch: (Boolean) -> Unit) {
    val master = FeatureTable.row(id)?.master?.let { m -> SettingsCats.ITEMS.firstOrNull { it.id == m }?.target }
    Panel {
        Box(if (master != null) settingHighlight(master) else Modifier) {
            SettingRow(page.label, line, { onSwitch(!on) }, icon = page.icon) { OrbitSwitch(on, onSwitch) }
        }
    }
}

/** The one quiet line of a feature's page: off ("Turn it on…") or nothing to set. */
@Composable
fun FeatureNote(text: String) {
    Text(text, style = MaterialTheme.typography.bodyMedium, color = Orbit.colors.muted, modifier = Modifier.padding(start = 4.dp, top = 12.dp))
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
