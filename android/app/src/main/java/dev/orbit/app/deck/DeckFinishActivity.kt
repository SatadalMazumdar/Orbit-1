// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.deck

import android.app.Activity
import android.content.Intent
import android.os.Bundle
import dev.orbit.app.quick.QuickActivity
import dev.orbit.app.ui.MainActivity
import dev.orbit.shared.Deck
import dev.orbit.shared.OrbitOff
import kotlinx.coroutines.runBlocking

/**
 * Where Orbit Launcher hands over what only Orbit may finish (PROTOCOL 56): a shortcut that needs the app lock or a
 * window (the clipboard, a PC's screen) goes to [QuickActivity], which authenticates, asks for the hold and offers
 * Undo exactly as it does for Orbit's own widgets and tiles; an agent's question opens in Orbit's inbox; anything
 * else just opens Orbit. It has no window of its own. Exported for the launcher only: starting it takes the signature
 * permission [Deck.PERMISSION], and all it accepts is a handle from the last snapshot, never an action or a device.
 */
class DeckFinishActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val handle = intent.getStringExtra(Deck.EXTRA_ID)?.takeIf(Deck::isHandle)
        // While Orbit is off the app itself says so (its own screen has the switch).
        val (quick, agent) = if (handle == null || OrbitOff.off) null to null else runBlocking { DeckHost.finish(applicationContext, handle) }
        val next = when {
            // A saved command opens on its sheet: its run, what it printed, Stop.
            quick != null && quick.startsWith(dev.orbit.shared.Quick.CMD) ->
                Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
                    .putExtra(MainActivity.EXTRA_COMMAND, quick)
            quick != null -> QuickActivity.intent(this, quick)
            else -> Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
                .apply { if (agent != null) putExtra(MainActivity.EXTRA_AGENT, agent) }
        }
        startActivity(next)
        finish()
    }
}
