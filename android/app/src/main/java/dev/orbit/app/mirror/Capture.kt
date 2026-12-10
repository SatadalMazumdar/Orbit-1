// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.mirror

import android.annotation.SuppressLint
import android.graphics.Rect
import android.media.MediaCodec
import android.media.MediaCodecInfo
import android.media.MediaCodecList
import android.media.MediaFormat
import android.net.LocalServerSocket
import android.os.Build
import android.os.Bundle
import android.os.IBinder
import android.os.Looper
import android.view.Surface
import dev.orbit.shared.MirrorCommands
import java.io.FileDescriptor
import java.io.FileOutputStream
import java.io.OutputStream
import java.lang.reflect.InvocationTargetException

/**
 * Orbit's own screen capture for PROTOCOL 24. Started by the PC's adb as the shell user:
 * `exec-out CLASSPATH=<this apk> app_process / dev.orbit.app.mirror.Capture <kbps> <width> <height> [options]`
 * ([CapturePlan.parse]). Mirrors display 0 into a virtual display backed by an H.264 encoder.
 *
 * Without `framed` (what agents before v4.9.2 ask for) stdout is a bare Annex B stream, the bytes `screenrecord
 * --output-format=h264 -` writes, with an access unit delimiter after each picture. With `framed`, stdout is
 * [CapturePlan.MAGIC] and then packets that carry each picture's capture time, so the PC can see how far behind the
 * link is, plus an info packet each second; a control socket ([CapturePlan.CONTROL], relayed by the injector) takes the
 * PC's bitrate and key frame requests; with `max=N` it follows the screen's rotation by itself. Errors go to stderr.
 *
 * Like the Injector it runs outside any app: framework classes only (hidden APIs through reflection), no AndroidX,
 * no app code. Kept by R8 (proguard-rules.pro: dev.orbit.app.mirror.**).
 */
@SuppressLint("PrivateApi", "DiscouragedPrivateApi", "BlockedPrivateApi", "SoonBlockedPrivateApi", "WrongConstant")
object Capture {
    private const val DISPLAY = 0
    private const val IFRAME_SECONDS = 10
    private const val REPEAT_US = 100_000L // a still screen re-sends its picture every 100 ms (the PC sees the link is alive)
    private const val ROTATION_POLL_MS = 300L
    private val AUD = byteArrayOf(0, 0, 0, 1, 0x09, 0xF0.toByte()) // access unit delimiter, any slice types

    @JvmStatic
    fun main(args: Array<String>) {
        val code = try {
            run(CapturePlan.parse(args))
            0
        } catch (t: Throwable) {
            System.err.println("capture stopped: " + describe(t))
            System.err.flush()
            1
        }
        System.exit(code)
    }

    /**
     * stdout (or, for the Orbit app's own capture, the upload's body): whole packets, one writer at a time; counts how
     * long writes blocked (the link is full).
     */
    private class Sink(private val framed: Boolean, private val out: OutputStream = FileOutputStream(FileDescriptor.out)) {
        private var blockedNs = 0L
        @Volatile private var writingSince = 0L // System.nanoTime() of the write in progress, 0 = none

        /**
         * Ends the process when one write blocks for [ms]: the PC is gone but the link didn't say so (a dropped Wi-Fi
         * leaves adb's connection open for minutes), and an app window's display must not stay behind.
         */
        fun watchdog(ms: Long) = Thread({
            while (true) {
                try { Thread.sleep(1000) } catch (_: InterruptedException) { return@Thread }
                val at = writingSince
                if (at != 0L && System.nanoTime() - at > ms * 1_000_000) System.exit(3)
            }
        }, "orbit-capture-watchdog").apply { isDaemon = true; start() }

        @Synchronized fun magic() = out.write(CapturePlan.MAGIC)

        /** An IOException here = the PC went away: the capture ends. */
        @Synchronized fun packet(type: Int, timeUs: Long, b: ByteArray, n: Int, delayMs: Long = 0) {
            val t0 = System.nanoTime()
            writingSince = t0
            if (framed) {
                out.write(CapturePlan.header(type, n, timeUs, delayMs))
                out.write(b, 0, n)
            } else {
                out.write(b, 0, n)
                // An access unit delimiter after each picture: its start code tells the PC the picture is whole now,
                // instead of when the next one comes (up to 100 ms on a still screen).
                if (type != CapturePlan.CONFIG) out.write(AUD)
            }
            out.flush()
            writingSince = 0L
            blockedNs += System.nanoTime() - t0
        }

