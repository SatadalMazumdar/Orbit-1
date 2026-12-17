// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.home

/** The hand the phone is held in. What is pressed most sits on that side, in the lower half of the screen. */
enum class Hand(val id: String, val label: String) {
    Right("right", "Right hand"),
    Left("left", "Left hand");

    companion object {
        /** Stored value to a hand; nothing stored (or anything unknown) is the right hand. */
        fun of(raw: String?): Hand = entries.firstOrNull { it.id == raw } ?: Right
    }
}

/** What stands in the home page's bottom row. */
enum class DockItem { Orbit, Apps, Search }

/**
 * Where things go for one [Hand], without Android: pure, so it is tested. The thumb rests at the bottom corner on its
 * own side, so the round buttons go in that corner, the wide search bar reaches across from there, and the long lists'
 * side controls (the letter strip, the drawer's buttons) go on that side too.
 */
object ThumbLayout {
    /**
     * The bottom row from left to right. Orbit is in the thumb's corner, All apps beside it, the search bar beside
     * that and stretching away: Orbit · Apps · Search for the left hand, mirrored for the right. Without Orbit
     * installed ([orbit] false) its button isn't there.
     */
    fun dock(hand: Hand, orbit: Boolean = true): List<DockItem> {
        val fromThumb = listOfNotNull(DockItem.Orbit.takeIf { orbit }, DockItem.Apps, DockItem.Search)
        return if (hand == Hand.Left) fromThumb else fromThumb.reversed()
    }

    /** The letter strip, the drawer's buttons and the glance page's tiles lean to the thumb's side: true = the left edge. */
    fun onLeft(hand: Hand): Boolean = hand == Hand.Left
}
