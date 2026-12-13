// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import android.view.SurfaceHolder
import android.view.SurfaceView
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import dev.orbit.app.R
import dev.orbit.app.data.OrbitRepository
import dev.orbit.app.notes.NotesFiles
import dev.orbit.shared.ApiResult
import dev.orbit.shared.HomeCamera
import dev.orbit.shared.HomeClip
import dev.orbit.shared.HomePtz
import dev.orbit.shared.RangeReader
import dev.orbit.shared.SmartHome
import dev.orbit.shared.VaultFiles
import dev.orbit.shared.VideoRecord
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.runBlocking
import java.io.IOException

// Home cameras on the phone (PROTOCOL 54): the live view, decoded like the PC screen's H.264 stream (the same record
// format, parser and VideoDecoder), PTZ arrows, and a recorded clip played a range at a time like a note's video.

private sealed interface LiveState {
    data object Connecting : LiveState
    data object Playing : LiveState
    data class Failed(val message: String) : LiveState
}

/**
 * Full-screen live view of [cam] on the PC [pcId]: GET /api/home/cameras/{id}/live (the camera's H.264 sub stream),
 * reconnected after a drop. Only H.264 is decoded here; another codec says so instead of showing a black picture.
 */
@Composable
internal fun CameraLiveView(pcId: String, cam: HomeCamera, onClose: () -> Unit) {
    val context = LocalContext.current
    val repo = remember { OrbitRepository.get(context) }
    val ptz = remember { Channel<HomePtz>(Channel.UNLIMITED) }
    var state by remember { mutableStateOf<LiveState>(LiveState.Connecting) }
    var ratio by remember { mutableStateOf(cam.live?.let { if (it.width > 0 && it.height > 0) it.width.toFloat() / it.height else null } ?: (16f / 9f)) }
    var tries by remember { mutableStateOf(0) }
    val decoder = remember {
        VideoDecoder(object : VideoDecoder.Events {
            override fun onRendered() { if (state != LiveState.Playing) onMain { state = LiveState.Playing } }
            override fun requestIdr() = Unit // a camera sends key frames on its own schedule
            override fun onFatal() = onMain { state = LiveState.Failed("This phone can't decode the camera's video") }
        })
    }
    DisposableEffect(Unit) { onDispose { decoder.release() } }
    LifecycleEventEffect(Lifecycle.Event.ON_STOP) { onClose() } // nothing streams out of sight

    // PTZ moves and stops go out one after another, so a stop can never overtake its move.
    LaunchedEffect(cam.id) { for (m in ptz) repo.agentClient(pcId, 4000)?.homePtz(cam.id, m) }

    LaunchedEffect(cam.id, tries) {
        val from = repo.settings.snapshot().phoneName
        while (true) {
            val api = repo.agentClient(pcId, 6000)
            if (api == null) { state = LiveState.Failed("Not paired with this PC"); return@LaunchedEffect }
            var refused: String? = null
            val r = api.screenVideo(SmartHome.livePath(cam.id), from) { rec ->
                when (rec) {
                    is VideoRecord.Config -> {
                        val c = rec.config
                        if (!SmartHome.isH264(c.codec)) {
                            refused = "This camera sends ${c.codec.substringBefore('.')} video, which the phone can't show live yet"
                            throw IOException("unsupported codec") // ends the stream: nothing here can show it
                        } else {
                            if (c.w > 0 && c.h > 0) onMain { ratio = c.w.toFloat() / c.h }
                            decoder.config(c)
                        }
                    }
                    is VideoRecord.Frame -> decoder.frame(rec)
                    else -> Unit
                }
            }
            refused?.let { state = LiveState.Failed(it); return@LaunchedEffect }
            if (r is ApiResult.Err && r.code in setOf(401, 403, 404, 409)) {
                state = LiveState.Failed(r.message.ifBlank { "The PC refused the live view" })
                return@LaunchedEffect
            }
            if (state == LiveState.Playing) state = LiveState.Connecting
            delay(2000) // the stream ended or the network dropped: try again
        }
    }

    Dialog(onClose, DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        Box(Modifier.fillMaxSize().background(Color.Black)) {
            AndroidView(
                factory = { ctx ->
                    SurfaceView(ctx).apply {
                        holder.addCallback(object : SurfaceHolder.Callback {
                            override fun surfaceCreated(h: SurfaceHolder) = decoder.setSurface(h.surface)
                            override fun surfaceChanged(h: SurfaceHolder, format: Int, width: Int, height: Int) = Unit
                            override fun surfaceDestroyed(h: SurfaceHolder) = decoder.setSurface(null)
                        })
                    }
                },
                modifier = Modifier.align(Alignment.Center).fillMaxWidth().aspectRatio(ratio).semantics { contentDescription = "Live view: ${cam.name}" },
            )
            when (val s = state) {
                LiveState.Connecting -> CircularProgressIndicator(Modifier.align(Alignment.Center).size(32.dp), color = Color.White, strokeWidth = 2.dp)
                is LiveState.Failed -> Column(Modifier.align(Alignment.Center).padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(s.message, color = Color.White, style = MaterialTheme.typography.bodyMedium, textAlign = TextAlign.Center)
                    Spacer(Modifier.size(12.dp))
                    GhostButton("Try again", { state = LiveState.Connecting; tries++ })
                }
                LiveState.Playing -> Unit
            }
            Row(Modifier.fillMaxWidth().statusBarsPadding().background(Color.Black.copy(alpha = 0.55f)).padding(horizontal = 4.dp),
                verticalAlignment = Alignment.CenterVertically) {
                IconBtn(R.drawable.ic_close, "Close", onClose, tint = Color.White)
                Column(Modifier.weight(1f)) {
                    Text(cam.name, color = Color.White, style = MaterialTheme.typography.titleSmall)
                    Text(SmartHome.motionLine(cam), color = Color.White.copy(alpha = 0.72f), style = MaterialTheme.typography.bodySmall)
                }
            }
            if (cam.ptz) PtzPad(Modifier.align(Alignment.BottomCenter).navigationBarsPadding().padding(bottom = 24.dp)) { ptz.trySend(it) }
        }
    }
}

