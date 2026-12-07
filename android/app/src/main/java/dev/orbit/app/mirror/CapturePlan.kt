// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.mirror

import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt
import kotlin.math.sqrt

/**
 * The pure parts of [Capture] (no Android classes, so unit tests run on the JVM): its arguments, the framed stream's
 * packet header (PROTOCOL 24, "Orbit's capture, framed"), the picture sizes and frame rates it tries, and the bitrate
 * it falls back to when its own writes block.
 */
object CapturePlan {
    /** The first bytes of a framed stream; a stream that starts with anything else is a bare Annex B stream (older apps). */
    val MAGIC = "ORBV1\n".toByteArray()
    const val HEADER = 16

    // Packet types (header byte 0).
    const val CONFIG = 1 // SPS + PPS, Annex B
    const val FRAME = 2 // one access unit, Annex B
    const val KEY = 3 // one access unit holding an IDR picture
    const val INFO = 4 // a JSON object (UTF-8): what the capture is doing, once a second

    /** The control socket's name (abstract namespace): the injector relays the PC's `capture …` lines to it. */
    const val CONTROL = "orbit.capture"

    /** Sizes the capture steps down through when an encoder refuses a bigger one (long side, px). */
    private val STEPS = intArrayOf(1600, 1280, 1024, 800)

    /**
     * `<kbps> <w> <h> [stats | framed [max=N] [fps=N] [fixed]]`. `framed` (v4.9.2): packets with capture times instead
     * of a bare stream, a control socket, encoder fallbacks and following rotation when `max` is given (then w × h are
     * ignored). `fixed`: the bitrate stays as asked unless the PC changes it (no brake of its own; for measuring).
     */
    data class Options(
        val kbps: Int = 6000,
        val w: Int = 0,
        val h: Int = 0,
        val stats: Boolean = false,
        val framed: Boolean = false,
        val maxSide: Int = 0,
        val fps: Int = 60,
        val fixed: Boolean = false,
    )

    fun parse(args: Array<String>): Options {
        val kbps = args.getOrNull(0)?.toIntOrNull()?.coerceIn(100, 100_000) ?: 6000
        val w = args.getOrNull(1)?.toIntOrNull()?.takeIf { it > 0 } ?: 0
        val h = args.getOrNull(2)?.toIntOrNull()?.takeIf { it > 0 } ?: 0
        var o = Options(kbps = kbps, w = w, h = h)
        for (a in args.drop(3)) {
            val (k, v) = a.split('=', limit = 2).let { it[0] to it.getOrNull(1) }
            o = when (k) {
                "stats" -> o.copy(stats = true)
                "framed" -> o.copy(framed = true)
                "fixed" -> o.copy(fixed = true)
                "max" -> o.copy(maxSide = v?.toIntOrNull()?.coerceIn(320, 4096) ?: 0)
                "fps" -> o.copy(fps = v?.toIntOrNull()?.coerceIn(10, 120) ?: 60)
                else -> o
            }
        }
        return o
    }

    /**
     * A packet header: type, a zero byte, how long the picture took from capture to being written (ms, two bytes: the
     * encoder plus any wait behind earlier pictures), the payload's length and a time in µs (all big-endian).
     */
    fun header(type: Int, length: Int, timeUs: Long, delayMs: Long = 0): ByteArray {
        val b = ByteArray(HEADER)
        b[0] = type.toByte()
        val d = delayMs.coerceIn(0, 65535).toInt()
        b[2] = (d ushr 8).toByte()
        b[3] = d.toByte()
        for (i in 0 until 4) b[4 + i] = (length ushr (24 - 8 * i)).toByte()
        for (i in 0 until 8) b[8 + i] = (timeUs ushr (56 - 8 * i)).toByte()
        return b
    }

    /** w × h scaled down to fit maxSide on its long side, both even (0 = as is). */
    fun fit(w: Int, h: Int, maxSide: Int): Pair<Int, Int> {
        if (w <= 0 || h <= 0) return 0 to 0
        val long = max(w, h)
        if (maxSide <= 0 || long <= maxSide) return (w and 1.inv()).coerceAtLeast(2) to (h and 1.inv()).coerceAtLeast(2)
        val k = maxSide.toDouble() / long
        return ((w * k).toInt() and 1.inv()).coerceAtLeast(2) to ((h * k).toInt() and 1.inv()).coerceAtLeast(2)
    }

    /** The picture sizes to try for a w × h display, biggest first: fitted within maxSide, then the smaller steps. */
    fun sizes(w: Int, h: Int, maxSide: Int): List<Pair<Int, Int>> {
        val first = fit(w, h, maxSide)
        val long = max(first.first, first.second)
        return (listOf(first) + STEPS.filter { it < long }.map { fit(w, h, it) }).distinct()
    }

    /**
     * The frame rate an encoder is fed at most: what was asked, but no more than it can keep up with at this size —
     * the middle (geometric mean) of the rates the maker measured for it (MediaCodec's achievable frame rates), never
     * below 30. Frames beyond it are skipped before encoding instead of queueing in front of the encoder (a 90 Hz
     * screen into an encoder that does 45: the delay grows). null = no measurement: as asked.
     */
    fun fpsCap(asked: Int, lo: Double?, hi: Double?): Int {
        if (lo == null || hi == null || lo <= 0 || hi < lo) return asked
        return min(asked, max(30, sqrt(lo * hi).roundToInt()))
    }

