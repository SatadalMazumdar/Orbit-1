// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.settings

import dev.orbit.launcher.apps.AppUse

/** The deck's sections; [id] is what is stored. */
enum class DeckSection(val id: String, val label: String) {
    Agents("agents", "Agents"),
    Shortcuts("shortcuts", "Shortcuts"),
    Playing("playing", "Now playing"),
    Home("home", "Home"),
}

data class SectionSetting(val section: DeckSection, val on: Boolean = true)

enum class ClockStyle(val id: String, val label: String) {
    System("system", "Like the phone"),
    H12("12", "12-hour"),
    H24("24", "24-hour");

    /** Whether the clock shows 24 hours, [system] being what the phone is set to. */
    fun is24(system: Boolean): Boolean = when (this) {
        System -> system
        H12 -> false
        H24 -> true
    }
}

/** Everything Orbit Launcher remembers. It lives in this app's own storage on this device and goes nowhere else. */
data class LauncherPrefs(
    /** "Use this device as a deck": the deck is the first page, full screen, and stays awake on a charger. */
    val deckMode: Boolean = false,
    val sections: List<SectionSetting> = PrefsCodec.DEFAULT_SECTIONS,
    /** App keys ([dev.orbit.launcher.apps.AppEntry.key]) pinned to the home page, in order. */
    val favourites: List<String> = emptyList(),
    val clock: ClockStyle = ClockStyle.System,
    /** The "Set as home app" line was dismissed. */
    val homeHintDismissed: Boolean = false,
    val usage: Map<String, AppUse> = emptyMap(),
    /** Read from storage (false = these are still the defaults of a cold start). */
    val loaded: Boolean = false,
) {
    val shownSections: List<DeckSection> get() = sections.filter { it.on }.map { it.section }
}

/**
 * Stored values to settings and back, without Android. Whatever is stored may be old, cut off or edited by hand: an
 * unknown word is dropped, something missing gets its default, and nothing here can throw.
 */
object PrefsCodec {
    const val MAX_FAVOURITES = 5
    const val MAX_USAGE = 400
    val DEFAULT_SECTIONS = DeckSection.entries.map { SectionSetting(it) }

    /** "agents,-shortcuts,playing": the order, a minus marks a hidden one. A section not named comes after, shown. */
    fun sections(raw: String?): List<SectionSetting> {
        val named = raw.orEmpty().split(',').mapNotNull { part ->
            val word = part.trim()
            DeckSection.entries.firstOrNull { it.id == word.removePrefix("-") }?.let { SectionSetting(it, !word.startsWith("-")) }
        }.distinctBy { it.section }
        return named + DEFAULT_SECTIONS.filter { d -> named.none { it.section == d.section } }
    }

    fun sections(list: List<SectionSetting>): String = list.joinToString(",") { (if (it.on) "" else "-") + it.section.id }

    /** One app key per line; no blanks, no repeats, at most [MAX_FAVOURITES]. */
    fun favourites(raw: String?): List<String> =
        raw.orEmpty().lineSequence().map { it.trim() }.filter { it.isNotEmpty() && it.length <= 400 }.distinct().take(MAX_FAVOURITES).toList()

    fun favourites(list: List<String>): String = list.joinToString("\n")

    fun clock(raw: String?): ClockStyle = ClockStyle.entries.firstOrNull { it.id == raw } ?: ClockStyle.System

    /** "count day key" per line (the key last: it may hold spaces). */
    fun usage(raw: String?): Map<String, AppUse> = raw.orEmpty().lineSequence().mapNotNull { line ->
        val parts = line.split(' ', limit = 3)
        val count = parts.getOrNull(0)?.toIntOrNull()?.takeIf { it > 0 } ?: return@mapNotNull null
        val day = parts.getOrNull(1)?.toLongOrNull()?.takeIf { it >= 0 } ?: return@mapNotNull null
        val key = parts.getOrNull(2)?.takeIf { it.isNotBlank() } ?: return@mapNotNull null
        key to AppUse(count, day)
    }.take(MAX_USAGE).toMap()

    /** The most lately used [MAX_USAGE] apps are kept. */
    fun usage(map: Map<String, AppUse>): String =
        map.entries.sortedByDescending { it.value.lastDay }.take(MAX_USAGE).joinToString("\n") { "${it.value.count} ${it.value.lastDay} ${it.key}" }

    /** [list] with the item at [index] moved one place up ([delta] -1) or down (+1); unchanged at an end. */
    fun <T> move(list: List<T>, index: Int, delta: Int): List<T> {
        val to = index + delta
        if (index !in list.indices || to !in list.indices) return list
        return list.toMutableList().apply { add(to, removeAt(index)) }
    }

    /** Pins [key] (at the end) or unpins it. Null when it can't be pinned because the row is full. */
    fun toggleFavourite(list: List<String>, key: String): List<String>? = when {
        key in list -> list - key
        list.size >= MAX_FAVOURITES -> null
        else -> list + key
    }

    /** Favourites whose app is still installed ([installed] keys), in their order. */
    fun present(favourites: List<String>, installed: Set<String>): List<String> = favourites.filter { it in installed }
}