/** Four arrows: pressing one moves the camera at [SmartHome.PTZ_SPEED], letting go stops it. */
@Composable
private fun PtzPad(modifier: Modifier, send: (HomePtz) -> Unit) {
    val v = SmartHome.PTZ_SPEED
    Column(modifier, horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp)) {
        PtzArrow("Tilt up", -90f, HomePtz(tilt = v), send)
        Row(horizontalArrangement = Arrangement.spacedBy(56.dp)) {
            PtzArrow("Pan left", 180f, HomePtz(pan = -v), send)
            PtzArrow("Pan right", 0f, HomePtz(pan = v), send)
        }
        PtzArrow("Tilt down", 90f, HomePtz(tilt = -v), send)
    }
}

@Composable
private fun PtzArrow(label: String, degrees: Float, move: HomePtz, send: (HomePtz) -> Unit) {
    Box(
        Modifier.size(52.dp).clip(CircleShape).background(Color.Black.copy(alpha = 0.55f))
            .pointerInput(move) {
                detectTapGestures(onPress = {
                    send(move)
                    tryAwaitRelease()
                    send(HomePtz(stop = true))
                })
            }
            .semantics { contentDescription = label },
        contentAlignment = Alignment.Center,
    ) { Glyph(R.drawable.ic_chevron_right, Color.White, 24.dp, Modifier.rotate(degrees)) }
}

/**
 * A recorded clip, streamed from the PC a range at a time (GET /api/home/clips/{cam}/{name} with Range) into the
 * platform's MediaPlayer, as Orbit Notes plays a video. Whether H.265 clips play depends on the phone's decoders.
 */
