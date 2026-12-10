// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import android.Manifest
import dev.orbit.shared.PermPlan
import dev.orbit.shared.PermPlan.Step
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/** The Permissions page's rows and "Allow all" order on each Android version Orbit supports (minSdk 26 … 36). */
class PermCatalogTest {
    private val base = listOf("notifications", "battery", "sms", "phone", "answer", "call_log", "listener", "dnd", "location",
        "mic", "camera", "photos", "contacts", "calendar", "control")

    private fun ids(sdk: Int, telephony: Boolean = true) = permissionCatalog(sdk, telephony).map { it.id }

    @Test fun rowsPerAndroidVersion() {
        assertEquals(base, ids(26))
        assertEquals(base, ids(28))
        assertEquals(base.withAfter("location", "bg_location"), ids(29))
        assertEquals(ids(29), ids(30))
        val s31 = base.withAfter("location", "bg_location").withAfter("bg_location", "bluetooth")
        assertEquals(s31, ids(31))
        assertEquals(s31, ids(32))
        val s33 = s31.withAfter("photos", "videos")
        assertEquals(s33, ids(33))
        val s34 = s33.withAfter("listener", "full_screen")
        assertEquals(s34, ids(34))
        assertEquals(s34, ids(35))
        assertEquals(s34, ids(36))
    }

    @Test fun noPhoneServiceNoCallRows() {
        assertFalse(ids(34, telephony = false).any { it in setOf("sms", "phone", "answer", "call_log") })
        assertTrue("contacts" in ids(34, telephony = false))
    }

    @Test fun permissionsPerAndroidVersion() {
        fun perms(sdk: Int, id: String) = permissionCatalog(sdk, true).first { it.id == id }.perms
        // Android 8–12: notifications are a settings page, 13+: a prompt
        assertEquals(emptyList<String>(), perms(32, "notifications"))
        assertEquals(listOf(Manifest.permission.POST_NOTIFICATIONS), perms(33, "notifications"))
        assertEquals(listOf(Manifest.permission.READ_EXTERNAL_STORAGE), perms(32, "photos"))
        assertEquals(listOf(Manifest.permission.READ_MEDIA_IMAGES), perms(33, "photos"))
        assertTrue(permissionCatalog(26, true).first { it.id == "battery" }.dialog)
    }

    @Test fun everyRuntimePermissionIsDeclared() {
        val manifest = File("src/main/AndroidManifest.xml").readText()
        (26..36).flatMap { permissionCatalog(it, true) }.flatMap { it.perms }.distinct().forEach {
            assertTrue("$it not in the manifest", "\"$it\"" in manifest)
        }
    }

    @Test fun sensitiveRowsShowTheirDisclosure() {
        val sensitive = setOf("sms", "phone", "answer", "call_log", "contacts", "location", "bg_location")
        permissionCatalog(36, true).filter { it.id in sensitive }.forEach { row ->
            assertNotNull(row.id, row.perms.firstNotNullOfOrNull { Disclosure.of(it) })
        }
    }

    @Test fun nothingIsRequired() {
        // Pairing and the device list need none of these: no row is marked as needed, the first group only recommends.
        assertEquals(listOf("notifications", "battery"), permissionCatalog(36, true).filter { it.group == G_RECOMMENDED }.map { it.id })
    }

    /** Allow all on a fresh install where the user allows everything: the steps, in order. */
    private fun walkAllowing(sdk: Int): List<Step> {
        var items = permissionCatalog(sdk, true).map { s ->
            // Android 8–12 starts with notifications on
            PermEntry(s, granted = s.id == "notifications" && sdk < 33).plan
        }
        val steps = mutableListOf<Step>()
        val tried = mutableSetOf<String>()
        while (true) {
            val s = PermPlan.next(items, tried) ?: break
            steps += s
            val ids = when (s) { is Step.Runtime -> s.ids; is Step.Special -> listOf(s.id) }
            tried += ids
            items = items.map { if (it.id in ids) it.copy(granted = true) else it }
        }
        return steps
    }

    private fun Step.names() = when (this) { is Step.Runtime -> "runtime:" + ids.joinToString(","); is Step.Special -> "page:$id" }

    @Test fun allowAllOrderPerAndroidVersion() {
        val calls = "sms,phone,answer,call_log"
        assertEquals(
            listOf("runtime:$calls,location,mic,camera,photos,contacts,calendar", "page:battery", "page:listener", "page:dnd", "page:control"),
            walkAllowing(26).map { it.names() },
        )
        // 10+: background location alone, after foreground location
        assertEquals(
            listOf("runtime:$calls,location,mic,camera,photos,contacts,calendar", "runtime:bg_location", "page:battery", "page:listener", "page:dnd", "page:control"),
            walkAllowing(29).map { it.names() },
        )
        assertEquals(
            listOf("runtime:$calls,location,bluetooth,mic,camera,photos,contacts,calendar", "runtime:bg_location", "page:battery", "page:listener", "page:dnd", "page:control"),
            walkAllowing(31).map { it.names() },
        )
        assertEquals(
            listOf("runtime:notifications,$calls,location,bluetooth,mic,camera,photos,videos,contacts,calendar", "runtime:bg_location",
                "page:battery", "page:listener", "page:dnd", "page:control"),
            walkAllowing(33).map { it.names() },
        )
        val s34 = listOf("runtime:notifications,$calls,location,bluetooth,mic,camera,photos,videos,contacts,calendar", "runtime:bg_location",
            "page:battery", "page:listener", "page:full_screen", "page:dnd", "page:control")
        assertEquals(s34, walkAllowing(34).map { it.names() })
        assertEquals(s34, walkAllowing(36).map { it.names() })
    }

    @Test fun allowAllNeverAsksTwiceAfterADenial() {
        for (sdk in listOf(26, 29, 31, 33, 34, 36)) {
            val items = permissionCatalog(sdk, true).map { PermEntry(it, granted = false).plan }
            val tried = mutableSetOf<String>()
            val asked = mutableListOf<String>()
            while (true) {
                // every answer "Don't allow" / back from the page without turning it on
                val s = PermPlan.next(items, tried) ?: break
                val ids = when (s) { is Step.Runtime -> s.ids; is Step.Special -> listOf(s.id) }
                asked += ids
                tried += ids
            }
            assertEquals("Android $sdk", asked.distinct(), asked)
            // background location is never asked while location is refused
            assertFalse("Android $sdk", "bg_location" in asked)
            assertEquals("Android $sdk", items.map { it.id }.filter { it != "bg_location" }.toSet(), asked.toSet())
        }
    }

    @Test fun privacyLineIsTheAgreedWording() {
        assertTrue(PRIVACY_LINE.startsWith("Your data stays on your own devices: on your home Wi-Fi"))
        assertTrue(PRIVACY_LINE.endsWith("Nothing is sent to us or shared with anyone else."))
        assertTrue(PRIVACY_EXCEPTIONS.startsWith("The exceptions:"))
        assertFalse(LEAVES.any { (_, title, _) -> title.isBlank() })
    }

    private fun List<String>.withAfter(after: String, id: String) = toMutableList().also { it.add(it.indexOf(after) + 1, id) }
}
