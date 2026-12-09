// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.mirror

import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class CapturePlanTest {
    @Test fun parse() {
        assertEquals(CapturePlan.Options(kbps = 6000, w = 720, h = 1600), CapturePlan.parse(arrayOf("6000", "720", "1600")))
        assertEquals(CapturePlan.Options(kbps = 6000, stats = true), CapturePlan.parse(arrayOf("6000", "0", "0", "stats")))
        assertEquals(
            CapturePlan.Options(kbps = 3000, w = 720, h = 1600, framed = true, maxSide = 1600, fps = 45),
            CapturePlan.parse(arrayOf("3000", "720", "1600", "framed", "max=1600", "fps=45", "unknown=1")),
        )
        assertEquals(
            CapturePlan.Options(kbps = 3000, framed = true, fixed = true),
            CapturePlan.parse(arrayOf("3000", "0", "0", "framed", "fixed")),
        )
        assertEquals(100, CapturePlan.parse(arrayOf("5")).kbps) // clamped
        assertEquals(320, CapturePlan.parse(arrayOf("6000", "0", "0", "framed", "max=10")).maxSide)
        assertEquals(60, CapturePlan.parse(arrayOf("6000", "0", "0", "framed", "fps=x")).fps)
    }

    @Test fun header() {
        val h = CapturePlan.header(CapturePlan.KEY, 0x01020304, 0x0102030405060708L)
        assertContentEquals(byteArrayOf(3, 0, 0, 0, 1, 2, 3, 4, 1, 2, 3, 4, 5, 6, 7, 8), h)
        assertEquals(CapturePlan.HEADER, h.size)
        assertContentEquals(byteArrayOf(2, 0, 1, 44, 0, 0, 0, 9, 0, 0, 0, 0, 0, 0, 0, 7), CapturePlan.header(CapturePlan.FRAME, 9, 7, 300))
        assertContentEquals(byteArrayOf(-1, -1), CapturePlan.header(CapturePlan.FRAME, 9, 7, 1_000_000).copyOfRange(2, 4)) // capped
    }

    @Test fun sizes() {
        assertEquals(720 to 1600, CapturePlan.fit(1080, 2400, 1600))
        assertEquals(1600 to 720, CapturePlan.fit(2400, 1080, 1600))
        assertEquals(1080 to 2400, CapturePlan.fit(1080, 2400, 0))
        assertEquals(720 to 1280, CapturePlan.fit(721, 1281, 4096)) // even
        assertEquals(listOf(720 to 1600, 576 to 1280, 460 to 1024, 360 to 800), CapturePlan.sizes(1080, 2400, 1600))
        assertEquals(listOf(576 to 1280, 460 to 1024, 360 to 800), CapturePlan.sizes(1080, 2400, 1280))
        assertEquals(listOf(360 to 800), CapturePlan.sizes(360, 800, 1600))
    }

    @Test fun fpsCap() {
        assertEquals(60, CapturePlan.fpsCap(60, null, null)) // nothing measured
        assertEquals(46, CapturePlan.fpsCap(60, 36.0, 59.0)) // between what the maker measured
        assertEquals(30, CapturePlan.fpsCap(60, 18.0, 39.0)) // never below 30
        assertEquals(30, CapturePlan.fpsCap(30, 100.0, 200.0)) // never above what was asked
        assertEquals(60, CapturePlan.fpsCap(60, 50.0, 40.0)) // nonsense: as asked
    }

    @Test fun selfRate() {
        val r = CapturePlan.SelfRate(6000)
        assertFalse(r.second(10))
        assertTrue(r.second(400)) // blocked: down
        assertEquals(4200, r.kbps)
        assertTrue(r.second(900))
        assertEquals(2940, r.kbps)
        assertFalse(r.second(0)); assertFalse(r.second(0))
        assertTrue(r.second(0)) // three calm seconds: up
        assertEquals(2940 * 115 / 100 + 50, r.kbps)
        repeat(30) { r.second(0) }
        assertEquals(6000, r.kbps) // never above what was asked
        repeat(30) { r.second(1000) }
        assertEquals(400, r.kbps) // never below the floor
    }

    @Test fun backlog() {
        val b = CapturePlan.Backlog(lateUs = 300_000, graceUs = 1_000_000)
        assertEquals(CapturePlan.Backlog.Verdict.SEND, b.picture(true, 50_000, 0))
        assertEquals(CapturePlan.Backlog.Verdict.SEND, b.picture(false, 900_000, 500_000)) // late, but within the grace after a key frame
        assertEquals(CapturePlan.Backlog.Verdict.SEND, b.picture(false, 100_000, 1_600_000))
        assertEquals(CapturePlan.Backlog.Verdict.DROP_ASK_KEY, b.picture(false, 400_000, 1_700_000)) // late: drop, ask for a key frame
        assertEquals(CapturePlan.Backlog.Verdict.DROP, b.picture(false, 10_000, 1_750_000)) // on time, but it depends on a dropped one
        assertEquals(CapturePlan.Backlog.Verdict.DROP_ASK_KEY, b.picture(false, 10_000, 2_800_000)) // no key frame for a second: ask again
        assertEquals(CapturePlan.Backlog.Verdict.SEND, b.picture(true, 500_000, 2_900_000)) // key frames always go
        assertEquals(CapturePlan.Backlog.Verdict.SEND, b.picture(false, 10_000, 2_950_000))
        assertEquals(3, b.dropped)
        // a slow encoder (always 400 ms) isn't late; 300 ms more than its usual is
        val s = CapturePlan.Backlog(lateUs = 300_000, graceUs = 1_000_000)
        assertEquals(CapturePlan.Backlog.Verdict.SEND, s.picture(true, 400_000, 0))
        for (t in 1..40) assertEquals(CapturePlan.Backlog.Verdict.SEND, s.picture(false, 400_000 + (t % 3) * 50_000L, t * 50_000L))
        assertEquals(CapturePlan.Backlog.Verdict.DROP_ASK_KEY, s.picture(false, 750_000, 2_100_000))
    }

    @Test fun fit() {
        val f = CapturePlan.Fit(asked = 6000)
        repeat(3) { assertNull(f.second(3000, 1000, 600, smaller = false)) }
        assertEquals(CapturePlan.Fit.Resize.SMALLER, f.second(3000, 1000, 600, smaller = false)) // 4 s far over the bitrate, blocking
        repeat(3) { assertNull(f.second(3000, 1000, 600, smaller = true)) }
        assertNull(f.second(3000, 1000, 100, smaller = true)) // not blocking: the link carries it
        assertNull(f.second(1200, 1000, 600, smaller = true)) // near the bitrate: the encoder keeps to it
        repeat(19) { assertNull(f.second(5000, 6000, 20, smaller = true)) }
        assertEquals(CapturePlan.Fit.Resize.BIGGER, f.second(5000, 6000, 20, smaller = true)) // 20 calm seconds at the full bitrate
        repeat(30) { assertNull(f.second(5000, 6000, 20, smaller = false)) } // at the start size: no bigger
        // an encoder that can't keep up (pictures out 0.8 s after capture, the link idle): smaller after 3 s
        repeat(2) { assertNull(f.second(2000, 6000, 20, smaller = false, lagMs = 800)) }
        assertEquals(CapturePlan.Fit.Resize.SMALLER, f.second(2000, 6000, 20, smaller = false, lagMs = 800))
        repeat(25) { assertNull(f.second(5000, 6000, 20, smaller = true, lagMs = 300)) } // not quick enough to grow
        // the second step down: 40 calm seconds to grow again
        repeat(39) { assertNull(f.second(5000, 6000, 20, smaller = true, lagMs = 50)) }
        assertEquals(CapturePlan.Fit.Resize.BIGGER, f.second(5000, 6000, 20, smaller = true, lagMs = 50))
    }

    @Test fun control() {
        assertEquals(CapturePlan.Control.Key, CapturePlan.control("key"))
        assertEquals(CapturePlan.Control.Kbps(2500), CapturePlan.control(" kbps 2500 "))
        assertNull(CapturePlan.control("kbps 10"))
        assertNull(CapturePlan.control("kbps"))
        assertNull(CapturePlan.control("rm -rf /"))
        assertEquals(CapturePlan.Control.Size(1080, 1920, 420), CapturePlan.control("size 1081 1920 420")) // even
        assertNull(CapturePlan.control("size 1080 1920 10"))
        assertNull(CapturePlan.control("size 1080 1920"))
        assertEquals("orbit.capture.7", CapturePlan.control(7))
    }

    @Test fun windowOptions() {
        assertEquals(
            CapturePlan.WindowOptions("win-one", 6000, 720, 1600, 280, maxSide = 1600, fps = 60, app = "com.android.chrome"),
            CapturePlan.parseWindow(arrayOf("win=win-one", "6000", "720", "1600", "280", "max=1600", "fps=60", "app=com.android.chrome", "other=1")),
        )
        assertEquals(CapturePlan.WindowOptions("abcd", 500, 1000, 1000, 560, fixed = true), CapturePlan.parseWindow(arrayOf("win=abcd", "500", "1000", "1000", "560", "fixed")))
        for (bad in listOf(
            arrayOf("win=ab", "6000", "720", "1600", "280"), arrayOf("abcd", "6000", "720", "1600", "280"),
            arrayOf("win=abcd;x", "6000", "720", "1600", "280"), arrayOf("win=abcd", "6000", "720", "1600"),
            arrayOf("win=abcd", "6000", "720", "1600", "900"), arrayOf("win=abcd", "6000", "0", "1600", "280"),
            arrayOf("win=abcd", "6000", "720", "1600", "280", "app=com.x;reboot"),
        )) {
            assertTrue(runCatching { CapturePlan.parseWindow(bad) }.isFailure, bad.joinToString(" "))
        }
    }

    @Test fun windowSizes() {
        // fitted within the largest side, then the capture's steps; the density shrinks with the size
        assertEquals(
            listOf(CapturePlan.WindowSize(720, 1600, 280), CapturePlan.WindowSize(576, 1280, 224), CapturePlan.WindowSize(460, 1024, 179), CapturePlan.WindowSize(360, 800, 140)),
            CapturePlan.windowSizes(1080, 2400, 420, 1600),
        )
        assertEquals(CapturePlan.WindowSize(1200, 900, 480), CapturePlan.windowSizes(1200, 900, 480, 1600).first())
        assertEquals(72, CapturePlan.windowSizes(4000, 4000, 80, 1600).last().dpi) // never below 72
    }

    @Test fun windowFlags() {
        val flags = CapturePlan.windowFlagSets(36)
        assertEquals(
            "public,own-content,touch,rotates,destroy-content,trusted,own-group,always-unlocked,no-touch-feedback,own-focus,keeps-phone-focus",
            CapturePlan.flagNames(flags.first()),
        )
        assertEquals("public,own-content,touch,rotates,destroy-content", CapturePlan.flagNames(flags.last()))
        for (sdk in listOf(30, 31, 33, 34, 36)) {
            val sets = CapturePlan.windowFlagSets(sdk)
            assertEquals(sets.distinct(), sets)
            // every set: public, only its own content, touch, its apps closed with it
            val base = CapturePlan.VD_PUBLIC or CapturePlan.VD_OWN_CONTENT_ONLY or CapturePlan.VD_SUPPORTS_TOUCH or CapturePlan.VD_DESTROY_CONTENT_ON_REMOVAL
            assertTrue(sets.all { it and base == base })
            // own focus (34+) only with trusted
            assertTrue(sets.none { it and CapturePlan.VD_OWN_FOCUS != 0 && it and CapturePlan.VD_TRUSTED == 0 })
        }
        assertFalse(CapturePlan.windowFlagSets(30).any { it and CapturePlan.VD_ALWAYS_UNLOCKED != 0 }) // 13+ only
        assertFalse(CapturePlan.windowFlagSets(33).any { it and CapturePlan.VD_OWN_FOCUS != 0 }) // 14+ only
    }
}
