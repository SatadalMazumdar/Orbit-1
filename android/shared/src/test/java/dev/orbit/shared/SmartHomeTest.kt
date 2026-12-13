// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** Home on phones (PROTOCOL 54): the trimmed state, grouping and lines, paths, the offer, the alert link, the event. */
class SmartHomeTest {
    private val state = """{"on":true,"running":true,"pc":"Desk PC","future":{"x":1},
        "devices":[
          {"id":"l1","name":"Lamp","kind":"light","hasKey":true,"state":{"id":"l1","online":true,"on":true,"brightness":40,"temp":20,"via":"local","at":"2026-12-13T10:00:00Z"}},
          {"id":"p1","name":"Kettle","kind":"plug","state":{"id":"p1","online":true,"on":false,"power":0.0}},
          {"id":"s1","name":"Door","kind":"sensor","armed":true,"state":{"id":"s1","online":true,"sensor":"open","battery":80}},
          {"id":"x1","name":"Hidden","kind":"plug","hidden":true},
          {"id":"w1","name":"Robot","kind":"vacuum","state":{"id":"w1","online":false,"error":"device unreachable"}}],
        "cameras":[{"id":"c1","name":"Front","armed":true,"ptz":true,"snapshot":false,"record":"main",
          "live":{"codec":"avc1.640033","width":640,"height":360},"main":{"codec":"hvc1.1.2.H150.90","width":2560,"height":1440},
          "motion":{"watching":true,"motion":true,"last":"2026-12-13T10:01:00Z"}}],
        "scenes":[{"id":"sc1","name":"Night","steps":[{"device":"l1","set":{"on":false}}]}],
        "clips":3}"""

    @Test fun parsesTheTrimmedState() {
        val v = OrbitJson.decodeFromString<HomeView>(state)
        assertTrue(v.on && v.running)
        assertEquals("Desk PC", v.pc)
        assertEquals(5, v.devices.size)
        assertEquals(40, v.devices[0].state?.brightness)
        assertEquals(20, v.devices[0].state?.temp)
        val cam = v.cameras.single()
        assertTrue(cam.ptz && cam.armed && cam.motion.motion)
        assertTrue(SmartHome.isH264(cam.live?.codec))
        assertFalse(SmartHome.isH264(cam.main?.codec))
        assertEquals("Night", v.scenes.single().name)
        assertEquals(3, v.clips)
        // A view without lists (Home just switched on) parses to empty ones.
        val empty = OrbitJson.decodeFromString<HomeView>("""{"on":true,"error":"not running"}""")
        assertTrue(empty.devices.isEmpty() && empty.cameras.isEmpty())
        assertEquals("not running", empty.error)
    }

    @Test fun groupsByKindAndWritesLines() {
        val v = OrbitJson.decodeFromString<HomeView>(state)
        val groups = SmartHome.groups(v.devices)
        assertEquals(listOf("Lights", "Plugs", "Sensors", "Other"), groups.map { it.first })
        assertEquals(listOf("Kettle"), groups[1].second.map { it.name }) // the hidden plug is left out
        assertEquals("Robot", groups[3].second.single().name) // an unknown kind goes under Other
        assertEquals("On · 40%", SmartHome.line(v.devices[0]))
        assertEquals("Off · 0 W", SmartHome.line(v.devices[1]))
        assertEquals("Open · armed · battery 80%", SmartHome.line(v.devices[2]))
        assertEquals("device unreachable", SmartHome.line(v.devices[4]))
        assertEquals("No state yet", SmartHome.line(v.devices[3]))
        assertFalse(SmartHome.switchable(v.devices[2]))
        assertEquals("Motion now", SmartHome.motionLine(v.cameras[0]))
        assertEquals("Not armed", SmartHome.motionLine(v.cameras[0].copy(armed = false, motion = HomeMotion(watching = true))))
    }

    @Test fun commandsSendOnlyWhatIsSet() {
        assertEquals("""{"on":true,"toggle":false}""", encodeJson(HomeCommand(on = true)))
        assertEquals("""{"toggle":false,"brightness":55}""", encodeJson(HomeCommand(brightness = 55)))
        assertEquals("""{"stop":true}""", encodeJson(HomePtz(stop = true)))
        assertEquals("""{"pan":-0.5}""", encodeJson(HomePtz(pan = -0.5)))
    }

    @Test fun pathsEscapeIds() {
        assertEquals("/api/home/devices/a%20b/control", SmartHome.controlPath("a b"))
        assertEquals("/api/home/cameras/c1/live", SmartHome.livePath("c1"))
        val clip = OrbitJson.decodeFromString<HomeClips>(
            """{"clips":[{"id":"c1a2/20261213-101500","camera":"c1a2","name":"20261213-101500","start":"2026-12-13T10:15:00Z",
               "seconds":42.5,"bytes":3250000,"codec":"hvc1.1.2.H150.90","live":true}]}""").clips.single()
        assertEquals("/api/home/clips/c1a2/20261213-101500", SmartHome.clipPath(clip))
        assertEquals("/api/home/clips/c9/n1", SmartHome.clipPath(HomeClip(id = "c9/n1")))
        assertNull(SmartHome.clipPath(HomeClip(id = "bad")))
        assertEquals("10:15 · 42 s · ${Format.bytes(3250000)} · recording", SmartHome.clipLine(clip, "10:15"))
        assertEquals("3 min 05 s", SmartHome.duration(185))
        assertEquals("1 h 02 min", SmartHome.duration(3720))
    }

    @Test fun offeredWhileThePcListsHomeOn() {
        assertFalse(SmartHome.offered(null)) // no live config heard yet
        assertFalse(SmartHome.offered(setOf("home", "screen")))
        assertTrue(SmartHome.offered(setOf("screen")))
        val cfg = LiveConfig.fromJson(OrbitJson.parseToJsonElement("""{"labs":{},"modules":{},"offFeatures":["home","notes"]}""") as kotlinx.serialization.json.JsonObject)
        assertEquals(setOf("home", "notes"), cfg?.offFeatures)
        val old = LiveConfig.fromJson(OrbitJson.parseToJsonElement("""{"labs":{}}""") as kotlinx.serialization.json.JsonObject)
        assertNull(old?.offFeatures)
    }

    @Test fun homeEventAndAlertCamera() {
        assertEquals(LiveMsg.Home, LiveMsg.parse(SseEvent("home", """{"changed":true}""")))
        val b = OrbitJson.decodeFromString<AlertBody>("""{"title":"Home","text":"Motion at Front","deviceId":"pc1","camera":"c1"}""")
        assertEquals("c1", b.camera)
        assertNull(OrbitJson.decodeFromString<AlertBody>("""{"title":"x"}""").camera)
        assertFalse(encodeJson(AlertBody("x")).contains("camera"))
    }
}
