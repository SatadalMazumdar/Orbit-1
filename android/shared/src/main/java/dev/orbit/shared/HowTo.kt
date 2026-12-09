// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import kotlinx.serialization.Serializable

// How to use each setting: one line on what it does and one example to try in about ten seconds. The text is the
// dashboard's file agent/web/ui/src/lib/shared/howto.json (bundled as an app asset, like tour.json); the phones read
// only its "phone" half, keyed by the phone's own settings index ids (app ui/SettingsIndex.kt, ios Core/SettingsIndex).
// Parsing is plain JVM code here; the app draws it (app ui/HowToCard.kt).

/** One how-to, filled for this phone: [how] = what the setting does, [eg] = an example to try. */
@Serializable
data class HowToText(val how: String = "", val eg: String = "")

/** A raw `phone` entry. [only] = "android" | "ios" keeps it to that phone; [ios] = the iPhone's own words. */
@Serializable
data class HowToEntry(val how: String = "", val eg: String = "", val only: String? = null, val ios: HowToText? = null)

@Serializable
private data class HowToFile(val phone: Map<String, HowToEntry> = emptyMap())

object HowTos {
    const val ANDROID = "android"
    const val IOS = "ios"
    const val MAX_HOW = 90
    const val MAX_EG = 100
    /** The only placeholders: {here} = "this phone" / "this iPhone", {mod} = the PC's shortcut key, {os} = Android / iOS. */
    val PLACEHOLDERS = setOf("{here}", "{mod}", "{os}")

    /** The raw `phone` half of howto.json; empty on a missing or bad file (no how-tos then, never a crash). */
    fun entries(json: String?): Map<String, HowToEntry> =
        if (json.isNullOrBlank()) emptyMap()
        else runCatching { OrbitJson.decodeFromString<HowToFile>(json).phone }.getOrDefault(emptyMap())

    /** [s] with the placeholders filled for [platform]. */
    fun fill(s: String, platform: String = ANDROID): String =
        s.replace("{here}", if (platform == IOS) "this iPhone" else "this phone")
            .replace("{mod}", Tour.PHONE_MOD)
            .replace("{os}", if (platform == IOS) "iOS" else "Android")

    /** The how-to of [key] on [platform], or null when there is none, it's blank, or it's for the other phone. */
    fun of(e: HowToEntry?, platform: String = ANDROID): HowToText? {
        if (e == null || (e.only != null && e.only != platform)) return null
        val how = (if (platform == IOS) e.ios?.how else null)?.takeIf { it.isNotBlank() } ?: e.how
        val eg = (if (platform == IOS) e.ios?.eg else null)?.takeIf { it.isNotBlank() } ?: e.eg
        if (how.isBlank()) return null
        return HowToText(fill(how, platform), fill(eg, platform))
    }

    /** Every how-to for [platform], filled: what the phone shows. */
    fun parse(json: String?, platform: String = ANDROID): Map<String, HowToText> =
        entries(json).mapNotNull { (k, e) -> of(e, platform)?.let { k to it } }.toMap()
}
