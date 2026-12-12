// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import dev.orbit.app.data.SettingsData
import dev.orbit.shared.PairInfo
import dev.orbit.shared.PcGrants

/**
 * What a new PC will get and the one choice about it (PROTOCOL 19.2, 19.6): "Let <PC> read texts, contacts and call
 * log", off by default; the words list only what is left on.
 */
@Composable
private fun PairChoices(p: PairInfo, settings: SettingsData?, reads: Boolean, onReads: (Boolean) -> Unit) {
    val c = Orbit.colors
    val telephony = settings?.shareTelephony == true
    Text(PcGrants.pairingText(p.name, reads && telephony, settings?.sendNotifications == true),
        style = MaterialTheme.typography.bodyMedium, color = c.muted)
    if (telephony) {
        Spacer(Modifier.height(8.dp))
        SettingRow("Let ${p.name} read texts, contacts and call log", "You can change this later in Settings → Paired devices",
            { onReads(!reads) }) { OrbitSwitch(reads, onReads) }
    }
}

/** The confirmation of a code scanned or typed in Orbit: name, address and what the PC will get. */
@Composable
fun PairDialog(p: PairInfo, settings: SettingsData?, onConfirm: (Boolean) -> Unit, onDismiss: () -> Unit) {
    val c = Orbit.colors
    var reads by rememberSaveable(p.code) { mutableStateOf(false) }
    AlertDialog(
        onDismissRequest = onDismiss,
        confirmButton = { TextBtn("Pair", { onConfirm(reads) }, c.text) },
        dismissButton = { TextBtn("Cancel", onDismiss, c.muted) },
        title = {
            NoObscuredTouches()
            Text("Pair with ${p.name} (${p.address})?", style = MaterialTheme.typography.titleLarge)
        },
        text = {
            Column {
                Text("Only pair if this is your PC and you just opened “Add a phone” on it." +
                    if (p.overLan) " Pairing over your home network (key checked)." else "", style = MaterialTheme.typography.bodyMedium)
                Spacer(Modifier.height(8.dp))
                PairChoices(p, settings, reads) { reads = it }
            }
        },
        containerColor = c.surface, titleContentColor = c.text, textContentColor = c.muted,
        shape = IslandShape, tonalElevation = 0.dp,
    )
}

/**
 * An orbit://pair link from outside the app (another app, a QR code read elsewhere): it only fills in this "Pair a
 * device" screen. Nothing pairs until the user presses its own Pair button.
 */
@Composable
fun PairLinkSheet(p: PairInfo, settings: SettingsData?, toast: Toast?, onConfirm: (Boolean) -> Unit, onDismiss: () -> Unit) {
    val c = Orbit.colors
    var reads by rememberSaveable(p.code) { mutableStateOf(false) }
    OrbitSheet(onDismiss, toast) {
        NoObscuredTouches()
        Column(Modifier.fillMaxWidth().padding(start = 20.dp, end = 20.dp, bottom = 20.dp)) {
            Text("Pair a device", style = MaterialTheme.typography.titleLarge, color = c.text, modifier = Modifier.padding(bottom = 8.dp))
            Text("Another app opened a pairing link. Only pair if this is your PC and you just opened “Add a phone” on it.",
                style = MaterialTheme.typography.bodySmall, color = c.muted)
            Spacer(Modifier.height(12.dp))
            Panel {
                SettingRow("PC", p.name)
                Divider()
                SettingRow("Address", p.address + if (p.overLan) " · home network" else " · Tailscale")
                p.pin?.let { pin ->
                    Divider()
                    SettingRow("Key", pin.take(8).chunked(4).joinToString(" ") + "…" + pin.takeLast(4))
                }
            }
            Spacer(Modifier.height(12.dp))
            PairChoices(p, settings, reads) { reads = it }
            Spacer(Modifier.height(16.dp))
            PrimaryButton("Pair with ${p.name}", { onConfirm(reads) }, Modifier.fillMaxWidth())
            Spacer(Modifier.height(8.dp))
            GhostButton("Cancel", onDismiss, Modifier.fillMaxWidth())
        }
    }
}