        /** One info packet (a JSON object). */
        fun info(json: String) {
            val b = json.toByteArray()
            packet(CapturePlan.INFO, System.nanoTime() / 1000, b, b.size)
        }

        @Synchronized fun takeBlockedMs(): Long = (blockedNs / 1_000_000).also { blockedNs = 0 }
    }

    /** What the PC asked for over the control socket; the encoder of the moment applies it. */
    private class Steer(asked: Int) {
        @Volatile var codec: MediaCodec? = null
        @Volatile var pcKbps = asked
        @Volatile var ctlError = "" // why there's no control socket (stderr would land inside the framed stream)
        @Volatile var connected = false
        @Volatile var resize: CapturePlan.Control.Size? = null // an app window's new size, until the capture loop takes it
        val self = CapturePlan.SelfRate(asked)
        var applied = asked

        /** Sets the encoder's bitrate to the lower of the PC's wish and the capture's own brake. */
        @Synchronized fun apply() {
            val k = minOf(pcKbps, self.kbps)
            if (k == applied) return
            applied = k
            try { codec?.setParameters(Bundle().apply { putInt(MediaCodec.PARAMETER_KEY_VIDEO_BITRATE, k * 1000) }) } catch (_: Throwable) {}
        }

        fun keyFrame() {
            try { codec?.setParameters(Bundle().apply { putInt(MediaCodec.PARAMETER_KEY_REQUEST_SYNC_FRAME, 0) }) } catch (_: Throwable) {}
        }
    }

    private fun run(o: CapturePlan.Options) {
        try { if (Looper.getMainLooper() == null) Looper.prepareMainLooper() } catch (_: Throwable) { /* already prepared */ }
        val sink = Sink(o.framed)
        val steer = Steer(o.kbps)
        if (o.framed) {
            sink.magic()
            listen(steer, CapturePlan.CONTROL)
        }
        loop(o, sink, steer, ::displaySize, { w, h, s -> Mirror.open(w, h, s).let { m -> { m.close() } } }, { false })
    }

    /**
     * Phone screen through the Orbit app (CTRL-CONTRACT 5): the same encoder, sizes, fallbacks and framed stream as the
     * adb capture, written to [out] (the chunked upload), from a display the caller mirrors into each encoder's surface
     * ([attach]: MediaProjection's virtual display; it returns what detaches it). [size] is the screen as it is turned
     * now; a turn starts a new encoder at the new shape (a new config and an info packet follow). Runs until [stop]
     * says so or a write fails (the PC went: IOException).
     */
    internal fun framed(out: OutputStream, kbps: Int, maxSide: Int, size: () -> Pair<Int, Int>,
                        attach: (Int, Int, Surface) -> () -> Unit, stop: () -> Boolean) {
        val o = CapturePlan.Options(kbps = kbps.coerceIn(100, 100_000), framed = true, maxSide = maxSide.coerceIn(320, 4096))
        val sink = Sink(true, out)
        sink.magic()
        loop(o, sink, Steer(o.kbps), size, attach, stop)
    }

