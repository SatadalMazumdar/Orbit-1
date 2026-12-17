// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.apps

import java.text.Normalizer

/**
 * App search and order, without Android: what the app list shows for what was typed. A better kind of match always
 * wins (the name starts with it > a word in it starts with it > the words' first letters spell it > it is inside
 * the name > its letters appear in order); among equal matches the app more likely to be opened now comes first (the
 * suggestions' score, [Suggest.scores]), then the alphabet.
 */
object AppSearch {
    const val PREFIX = 5
    const val WORD = 4
    const val INITIALS = 3
    const val INSIDE = 2
    const val SCATTERED = 1
    const val NONE = 0

    /** Lower case, accents off, anything but letters and digits is a space. */
    fun normalize(s: String): String =
        Normalizer.normalize(s, Normalizer.Form.NFD).replace(Regex("\\p{M}+"), "").lowercase()
            .replace(Regex("[^\\p{L}\\p{N}]+"), " ").trim()

    /** How well normalized [name] answers normalized [query] ([PREFIX] … [NONE]). */
    fun tier(name: String, query: String): Int {
        if (query.isEmpty()) return PREFIX
        val q = query.replace(" ", "")
        if (name.startsWith(query) || name.replace(" ", "").startsWith(q)) return PREFIX
        val words = name.split(' ')
        if (words.any { it.startsWith(query) } || name.contains(" $query")) return WORD
        if (q.length >= 2 && words.size >= 2 && words.joinToString("") { it.take(1) }.startsWith(q)) return INITIALS
        if (name.contains(query) || name.replace(" ", "").contains(q)) return INSIDE
        return if (q.length >= 2 && subsequence(name, q)) SCATTERED else NONE
    }

    private fun subsequence(name: String, q: String): Boolean {
        var i = 0
        for (ch in name) if (i < q.length && ch == q[i]) i++
        return i == q.length
    }

    /**
     * [apps] (anything with a [label]) that answer [query], best first. An empty query keeps everything, in the
     * alphabet's order: that is the list itself, and it must not jump around as apps are used.
     */
    fun <T> rank(query: String, apps: List<T>, label: (T) -> String, score: (T) -> Double = { 0.0 }): List<T> {
        val q = normalize(query)
        if (q.isEmpty()) return apps.sortedWith(compareBy({ normalize(label(it)) }, { label(it) }))
        return apps.map { it to tier(normalize(label(it)), q) }.filter { it.second > NONE }
            .sortedWith(compareByDescending<Pair<T, Int>> { it.second }.thenByDescending { score(it.first) }
                .thenBy { normalize(label(it.first)) })
            .map { it.first }
    }

    /** The letter an app is filed under in the list: A–Z, or # for everything else. */
    fun letter(label: String): Char = normalize(label).firstOrNull()?.uppercaseChar()?.takeIf { it in 'A'..'Z' } ?: '#'

    /** For the letter scrubber: each letter present in [labels] (already in list order) with the index it starts at. */
    fun sections(labels: List<String>): List<Pair<Char, Int>> {
        val out = mutableListOf<Pair<Char, Int>>()
        labels.forEachIndexed { i, l -> val c = letter(l); if (out.none { it.first == c }) out += c to i }
        return out.sortedBy { if (it.first == '#') '￿' else it.first }
    }
}
