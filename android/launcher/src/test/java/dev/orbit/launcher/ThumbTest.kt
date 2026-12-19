// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher

import dev.orbit.launcher.apps.DrawerLayout
import dev.orbit.launcher.apps.DrawerMode
import dev.orbit.launcher.home.DockItem
import dev.orbit.launcher.home.Hand
import dev.orbit.launcher.home.ThumbLayout
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/** Handedness and the drawer's layout. */
class ThumbTest {
    @Test fun nothingStoredIsTheRightHand() {
        assertEquals(Hand.Right, Hand.of(null))
        assertEquals(Hand.Right, Hand.of("sideways"))
        assertEquals(Hand.Left, Hand.of("left"))
        Hand.entries.forEach { assertEquals(it, Hand.of(it.id)) }
    }

    @Test fun theDockMirrorsWithOrbitInTheThumbsCorner() {
        assertEquals(listOf(DockItem.Orbit, DockItem.Apps, DockItem.Search), ThumbLayout.dock(Hand.Left))
        assertEquals(listOf(DockItem.Search, DockItem.Apps, DockItem.Orbit), ThumbLayout.dock(Hand.Right))
        // the two are mirror images, and All apps is always next to Orbit
        assertEquals(ThumbLayout.dock(Hand.Left), ThumbLayout.dock(Hand.Right).reversed())
        Hand.entries.forEach { h ->
            val d = ThumbLayout.dock(h)
            assertEquals(1, kotlin.math.abs(d.indexOf(DockItem.Apps) - d.indexOf(DockItem.Orbit)))
        }
    }

    @Test fun withoutOrbitAllAppsTakesTheCorner() {
        assertEquals(listOf(DockItem.Apps, DockItem.Search), ThumbLayout.dock(Hand.Left, orbit = false))
        assertEquals(listOf(DockItem.Search, DockItem.Apps), ThumbLayout.dock(Hand.Right, orbit = false))
    }

    @Test fun sideControlsFollowTheHand() {
        assertTrue(ThumbLayout.onLeft(Hand.Left))
        assertFalse(ThumbLayout.onLeft(Hand.Right))
    }

    @Test fun drawerModeDefaultsToTheList() {
        assertEquals(DrawerMode.List, DrawerMode.of(null))
        assertEquals(DrawerMode.List, DrawerMode.of("tiles"))
        assertEquals(DrawerMode.Grid, DrawerMode.of("grid"))
        assertEquals(DrawerMode.Grid, DrawerMode.List.other)
        assertEquals(DrawerMode.List, DrawerMode.Grid.other)
    }

    @Test fun gridHasFourOrFiveColumnsOnAPhone() {
        assertEquals(4, DrawerLayout.columns(360f))
        assertEquals(4, DrawerLayout.columns(393f))
        assertEquals(5, DrawerLayout.columns(412f))
        assertEquals(5, DrawerLayout.columns(480f))
        // a tablet or a phone on its side gets more, never a cell under the minimum, at most eight
        assertEquals(6, DrawerLayout.columns(600f))
        assertEquals(8, DrawerLayout.columns(1280f))
        // a split screen: as many as still fit
        assertEquals(3, DrawerLayout.columns(260f))
        listOf(240f, 300f, 360f, 412f, 600f, 800f, 1200f).forEach { w -> assertTrue(w / DrawerLayout.columns(w) >= DrawerLayout.MIN_CELL || DrawerLayout.columns(w) == 3, "$w") }
    }
}