    private fun loop(o: CapturePlan.Options, sink: Sink, steer: Steer, displaySize: () -> Pair<Int, Int>,
                     attach: (Int, Int, Surface) -> () -> Unit, stop: () -> Boolean) {
        val follow = o.framed && o.maxSide > 0
        var failedSizes = 0 // the biggest sizes, which an encoder refused or failed at before its first picture
        var step = 0 // the size in use (index into the sizes): stepped down and up by CapturePlan.Fit
        val fit = CapturePlan.Fit(o.kbps)
        while (true) {
            val (dw, dh) = displaySize()
            val all = when {
                follow -> CapturePlan.sizes(dw, dh, o.maxSide)
                o.w > 0 && o.h > 0 -> CapturePlan.sizes(o.w, o.h, 0)
                else -> CapturePlan.sizes(dw, dh, 0)
            }
            if (failedSizes >= all.size) error("no encoder on this phone takes the screen at any size")
            val at = maxOf(failedSizes, step).coerceAtMost(all.size - 1)
            val enc = open(all.drop(at), steer.applied, o.fps, attach)
            val idx = all.indexOf(enc.w to enc.h)
            if (at == failedSizes) failedSizes = idx // the sizes above the one that started refused it
            step = idx
            steer.codec = enc.codec
            val rotation = if (follow) Thread({ watchRotation(dw, dh, enc.codec, displaySize) }, "orbit-rotation").apply { isDaemon = true; start() } else null
            val end = try {
                pump(enc, sink, steer, o, fit, idx > failedSizes, idx < all.size - 1, stop = stop)
            } finally {
                rotation?.interrupt()
                steer.codec = null
                enc.close()
            }
            if (stop()) return
            when (end) {
                End.ROTATED -> continue // the screen turned: a new encoder at the new shape (a new config follows)
                End.FAILED_EARLY -> { // the encoder broke before any picture: smaller
                    if (idx == failedSizes || idx == all.size - 1) failedSizes = idx + 1 else step = idx + 1
                    continue
                }
                End.SMALLER -> { step = idx + 1; continue } // the link or the encoder can't keep up (a new config follows)
                End.BIGGER -> { step = idx - 1; continue }
                End.STOPPED -> return
            }
        }
    }

    private enum class End { ROTATED, FAILED_EARLY, SMALLER, BIGGER, STOPPED }

    /**
     * An app window ([AppWindow]): a display of its own for one app, streamed framed like the phone's screen. The display
     * lives as long as this process; a new encoder (a new config + key frame) follows when the PC resizes it, when the
     * app turns it, or when the link or the encoder needs a smaller size (the density shrinks with it, so the app's
     * layout stays). Info packets carry the display's id; one right away, before any picture, tells the PC it's there.
     */
    internal fun window(w: CapturePlan.WindowOptions) {
        if (Build.VERSION.SDK_INT < CapturePlan.WINDOW_MIN_SDK) error(CapturePlan.WINDOW_TOO_OLD)
        try { if (Looper.getMainLooper() == null) Looper.prepareMainLooper() } catch (_: Throwable) { /* already prepared */ }
        var sizes = CapturePlan.windowSizes(w.w, w.h, w.dpi, w.maxSide)
        val display = AppDisplay.create(sizes[0])
        try {
            val sink = Sink(true)
            sink.magic()
            sink.watchdog(15_000)
            val steer = Steer(w.kbps)
            listen(steer, CapturePlan.control(display.id)) { try { steer.codec?.signalEndOfInputStream() } catch (_: Throwable) {} }
            val here = { s: CapturePlan.WindowSize, ew: Int, eh: Int ->
                sink.info("{\"display\":${display.id},\"w\":$ew,\"h\":$eh,\"dpi\":${s.dpi},\"flags\":\"${CapturePlan.flagNames(display.flags)}\",\"ime\":\"${display.ime}\"}")
            }
            here(sizes[0], sizes[0].w, sizes[0].h)
            w.app?.let { app ->
                Thread({
                    val line = try { Injector.Phone.launch(app, display.id) } catch (t: Throwable) { MirrorCommands.launchFailed(app, AppWindow.describe(t)) }
                    val why = line.removePrefix("launch-failed $app ").takeIf { it != line }
                    sink.info(if (why == null) "{\"app\":\"$app\",\"launched\":true}" else "{\"app\":\"$app\",\"error\":$why}")
                }, "orbit-launch").apply { isDaemon = true }.start()
            }
            val o = CapturePlan.Options(kbps = w.kbps, framed = true, fps = w.fps, fixed = w.fixed)
            val fit = CapturePlan.Fit(w.kbps)
            var failedSizes = 0
            var step = 0
            while (true) {
                steer.resize?.let { r ->
                    steer.resize = null
                    sizes = CapturePlan.windowSizes(r.w, r.h, r.dpi, w.maxSide)
                    failedSizes = 0; step = 0
                }
                if (failedSizes >= sizes.size) error("no encoder on this phone takes the app window at any size")
                val at = maxOf(failedSizes, step).coerceAtMost(sizes.size - 1)
                val turned = display.turned()
                val tries = sizes.drop(at)
                val encSizes = tries.map { if (turned) it.h to it.w else it.w to it.h }
                val enc = open(encSizes, steer.applied, o.fps) { ew, eh, surface -> display.show(tries[encSizes.indexOf(ew to eh)], surface) }
                val idx = at + encSizes.indexOf(enc.w to enc.h)
                if (at == failedSizes) failedSizes = idx
                step = idx
                steer.codec = enc.codec
                here(sizes[idx], enc.w, enc.h)
                val watch = Thread({ watchWindow(display, turned, enc.codec, steer) }, "orbit-window").apply { isDaemon = true; start() }
                val end = try {
                    pump(enc, sink, steer, o, fit, idx > failedSizes, idx < sizes.size - 1, "\"display\":${display.id},\"dpi\":${sizes[idx].dpi},")
                } finally {
                    watch.interrupt()
                    steer.codec = null
                    enc.close()
                }
                when (end) {
                    End.ROTATED -> continue // turned or resized: a new encoder (a new config follows)
                    End.FAILED_EARLY -> {
                        if (idx == failedSizes || idx == sizes.size - 1) failedSizes = idx + 1 else step = idx + 1
                        continue
                    }
                    End.SMALLER -> { step = idx + 1; continue }
                    End.BIGGER -> { step = idx - 1; continue }
                    End.STOPPED -> return
                }
            }
        } finally {
            display.release()
        }
    }

