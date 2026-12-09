// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.msg

import android.content.Context
import dev.orbit.app.data.OrbitRepository
import dev.orbit.shared.Acks
import dev.orbit.shared.Msg
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * PROTOCOL 50 on this phone: after it really rang, or really set its clipboard, for a `ring` / `clipboard` from a paired
 * PC (MessageHandler), that PC hears so. The rules are in :shared [Acks]: once per message, straight to the PC that
 * sent it (its own address and this phone's token for it, never the home agent or "*"), and not after 30 s.
 */
object AckSender {
    private const val TIMEOUT = 4000
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val once = Acks.Once()

    /** [m] was acted on at [atMs]; [fromPairedPc]: its `from` is a PC paired with this phone. */
    fun send(context: Context, m: Msg, fromPairedPc: Boolean, atMs: Long = System.currentTimeMillis()) {
        val app = context.applicationContext
        scope.launch {
            runCatching {
                val repo = OrbitRepository.get(app)
                val selfId = repo.settings.phoneId()
                val ack = Acks.build(m, selfId, repo.settings.snapshot().phoneName, fromPairedPc) ?: return@launch
                if (!once.first(m.type, m.id)) return@launch
                Acks.deliver(
                    ack, atMs,
                    post = { pc, a -> repo.callAgentById(pc, TIMEOUT) { msg(a) } },
                    now = System::currentTimeMillis, sleep = { delay(it) },
                )
            }
        }
    }
}
