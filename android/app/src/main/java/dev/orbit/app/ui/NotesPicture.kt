// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import dev.orbit.app.R
import dev.orbit.app.notes.NotesPictures
import dev.orbit.app.notes.NotesVault
import dev.orbit.shared.MdTarget

// Orbit Notes: a picture written inside a note (docs/NOTES.md 1 and 4), shown in place in the reading view, and the
// full-screen viewer a tap opens.

/** The longest side a picture is decoded at: in the text column, and full screen (room to zoom in). */
private const val COLUMN_SIDE = 2048
private const val VIEWER_SIDE = 2048
/** The tallest a picture stands in the text: a taller one is shown narrower. */
private val TALL = 480.dp

/**
 * [pic] of the note [from], as wide as the text column at most (never wider than it is), the app's corner radius, its
 * caption under it. While it loads: a quiet box of its shape when that is known. Not on the phone and no PC in reach,
 * or failed: the caption and why, a tap tries again. [onOpen]: a tap on the picture (its vault path, the caption).
 */
@Composable
internal fun NotePicture(pic: MdTarget.Picture, from: String, state: NotesVault.State, onOpen: (String, String) -> Unit) {
    val c = Orbit.colors
    val context = LocalContext.current
    val vault = remember { NotesVault.get(context) }
    val pictures = remember { NotesPictures.get(context) }
    val path = remember(pic, from, state.links) { state.links.picture(pic, from) }
    val entry = remember(path, state.others) { state.others.firstOrNull { it.path == path } }
    val name = (path ?: pic.target).substringAfterLast('/')
    val label = pic.alt.ifBlank { name }
    BoxWithConstraints(Modifier.fillMaxWidth()) {
        val width = constraints.maxWidth.coerceAtLeast(1)
        var tries by remember(path) { mutableIntStateOf(0) }
        var result by remember(path, entry, width) {
            mutableStateOf<NotesPictures.Result?>(path?.let { p -> pictures.cached(p, entry, width, COLUMN_SIDE)?.let { NotesPictures.Result.Ok(it) } })
        }
        LaunchedEffect(path, entry, width, tries) {
            if (path == null) { result = NotesPictures.Result.Failed; return@LaunchedEffect }
            if (result is NotesPictures.Result.Ok) return@LaunchedEffect
            result = null
            result = pictures.load(vault, path, entry, width, COLUMN_SIDE)
        }
        Column(Modifier.fillMaxWidth()) {
            when (val r = result) {
                is NotesPictures.Result.Ok -> {
                    val bitmap = remember(r) { r.bitmap.asImageBitmap() }
                    // Its own pixels as dp, so a small picture isn't blown up; a big one fills the column; a tall one
                    // (a phone's screenshot) stops at TALL.
                    val ratio = r.bitmap.width.toFloat() / r.bitmap.height.coerceAtLeast(1)
                    val natural = ((path?.let { pictures.size(it)?.first } ?: r.bitmap.width).coerceAtLeast(1)).dp
                    Image(
                        bitmap, contentDescription = null, contentScale = ContentScale.Fit,
                        modifier = Modifier.widthIn(max = minOf(natural, TALL * ratio)).fillMaxWidth().aspectRatio(ratio)
                            .clip(TileShape).background(c.surface).border(1.dp, c.line, TileShape) // a white slide on a light page keeps its edge
                            .clickable(onClickLabel = "Open full screen", role = Role.Image) { if (path != null) onOpen(path, pic.alt) }
                            .semantics { contentDescription = label },
                    )
                }
                null -> {
                    val ratio = path?.let { pictures.ratio(it) } ?: (16f / 10f)
                    Box(
                        Modifier.widthIn(max = TALL * ratio).fillMaxWidth().aspectRatio(ratio).clip(TileShape).background(c.surface)
                            .semantics { contentDescription = "Loading picture: $label" },
                    )
                }
                else -> {
                    val away = r is NotesPictures.Result.Away
                    Row(
                        Modifier.fillMaxWidth().heightIn(min = 72.dp).clip(TileShape).background(c.surface)
                            .then(if (path != null) Modifier.clickable(onClickLabel = "Try again", role = Role.Button) { tries++ } else Modifier)
                            .padding(horizontal = 14.dp, vertical = 12.dp)
                            .semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite },
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Glyph(if (away) R.drawable.ic_cloud_off else R.drawable.ic_alert, if (away) c.muted else c.warn, 20.dp)
                        Spacer(Modifier.width(12.dp))
                        Column(Modifier.weight(1f)) {
                            Text(label, style = MaterialTheme.typography.bodyMedium, color = c.text, maxLines = 3)
                            Text(
                                if (away) "Not on this phone yet" else "Couldn't load this picture",
                                style = MaterialTheme.typography.bodySmall, color = c.muted,
                            )
                        }
                        if (path != null) Glyph(R.drawable.ic_refresh, c.muted, 18.dp)
                    }
                }
            }
            // The caption under the picture (the failure box already says it).
            if (pic.alt.isNotBlank() && (result == null || result is NotesPictures.Result.Ok)) {
                Text(
                    pic.alt, style = MaterialTheme.typography.bodySmall, color = c.muted,
                    modifier = Modifier.padding(top = 6.dp).clearAndSetSemantics {},
                )
            }
        }
    }
}

