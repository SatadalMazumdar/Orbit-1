// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import android.content.Context
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.media.MediaDataSource
import android.media.MediaPlayer
import android.view.SurfaceHolder
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import dev.orbit.app.notes.NotesFiles
import dev.orbit.shared.VaultFiles
import java.io.IOException
import kotlin.concurrent.thread

/**
 * Sound and video of Orbit Notes, played inside Orbit with the platform's own [MediaPlayer] (docs/NOTES.md 4): from the
 * phone's copy, or from the PC a range at a time. It plays only while it is shown: no background playback, no
 * notification. It asks for audio focus while playing and pauses when another app takes it.
 */
internal class NotesPlayer(context: Context) {
    sealed interface State {
        data object Preparing : State
        data object Ready : State
        /** The PC stopped answering while streaming. */
        data object Away : State
        data object CantPlay : State
    }

    var state by mutableStateOf<State>(State.Preparing); private set
    var playing by mutableStateOf(false); private set
    var duration by mutableLongStateOf(0L); private set
    var position by mutableLongStateOf(0L); private set
    var speed by mutableFloatStateOf(1f); private set
    /** The video's own size in pixels, once known. */
    var videoSize by mutableStateOf<Pair<Int, Int>?>(null); private set

    private val app = context.applicationContext
    private var mp: MediaPlayer? = null
    private var display: SurfaceHolder? = null
    @Volatile private var streamAway = false
    private val audio = app.getSystemService(AudioManager::class.java)
    private val focus = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN)
        .setAudioAttributes(AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).setContentType(AudioAttributes.CONTENT_TYPE_SPEECH).build())
        .setOnAudioFocusChangeListener { if (it == AudioManager.AUDIOFOCUS_LOSS || it == AudioManager.AUDIOFOCUS_LOSS_TRANSIENT) pause() }
        .build()

    fun open(source: NotesFiles.Source, video: Boolean) {
        release()
        state = State.Preparing
        streamAway = false
        val p = MediaPlayer()
        mp = p
        p.setAudioAttributes(AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA)
            .setContentType(if (video) AudioAttributes.CONTENT_TYPE_MOVIE else AudioAttributes.CONTENT_TYPE_SPEECH).build())
        p.setOnPreparedListener { if (mp === it) { duration = it.duration.toLong().coerceAtLeast(0L); state = State.Ready; play() } }
        p.setOnCompletionListener { if (mp === it) { playing = false; position = duration; audio?.abandonAudioFocusRequest(focus) } }
        p.setOnErrorListener { it, _, _ ->
            if (mp === it) { playing = false; state = if (streamAway) State.Away else State.CantPlay; audio?.abandonAudioFocusRequest(focus) }
            true
        }
        p.setOnVideoSizeChangedListener { it, w, h -> if (mp === it && w > 0 && h > 0) videoSize = w to h }
        try {
            when (source) {
                is NotesFiles.Source.Saved -> p.setDataSource(app, source.uri)
                is NotesFiles.Source.Cached -> p.setDataSource(source.file.path)
                is NotesFiles.Source.Stream -> p.setDataSource(object : MediaDataSource() {
                    override fun readAt(position: Long, buffer: ByteArray, offset: Int, size: Int): Int = try {
                        source.reader.readAt(position, buffer, offset, size)
                    } catch (e: IOException) {
                        streamAway = e.message == NotesFiles.AWAY
                        throw e
                    }
                    override fun getSize(): Long = source.reader.size
                    override fun close() {}
                })
            }
            display?.let { p.setDisplay(it) }
            p.prepareAsync()
        } catch (_: Exception) {
            state = State.CantPlay
        }
    }

    fun play() {
        val p = mp ?: return
        if (state != State.Ready) return
        if (audio?.requestAudioFocus(focus) == AudioManager.AUDIOFOCUS_REQUEST_FAILED) return
        runCatching {
            p.start()
            if (speed != 1f) p.playbackParams = p.playbackParams.setSpeed(speed)
            playing = true
        }
    }

    fun pause() {
        val p = mp ?: return
        if (playing) runCatching { p.pause() }
        playing = false
        tick()
    }

    fun toggle() = if (playing) pause() else play()

    fun seekTo(ms: Long) {
        val p = mp ?: return
        if (state != State.Ready) return
        val to = ms.coerceIn(0L, duration)
        runCatching { p.seekTo(to.toInt()) }
        position = to
    }

    fun skip(by: Long) = seekTo(VaultFiles.skip(position, by, duration))

    /** 1× → 1.5× → 2× → 1×. A paused player keeps it for when it plays (setting it would start playback). */
    fun nextSpeed() {
        speed = VaultFiles.nextSpeed(speed)
        val p = mp ?: return
        if (playing) runCatching { p.playbackParams = p.playbackParams.setSpeed(speed) }
    }

    /** Reads where playback is (the screen asks a few times a second while it plays). */
    fun tick() {
        val p = mp ?: return
        if (state == State.Ready) runCatching { position = p.currentPosition.toLong().coerceIn(0L, duration) }
    }

    fun setDisplay(holder: SurfaceHolder?) {
        display = holder
        runCatching { mp?.setDisplay(holder) }
    }

    /** Stops and lets go. Released off the main thread: a stream's read may be waiting on the network. */
    fun release() {
        val p = mp ?: return
        mp = null
        playing = false
        audio?.abandonAudioFocusRequest(focus)
        p.setOnPreparedListener(null)
        p.setOnCompletionListener(null)
        p.setOnErrorListener(null)
        p.setOnVideoSizeChangedListener(null)
        thread(name = "notes-player-release") { runCatching { p.stop() }; p.release() }
    }
}