    /**
     * The capture's own brake, for when the PC can't steer the bitrate (no control): each second, how long writes to
     * the PC blocked. Blocking a quarter of the second or more = the link carries less than the encoder makes: down to
     * 70 %; three calm seconds in a row: back up 15 % towards what was asked.
     */
    class SelfRate(private val asked: Int, private val floor: Int = 400) {
        var kbps = asked
            private set
        private var calm = 0

        /** One second's blocked time; true when [kbps] changed. */
        fun second(blockedMs: Long): Boolean {
            val old = kbps
            if (blockedMs >= 250) {
                calm = 0
                kbps = max(floor, kbps * 7 / 10)
            } else if (++calm >= 3 && kbps < asked) {
                calm = 0
                kbps = min(asked, kbps * 115 / 100 + 50)
            }
            return kbps != old
        }
    }

    /**
     * Drop rather than queue: a picture that comes out of the encoder late (it waited behind earlier ones because the
     * link carries less than the encoder makes) is dropped. Late = [lateUs] more than the encoder's own delay (the
     * lowest of the last 5–10 s: a slow encoder isn't helped by dropping what it already made). It is dropped, and so is every picture after it until a key frame, which
     * is asked for at once (again each second until it comes). Key frames always go. After a key frame, [graceUs] passes
     * before pictures are judged late again, so a slow link still gets a picture now and then. The delay on the screen
     * stays near [lateUs] instead of growing without end.
     */
    class Backlog(private val lateUs: Long = 300_000, private val graceUs: Long = 1_000_000) {
        enum class Verdict { SEND, DROP, DROP_ASK_KEY }

        var dropped = 0L
            private set
        private var skipping = false
        private var keyAt = Long.MIN_VALUE / 2
        private var askedAt = 0L
        private var low = Long.MAX_VALUE
        private var lowPrev = Long.MAX_VALUE
        private var lowAt = Long.MIN_VALUE / 2

        /** One encoded picture, [delayUs] after its capture; [nowUs] on any steady clock. */
        fun picture(key: Boolean, delayUs: Long, nowUs: Long): Verdict {
            if (nowUs - lowAt >= 5_000_000) { lowPrev = low; low = Long.MAX_VALUE; lowAt = nowUs }
            low = minOf(low, delayUs)
            val excess = delayUs - minOf(low, lowPrev)
            if (key) {
                skipping = false
                keyAt = nowUs
                return Verdict.SEND
            }
            if (skipping) {
                dropped++
                if (nowUs - askedAt < 1_000_000) return Verdict.DROP
                askedAt = nowUs
                return Verdict.DROP_ASK_KEY
            }
            if (excess > lateUs && nowUs - keyAt > graceUs) {
                skipping = true
                dropped++
                askedAt = nowUs
                return Verdict.DROP_ASK_KEY
            }
            return Verdict.SEND
        }
    }

    /**
     * For encoders that don't keep to the bitrate they're given (some software and older hardware ones make twice what
     * they're asked for on a busy screen): four seconds in a row of making over 1.5 × the bitrate while the writes to
     * the PC block = one size smaller ([Resize.SMALLER]). So does an encoder that can't keep up at all: three seconds
     * in a row of pictures coming out of it over half a second after their capture while the writes don't block (a
     * busy phone, or a software encoder). Twenty calm seconds back at (nearly) the full bitrate with a quick encoder =
     * one size bigger again, while smaller than at the start ([Resize.BIGGER]); each step down doubles the calm it
     * takes (20, 40, 80 … 320 s), so a phone that can't hold the bigger size doesn't keep switching.
     */
    class Fit(private val asked: Int) {
        enum class Resize { SMALLER, BIGGER }

        private var over = 0
        private var slow = 0
        private var calm = 0
        private var calmNeed = 10

        /** One second: kbps the encoder made, its bitrate, ms the writes blocked, its average capture → out delay. */
        fun second(madeKbps: Int, appliedKbps: Int, blockedMs: Long, smaller: Boolean, lagMs: Long = 0): Resize? {
            over = if (madeKbps * 2 > appliedKbps * 3 && blockedMs >= 250) over + 1 else 0
            slow = if (lagMs > 500 && blockedMs < 250) slow + 1 else 0
            calm = if (smaller && blockedMs < 100 && lagMs < 200 && appliedKbps * 10 >= asked * 9) calm + 1 else 0
            return when {
                over >= 4 || slow >= 3 -> { over = 0; slow = 0; calm = 0; calmNeed = minOf(calmNeed * 2, 320); Resize.SMALLER }
                calm >= calmNeed -> { over = 0; slow = 0; calm = 0; Resize.BIGGER }
                else -> null
            }
        }
    }

    /** A control line from the PC: `kbps N` or `key`; null for anything else. */
    sealed interface Control {
        data class Kbps(val kbps: Int) : Control
        data object Key : Control
    }

    fun control(line: String): Control? {
        val f = line.trim().split(' ').filter { it.isNotEmpty() }
        return when {
            f.size == 1 && f[0] == "key" -> Control.Key
            f.size == 2 && f[0] == "kbps" -> f[1].toIntOrNull()?.takeIf { it in 100..100_000 }?.let { Control.Kbps(it) }
            else -> null
        }
    }
}