@Composable
internal fun ClipPlayer(pcId: String, pcName: String, clip: HomeClip, title: String, onClose: () -> Unit) {
    val context = LocalContext.current
    val repo = remember { OrbitRepository.get(context) }
    val player = remember { NotesPlayer(context) }
    DisposableEffect(clip.id) {
        val path = SmartHome.clipPath(clip)
        if (path != null && clip.bytes > 0) player.open(NotesFiles.Source.Stream(clipReader(repo, pcId, path, clip.bytes), pcName), video = true)
        onDispose { player.release() }
    }
    LifecycleEventEffect(Lifecycle.Event.ON_STOP) { player.pause() }
    LaunchedEffect(player.playing) { while (player.playing) { player.tick(); delay(250) } }

    Dialog({ player.release(); onClose() }, DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        Box(Modifier.fillMaxSize().background(Color.Black)) {
            val ratio = player.videoSize?.let { (w, h) -> w.toFloat() / h }
                ?: clip.width?.let { w -> clip.height?.takeIf { it > 0 }?.let { w.toFloat() / it } } ?: (16f / 9f)
            val st = player.state
            if (st == NotesPlayer.State.Away || st == NotesPlayer.State.CantPlay || clip.bytes <= 0) {
                Text(
                    if (st == NotesPlayer.State.Away) "$pcName isn't reachable right now" else "This phone can't play this clip (${clip.codec.ifEmpty { "unknown codec" }})",
                    color = Color.White, style = MaterialTheme.typography.bodyMedium, textAlign = TextAlign.Center,
                    modifier = Modifier.align(Alignment.Center).padding(24.dp),
                )
            } else {
                AndroidView(
                    factory = { ctx ->
                        SurfaceView(ctx).apply {
                            holder.addCallback(object : SurfaceHolder.Callback {
                                override fun surfaceCreated(h: SurfaceHolder) = player.setDisplay(h)
                                override fun surfaceChanged(h: SurfaceHolder, format: Int, width: Int, height: Int) = Unit
                                override fun surfaceDestroyed(h: SurfaceHolder) = player.setDisplay(null)
                            })
                        }
                    },
                    modifier = Modifier.align(Alignment.Center).fillMaxWidth().aspectRatio(ratio)
                        .pointerInput(Unit) { detectTapGestures(onTap = { player.toggle() }) }
                        .semantics { contentDescription = "Clip: $title" },
                )
                if (st == NotesPlayer.State.Ready) {
                    PlayerControls(player, Modifier.align(Alignment.BottomCenter).background(Color.Black.copy(alpha = 0.55f))
                        .navigationBarsPadding().padding(horizontal = 16.dp, vertical = 8.dp))
                } else CircularProgressIndicator(Modifier.align(Alignment.Center).size(32.dp), color = Color.White, strokeWidth = 2.dp)
            }
            Row(Modifier.fillMaxWidth().statusBarsPadding().background(Color.Black.copy(alpha = 0.55f)).padding(horizontal = 4.dp),
                verticalAlignment = Alignment.CenterVertically) {
                IconBtn(R.drawable.ic_close, "Close", { player.release(); onClose() }, tint = Color.White)
                Text(title, color = Color.White, style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
            }
        }
    }
}

/** Reads ranges of the clip at [path] from the PC, on the player's own thread (the sign-in stays in the header). */
private fun clipReader(repo: OrbitRepository, pcId: String, path: String, size: Long) = RangeReader(size) { from, to ->
    val want = (to - from + 1).toInt()
    val r = runBlocking(Dispatchers.IO) {
        val api = repo.agentClient(pcId, 6000) ?: return@runBlocking ApiResult.Err(0, NotesFiles.AWAY, true)
        api.homeClipRange(path, from, to) { input, code, range ->
            val cr = VaultFiles.contentRange(range)
            if (code != 206 || cr == null || cr[0] != from) throw IOException("unexpected range")
            readExactly(input, want)
        }
    }
    when (r) {
        is ApiResult.Ok -> r.value
        is ApiResult.Err -> throw IOException(if (r.code == 0) NotesFiles.AWAY else r.message)
    }
}

private fun readExactly(input: java.io.InputStream, n: Int): ByteArray {
    val out = ByteArray(n)
    var got = 0
    while (got < n) {
        val k = input.read(out, got, n - got)
        if (k < 0) break
        got += k
    }
    return if (got == n) out else out.copyOf(got)
}
