// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.notes

import java.io.ByteArrayInputStream
import java.io.File
import java.nio.file.Files
import kotlinx.coroutines.Job
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class FileCacheTest {
    private val dir: File = Files.createTempDirectory("vault-files").toFile()
    private var clock = 1_000_000_000_000L
    private val cache = FileCache(dir, max = 300, now = { clock })

    @AfterTest fun clean() { dir.deleteRecursively() }

    private fun add(key: String, n: Int): File? { clock += 10_000; return cache.put(key) { it.writeBytes(ByteArray(n)); true } }

    @Test fun keepsWhatWasWrittenAndFindsItAgain() {
        assertNull(cache.get("a.wav"))
        val f = assertNotNull(add("a.wav", 100))
        assertEquals(100, f.length())
        assertEquals(f, cache.get("a.wav"))
        assertFalse(File(dir, "a.wav.part").exists())
    }

    @Test fun aFailedWriteLeavesNothing() {
        assertNull(cache.put("b.pdf") { it.writeBytes(ByteArray(10)); false })
        assertNull(cache.put("c.pdf") { error("network") })
        assertEquals(0, dir.listFiles()!!.size)
    }

    @Test fun trimsTheFilesLookedAtLongestAgo() {
        add("1", 100)
        add("2", 100)
        add("3", 100)
        clock += 10_000
        cache.get("1") // looked at again: now the newest of the three
        add("4", 100) // 400 > 300: the oldest look goes ("2")
        assertNotNull(cache.get("1"))
        assertNull(cache.get("2"))
        assertNotNull(cache.get("3"))
        assertNotNull(cache.get("4"))
        assertTrue(cache.size() <= 300)
    }

    @Test fun theFileJustAddedStaysEvenWhenAloneItIsTooBig() {
        add("1", 100)
        val big = assertNotNull(add("big", 500))
        assertTrue(big.isFile)
        assertNull(cache.get("1"))
    }

    @Test fun staleHalfWrittenFilesGo() {
        val part = File(dir.also { it.mkdirs() }, "x.part").apply { writeBytes(ByteArray(5)); setLastModified(clock - 2 * 3_600_000L) }
        val fresh = File(dir, "y.part").apply { writeBytes(ByteArray(5)); setLastModified(clock) }
        cache.trim()
        assertFalse(part.exists())
        assertTrue(fresh.exists()) // maybe still being written
    }

    @Test fun copyStopsAtTheLimitOrWhenNobodyWaits() {
        val to = File(dir.also { it.mkdirs() }, "c")
        var told = 0L
        assertTrue(NotesFiles.copyCapped(ByteArrayInputStream(ByteArray(1000)), to, 1000, null) { told = it })
        assertEquals(1000, to.length())
        assertEquals(1000, told)
        assertFalse(NotesFiles.copyCapped(ByteArrayInputStream(ByteArray(1001)), to, 1000, null) {})
        val gone = Job().apply { cancel() }
        assertFalse(NotesFiles.copyCapped(ByteArrayInputStream(ByteArray(10)), to, 1000, gone) {})
    }
}
