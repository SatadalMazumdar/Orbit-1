// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher

import dev.orbit.shared.Deck
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/**
 * What Orbit Launcher may ask Android for is written down here, and the manifest must say exactly that. A new
 * permission fails this test until it is added below, with its reason in the manifest.
 */
class LauncherManifestTest {
    private val manifest = File("src/main/AndroidManifest.xml").readText()
    /** The manifest without its comments (they name what is deliberately absent). */
    private val xml = manifest.replace(Regex("<!--.*?-->", RegexOption.DOT_MATCHES_ALL), "")
    private val asked = Regex("""<uses-permission(?:-sdk-\d+)?\s+android:name="([^"]+)"""").findAll(xml).map { it.groupValues[1] }.toList()

    @Test fun exactlyThesePermissions() {
        assertEquals(
            listOf(
                Deck.PERMISSION,                               // the deck link with the Orbit app (signature level)
                "android.permission.EXPAND_STATUS_BAR",        // pull down for the notification shade
                "android.permission.REQUEST_DELETE_PACKAGES",  // Android's own uninstall question, from an app's menu
            ),
            asked,
        )
    }

    @Test fun itCannotGoOnlineOrSeeEveryPackage() {
        listOf("INTERNET", "ACCESS_NETWORK_STATE", "QUERY_ALL_PACKAGES", "PACKAGE_USAGE_STATS", "READ_EXTERNAL_STORAGE", "BIND_NOTIFICATION_LISTENER_SERVICE")
            .forEach { assertFalse(xml.contains(it), "$it is in the launcher's manifest") }
        assertFalse(xml.contains("usesCleartextTraffic"))
    }

    @Test fun itListsOnlyWhatALauncherLists() {
        val queries = Regex("<queries>(.*?)</queries>", RegexOption.DOT_MATCHES_ALL).find(xml)!!.groupValues[1].replace(Regex("\\s+"), " ").trim()
        assertEquals(
            """<intent> <action android:name="android.intent.action.MAIN" /> <category android:name="android.intent.category.LAUNCHER" /> </intent> <package android:name="${Deck.ORBIT_PACKAGE}" />""",
            queries,
        )
    }

    @Test fun theDeckPermissionIsSignatureLevel() {
        val p = Regex("""<permission\b[^>]*>""").findAll(xml).map { it.value }.toList()
        assertEquals(1, p.size)
        assertTrue(p[0].contains("""android:name="${Deck.PERMISSION}""""))
        assertTrue(p[0].contains("""android:protectionLevel="signature""""))
    }

    @Test fun itIsAHomeAppAndNothingElse() {
        val activity = Regex("""<activity\b[^>]*>""").findAll(xml).map { it.value }.toList()
        assertEquals(1, activity.size)
        assertTrue(activity[0].contains("""android:launchMode="singleTask""""))
        assertTrue(activity[0].contains("""android:stateNotNeeded="true""""))
        listOf("android.intent.category.HOME", "android.intent.category.DEFAULT", "android.intent.action.MAIN").forEach { assertTrue(xml.contains("\"$it\""), it) }
        // no background parts at all: nothing of the launcher runs while it is not on screen
        listOf("<service", "<receiver", "<provider").forEach { assertFalse(xml.contains(it), "$it in the launcher's manifest") }
        assertTrue(xml.contains("""android:allowBackup="false""""))
        assertEquals("dev.orbit.launcher", Regex("""applicationId = "([^"]+)"""").find(File("build.gradle.kts").readText())!!.groupValues[1])
    }
}
