// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.mirror

import android.annotation.SuppressLint
import android.graphics.Rect
import android.media.MediaCodec
import android.media.MediaCodecInfo
import android.media.MediaFormat
import android.os.Build
import android.os.IBinder
import android.os.Looper
import android.view.Surface
import java.io.FileDescriptor
import java.io.FileOutputStream
import java.lang.reflect.InvocationTargetException

/**
 * Orbit's own screen capture for PROTOCOL 24, for phones whose `screenrecord` is missing or crashes (some Realme /
 * OPPO builds ship one that segfaults on start). Started by the PC's adb as the shell user:
 * `exec-out CLASSPATH=<this apk> app_process / dev.orbit.app.mirror.Capture <kbps> <width> <height>` (0 × 0 = the
 * display's own size). Mirrors display 0 into a virtual display backed by an H.264 encoder and writes the encoder's
 * output to stdout as an Annex B stream — the same bytes `screenrecord --output-format=h264 -` writes, so the PC
 * treats both alike. Messages go to stderr; stdout carries video only.
 *
 * Like the Injector it runs outside any app: framework classes only (hidden APIs through reflection), no AndroidX,
 * no app code. Kept by R8 (proguard-rules.pro: dev.orbit.app.mirror.**).
 */
@SuppressLint("PrivateApi", "DiscouragedPrivateApi", "BlockedPrivateApi", "SoonBlockedPrivateApi", "WrongConstant")
object Capture {
    private const val DISPLAY = 0
    private const val FPS = 60
    private const val IFRAME_SECONDS = 10
    private const val REPEAT_US = 100_000L // a still screen re-sends its picture every 100 ms
    private val AUD = byteArrayOf(0, 0, 0, 1, 0x09, 0xF0.toByte()) // access unit delimiter, any slice types

    @JvmStatic
    fun main(args: Array<String>) {
        val code = try {
            run(args)
            0
        } catch (t: Throwable) {
            System.err.println("capture stopped: " + describe(t))
            System.err.flush()
            1
        }
        System.exit(code)
    }

    private fun run(args: Array<String>) {
        val kbps = args.getOrNull(0)?.toIntOrNull()?.coerceIn(100, 100_000) ?: 6000
        var w = args.getOrNull(1)?.toIntOrNull() ?: 0
        var h = args.getOrNull(2)?.toIntOrNull() ?: 0
        if (w <= 0 || h <= 0) {
            val (dw, dh) = displaySize()
            w = dw; h = dh
        }
        w = w and 1.inv(); h = h and 1.inv()
        val stats = args.getOrNull(3) == "stats" // each second to stderr: pictures and the encoder's delay (for tuning)
        try { if (Looper.getMainLooper() == null) Looper.prepareMainLooper() } catch (_: Throwable) { /* already prepared */ }

        fun format(lowLatency: Boolean) = MediaFormat.createVideoFormat(MediaFormat.MIMETYPE_VIDEO_AVC, w, h).apply {
            setInteger(MediaFormat.KEY_COLOR_FORMAT, MediaCodecInfo.CodecCapabilities.COLOR_FormatSurface)
            setInteger(MediaFormat.KEY_BIT_RATE, kbps * 1000)
            setInteger(MediaFormat.KEY_FRAME_RATE, FPS)
            setInteger(MediaFormat.KEY_I_FRAME_INTERVAL, IFRAME_SECONDS)
            setLong(MediaFormat.KEY_REPEAT_PREVIOUS_FRAME_AFTER, REPEAT_US)
            if (lowLatency) { // each picture out as soon as it's encoded: real time, no B-frames, no look-ahead
                setInteger(MediaFormat.KEY_PRIORITY, 0)
                if (Build.VERSION.SDK_INT >= 29) setInteger(MediaFormat.KEY_MAX_B_FRAMES, 0)
                if (Build.VERSION.SDK_INT >= 30) setInteger(MediaFormat.KEY_LATENCY, 1)
            }
        }
        var codec = MediaCodec.createEncoderByType(MediaFormat.MIMETYPE_VIDEO_AVC)
        try {
            codec.configure(format(true), null, null, MediaCodec.CONFIGURE_FLAG_ENCODE)
        } catch (t: Throwable) { // an encoder that refuses the low-latency keys: without them
            codec.release()
            codec = MediaCodec.createEncoderByType(MediaFormat.MIMETYPE_VIDEO_AVC)
            codec.configure(format(false), null, null, MediaCodec.CONFIGURE_FLAG_ENCODE)
        }
        val surface = codec.createInputSurface()
        val mirror = Mirror.open(w, h, surface)
        codec.start()
        val out = FileOutputStream(FileDescriptor.out)
        val info = MediaCodec.BufferInfo()
        var buf = ByteArray(256 * 1024)
        var statN = 0; var statLag = 0L; var statMax = 0L; var statAt = System.nanoTime()
        try {
            while (true) {
                val i = codec.dequeueOutputBuffer(info, 500_000)
                if (i < 0) continue
                if (info.size > 0) {
                    val bb = codec.getOutputBuffer(i) ?: run { codec.releaseOutputBuffer(i, false); null }
                    if (bb != null) {
                        if (buf.size < info.size) buf = ByteArray(info.size)
                        bb.position(info.offset)
                        bb.get(buf, 0, info.size)
                        codec.releaseOutputBuffer(i, false)
                        out.write(buf, 0, info.size) // an IOException here = the PC went away: done
                        // An access unit delimiter after each picture: its start code tells the PC the picture is
                        // whole now, instead of when the next one comes (up to 100 ms on a still screen).
                        if (info.flags and MediaCodec.BUFFER_FLAG_CODEC_CONFIG == 0) out.write(AUD)
                        out.flush()
                        if (stats && info.flags and MediaCodec.BUFFER_FLAG_CODEC_CONFIG == 0) {
                            val now = System.nanoTime()
                            val lag = now / 1000 - info.presentationTimeUs // the picture's capture time, same clock
                            statN++; statLag += lag; statMax = maxOf(statMax, lag)
                            if (now - statAt >= 1_000_000_000L) {
                                System.err.println("stats ${statN} fps, encoder delay avg ${statLag / statN / 1000} ms max ${statMax / 1000} ms")
                                statN = 0; statLag = 0; statMax = 0; statAt = now
                            }
                        }
                    }
                } else {
                    codec.releaseOutputBuffer(i, false)
                }
                if (info.flags and MediaCodec.BUFFER_FLAG_END_OF_STREAM != 0) break
            }
        } finally {
            try { codec.stop() } catch (_: Throwable) {}
            codec.release()
            mirror.close()
            surface.release()
        }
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