/** A picture of the vault full screen: pinch or double-tap to zoom, drag when zoomed in, Back or ✕ to close. */
@Composable
internal fun PictureViewer(path: String, alt: String, state: NotesVault.State, onClose: () -> Unit) {
    val context = LocalContext.current
    val vault = remember { NotesVault.get(context) }
    val pictures = remember { NotesPictures.get(context) }
    val entry = remember(path, state.others) { state.others.firstOrNull { it.path == path } }
    val label = alt.ifBlank { path.substringAfterLast('/') }
    var tries by remember { mutableIntStateOf(0) }
    var result by remember(path) { mutableStateOf<NotesPictures.Result?>(null) }
    LaunchedEffect(path, tries) {
        result = null
        result = pictures.load(vault, path, entry, VIEWER_SIDE, VIEWER_SIDE)
    }
    Dialog(onClose, DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        Box(Modifier.fillMaxSize().background(Color.Black)) {
            when (val r = result) {
                is NotesPictures.Result.Ok -> ZoomableBitmap(r, label)
                null -> {}
                else -> Column(Modifier.align(Alignment.Center).padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(
                        if (r is NotesPictures.Result.Away) "Not on this phone yet" else "Couldn't load this picture",
                        style = MaterialTheme.typography.titleMedium, color = Color.White, textAlign = TextAlign.Center,
                    )
                    Spacer(Modifier.height(12.dp))
                    TextBtn("Try again", { tries++ }, Color.White)
                }
            }
            Row(Modifier.fillMaxWidth().statusBarsPadding().padding(4.dp), horizontalArrangement = Arrangement.End) {
                IconBtn(R.drawable.ic_close, "Close", onClose, tint = Color.White)
            }
            if (alt.isNotBlank()) {
                Text(
                    alt, style = MaterialTheme.typography.bodyMedium, color = Color.White.copy(alpha = 0.85f), textAlign = TextAlign.Center,
                    modifier = Modifier.align(Alignment.BottomCenter).fillMaxWidth().background(Color.Black.copy(alpha = 0.5f))
                        .navigationBarsPadding().padding(horizontal = 20.dp, vertical = 12.dp),
                )
            }
        }
    }
}

@Composable
private fun ZoomableBitmap(r: NotesPictures.Result.Ok, label: String) {
    val bitmap = remember(r) { r.bitmap.asImageBitmap() }
    var scale by remember { mutableFloatStateOf(1f) }
    var offset by remember { mutableStateOf(Offset.Zero) }
    var box by remember { mutableStateOf(IntSize.Zero) }
    // Never dragged past the picture's edges.
    fun clamp(o: Offset, s: Float): Offset {
        val mx = box.width * (s - 1) / 2
        val my = box.height * (s - 1) / 2
        return Offset(o.x.coerceIn(-mx, mx), o.y.coerceIn(-my, my))
    }
    Image(
        bitmap, contentDescription = label, contentScale = ContentScale.Fit,
        modifier = Modifier.fillMaxSize().onSizeChanged { box = it }
            .pointerInput(Unit) {
                detectTapGestures(onDoubleTap = { at ->
                    if (scale > 1f) { scale = 1f; offset = Offset.Zero }
                    else { scale = 2.5f; offset = clamp(Offset((box.width / 2f - at.x) * 1.5f, (box.height / 2f - at.y) * 1.5f), 2.5f) }
                })
            }
            .pointerInput(Unit) {
                detectTransformGestures { _, pan, zoom, _ ->
                    scale = (scale * zoom).coerceIn(1f, 5f)
                    offset = if (scale == 1f) Offset.Zero else clamp(offset + pan, scale)
                }
            }
            .graphicsLayer { scaleX = scale; scaleY = scale; translationX = offset.x; translationY = offset.y },
    )
}
