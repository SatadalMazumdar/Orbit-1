// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.unit.dp
import dev.orbit.shared.Actions
import dev.orbit.shared.Device
import dev.orbit.shared.Format

/** A line that replaces the tile's meta (pending timer, left-behind) and, with [action], its button. */
class TileNotice(val text: String, val warn: Boolean, val action: Pair<String, () -> Unit>? = null)

class TileCallbacks(
    val open: (Device) -> Unit,
    /** Auth-wrapped action run (optimistic in the view model). */
    val run: (Device, String) -> Unit,
    /** Long-press: show the radial menu around the ring centered at [Offset] (root coordinates). */
    val radialOpen: (Device, Offset) -> Unit,
    val radialDrag: (Offset) -> Unit,
    val radialRelease: () -> Unit,
)

/** A Find Hub tag's ring: full and thin like a device without battery, never dimmed or animated (nothing to track). */
internal val FIND_HUB_RING = RingModel(1f, thin = true, tone = RingTone.Offline, online = true, charging = false)

/** Placeholder tile while the first sync runs (static: no shimmer loop). */
@Composable
fun SkeletonTile(modifier: Modifier = Modifier) {
    val c = Orbit.colors
    Column(modifier.fillMaxWidth().clip(TileShape).background(c.surface).padding(14.dp)) {
        OrbitRing(RingModel(1f, thin = true, tone = RingTone.Offline, online = false, charging = false), null, 56.dp)
        Spacer(Modifier.height(10.dp))
        Box(Modifier.width(90.dp).height(14.dp).clip(PillShape).background(c.raised))
        Spacer(Modifier.height(8.dp))
        Box(Modifier.width(120.dp).height(10.dp).clip(PillShape).background(c.raised))
        Spacer(Modifier.height(14.dp))
        Box(Modifier.fillMaxWidth().height(44.dp).clip(PillShape).background(c.raised.copy(alpha = 0.6f)))
    }
}

/** The pending-timer / left-behind notice of a tile, if any. */
fun tileNotice(
    d: Device, leftBehind: Boolean, onCancel: () -> Unit, onWithMe: () -> Unit,
): TileNotice? {
    val p = d.pending?.takeIf { d.online && it.action.isNotBlank() }
    if (p != null) {
        val at = p.atInstant?.let { " " + Format.clock(it) } ?: ""
        return TileNotice("${Actions.pendingVerb(p.action)}$at", warn = true, action = "Cancel" to onCancel)
    }
    if (leftBehind) {
        val seen = Format.lastSeen(d).ifEmpty { "Not connected" }
        return TileNotice("Left behind? $seen", warn = true, action = "With me" to onWithMe)
    }
    return null
}
