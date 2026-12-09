// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp

// Settings' Simple and Advanced views (the same rule as the desktop's Settings). Simple draws only the rows the index
// flags `simple` (SettingsCats.ITEMS); Advanced draws everything. A row hides by its title, looked up in that one index,
// so there is no second list to keep: SettingsIndexTest fails when a hidden title isn't indexed, or an Advanced
// setting isn't hidden in Simple. Hiding never changes a value: a setting turned on in Advanced keeps working.
// A feature turned off in Features hides its rows the same way, in both views (SettingsCats.featureOff), and a row
// the index puts on another page hides (SettingsCats.elsewhere): a feature's page shows only its own settings.

/**
 * What a category page draws: [simple] hides the rows [SettingsCats.simpleRow] doesn't keep; [off] = the features
 * turned off (FeatureTable.offIds), whose rows hide in both views, through the same lookup.
 */
@Immutable
data class SettingsView(val cat: String, val simple: Boolean, val off: Set<String> = emptySet())

/** Set on a Settings category page only; elsewhere (onboarding, other screens) every row shows. */
val LocalSettingsView = compositionLocalOf<SettingsView?> { null }

/**
 * Whether the row titled one of [titles] shows: always outside Settings and in Advanced; in Simple when the index
 * keeps it, or when it needs [attention] (a permission missing for something that is on), wherever it lives. Never on
 * a page the index doesn't put it on.
 */
@Composable
fun settingShown(vararg titles: String, attention: Boolean = false): Boolean {
    val v = LocalSettingsView.current ?: return true
    // A block two pages share draws on each only the rows indexed there (SettingsBlocks.kt).
    val here = titles.filterNot { SettingsCats.elsewhere(v.cat, it) }
    if (titles.isNotEmpty() && here.isEmpty()) return false
    if (here.isNotEmpty() && here.all { SettingsCats.featureOff(v.cat, it, v.off) }) return false
    return !v.simple || attention || here.any { SettingsCats.simpleRow(v.cat, it) }
}

/** Draws [content] (a row with the divider above it, or a whole block) when [settingShown]. */
@Composable
fun IndexedRow(vararg titles: String, attention: Boolean = false, content: @Composable () -> Unit) {
    if (settingShown(*titles, attention = attention)) content()
}

/** The control at the top of Settings: two plain words, the current view filled. */
@Composable
fun SettingsViewSwitch(simple: Boolean, onPick: (Boolean) -> Unit) {
    val c = Orbit.colors
    Row(
        Modifier.padding(horizontal = 16.dp, vertical = 4.dp).fillMaxWidth().clip(PillShape).background(c.surface).padding(4.dp)
            .selectableGroup(),
    ) {
        listOf(true to "Simple", false to "Advanced").forEach { (value, label) ->
            val on = simple == value
            Box(
                Modifier.weight(1f).heightIn(min = 40.dp).clip(PillShape).background(if (on) c.accent else Color.Transparent)
                    .selectable(on, role = Role.Tab) { if (!on) onPick(value) },
                contentAlignment = Alignment.Center,
            ) { Text(label, style = MaterialTheme.typography.labelLarge, color = if (on) c.accentText else c.muted, maxLines = 1) }
        }
    }
}

/** The quiet last line of a category in Simple: "3 more in Advanced" switches the view and stays here. */
@Composable
fun MoreInAdvanced(count: Int, onClick: () -> Unit) {
    if (count <= 0) return
    Row(Modifier.padding(top = 8.dp)) { TextBtn("$count more in Advanced", onClick, Orbit.colors.muted) }
}
