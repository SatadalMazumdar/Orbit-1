// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.home

import dev.orbit.shared.Deck
import dev.orbit.shared.DeckSnapshot

/** Whether the Orbit app can be asked at all. */
enum class OrbitLink {
    /** Not asked yet. */
    Unknown,
    Ready,
    /** Orbit isn't installed. */
    Missing,
    /** Orbit is installed but older than the deck link. */
    Old,
    /** Orbit is signed with another key than this launcher: Android won't let them talk. */
    Stranger,
    /** Orbit speaks a newer deck than this launcher reads. */
    Newer;

    /** Orbit is on this device, so it can be opened, whether or not the two can talk. */
    val installed: Boolean get() = this != Unknown && this != Missing
}

/** What a tap on the line does. */
enum class GlanceTap { None, OpenDeck, OpenOrbit, GetOrbit }

/** [live]: something is happening now (drawn in the accent). */
data class GlanceLine(val text: String, val tap: GlanceTap = GlanceTap.None, val button: String? = null, val live: Boolean = false)

/**
 * The one line under the clock: the single thing about Orbit worth a glance right now. An agent waiting for you
 * beats everything; then what stands in the way (not installed, not set up, off, out of reach); then what is playing;
 * then who is online.
 */
object Glance {
    fun line(link: OrbitLink, s: DeckSnapshot?): GlanceLine = when {
        link == OrbitLink.Missing -> GlanceLine("Orbit isn't installed.", GlanceTap.GetOrbit, "Get Orbit")
        link == OrbitLink.Old -> GlanceLine("Update Orbit to use it from here.", GlanceTap.OpenOrbit, "Open Orbit")
        link == OrbitLink.Stranger -> GlanceLine("This launcher and Orbit come from different builds, so they can't talk.")
        link == OrbitLink.Newer -> GlanceLine("Update Orbit Launcher to keep up with Orbit.")
        s == null -> GlanceLine("")
        s.state == Deck.UNPAIRED -> GlanceLine("Orbit isn't set up.", GlanceTap.OpenOrbit, "Open Orbit")
        s.state == Deck.OFF -> GlanceLine("Orbit is off.", GlanceTap.OpenOrbit, "Open Orbit")
        s.agentsWaiting > 0 -> GlanceLine(agents(s), GlanceTap.OpenDeck, live = true)
        s.state == Deck.UNREACHABLE -> GlanceLine(s.message.ifBlank { "None of your PCs is in reach." }, GlanceTap.OpenDeck)
        else -> playing(s) ?: GlanceLine(online(s), GlanceTap.OpenDeck)
    }

    private fun agents(s: DeckSnapshot): String {
        val first = s.agents.firstOrNull()
        return when {
            s.agentsWaiting > 1 -> "${s.agentsWaiting} agents need you."
            first == null -> "An agent needs you."
            first.title.isBlank() -> "${first.agent.ifBlank { "An agent" }} needs you."
            else -> "${first.agent.ifBlank { "An agent" }} asks: ${first.title}"
        }
    }

    private fun playing(s: DeckSnapshot): GlanceLine? {
        val m = s.media.firstOrNull { it.playing } ?: return null
        val what = listOf(m.title, m.artist).filter { it.isNotBlank() }.joinToString(" · ").ifBlank { m.app.ifBlank { "Something" } }
        return GlanceLine(if (m.device.isBlank()) what else "$what, on ${m.device}", GlanceTap.OpenDeck, live = true)
    }

    private fun online(s: DeckSnapshot): String {
        val names = s.devices.names
        return when {
            names.isEmpty() -> "Nothing else is online."
            names.size == 1 -> "${names[0]} is online."
            names.size == 2 -> "${names[0]} and ${names[1]} are online."
            else -> "${names[0]}, ${names[1]} and ${names.size - 2} more are online."
        }
    }
}
