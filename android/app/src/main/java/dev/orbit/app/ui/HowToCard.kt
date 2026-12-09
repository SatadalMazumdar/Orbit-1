// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import android.content.Context
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import dev.orbit.shared.HowToText
import dev.orbit.shared.HowTos
import dev.orbit.shared.SettingsSearch

// Settings' "How to" (the dashboard's too): at the top of a category, a button opens a card with one row per setting
// showing now (Simple or Advanced) — its name, what it does, and “Try: …”. A row scrolls to its setting and tints it,
// like a search result. Search results show the how line under each one. The words: howto.json (:shared HowTos).

/** howto.json's "phone" half for Android, read from the app's assets; empty when it is missing or bad. */
fun loadHowTos(context: Context): Map<String, HowToText> =
    HowTos.parse(runCatching { context.assets.open("howto.json").bufferedReader().use { it.readText() } }.getOrNull())

/** "How to" / "Hide how to", at the right of a category's top. */
@Composable
fun HowToButton(open: Boolean, onToggle: () -> Unit) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
        TextBtn(if (open) "Hide how to" else "How to", onToggle, Orbit.colors.muted)
    }
}

/** The card: [rows] in index order; [onPick] scrolls to that setting. */
@Composable
fun HowToCard(rows: List<Pair<SettingsSearch.Item, HowToText>>, onPick: (SettingsSearch.Item) -> Unit) {
    val c = Orbit.colors
    Panel(Modifier.padding(bottom = 8.dp)) {
        rows.forEachIndexed { i, (item, t) ->
            if (i > 0) Divider()
            Column(Modifier.fillMaxWidth().clickable { onPick(item) }.padding(horizontal = 16.dp, vertical = 10.dp)) {
                Text(item.label, style = MaterialTheme.typography.titleSmall, color = c.text)
                Text(t.how, style = MaterialTheme.typography.bodySmall, color = c.muted)
                Text("Try: ${t.eg}", style = MaterialTheme.typography.bodySmall, color = c.faint)
            }
        }
    }
}
