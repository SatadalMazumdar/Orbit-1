// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import dev.orbit.app.data.OrbitState
import dev.orbit.shared.CodingMode
import dev.orbit.shared.Device
import dev.orbit.shared.NetInfo
import org.junit.Assert.assertEquals
import org.junit.Test

/** PROTOCOL 53: a PC card's meta line ends with its Coding mode while on. */
class CodingMetaTest {
    private val pc = Device("a1", "Desk PC", "pc", source = "agent", agent = true, online = true, network = NetInfo(type = "ethernet", latencyMs = 12))

    @Test fun cardSaysCodingMode() {
        assertEquals("Ethernet · 12 ms", meta(pc, OrbitState(devices = listOf(pc))))
        val on = pc.copy(codingMode = CodingMode(on = true, source = "auto", watts = 96.0))
        assertEquals("Ethernet · 12 ms · Coding mode · auto · 96 W", meta(on, OrbitState(devices = listOf(on))))
        val off = pc.copy(codingMode = CodingMode(on = false, schedule = "auto"))
        assertEquals("Ethernet · 12 ms", meta(off, OrbitState(devices = listOf(off))))
    }
}
