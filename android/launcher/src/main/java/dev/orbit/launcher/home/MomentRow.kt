// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.home

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import dev.orbit.launcher.apps.AppEntry
import dev.orbit.launcher.apps.AppMenu
import dev.orbit.launcher.apps.MenuItem
import dev.orbit.launcher.routine.Moment
import dev.orbit.launcher.settings.PrefsCodec
import dev.orbit.launcher.ui.AppIcon
import dev.orbit.launcher.ui.Gap
import dev.orbit.launcher.ui.Glyph
import dev.orbit.launcher.ui.pressable
import dev.orbit.shared.R
import dev.orbit.ui.Orbit

/** What home shows of a moment: which one, and its apps in order. */
class MomentOnHome(val moment: Moment, val apps: List<AppEntry>)

/** What a press in the moment row does. */
class MomentActions(
    val onLaunch: (AppEntry) -> Unit,
    val onPin: (AppEntry) -> Unit,
    val onNotIn: (AppEntry) -> Unit,
    val onHide: (AppEntry) -> Unit,
    val onInfo: (AppEntry) -> Unit,
    val onNotNow: () -> Unit,
    val onChange: () -> Unit,
    val onSettings: () -> Unit,
)

/**
 * The quiet row above the six: the moment's name ("Study time") and up to five apps, type straight on the wallpaper.
 * The name opens a small menu (Not now, Change apps, Routine settings); a long press on an app: Pin to home, Not in
 * this moment, Don't suggest this app, App info. [labels]: the app names under the icons, left out where room is short.
 * Its cells are as wide as the six's, so the two rows line up.
 */
@Composable
fun MomentRow(shown: MomentOnHome, labels: Boolean, wide: Boolean, actions: MomentActions, modifier: Modifier = Modifier) {
    val c = Orbit.colors
    var menu by remember { mutableStateOf(false) }
    val title = shown.moment.title
    val control = listOf(
        MenuItem("Not now") { actions.onNotNow() },
        MenuItem("Change apps") { actions.onChange() },
        MenuItem("Routine settings") { actions.onSettings() },
    )
    Column(modifier.fillMaxWidth().widthIn(max = 520.dp)) {
        Box {
            Row(
                Modifier.defaultMinSize(minHeight = 48.dp).pressable { menu = true }.padding(start = 4.dp, end = 8.dp)
                    .semantics(mergeDescendants = true) {
                        heading()
                        role = Role.Button
                        contentDescription = "$title. Routine options"
                        customActions = control.map { a -> CustomAccessibilityAction(a.label) { a.run(); true } }
                    },
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(title, style = onWallpaper(MaterialTheme.typography.titleSmall), color = c.muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Gap(w = 6.dp)
                Glyph(R.drawable.ic_chevron_right, c.faint, 14.dp, Modifier.rotate(90f))
            }
            AppMenu(menu, { menu = false }, control)
        }
        BoxWithConstraints(Modifier.fillMaxWidth()) {
            val cell = if (wide) 76.dp else maxWidth / PrefsCodec.MAX_FAVOURITES
            Row {
                shown.apps.forEach { app -> MomentIcon(app, shown.moment, labels, actions, Modifier.width(cell)) }
            }
        }
    }
}

@Composable
private fun MomentIcon(app: AppEntry, moment: Moment, label: Boolean, actions: MomentActions, modifier: Modifier = Modifier) {
    val c = Orbit.colors
    var menu by remember { mutableStateOf(false) }
    val items = listOf(
        MenuItem("Pin to home") { actions.onPin(app) },
        MenuItem("Not in ${moment.short}") { actions.onNotIn(app) },
        MenuItem("Don't suggest this app") { actions.onHide(app) },
        MenuItem("App info") { actions.onInfo(app) },
    )
    Box(
        modifier.defaultMinSize(minHeight = 56.dp)
            .pressable(onLongClick = { menu = true }) { actions.onLaunch(app) }
            .semantics {
                role = Role.Button
                contentDescription = "${app.label}, for ${moment.short}"
                onClick("Open") { actions.onLaunch(app); true }
                customActions = items.map { a -> CustomAccessibilityAction(a.label) { a.run(); true } }
            },
        contentAlignment = Alignment.Center,
    ) {
        Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.padding(vertical = 4.dp)) {
            AppIcon(app.key, 44.dp)
            if (label) {
                Gap(h = 4.dp)
                Text(app.label, style = onWallpaper(MaterialTheme.typography.labelSmall), color = c.muted, maxLines = 1, overflow = TextOverflow.Ellipsis,
                    textAlign = TextAlign.Center, modifier = Modifier.padding(horizontal = 2.dp).clearAndSetSemantics { })
            }
        }
        AppMenu(menu, { menu = false }, items)
    }
}