    /** Ends the encoder's input when the app turns the display or the PC asked for a new size. */
    private fun watchWindow(display: AppDisplay, turned: Boolean, codec: MediaCodec, steer: Steer) {
        var odd = 0
        while (true) {
            try { Thread.sleep(ROTATION_POLL_MS) } catch (_: InterruptedException) { return }
            // a turn is believed on the second look: right after a resize the display's info can lag behind
            odd = if (display.turned() != turned) odd + 1 else 0
            if (steer.resize != null || odd >= 2) {
                try { codec.signalEndOfInputStream() } catch (_: Throwable) {}
                return
            }
        }
    }

    /** Moves the encoder's output to the PC until the stream ends; info packets each second (framed). */
    private fun pump(enc: Encoder, sink: Sink, steer: Steer, o: CapturePlan.Options, fit: CapturePlan.Fit, smaller: Boolean, canShrink: Boolean,
                     extra: String = "", stop: () -> Boolean = { false }): End {
        val info = MediaCodec.BufferInfo()
        var buf = ByteArray(256 * 1024)
        var pictures = 0L
        var secN = 0; var secLag = 0L; var secMax = 0L; var secBytes = 0L; var secAt = System.nanoTime()
        // Framed and steered (not `fixed`): late pictures are dropped instead of queueing behind each other.
        val backlog = if (o.framed && !o.fixed) CapturePlan.Backlog() else null
        var dropped = 0L
        while (true) {
            if (stop()) return End.STOPPED
            val i = try {
                enc.codec.dequeueOutputBuffer(info, 100_000)
            } catch (e: IllegalStateException) {
                if (pictures == 0L) return End.FAILED_EARLY
                throw e
            }
            if (i >= 0) {
                val eos = info.flags and MediaCodec.BUFFER_FLAG_END_OF_STREAM != 0
                if (info.size > 0) {
                    val bb = enc.codec.getOutputBuffer(i)
                    if (bb != null) {
                        if (buf.size < info.size) buf = ByteArray(info.size)
                        bb.position(info.offset)
                        bb.get(buf, 0, info.size)
                    }
                    enc.codec.releaseOutputBuffer(i, false)
                    if (bb != null) {
                        val type = when {
                            info.flags and MediaCodec.BUFFER_FLAG_CODEC_CONFIG != 0 -> CapturePlan.CONFIG
                            info.flags and MediaCodec.BUFFER_FLAG_KEY_FRAME != 0 -> CapturePlan.KEY
                            else -> CapturePlan.FRAME
                        }
                        val nowUs = System.nanoTime() / 1000
                        val lag = nowUs - info.presentationTimeUs // capture → encoded, same clock
                        val verdict = if (type == CapturePlan.CONFIG || backlog == null) CapturePlan.Backlog.Verdict.SEND
                            else backlog.picture(type == CapturePlan.KEY, lag, nowUs)
                        if (verdict == CapturePlan.Backlog.Verdict.DROP_ASK_KEY) steer.keyFrame()
                        if (verdict == CapturePlan.Backlog.Verdict.SEND) {
                            sink.packet(type, info.presentationTimeUs, buf, info.size, if (type == CapturePlan.CONFIG) 0 else lag / 1000)
                        }
                        if (type != CapturePlan.CONFIG) {
                            pictures++
                            secN++; secLag += lag; secMax = maxOf(secMax, lag); secBytes += info.size
                        }
                    }
                } else {
                    enc.codec.releaseOutputBuffer(i, false)
                }
                if (eos) return End.ROTATED
            }
            val now = System.nanoTime()
            if (now - secAt >= 1_000_000_000L) {
                val blocked = sink.takeBlockedMs()
                if (!o.fixed && steer.self.second(blocked)) steer.apply()
                val made = (secBytes * 8 * 1_000_000_000L / (now - secAt) / 1000).toInt()
                val resize = if (o.framed && !o.fixed) fit.second(made, steer.applied, blocked, smaller, if (secN > 0) secLag / secN / 1000 else 0) else null
                val drops = (backlog?.dropped ?: 0) - dropped
                dropped = backlog?.dropped ?: 0
                if (o.framed) {
                    val json = "{$extra\"enc\":\"${enc.name}\",\"hw\":${enc.hw},\"w\":${enc.w},\"h\":${enc.h},\"fps\":${enc.fps}," +
                        "\"kbps\":${steer.applied},\"out\":$secN,\"lag\":${if (secN > 0) secLag / secN / 1000 else 0}," +
                        "\"lagMax\":${secMax / 1000},\"block\":$blocked,\"drop\":$drops,\"made\":$made,\"ctl\":${steer.connected}," +
                        (if (steer.ctlError.isNotEmpty()) "\"ctlError\":\"${steer.ctlError}\"," else "") +
                        "\"mono\":${now / 1000},\"wall\":${System.currentTimeMillis()}}"
                    val b = json.toByteArray()
                    sink.packet(CapturePlan.INFO, now / 1000, b, b.size)
                } else if (o.stats && secN > 0) {
                    System.err.println("stats $secN fps, encoder delay avg ${secLag / secN / 1000} ms max ${secMax / 1000} ms")
                }
                secN = 0; secLag = 0; secMax = 0; secBytes = 0; secAt = now
                when (resize) { // a new encoder at the next size (a new config follows)
                    CapturePlan.Fit.Resize.SMALLER -> if (canShrink) return End.SMALLER
                    CapturePlan.Fit.Resize.BIGGER -> return End.BIGGER
                    null -> Unit
                }
            }
        }
    }

