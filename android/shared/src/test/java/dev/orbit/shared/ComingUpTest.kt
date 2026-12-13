// SPDX-License-Identifier: GPL-3.0-or-later

package dev.orbit.shared

import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.time.Instant

class ComingUpTest {
    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun nearestSkipsTimersOfOtherDevicesAndPastTimes() {
        val now = Instant.parse("2026-11-05T17:30:00Z")
        val d = json.decodeFromString<Device>(
            """{"id":"pc1","name":"Desk","kind":"pc","online":true,"upcoming":[
              {"rule":"r:1","name":"Old","what":"Old","at":"2026-11-05T17:29:00Z"},
              {"rule":"r:2","name":"Goodnight","what":"Shut down Laptop","at":"2026-11-05T17:31:00Z","pending":"lap"},
              {"rule":"r:3","name":"Bedtime","what":"Sleep Desk","at":"2026-11-05T17:34:12Z","idle":true},
              {"rule":"r:4","name":"Later","what":"Later","at":"2026-11-05T18:10:00Z"}]}""",
        )
        val u = ComingUp.nearest(d, now)
        assertEquals("r:3", u?.rule)
        assertEquals("Sleep Desk in 4:12", ComingUp.text(u, now))
        assertEquals("Sleep Desk in 4:11", ComingUp.text(u, now.plusSeconds(1)))
        assertEquals("", ComingUp.text(u, Instant.parse("2026-11-05T17:35:00Z")))
        assertNull(ComingUp.nearest(d.copy(online = false), now))
        assertNull(ComingUp.nearest(json.decodeFromString<Device>("""{"id":"pc2","name":"Old PC","online":true}"""), now))
    }
}
