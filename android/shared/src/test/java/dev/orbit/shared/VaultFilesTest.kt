// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import dev.orbit.shared.VaultFiles.Kind
import java.io.IOException
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class VaultFilesTest {
    @Test fun kindFromTheExtensionAnyCase() {
        mapOf(
            "Meetings/m/audio-me.wav" to Kind.SOUND, "a.MP3" to Kind.SOUND, "a.m4a" to Kind.SOUND, "a.aac" to Kind.SOUND,
            "a.ogg" to Kind.SOUND, "a.opus" to Kind.SOUND, "a.flac" to Kind.SOUND,
            "a.mp4" to Kind.VIDEO, "a.webm" to Kind.VIDEO, "a.mkv" to Kind.VIDEO, "a.MOV" to Kind.VIDEO,
            "Files/Invoice.pdf" to Kind.PDF, "shots/0001.jpg" to Kind.PICTURE, "a.png" to Kind.PICTURE, "a.webp" to Kind.PICTURE,
            "build.log" to Kind.TEXT, "a.txt" to Kind.TEXT, "a.csv" to Kind.TEXT, "a.json" to Kind.TEXT, "a.yaml" to Kind.TEXT,
            "a.xml" to Kind.TEXT, "main.go" to Kind.TEXT, "a.svg" to Kind.TEXT, "a.html" to Kind.TEXT,
            "transcript.md" to Kind.NOTE,
            "backup.zip" to Kind.OTHER, "app.apk" to Kind.OTHER, "README" to Kind.OTHER, ".hidden" to Kind.OTHER, "folder.v2/file" to Kind.OTHER,
        ).forEach { (p, k) -> assertEquals(k, VaultFiles.kind(p), p) }
    }

    @Test fun tooBigToShow() {
        assertFalse(VaultFiles.tooBig(Kind.TEXT, VaultFiles.TEXT_MAX))
        assertTrue(VaultFiles.tooBig(Kind.TEXT, VaultFiles.TEXT_MAX + 1))
        assertTrue(VaultFiles.tooBig(Kind.PDF, VaultFiles.PDF_MAX + 1))
        assertTrue(VaultFiles.tooBig(Kind.SOUND, VaultFiles.COPY_MAX + 1))
        assertFalse(VaultFiles.tooBig(Kind.SOUND, VaultFiles.COPY_MAX + 1, streams = true)) // a stream needs no copy
        assertFalse(VaultFiles.tooBig(Kind.OTHER, 1L shl 40))
    }

    @Test fun streamWhenThePcAnswersRangesElseCopy() {
        assertEquals("bytes=0-0", VaultFiles.range(0, 0))
        assertEquals(VaultFiles.Way.STREAM to 1234L, VaultFiles.way(206, "bytes 0-0/1234"))
        assertEquals(VaultFiles.Way.COPY to null, VaultFiles.way(200, null)) // the whole file: an older or proxied answer
        assertEquals(VaultFiles.Way.COPY to null, VaultFiles.way(206, "bytes 0-0/*")) // size not said
        assertEquals(VaultFiles.Way.COPY to null, VaultFiles.way(206, "bytes 5-9/1234")) // not what was asked
        assertEquals(VaultFiles.Way.COPY to null, VaultFiles.way(206, "nonsense"))
        assertContentEquals(longArrayOf(900, 999, 1000), VaultFiles.contentRange("bytes 900-999/1000"))
        assertNull(VaultFiles.contentRange("bytes 9-1/10"))
        assertNull(VaultFiles.contentRange("bytes 0-10/10"))
        assertNull(VaultFiles.contentRange(null))
    }

    @Test fun speedsAndSkips() {
        assertEquals(1.5f, VaultFiles.nextSpeed(1f))
        assertEquals(2f, VaultFiles.nextSpeed(1.5f))
        assertEquals(1f, VaultFiles.nextSpeed(2f))
        assertEquals(1f, VaultFiles.nextSpeed(0.75f))
        assertEquals("1×", VaultFiles.speedLabel(1f))
        assertEquals("1.5×", VaultFiles.speedLabel(1.5f))
        assertEquals("2×", VaultFiles.speedLabel(2f))
        assertEquals(0L, VaultFiles.skip(4_000, -10_000, 60_000))
        assertEquals(60_000L, VaultFiles.skip(55_000, 10_000, 60_000))
        assertEquals(25_000L, VaultFiles.skip(15_000, 10_000, 60_000))
    }

    @Test fun textUtf8ElseLatin1InPieces() {
        assertEquals("hé", VaultFiles.text(byteArrayOf(0xEF.toByte(), 0xBB.toByte(), 0xBF.toByte(), 0x68, 0xC3.toByte(), 0xA9.toByte())))
        assertEquals("café", VaultFiles.text(byteArrayOf(0x63, 0x61, 0x66, 0xE9.toByte())))
        val t = (1..250).joinToString("\n") { "line $it" } + "\n"
        val p = VaultFiles.pieces(t, 100)
        assertEquals(3, p.size)
        assertEquals("line 101", p[1].lines().first())
        assertEquals("line 250", p[2].lines().last())
        assertEquals(t.removeSuffix("\n"), p.joinToString("\n"))
    }

    @Test fun rangeReaderAsksOnlyForWhatItHasnt() {
        val file = ByteArray(1000) { (it * 7).toByte() }
        val asked = mutableListOf<Pair<Long, Long>>()
        val r = RangeReader(file.size.toLong(), block = 256, keep = 2) { from, to -> asked += from to to; file.copyOfRange(from.toInt(), to.toInt() + 1) }
        val buf = ByteArray(100)
        assertEquals(100, r.readAt(0, buf, 0, 100))
        assertContentEquals(file.copyOfRange(0, 100), buf)
        assertEquals(56, r.readAt(200, buf, 0, 100)) // up to the end of the block
        assertContentEquals(file.copyOfRange(200, 256), buf.copyOf(56))
        assertEquals(listOf(0L to 255L), asked) // one request so far
        assertEquals(24, r.readAt(976, buf, 0, 100)) // the last, short block
        assertContentEquals(file.copyOfRange(976, 1000), buf.copyOf(24))
        assertEquals(768L to 999L, asked.last())
        assertEquals(-1, r.readAt(1000, buf, 0, 10)) // the end
        r.readAt(300, buf, 0, 10) // a third block: the first one is let go (keep = 2)
        r.readAt(10, buf, 0, 10)
        assertEquals(listOf(0L to 255L, 768L to 999L, 256L to 511L, 0L to 255L), asked)
    }

    @Test fun rangeReaderFailsWhenThePcDoes() {
        val r = RangeReader(1000, block = 256) { _, _ -> throw IOException("No PC in reach") }
        assertFailsWith<IOException> { r.readAt(0, ByteArray(10), 0, 10) }
        val short = RangeReader(1000, block = 256) { _, _ -> ByteArray(10) }
        assertFailsWith<IOException> { short.readAt(0, ByteArray(10), 0, 10) }
    }
}