    /** Ends the encoder's input when the display's size turns (rotation): the pump sees end of stream. */
    private fun watchRotation(w: Int, h: Int, codec: MediaCodec, displaySize: () -> Pair<Int, Int>) {
        while (true) {
            try { Thread.sleep(ROTATION_POLL_MS) } catch (_: InterruptedException) { return }
            val s = try { displaySize() } catch (_: Throwable) { continue }
            if (s != w to h) {
                try { codec.signalEndOfInputStream() } catch (_: Throwable) {}
                return
            }
        }
    }

    /** The control socket: one connection at a time, a line each (`kbps N`, `key`); the injector relays the PC's. */
    private fun listen(steer: Steer, name: String, onSize: () -> Unit = {}) {
        val server = try { LocalServerSocket(name) } catch (t: Throwable) {
            steer.ctlError = describe(t).replace('"', '\'').replace('\\', '/'); return
        }
        Thread({
            while (true) {
                val s = try { server.accept() } catch (_: Throwable) { return@Thread }
                // Only the injector (the shell user, like this process) steers it; an app on the phone can't.
                if (runCatching { s.peerCredentials.uid }.getOrNull() != android.os.Process.myUid()) { runCatching { s.close() }; continue }
                steer.connected = true
                try {
                    s.inputStream.bufferedReader().forEachLine { line ->
                        when (val c = CapturePlan.control(line)) {
                            is CapturePlan.Control.Kbps -> { steer.pcKbps = c.kbps; steer.apply() }
                            CapturePlan.Control.Key -> steer.keyFrame()
                            is CapturePlan.Control.Size -> { steer.resize = c; onSize() }
                            null -> Unit
                        }
                    }
                } catch (_: Throwable) {
                } finally {
                    runCatching { s.close() }
                }
            }
        }, "orbit-capture-control").apply { isDaemon = true }.start()
    }

