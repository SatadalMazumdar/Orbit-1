// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.deck

import android.text.format.DateFormat
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import dev.orbit.launcher.home.GlanceLine
import dev.orbit.launcher.home.clockText
import dev.orbit.launcher.home.dateText
import dev.orbit.launcher.home.rememberNow
import dev.orbit.launcher.settings.ClockStyle
import dev.orbit.launcher.ui.Gap
import dev.orbit.ui.DarkColors
import dev.orbit.ui.Geist
import dev.orbit.ui.Tabular

/**
 * What a deck on a stand shows after a quiet minute: the time, large and dim on black, the date, and Orbit's one line
 * only while something is live (an agent waiting, music). It always draws light on black, whatever the wallpaper,
 * and steps a few pixels aside every minute so nothing burns into an old screen. Any touch brings the deck back.
 */
@Composable
fun RestingClock(clock: ClockStyle, line: GlanceLine, onWake: () -> Unit) {
    val c = DarkColors
    val context = LocalContext.current
    val now = rememberNow()
    val (time, half) = clockText(now, clock.is24(DateFormat.is24HourFormat(context)))
    val config = LocalConfiguration.current
    val size = minOf(config.screenWidthDp * 0.30f, config.screenHeightDp * 0.34f).coerceIn(72f, 220f)
    val step = now.minute % 5 - 2
    Box(
        Modifier.fillMaxSize().background(Color.Black) // solid: nothing of the deck ghosts through, and an OLED panel is off around the clock
            .semantics { contentDescription = "Resting. $time $half, ${dateText(now)}. ${line.text}"; onClick("Wake the deck") { onWake(); true } },
        contentAlignment = Alignment.Center,
    ) {
        Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.offset((step * 7).dp, (-step * 5).dp).padding(24.dp)) {
            Row(verticalAlignment = Alignment.Bottom) {
                Text(time, style = TextStyle(fontFamily = Geist, fontWeight = FontWeight.Normal, fontSize = size.sp, lineHeight = size.sp, letterSpacing = (-0.04).em).merge(Tabular),
                    color = c.text.copy(alpha = 0.86f), maxLines = 1, softWrap = false)
                if (half.isNotEmpty()) {
                    Gap(w = 10.dp)
                    Text(half, style = MaterialTheme.typography.headlineSmall, color = c.faint, modifier = Modifier.padding(bottom = (size * 0.17f).dp))
                }
            }
            Text(dateText(now), style = MaterialTheme.typography.headlineSmall.copy(fontWeight = FontWeight.Normal), color = c.faint)
            if (line.live && line.text.isNotBlank()) {
                Gap(h = 28.dp)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(Modifier.size(8.dp).clip(CircleShape).background(c.live))
                    Gap(w = 12.dp)
                    Text(line.text, style = MaterialTheme.typography.titleMedium, color = c.text.copy(alpha = 0.8f), maxLines = 2, overflow = TextOverflow.Ellipsis, textAlign = TextAlign.Center)
                }
            }
        }
    }
}
