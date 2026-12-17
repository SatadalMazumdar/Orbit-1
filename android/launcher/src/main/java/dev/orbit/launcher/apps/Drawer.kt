// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.apps

/** How the app drawer lays out every app: a list with names beside the icons, or a grid with names under them. */
enum class DrawerMode(val id: String, val label: String) {
    List("list", "List"),
    Grid("grid", "Grid");

    val other: DrawerMode get() = if (this == List) Grid else List

    companion object {
        /** Stored value to a mode; nothing stored (or anything unknown) is the list. */
        fun of(raw: String?): DrawerMode = entries.firstOrNull { it.id == raw } ?: List
    }
}

object DrawerLayout {
    /** A grid cell never gets narrower than this (dp): a 48 dp icon, its name under it and a margin. */
    const val MIN_CELL = 76f

    /**
     * Columns of the grid for a drawer [width] dp wide: 4 on a phone, 5 on a wide phone (from 400 dp), more on a
     * tablet or a phone on its side, but never a cell under [MIN_CELL], at most 8.
     */
    fun columns(width: Float): Int = when {
        width < 400f -> 4
        width < 600f -> 5
        else -> (width / 96f).toInt().coerceIn(5, 8)
    }.coerceAtMost((width / MIN_CELL).toInt().coerceAtLeast(3))
}