    /** A running encoder and the display mirrored into it. */
    private class Encoder(val codec: MediaCodec, val name: String, val hw: Boolean, val w: Int, val h: Int, val fps: Int,
                          private val surface: Surface, private val detach: () -> Unit) {
        fun close() {
            try { codec.stop() } catch (_: Throwable) {}
            try { codec.release() } catch (_: Throwable) {}
            detach()
            surface.release()
        }
    }

    /**
     * The first encoder that starts, at the first size it takes: hardware H.264 encoders first, then software ones; each
     * with real-time and low-latency keys, then without them (some refuse those keys).
     */
    private fun open(
        sizes: List<Pair<Int, Int>>, kbps: Int, fps: Int,
        attach: (Int, Int, Surface) -> () -> Unit = { w, h, s -> Mirror.open(w, h, s).let { m -> { m.close() } } },
    ): Encoder {
        val errors = ArrayList<String>()
        for ((w, h) in sizes) {
            for (ci in encoders()) {
                for (lowLatency in booleanArrayOf(true, false)) {
                    var codec: MediaCodec? = null
                    var surface: Surface? = null
                    try {
                        val cap = frameRateCap(ci, w, h, fps)
                        codec = MediaCodec.createByCodecName(ci.name)
                        codec.configure(format(w, h, kbps, cap, lowLatency), null, null, MediaCodec.CONFIGURE_FLAG_ENCODE)
                        surface = codec.createInputSurface()
                        val detach = attach(w, h, surface)
                        try { codec.start() } catch (t: Throwable) { detach(); throw t }
                        return Encoder(codec, ci.name, hardware(ci), w, h, cap, surface, detach)
                    } catch (t: Throwable) {
                        errors += "${ci.name} ${w}x$h: " + describe(t)
                        surface?.release()
                        try { codec?.release() } catch (_: Throwable) {}
                    }
                }
            }
        }
        throw IllegalStateException(errors.takeLast(4).joinToString("; "))
    }

    private fun format(w: Int, h: Int, kbps: Int, fps: Int, lowLatency: Boolean) =
        MediaFormat.createVideoFormat(MediaFormat.MIMETYPE_VIDEO_AVC, w, h).apply {
            setInteger(MediaFormat.KEY_COLOR_FORMAT, MediaCodecInfo.CodecCapabilities.COLOR_FormatSurface)
            setInteger(MediaFormat.KEY_BIT_RATE, kbps * 1000)
            setInteger(MediaFormat.KEY_FRAME_RATE, fps)
            setInteger(MediaFormat.KEY_I_FRAME_INTERVAL, IFRAME_SECONDS)
            setLong(MediaFormat.KEY_REPEAT_PREVIOUS_FRAME_AFTER, REPEAT_US)
            // Frames beyond fps are skipped before the encoder (MediaFormat.KEY_MAX_FPS_TO_ENCODER, API 29; the key
            // works on older Androids too): a 90 or 120 Hz screen never queues pictures in front of it.
            setFloat("max-fps-to-encoder", fps.toFloat())
            if (lowLatency) { // each picture out as soon as it's encoded: real time, no B-frames, no look-ahead
                setInteger(MediaFormat.KEY_PRIORITY, 0)
                if (Build.VERSION.SDK_INT >= 29) setInteger(MediaFormat.KEY_MAX_B_FRAMES, 0)
                if (Build.VERSION.SDK_INT >= 30) setInteger(MediaFormat.KEY_LATENCY, 1)
            }
        }

    /** H.264 encoders, hardware first (the list's own order within each group). */
    private fun encoders(): List<MediaCodecInfo> {
        val all = MediaCodecList(MediaCodecList.REGULAR_CODECS).codecInfos.filter { ci ->
            ci.isEncoder && ci.supportedTypes.any { it.equals(MediaFormat.MIMETYPE_VIDEO_AVC, ignoreCase = true) }
        }
        return all.filter { hardware(it) } + all.filterNot { hardware(it) }
    }

