// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import java.net.ServerSocket
import kotlin.concurrent.thread
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue

// "Turn Orbit off" (OrbitOff): every request passes one gate in OrbitApi; while off nothing reaches a PC except the one
// goodbye report under Bypass, received messages are dropped, nothing starts, and the switch persists.
class OrbitOffTest {
    private val server = ServerSocket(0, 50, java.net.InetAddress.getLoopbackAddress())
    private val paths = mutableListOf<String>()
    private val bodies = mutableListOf<String>()

    init {
        thread(isDaemon = true) {
            while (!server.isClosed) {
                val s = runCatching { server.accept() }.getOrNull() ?: break
                s.use { sock ->
                    val input = sock.getInputStream().bufferedReader()
                    val (_, path) = input.readLine().split(' ')
                    val headers = generateSequence { input.readLine()?.takeIf { it.isNotEmpty() } }
                        .associate { it.substringBefore(':').lowercase() to it.substringAfter(':').trim() }
                    val len = headers["content-length"]?.toInt() ?: 0
                    val body = CharArray(len).also { var n = 0; while (n < len) n += input.read(it, n, len - n) }.concatToString()
                    synchronized(paths) { paths += path; bodies += body }
                    val bytes = "{}".encodeToByteArray()
                    sock.getOutputStream().apply {
                        write("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: ${bytes.size}\r\nConnection: close\r\n\r\n".encodeToByteArray())
                        write(bytes); flush()
                    }
                }
            }
        }
    }

    @AfterTest fun close() {
        OrbitOff.off = false
        server.close()
    }

    private var opened = 0
    private fun api() = OrbitApi(
        "127.0.0.1", server.localPort, "tok_123", 2000, { it.isLoopbackAddress },
        Link(open = { url -> opened++; url.openConnection() }),
    )
    private fun msg() = Msg("m1", Msgs.CLIPBOARD, "android-1", body = JsonObject(emptyMap()))
    private fun seen() = synchronized(paths) { paths.toList() }

    // Every sender goes through OrbitApi: while off a request is refused before a connection is even opened.
    @Test fun offRefusesEveryRequestBeforeConnecting() = runBlocking {
        OrbitOff.off = true
        val r = api().msg(msg())
        assertIs<ApiResult.Err>(r)
        assertEquals(OrbitOff.MESSAGE, r.message)
        assertIs<ApiResult.Err>(api().report(Report(id = "android-1", name = "Pixel")))
        assertIs<ApiResult.Err>(api().inbox(presence = null))
        assertIs<ApiResult.Err>(api().devices())
        assertIs<ApiResult.Err>(api().ping())
        assertEquals(0, opened)
        assertEquals(emptyList(), seen())
    }

    // Turning on brings it back: the same call goes out again.
    @Test fun onSendsAgain() = runBlocking {
        OrbitOff.off = true
        assertIs<ApiResult.Err>(api().msg(msg()))
        OrbitOff.off = false
        assertIs<ApiResult.Ok<Unit>>(api().msg(msg()))
        assertEquals(listOf("/api/msg"), seen())
    }

    // The one exception: the goodbye report, sent under Bypass while the gate is already closed.
    @Test fun bypassLetsOnlyTheGoodbyeOut() = runBlocking {
        OrbitOff.off = true
        val bye = OrbitOff.goodbye("android-1", "Pixel", "phone", "5.0.0", time = "2026-12-09T10:00:00Z")
        val r = withContext(OrbitOff.Bypass) { api().report(bye) }
        assertIs<ApiResult.Ok<Unit>>(r)
        assertIs<ApiResult.Err>(api().msg(msg())) // outside Bypass: still refused
        assertEquals(listOf("/api/report"), seen())
        val sent = OrbitJson.parseToJsonElement(synchronized(paths) { bodies.single() }).jsonObject
        assertEquals("true", sent["off"].toString())
        assertEquals("\"android-1\"", sent["id"].toString())
        // Nothing about the phone: no battery, location, media, accessories, Do Not Disturb.
        listOf("battery", "location", "media", "dnd", "dndSettable", "telephony", "btName").forEach { assertNull(sent[it], it) }
        assertEquals(emptyList(), OrbitJson.decodeFromJsonElement(Report.serializer(), sent).accessories)
    }

    // An ordinary report never carries `off` (an older PC ignores it either way).
    @Test fun ordinaryReportHasNoOff() {
        val json = OrbitJson.parseToJsonElement(encodeJson(Report(id = "a", name = "b"))).jsonObject
        assertFalse("off" in json)
    }

    @Test fun receivedMessagesAreDroppedWhileOff() {
        val msgs = listOf(msg(), msg().copy(id = "m2", type = Msgs.RING))
        assertEquals(msgs, OrbitOff.received(msgs))
        OrbitOff.off = true
        assertEquals(emptyList(), OrbitOff.received(msgs))
    }

    // Boot, widgets and the app all start the service through mayStart: never while off.
    @Test fun nothingStartsTheServiceWhileOff() {
        assertTrue(OrbitOff.mayStart(runInBackground = true))
        assertFalse(OrbitOff.mayStart(runInBackground = false))
        OrbitOff.off = true
        assertFalse(OrbitOff.mayStart(runInBackground = true))
    }

    // Stored first, then the gate: a restart (a new Switch on the same store) comes back in the same state, and stays
    // off until turned on (no timer).
    @Test fun offPersistsOverARestartUntilTurnedOn() {
        var disk = false
        val store = object : OrbitOff.Switch.Store {
            override fun read() = disk
            override fun write(off: Boolean) { disk = off }
        }
        assertFalse(OrbitOff.Switch(store).load())
        assertTrue(OrbitOff.Switch(store).set(true))
        assertTrue(disk)
        assertTrue(OrbitOff.off)
        assertFalse(OrbitOff.Switch(store).set(true)) // already off: the PCs are told once
        OrbitOff.off = false // the process ends; the next one reads the store first
        assertTrue(OrbitOff.Switch(store).load())
        assertTrue(OrbitOff.off)
        assertTrue(OrbitOff.Switch(store).set(false))
        assertFalse(disk)
        assertFalse(OrbitOff.off)
    }

    @Test fun wakeOnLanSendsNothingWhileOff() = runBlocking {
        OrbitOff.off = true
        assertEquals(emptyList(), Wol.send("aa:bb:cc:dd:ee:ff", "127.0.0.1"))
    }
}
