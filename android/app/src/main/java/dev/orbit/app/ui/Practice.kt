// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import dev.orbit.app.data.FeatureSwitches
import dev.orbit.shared.Features
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.core.app.NotificationCompat
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.orbit.app.data.OrbitRepository
import dev.orbit.app.data.OrbitSettings
import dev.orbit.app.msg.Messenger
import dev.orbit.app.notify.Notifier
import dev.orbit.shared.Actions
import dev.orbit.shared.Practice
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

// Practice (Quick start → Practice, Settings → About → Practice): one step at a time, each one real and harmless,
// skippable, and put back when the person goes on, stops or closes (:shared Practice has the steps, the state machine
// and the words). Nothing runs until a button is pressed.

/** Put-backs outlive the card: closing it mid-step still turns the volume up and removes the notification. */
private val undoScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

/** [onSettings] opens a Settings category (the fix for a step that can't run); null = no fix buttons. */
@Composable
fun PracticeDialog(onSettings: ((String) -> Unit)?, onDismiss: () -> Unit) {
    val c = Orbit.colors
    val context = LocalContext.current
    val app = context.applicationContext
    val repo = remember { OrbitRepository.get(app) }
    val st by repo.state.collectAsStateWithLifecycle()
    val settings by remember { OrbitSettings.get(context).data }.collectAsStateWithLifecycle(null)
    val tick = rememberResumeTick()
    val scope = rememberCoroutineScope()
    val agents = settings?.agents.orEmpty()
    // The PC the steps use: the home PC when it is online, else the first online one, else the first paired one.
    val pc = agents.firstOrNull { it.id == Messenger.homeId && st.device(it.id)?.online == true }
        ?: agents.firstOrNull { st.device(it.id)?.online == true } ?: agents.firstOrNull()
    val dev = pc?.let { st.device(it.id) }
    val access = remember(tick) { repo.notificationAccessGranted() }
    val canPost = remember(tick) { Notifier.canPost(app) }
    val ctx = Practice.Ctx(
        android = true, pc = pc?.name.orEmpty(), pcOnline = dev?.online == true,
        pcVolume = dev?.actions?.containsAll(listOf(Actions.VOLUME_DOWN, Actions.VOLUME_UP)) == true,
        notifAccess = access, sendNotifs = settings?.sendNotifications == true, canPost = canPost,
    )
    // Features: a step whose feature is off isn't practised (sending text needs Files, the notification needs Notifications, ringing needs Find).
    val featuresOff = FeatureTable.offIds(settings, FeatureSwitches.off.value)
    val stepFeature = mapOf(Practice.Step.TEXT to Features.FILES, Practice.Step.NOTIFY to Features.NOTIFICATIONS, Practice.Step.FIND to Features.FIND)
    var state by remember { mutableStateOf(Practice.State(Practice.steps(ctx).map { it.step }.filter { stepFeature[it] !in featuresOff })) }
    // What the current step changed and must put back, and on which PC.
    var undo by remember { mutableStateOf(Practice.Undo.NONE) }
    var undoPc by remember { mutableStateOf<String?>(null) }

    fun putBack() {
        val u = undo
        val id = undoPc
        undo = Practice.Undo.NONE
        undoPc = null
        when (u) {
            Practice.Undo.VOLUME_UP -> if (id != null) undoScope.launch { runCatching { repo.runAction(id, Actions.VOLUME_UP) } }
            Practice.Undo.CANCEL_NOTIFICATION -> Notifier.cancel(app, Practice.NOTIF_TAG, Notifier.ID_ITEM)
            Practice.Undo.NONE -> Unit
        }
    }
    val putBackNow by rememberUpdatedState(::putBack)
    DisposableEffect(Unit) { onDispose { putBackNow() } }

    fun leave(ev: Practice.Event) {
        putBack()
        state = Practice.next(state, ev)
    }

    fun run(step: Practice.Step, blocked: Boolean) {
        state = Practice.next(state, Practice.Event.DO, blocked)
        val target = pc ?: return
        if (state.cur != Practice.Status.DOING) return
        scope.launch {
            val ok = when (step) {
                Practice.Step.TEXT -> Messenger.shareText(app, target.id, target.name, Practice.SAMPLE).ok
                Practice.Step.VOLUME -> {
                    val down = runCatching { repo.runAction(target.id, Actions.VOLUME_DOWN) }.getOrNull()?.ok == true
                    if (down) { undo = Practice.undoOf(step, acted = true); undoPc = target.id }
                    down
                }
                Practice.Step.NOTIFY -> {
                    val n = Notifier.builder(app, Notifier.CH_OTHER)
                        .setContentTitle(Practice.NOTIF_TITLE)
                        .setContentText("A sample for your PC. It goes away when you go on.")
                        .setVisibility(NotificationCompat.VISIBILITY_PUBLIC)
                        .setAutoCancel(true)
                        .build()
                    Notifier.post(app, Practice.NOTIF_TAG, Notifier.ID_ITEM, n)
                    undo = Practice.undoOf(step, acted = true)
                    true
                }
                Practice.Step.FIND -> true
            }
            state = Practice.next(state, if (ok) Practice.Event.ACTED else Practice.Event.FAIL)
        }
    }

    Dialog(onDismiss) {
        Column(
            Modifier.widthIn(max = 480.dp).fillMaxWidth().clip(CardShape).background(c.surface).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            val step = state.step
            if (step == null) {
                Text("Learn Orbit", style = MaterialTheme.typography.titleLarge, color = c.text)
                Text(Practice.summaryLine(Practice.summary(state)), style = MaterialTheme.typography.bodyLarge, color = c.muted)
                PrimaryButton("Done", onDismiss, Modifier.fillMaxWidth())
                return@Column
            }
            val w = Practice.words(step, ctx)
            val block = Practice.blockOf(step, ctx)
            Text(state.progress, style = MaterialTheme.typography.labelMedium, color = c.faint)
            Text(w.title, style = MaterialTheme.typography.titleLarge, color = c.text)
            Text(w.how, style = MaterialTheme.typography.bodyMedium, color = c.muted)
            if (block != null && state.cur == Practice.Status.TODO) {
                val (why, fix) = Practice.blockWords(block, ctx)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(why, style = MaterialTheme.typography.bodyMedium, color = c.warn, modifier = Modifier.weight(1f))
                    val cat = fixCategory(block)
                    if (fix.isNotEmpty() && cat != null && onSettings != null) TextBtn(fix, { putBack(); onSettings(cat) })
                }
            }
            when (state.cur) {
                Practice.Status.TODO -> PrimaryButton(w.go, { run(step, block != null) }, Modifier.fillMaxWidth(), enabled = block == null)
                Practice.Status.DOING -> Text(w.wait, style = MaterialTheme.typography.bodyMedium, color = c.muted)
                Practice.Status.ASKING -> {
                    Text(w.ask, style = MaterialTheme.typography.titleSmall, color = c.text)
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        PrimaryButton("Yes", { state = Practice.next(state, Practice.Event.YES) }, Modifier.weight(1f))
                        GhostButton("No", { state = Practice.next(state, Practice.Event.NO) }, Modifier.weight(1f))
                    }
                }
                Practice.Status.DONE -> {
                    Text(w.done, style = MaterialTheme.typography.bodyMedium, color = c.muted)
                    PrimaryButton("Next", { leave(Practice.Event.NEXT) }, Modifier.fillMaxWidth())
                }
                Practice.Status.FAILED -> {
                    if (w.no.isNotEmpty()) Text(w.no, style = MaterialTheme.typography.bodyMedium, color = c.muted)
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        GhostButton("Try again", { putBack(); state = Practice.next(state, Practice.Event.RETRY) }, Modifier.weight(1f))
                        PrimaryButton("Next", { leave(Practice.Event.NEXT) }, Modifier.weight(1f))
                    }
                }
                Practice.Status.SKIPPED -> Unit
            }
            Spacer(Modifier.height(4.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (state.cur != Practice.Status.DONE && state.cur != Practice.Status.FAILED) TextBtn("Skip", { leave(Practice.Event.SKIP) }, c.muted)
                Box(Modifier.weight(1f))
                TextBtn("Stop", { leave(Practice.Event.STOP) }, c.muted)
            }
        }
    }
}

/** The Settings category that fixes [b] (null: nothing on this phone does). */
internal fun fixCategory(b: Practice.Block): String? = when (b) {
    Practice.Block.PAIR -> SettingsCats.PAIR
    // Notification access goes through Phone notifications' page, which shows Android's required notice first.
    Practice.Block.ACCESS, Practice.Block.SEND_OFF -> SettingsCats.page(dev.orbit.shared.Features.NOTIFICATIONS)
    Practice.Block.POST -> SettingsCats.GENERAL
    Practice.Block.OFFLINE, Practice.Block.NO_VOLUME -> null
}