    private fun hardware(ci: MediaCodecInfo): Boolean {
        if (Build.VERSION.SDK_INT >= 29) return ci.isHardwareAccelerated
        val n = ci.name.lowercase()
        return !(n.startsWith("omx.google.") || n.startsWith("c2.android.") || n.contains(".sw."))
    }

    private fun frameRateCap(ci: MediaCodecInfo, w: Int, h: Int, fps: Int): Int {
        val r = try { ci.getCapabilitiesForType(MediaFormat.MIMETYPE_VIDEO_AVC).videoCapabilities?.getAchievableFrameRatesFor(w, h) } catch (_: Throwable) { null }
        return CapturePlan.fpsCap(fps, r?.lower, r?.upper)
    }

    /** The default display's logical size, through DisplayManagerGlobal. */
    private fun displaySize(): Pair<Int, Int> {
        val c = Class.forName("android.hardware.display.DisplayManagerGlobal")
        val dmg = c.getDeclaredMethod("getInstance").apply { isAccessible = true }.invoke(null)
        val info = c.getDeclaredMethod("getDisplayInfo", Int::class.javaPrimitiveType).apply { isAccessible = true }.invoke(dmg, DISPLAY)
            ?: error("no display info")
        val ic = info.javaClass
        return ic.getField("logicalWidth").getInt(info) to ic.getField("logicalHeight").getInt(info)
    }

    /** The display mirrored into the encoder's surface: a virtual display (Android 14+, and most 10+), else SurfaceControl. */
    private class Mirror(private val virtual: Any?, private val token: IBinder?) {
        fun close() {
            try { virtual?.javaClass?.getMethod("release")?.invoke(virtual) } catch (_: Throwable) {}
            if (token != null) try {
                Class.forName("android.view.SurfaceControl").getMethod("destroyDisplay", IBinder::class.java).invoke(null, token)
            } catch (_: Throwable) {}
        }

        companion object {
            fun open(w: Int, h: Int, surface: Surface): Mirror {
                val errors = ArrayList<String>()
                try { // DisplayManager.createVirtualDisplay(String, int, int, int displayIdToMirror, Surface): hidden, static
                    val m = Class.forName("android.hardware.display.DisplayManager").getMethod(
                        "createVirtualDisplay", String::class.java, Int::class.javaPrimitiveType, Int::class.javaPrimitiveType,
                        Int::class.javaPrimitiveType, Surface::class.java)
                    val vd = m.invoke(null, "orbit", w, h, DISPLAY, surface)
                    if (vd != null) return Mirror(vd, null)
                    errors += "DisplayManager: null"
                } catch (t: Throwable) { errors += "DisplayManager: " + describe(t) }
                try { // SurfaceControl display with the default display's layer stack (Android 10–13)
                    val sc = Class.forName("android.view.SurfaceControl")
                    val secure = Build.VERSION.SDK_INT < Build.VERSION_CODES.R
                    val token = sc.getMethod("createDisplay", String::class.java, Boolean::class.javaPrimitiveType)
                        .invoke(null, "orbit", secure) as IBinder
                    val (dw, dh) = displaySizeOrNull() ?: (w to h)
                    sc.getMethod("openTransaction").invoke(null)
                    try {
                        sc.getMethod("setDisplaySurface", IBinder::class.java, Surface::class.java).invoke(null, token, surface)
                        sc.getMethod("setDisplayProjection", IBinder::class.java, Int::class.javaPrimitiveType, Rect::class.java, Rect::class.java)
                            .invoke(null, token, 0, Rect(0, 0, dw, dh), Rect(0, 0, w, h))
                        sc.getMethod("setDisplayLayerStack", IBinder::class.java, Int::class.javaPrimitiveType).invoke(null, token, 0)
                    } finally {
                        sc.getMethod("closeTransaction").invoke(null)
                    }
                    return Mirror(null, token)
                } catch (t: Throwable) { errors += "SurfaceControl: " + describe(t) }
                throw IllegalStateException(errors.joinToString("; "))
            }

            private fun displaySizeOrNull(): Pair<Int, Int>? = try { displaySize() } catch (_: Throwable) { null }
        }
    }

    private fun describe(t: Throwable): String {
        val c = if (t is InvocationTargetException && t.targetException != null) t.targetException else t
        return c.javaClass.simpleName + (c.message?.let { ": $it" } ?: "")
    }
}
