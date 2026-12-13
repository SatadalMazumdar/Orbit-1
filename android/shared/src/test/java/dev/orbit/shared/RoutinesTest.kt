// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/** Routines (PROTOCOL 26 + 54): rules round-trip without loss, edits touch only their fields, labels read well. */
class RoutinesTest {
    private val pc = """{"rules":[
      {"id":"r1","name":"Away","enabled":true,"trigger":{"type":"leave_home","device":"phone1"},
       "conditions":[{"type":"nobody_home"}],
       "actions":[{"type":"camera_arm","on":true},{"type":"home_device","deviceId":"l1","set":{"on":true}},{"type":"wait","delaySec":90},
                  {"type":"notify_phone","text":"Motion at {device}","deviceId":"c1"}],
       "futureField":{"a":[1,2]}},
      {"id":"r2","name":"Later","enabled":false,"trigger":{"type":"time","at":"07:30","days":[1,2,3],"windowMin":10,"newKnob":true},
       "conditions":[{"type":"between","from":"07:00","to":"09:00"},{"type":"moon_phase","full":true}],
       "actions":[{"type":"teleport","where":"mars"}]}
    ]}"""

    private val names = Routines.Names { mapOf("l1" to "Lamp", "c1" to "Front", "s1" to "Door").get(it) }

    @Test fun roundTripsUnknownKindsAndFields() {
        val rules = Routines.parse(pc)
        assertEquals(2, rules.size)
        val back = Routines.parse(Routines.encode(rules))
        assertEquals(rules, back)
        // Switching a rule off changes that one field only.
        val off = Routines.withEnabled(rules[0], false)
        assertFalse(Routines.enabled(off))
        assertEquals(rules[0] - "enabled", off - "enabled")
        val saved = Routines.parse(Routines.encode(Routines.put(rules, "r1", off)))
        assertEquals(off, saved[0])
        assertEquals(rules[1], saved[1]) // the other rule, with kinds this phone doesn't know, is untouched
        assertTrue(saved[1].toString().contains("newKnob") && saved[1].toString().contains("moon_phase"))
    }

    @Test fun putAppendsNewAndRemoveDrops() {
        val rules = Routines.parse(pc)
        val fresh = Routines.newRule("Night", Routines.trigger(Routines.CAMERA_MOTION, "c1"), listOf(Routines.condition(Routines.AFTER_DARK)),
            listOf(Routines.notifyPhone("  Someone at the door  ", "c1")))
        val list = Routines.put(rules, Routines.id(fresh), fresh)
        assertEquals(3, list.size)
        assertEquals("", Routines.id(list[2])) // the PC gives it its id
        assertTrue(Routines.enabled(list[2]))
        assertEquals("Someone at the door", (Routines.actions(list[2])[0]["text"] as JsonPrimitive).content)
        assertEquals(listOf("r2"), Routines.remove(rules, "r1").map(Routines::id))
        assertEquals(2, Routines.remove(rules, "").size) // an unsaved rule's empty id removes nothing
    }

    @Test fun buildsTheHomeKinds() {
        assertEquals("""{"type":"sensor","device":"s1","kind":"open"}""", Routines.trigger(Routines.SENSOR, "s1", "open").toString())
        assertEquals("""{"type":"device_state"}""", Routines.trigger(Routines.DEVICE_STATE).toString())
        assertEquals("""{"type":"camera_arm","deviceId":"","on":false}""", Routines.cameraArm("", false).toString())
        assertEquals("""{"type":"home_device","deviceId":"l1","set":{"on":true}}""", Routines.homeDevice("l1", true).toString())
        assertEquals("""{"type":"wait","delaySec":3600}""", Routines.wait(99999).toString())
        assertEquals("""{"type":"notify_phone","text":"Hi"}""", Routines.notifyPhone("Hi").toString())
        assertEquals("""{"type":"coding_on"}""", Routines.condition(Routines.CODING_ON).toString())
        // Changing the trigger keeps the rule's other fields.
        val r = Routines.parse(pc)[0]
        val t = Routines.withTrigger(r, Routines.trigger(Routines.ARRIVE_HOME))
        assertEquals(r["futureField"], t["futureField"])
        assertEquals(Routines.ARRIVE_HOME, Routines.type(Routines.trigger(t)))
    }

    @Test fun labelsReadAsSentences() {
        val rules = Routines.parse(pc)
        assertEquals(
            "When I leave home, if nobody is home: Arm every camera, then turn on Lamp, then wait 1 min 30 s, " +
                "then notify phones: “Motion at {device}” (opens Front)",
            Routines.summary(rules[0], names),
        )
        assertEquals("When it is 07:30, if between (07:00–09:00) and moon phase: Teleport", Routines.summary(rules[1], names))
        assertEquals("Front sees motion", Routines.triggerLabel(Routines.trigger(Routines.CAMERA_MOTION, "c1"), names))
        assertEquals("Any camera sees motion", Routines.triggerLabel(Routines.trigger(Routines.CAMERA_MOTION), names))
        assertEquals("Door is open", Routines.triggerLabel(Routines.trigger(Routines.SENSOR, "s1", "open"), names))
        assertEquals("Any sensor changes", Routines.triggerLabel(Routines.trigger(Routines.SENSOR), names))
        assertEquals("Lamp turns off", Routines.triggerLabel(Routines.trigger(Routines.DEVICE_STATE, "l1", "off"), names))
        assertEquals("A device is switched", Routines.triggerLabel(Routines.trigger(Routines.DEVICE_STATE, "gone"), names))
        assertEquals("after dark", Routines.conditionLabel(Routines.condition(Routines.AFTER_DARK)))
        assertEquals("coding mode is on", Routines.conditionLabel(Routines.condition(Routines.CODING_ON)))
        assertEquals("Disarm Front", Routines.actionLabel(Routines.cameraArm("c1", false), names))
        assertEquals("Turn off Lamp", Routines.actionLabel(Routines.homeDevice("l1", false), names))
    }

    @Test fun badInputIsEmpty() {
        assertEquals(emptyList(), Routines.parse(null))
        assertEquals(emptyList(), Routines.parse("not json"))
        assertEquals(emptyList(), Routines.parse("""{"rules":[1,"x",{"id":"ok"}]}""").drop(1))
        assertEquals("ok", Routines.id(Routines.parse("""{"rules":[1,{"id":"ok"}]}""").single()))
        assertEquals(JsonObject(emptyMap()), Routines.trigger(JsonObject(emptyMap())))
    }
}
