// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import android.Manifest
import android.annotation.SuppressLint
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.PowerManager
import android.provider.Settings
import androidx.activity.compose.BackHandler
import androidx.activity.compose.LocalActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.core.app.ActivityCompat
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.orbit.app.R
import dev.orbit.app.calendar.PhoneCalendar
import dev.orbit.app.data.OrbitRepository
import dev.orbit.app.data.OrbitSettings
import dev.orbit.app.find.LeftBehindHealth
import dev.orbit.app.find.Locator
import dev.orbit.app.medialink.ScreenshotWatcher
import dev.orbit.app.notify.Notifier
import dev.orbit.app.notify.OrbitNotificationListener
import dev.orbit.app.phonelink.PhoneControls
import dev.orbit.app.service.OrbitService
import dev.orbit.app.sync.BluetoothCollector
import dev.orbit.app.sync.granted
import dev.orbit.app.tel.Tel
import dev.orbit.shared.ApiResult
import dev.orbit.shared.MediaLinks
import dev.orbit.shared.Modules
import dev.orbit.shared.PermPlan
import dev.orbit.shared.PhoneLinkCaps
import dev.orbit.shared.PhoneTrust
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

// The Permissions page (docs/ONBOARDING.md 4): the first page of first run, and Settings → Permissions. On top, what
// happens to the data (PrivacyCard, the same words on every Orbit app); then every permission and special access Orbit
// uses on this phone and Android version, one row each with what it's for, its live state (re-read on resume) and one
// button that does the right thing (Android's prompt; the exact system page; Android's settings for Orbit once Android
// stops asking). "Allow all" walks every missing one (:shared PermPlan: runtime ones in one request, background location
// alone after location, then the special pages one at a time, each with a "Next" the user opens or skips). Sensitive
// groups show their prominent disclosure (Disclosure.kt) before Android's prompt. Nothing here is required: pairing and
// the device list need none of it. Settings adds what each paired PC / phone may do (DevicePermissions).

/** What one row is: fixed for a given Android version and phone. [perms] empty = a special access (system page). */
internal data class PermSpec(
    val id: String,
    val group: String,
    val title: String,
    /** What Orbit uses it for, and what stops working without it (one short line). */
    val why: String,
    val icon: Int,
    val perms: List<String> = emptyList(),
    val after: String? = null,
    val alone: Boolean = false,
    /** Android asks with a dialog of its own (battery), not a settings page. */
    val dialog: Boolean = false,
)

/** One row of the Permissions page: its [spec] and live state. */
internal data class PermEntry(val spec: PermSpec, val granted: Boolean, val asked: Boolean = false, val blocked: Boolean = false) {
    val id: String get() = spec.id
    val title: String get() = spec.title
    val perms: List<String> get() = spec.perms
    val kind: PermPlan.Kind get() = if (spec.perms.isEmpty()) PermPlan.Kind.SPECIAL else PermPlan.Kind.RUNTIME
    val plan: PermPlan.Item get() = PermPlan.Item(id, kind, granted, spec.perms, spec.after, spec.alone, asked, blocked, spec.dialog)
}

internal const val G_RECOMMENDED = "Recommended"
private const val G_CALLS = "Calls & SMS"
private const val G_ALERTS = "Notifications & alerts"
private const val G_LOCATION = "Location"
private const val G_BLUETOOTH = "Bluetooth"
private const val G_MEDIA = "Microphone, camera & photos"
private const val G_PEOPLE = "Contacts & calendar"
private const val G_PC = "Your PCs"

@SuppressLint("InlinedApi") private const val NOTIF = Manifest.permission.POST_NOTIFICATIONS
@SuppressLint("InlinedApi") private const val BT = Manifest.permission.BLUETOOTH_CONNECT
@SuppressLint("InlinedApi") private const val BG_LOCATION = Manifest.permission.ACCESS_BACKGROUND_LOCATION
@SuppressLint("InlinedApi") private const val IMAGES = Manifest.permission.READ_MEDIA_IMAGES
@SuppressLint("InlinedApi") private const val VIDEO = Manifest.permission.READ_MEDIA_VIDEO

/**
 * Every permission / special access Orbit uses on Android [sdk] (on a phone with [telephony]), in page order. Android
 * 8–12: notifications are on unless turned off in Android's settings (no prompt); 8–9: location covers the background
 * too; 8–11: Bluetooth needs no prompt; 13+: photos and videos are separate; 14+: full-screen alerts can be turned off.
 */
internal fun permissionCatalog(sdk: Int, telephony: Boolean): List<PermSpec> = buildList {
    add(PermSpec("notifications", G_RECOMMENDED, "Notifications",
        "Rings, received files, links and calls show up. Without it they arrive silently.",
        R.drawable.ic_bell, if (sdk >= 33) listOf(NOTIF) else emptyList()))
    add(PermSpec("battery", G_RECOMMENDED, "Unrestricted battery",
        "Keeps Orbit connected while the phone sleeps. Without it, rings and files can wait until you open Orbit.",
        R.drawable.ic_battery, dialog = true))

    if (telephony) {
        add(PermSpec("sms", G_CALLS, "SMS", "Read and reply to your texts on your PCs. Without it, texts stay on this phone.",
            R.drawable.ic_send, Tel.SMS_PERMISSIONS.toList()))
        add(PermSpec("phone", G_CALLS, "Phone", "Shows calls on your PCs and places them from there. Without it, calls don't appear.",
            R.drawable.ic_phone, Tel.PHONE_PERMISSIONS.toList()))
        add(PermSpec("answer", G_CALLS, "Answer calls", "Answer, decline and hang up from a PC. Without it, only on this phone.",
            R.drawable.ic_phone, listOf(Tel.ANSWER)))
        add(PermSpec("call_log", G_CALLS, "Call log", "Shows the caller's number while it rings. Without it, calls show no number.",
            R.drawable.ic_phone, listOf(Tel.CALL_LOG)))
    }

    add(PermSpec("listener", G_ALERTS, "Notification access",
        "This phone's notifications and what's playing, on your PCs. Without it, neither shows there.", R.drawable.ic_key))
    if (sdk >= 34) add(PermSpec("full_screen", G_ALERTS, "Full-screen alerts",
        "Left-behind alerts and call confirmations over the lock screen. Without it, a plain notification.", R.drawable.ic_bell))
    add(PermSpec("dnd", G_ALERTS, "Do Not Disturb access",
        "Do Not Disturb follows your PCs (Settings → Features → Sync and automation). Without it, this phone can't follow.", R.drawable.ic_bell_off))

    add(PermSpec("location", G_LOCATION, "Location",
        "Wi-Fi name, where you left your earbuds, Locate. Without it, none of these.", R.drawable.ic_map_pin,
        listOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION)))
    if (sdk >= 29) add(PermSpec("bg_location", G_LOCATION, "Location all the time",
        "Left-behind alerts and Locate with Orbit closed (choose “Allow all the time”). Without it, only while Orbit is open.",
        R.drawable.ic_radar, listOf(BG_LOCATION), after = "location", alone = true))

    if (sdk >= 31) add(PermSpec("bluetooth", G_BLUETOOTH, "Nearby devices",
        "Earbud and watch battery, left-behind alerts, Bluetooth tags. Without it, none of these.", R.drawable.ic_bluetooth, listOf(BT)))

    add(PermSpec("mic", G_MEDIA, "Microphone", "Use this phone as a PC's microphone. Without it, that can't start.",
        R.drawable.ic_mic, listOf(Manifest.permission.RECORD_AUDIO)))
    add(PermSpec("camera", G_MEDIA, "Camera", "Scan the pairing code, and use this phone as a PC's camera when you say yes. Without it, neither.",
        R.drawable.ic_camera, listOf(Manifest.permission.CAMERA)))
    add(PermSpec("photos", G_MEDIA, "Photos", "Send new screenshots, browse your photos from a PC. Without it, both stay off.",
        R.drawable.ic_file, listOf(if (sdk >= 33) IMAGES else Manifest.permission.READ_EXTERNAL_STORAGE)))
    // PROTOCOL 45: videos too, for "Share photos with"
    if (sdk >= 33) add(PermSpec("videos", G_MEDIA, "Videos", "Browse your videos from a PC. Without it, photos only.",
        R.drawable.ic_file, listOf(VIDEO)))

    add(PermSpec("contacts", G_PEOPLE, "Contacts", "Caller names, and calling a contact from a PC. Without it, numbers only.",
        R.drawable.ic_phone, listOf(Tel.CONTACTS)))
    add(PermSpec("calendar", G_PEOPLE, "Calendar", "Your next meetings on your PCs. Without it, they can't show.",
        R.drawable.ic_bell, listOf(Manifest.permission.READ_CALENDAR)))

    // CTRL-CONTRACT: the Accessibility service; its disclosure first (Disclosure.CONTROL)
    add(PermSpec("control", G_PC, "Control from your PC",
        "Your PC's mouse, keyboard and Phone screen work on this phone. Without it, only through Wireless debugging.", R.drawable.ic_pc))
}

/** Rows Android 13+ restricts for sideloaded apps ("Allow restricted settings"). */
private val RESTRICTED = setOf("sms", "call_log", "listener")

/** Flags of the older one-off asks (Bluetooth and notifications on Home), read as "asked" so they don't show as new. */
private val LEGACY_ASKED = mapOf("bluetooth" to "bt_asked", "notifications" to "notif_asked")

private fun isGranted(context: Context, id: String, perms: List<String>): Boolean = when (id) {
    "notifications" -> Notifier.canPost(context)
    "battery" -> context.getSystemService(PowerManager::class.java)?.isIgnoringBatteryOptimizations(context.packageName) == true
    "listener" -> OrbitNotificationListener.isEnabled(context)
    "full_screen" -> LeftBehindHealth.fullScreenAllowed(context)
    "dnd" -> PhoneControls.dndAccess(context)
    "location" -> Locator.hasPermission(context)
    "bg_location" -> Locator.hasBackground(context)
    "bluetooth" -> BluetoothCollector.hasPermission(context)
    "photos" -> ScreenshotWatcher.hasPermission(context)
    "calendar" -> PhoneCalendar.hasPermission(context)
    "control" -> dev.orbit.app.control.ControlState.isOn(context)
    else -> perms.all { granted(context, it) }
}

/** Every permission / special access that applies on this phone and Android version, with its current state. */
internal fun permissionEntries(context: Context): List<PermEntry> {
    val prefs = UiPrefs.get(context)
    return permissionCatalog(Build.VERSION.SDK_INT, Tel.hasFeature(context)).map { s ->
        val asked = prefs.flag("perm_asked:${s.id}") || LEGACY_ASKED[s.id]?.let(prefs::flag) == true
        PermEntry(s, isGranted(context, s.id, s.perms), asked, s.perms.isNotEmpty() && prefs.flag("perm_blocked:${s.id}"))
    }
}

/** Opens the system page of special access [id]. */
private fun openSpecial(context: Context, id: String) {
    fun open(i: Intent) = runCatching { context.startActivity(i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }.isSuccess
    when (id) {
        "notifications" -> openNotificationSettings(context)
        "battery" -> requestUnrestricted(context)
        "listener" -> openListenerSettings(context)
        "full_screen" -> LeftBehindHealth.open(context, LeftBehindHealth.Fix.FULL_SCREEN)
        "dnd" -> if (!open(Intent(Settings.ACTION_NOTIFICATION_POLICY_ACCESS_SETTINGS))) openAppInfo(context)
        "control" -> if (!dev.orbit.app.control.ControlState.openSettings(context)) openAppInfo(context)
        else -> openAppInfo(context)
    }
}

/**
 * Asking for one permission row, shared by the Permissions page and in-context asks (adding a Bluetooth device).
 * Special access opens its system page; a runtime permission Android no longer prompts for opens Android's settings
 * for Orbit (notifications: Orbit's notification settings, the rest: App info → Permissions).
 *
 * "Blocked" (Android no longer shows its prompt) is only known from a request's result: denied with no rationale
 * after a denial that had one (the second "Don't allow"), or twice in a row (the first may be a dismissed prompt).
 * Persisted per permission: perm_asked:<id> = asked (or its page opened) at least once, perm_denied:<id> = one such
 * result, perm_blocked:<id> = send to Android's settings.
 */
internal class PermAsker(
    private val context: Context, private val activity: Activity?, private val prefs: UiPrefs,
    /** Location, notification access, SMS and calls show their prominent disclosure first (Disclosure.kt). */
    val gate: DisclosureGate,
) {
    /** id → rationale shown before asking. */
    private var asking by mutableStateOf(mapOf<String, Boolean>())

    fun rationale(e: PermEntry) = activity != null &&
        e.perms.any { !granted(context, it) && ActivityCompat.shouldShowRequestPermissionRationale(activity, it) }

    fun ask(list: List<PermEntry>) {
        list.forEach { prefs.setFlag("perm_asked:${it.id}") }
        asking = asking + list.associate { it.id to rationale(it) }
    }

    /** After a request came back: record refusals (see the class comment). */
    fun noteResults() {
        if (activity == null) { asking = emptyMap(); return }
        val now = permissionEntries(context).associateBy { it.id }
        asking.forEach { (id, before) ->
            val e = now[id] ?: return@forEach
            when {
                e.granted || rationale(e) -> { prefs.clearFlag("perm_denied:$id"); prefs.clearFlag("perm_blocked:$id") }
                before || prefs.flag("perm_denied:$id") -> prefs.setFlag("perm_blocked:$id")
                else -> prefs.setFlag("perm_denied:$id")
            }
        }
        asking = emptyMap()
    }

    /** The row's one button; runtime permissions go through [launch] (a RequestMultiplePermissions launcher). */
    fun grant(e: PermEntry, launch: (Array<String>) -> Unit) {
        if (e.kind == PermPlan.Kind.SPECIAL) return openPage(e.id)
        // Android stopped prompting ("Don't ask again", or a restricted setting): its settings, where it can still be allowed.
        // Background location on Android 11+ always goes to a settings page, so it is simply asked again.
        if (e.blocked && !rationale(e) && e.id != "bg_location") return openBlocked(e.id)
        gate.request(e.perms.toTypedArray()) { ok ->
            if (ok.isEmpty()) return@request // "Not now" on the disclosure: nothing asked, nothing recorded
            ask(listOf(e)); launch(ok)
        }
    }

    /** Android's settings for a runtime permission it no longer prompts for. */
    private fun openBlocked(id: String) = if (id == "notifications") openNotificationSettings(context) else openAppInfo(context)

    /** The system page of special access [id], noted as asked; notification access after its disclosure ([declined] on "Not now"). */
    fun openPage(id: String, declined: () -> Unit = {}) {
        when (id) {
            "listener" -> gate.openNotificationAccess(declined) { prefs.setFlag("perm_asked:$id") }
            "control" -> gate.openControl(declined) { prefs.setFlag("perm_asked:$id") }
            else -> { prefs.setFlag("perm_asked:$id"); openSpecial(context, id) }
        }
    }
}

@Composable
internal fun rememberPermAsker(): PermAsker {
    val context = LocalContext.current
    val activity = LocalActivity.current
    val gate = rememberDisclosureGate()
    return remember(activity) { PermAsker(context, activity, UiPrefs.get(context), gate) }
}

/** A permission changed: report it and (re)start what depends on it. */
internal fun permissionsChanged(context: Context, vm: MainViewModel) {
    vm.refresh() // report Bluetooth, telephony …
    OrbitService.ensureRunning(context) // the call watcher
    ScreenshotWatcher.permissionChanged(context)
    PhoneCalendar.permissionChanged(context)
}

/** "4 of 15 allowed" style summary for the Settings row. */
@Composable
internal fun rememberPermissionSummary(): Pair<Int, Int> {
    val context = LocalContext.current
    val tick = rememberResumeTick()
    return remember(tick) { permissionEntries(context).let { l -> l.count { it.granted } to l.size } }
}

/** Full-screen Permissions over whatever opened it (onboarding's last page, Quick start). */
@Composable
fun PermissionsDialog(vm: MainViewModel, onDismiss: () -> Unit) {
    Dialog(onDismiss, DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        PermissionsScreen(vm, onBack = onDismiss)
    }
}

/** Settings → Permissions; [focus]: a row id to scroll to and highlight (a feature's "Permissions" notice). */
@Composable
fun PermissionsScreen(vm: MainViewModel, focus: String? = null, onBack: () -> Unit) {
    val c = Orbit.colors
    val context = LocalContext.current
    val toast by vm.toast.collectAsStateWithLifecycle()
    val (allowed, total) = rememberPermissionSummary()
    Box(Modifier.fillMaxSize().background(c.bg)) {
        Column(Modifier.fillMaxSize()) {
            ScreenHeader("Permissions", "$allowed of $total allowed", onBack = onBack)
            Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp)) {
                PermissionsBody(vm, focus, onBack)
                DevicePermissions(vm)
                Spacer(Modifier.height(8.dp))
                Panel { SettingRow("App info", "Everything Android lists for Orbit", { openAppInfo(context) }, icon = R.drawable.ic_settings) }
                Spacer(Modifier.height(48.dp))
                Spacer(Modifier.navigationBarsPadding())
            }
        }
        ToastHost(toast, Modifier.align(Alignment.BottomCenter).navigationBarsPadding())
    }
}

/**
 * The page's content, shared by first run and Settings (the caller scrolls it): the privacy card, Allow all, one row
 * per permission. [onBack]: Back while no Allow all walk runs (null: Back isn't handled here).
 */
@Composable
internal fun PermissionsBody(vm: MainViewModel, focus: String? = null, onBack: (() -> Unit)? = null) {
    val c = Orbit.colors
    val context = LocalContext.current
    val prefs = remember { UiPrefs.get(context) }
    var tick by remember { mutableIntStateOf(0) }
    val resume = rememberResumeTick()
    val entries = remember(tick, resume) { permissionEntries(context) }
    val plan = entries.map { it.plan }

    // Allow all: ids asked during this walk (a refusal isn't asked again), and the special page waiting for the user.
    var walking by rememberSaveable { mutableStateOf(false) }
    var tried by rememberSaveable { mutableStateOf(listOf<String>()) }
    var pendingPage by rememberSaveable { mutableStateOf<String?>(null) }
    var leaves by rememberSaveable { mutableStateOf(false) }
    val stop = { walking = false; pendingPage = null; tried = emptyList() }

    val asker = rememberPermAsker()
    TurnOnModules(vm, entries)
    // Allowed in Android's settings since: Android prompts again if it is ever turned off, so forget the refusals.
    LaunchedEffect(entries) {
        entries.filter { it.granted && it.blocked }.forEach { prefs.clearFlag("perm_denied:${it.id}"); prefs.clearFlag("perm_blocked:${it.id}") }
    }

    val afterGrant: () -> Unit = {
        asker.noteResults()
        tick++
        permissionsChanged(context, vm)
    }
    var walkNext: () -> Unit = {}
    val single = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { afterGrant() }
    val walkLauncher = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) {
        afterGrant()
        walkNext()
    }
    walkNext = {
        val list = permissionEntries(context)
        when (val s = PermPlan.next(list.map { it.plan }, tried.toSet())) {
            null -> {
                stop()
                val left = list.count { !it.granted }
                vm.toast(if (left == 0) "Everything is allowed" else "$left not allowed · you can allow them any time here", left == 0)
            }
            is PermPlan.Step.Runtime -> {
                tried = tried + s.ids
                // Sensitive groups show their disclosure first; "Not now" drops them from this request (an empty
                // request comes straight back, so the walk goes on).
                asker.gate.request(s.perms.toTypedArray()) { ok ->
                    asker.ask(list.filter { it.id in s.ids && it.perms.any { p -> p in ok } })
                    walkLauncher.launch(ok)
                }
            }
            // A system page: say which one is next and let the user open it (one at a time).
            is PermPlan.Step.Special -> pendingPage = s.id
        }
    }
    // Back from a special page: its state is re-read; move on.
    LaunchedEffect(resume) {
        val p = pendingPage
        if (walking && p != null && p in tried) { pendingPage = null; walkNext() }
    }

    val grant: (PermEntry) -> Unit = { e -> asker.grant(e) { single.launch(it) } }

    BackHandler(enabled = walking || onBack != null) { if (walking) stop() else onBack?.invoke() }

    val target = remember(focus) { focus?.let { id -> entries.firstOrNull { it.id == id }?.let { SettingTarget(it.title, 1) } } }
    CompositionLocalProvider(LocalSettingTarget provides target) {
        Column(Modifier.fillMaxWidth()) {
            PrivacyCard { leaves = true }
            Spacer(Modifier.height(12.dp))
            Panel {
                val page = pendingPage?.let { id -> entries.firstOrNull { it.id == id } }
                val steps = PermPlan.askable(plan)
                when {
                    walking && page != null -> {
                        SettingRow(
                            "Next: ${page.title}",
                            if (page.spec.dialog) "Android asks in a dialog of its own." else "Orbit opens Android's settings. Turn Orbit on there, then come back here.",
                            icon = page.spec.icon,
                        )
                        Row(Modifier.fillMaxWidth().padding(start = 12.dp, end = 12.dp, bottom = 4.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            PrimaryButton(if (page.spec.dialog) "Allow" else "Open Settings", {
                                tried = tried + page.id
                                asker.openPage(page.id) { pendingPage = null; walkNext() }
                            }, Modifier.weight(1f))
                            GhostButton("Skip", { tried = tried + page.id; pendingPage = null; walkNext() }, Modifier.weight(1f))
                        }
                        Row(Modifier.padding(start = 4.dp, bottom = 4.dp)) { TextBtn("Stop", stop, c.muted) }
                    }
                    entries.all { it.granted } -> SettingRow("Everything is allowed", "Orbit can do all it does on this phone", icon = R.drawable.ic_check)
                    steps == 0 -> SettingRow(
                        "Nothing left to ask", "What's still off is off in Android's settings: Open Settings on its row.", icon = R.drawable.ic_check,
                    )
                    else -> Column(Modifier.padding(12.dp)) {
                        PrimaryButton("Allow all", { walking = true; tried = emptyList(); walkNext() }, Modifier.fillMaxWidth(), busy = walking)
                        Spacer(Modifier.height(8.dp))
                        Text(
                            "Asks for each one in turn. Skip anything you won't use. All optional: pairing and your devices work without them.",
                            style = MaterialTheme.typography.bodySmall, color = c.muted, modifier = Modifier.padding(horizontal = 4.dp),
                        )
                    }
                }
            }
            // Android 13+ greys these out for sideloaded apps until "Allow restricted settings": said once one was refused.
            if (Build.VERSION.SDK_INT >= 33 && entries.any { it.id in RESTRICTED && it.asked && !it.granted }) {
                Hint("SMS, call log or notification access refused without asking? Sideloaded apps need App info → ⋮ → Allow restricted settings first.")
            }
            // CTRL-CONTRACT: the same restriction greys out "Control from your PC"; how to allow it, with App info.
            if (entries.any { it.id == "control" && it.asked && !it.granted }) ControlRestrictedHelp()
            entries.groupBy { it.spec.group }.forEach { (group, rows) ->
                SectionLabel(group)
                Panel {
                    rows.forEachIndexed { i, e ->
                        if (i > 0) Divider()
                        PermRow(e, entries) { grant(e) }
                    }
                }
            }
        }
    }
    if (leaves) LeavesScreen { leaves = false }
}

/**
 * Granting the permissions of a module that is off (SMS or Phone → Calls & SMS, notification access → Notifications)
 * on this page turns the module on: the user just allowed exactly what it shares, after its disclosure. Only for a
 * change seen here (not granted → granted), so a module turned off later stays off.
 */
@Composable
private fun TurnOnModules(vm: MainViewModel, entries: List<PermEntry>) {
    val context = LocalContext.current
    val before = remember { mutableStateMapOf<String, Boolean>() }
    LaunchedEffect(entries) {
        val now = entries.associate { it.id to it.granted }
        val newly = now.filter { (id, on) -> on && before[id] == false }.keys
        before.putAll(now)
        if (newly.isEmpty()) return@LaunchedEffect
        val s = OrbitSettings.get(context).data.first()
        val modules = buildList {
            if (("sms" in newly || "phone" in newly) && !s.moduleOn(Modules.CALLS)) add(Modules.CALLS to "Calls & SMS")
            if ("listener" in newly && !s.moduleOn(Modules.NOTIFICATIONS)) add(Modules.NOTIFICATIONS to "Notifications")
        }
        modules.forEach { (id, _) -> vm.setModule(id, true) }
        if (modules.isNotEmpty()) vm.toast("${modules.joinToString(" and ") { it.second }} on · turn off in Settings → Features")
    }
}

/** One permission: what it's for, its state, and its one button. */
@Composable
private fun PermRow(e: PermEntry, all: List<PermEntry>, onAction: () -> Unit) {
    val c = Orbit.colors
    val plans = all.map { it.plan }
    val state = PermPlan.state(e.plan)
    val action = PermPlan.action(e.plan, plans)
    val (label, color) = when {
        action == PermPlan.Action.WAIT -> "Allow ${all.first { it.id == e.spec.after }.title} first" to c.muted
        state == PermPlan.State.ALLOWED -> state.label to c.live
        state == PermPlan.State.NOT_ALLOWED -> state.label to c.warn
        else -> state.label to c.muted
    }
    Row(Modifier.fillMaxWidth().then(settingHighlight(e.title)).padding(start = 16.dp, end = 8.dp, top = 12.dp)) {
        Glyph(e.spec.icon, c.muted, 20.dp, Modifier.padding(top = 2.dp))
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f)) {
            Text(e.title, style = MaterialTheme.typography.titleSmall, color = c.text, modifier = Modifier.padding(end = 8.dp))
            Text(e.spec.why, style = MaterialTheme.typography.bodySmall, color = c.muted, modifier = Modifier.padding(end = 8.dp))
            Row(Modifier.fillMaxWidth().heightIn(min = if (action.label != null) 48.dp else 36.dp), verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.size(8.dp).clip(CircleShape).background(color))
                Spacer(Modifier.width(8.dp))
                Text(label, style = MaterialTheme.typography.labelMedium, color = color, modifier = Modifier.weight(1f))
                action.label?.let { TextBtn(it, onAction) }
            }
        }
    }
}

/** The privacy line (the same words on Orbit for Android, iPhone and Mac), its one exception sentence and the details link. */
@Composable
internal fun PrivacyCard(onDetails: () -> Unit) {
    val c = Orbit.colors
    Panel {
        Row(Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 14.dp)) {
            Glyph(R.drawable.tour_shield, c.live, 22.dp, Modifier.padding(top = 2.dp))
            Spacer(Modifier.width(14.dp))
            Column(Modifier.weight(1f)) {
                Text(PRIVACY_LINE, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold, color = c.text)
                Spacer(Modifier.height(6.dp))
                Text(PRIVACY_EXCEPTIONS, style = MaterialTheme.typography.bodySmall, color = c.muted)
            }
        }
        Row(Modifier.padding(start = 40.dp, bottom = 4.dp)) { TextBtn("What leaves this device", onDetails) }
    }
}

internal const val PRIVACY_LINE =
    "Your data stays on your own devices: on your home Wi-Fi, over Tailscale if you add it for away from home, or over Bluetooth between them. " +
        "Nothing is sent to us or shared with anyone else."
internal const val PRIVACY_EXCEPTIONS =
    "The exceptions: this phone's location comes from Android's location service (Google's, on phones with Google services), " +
        "Android sends crash reports if you allowed it, " +
        "and what you send to an AI agent on your PC goes wherever that agent sends it."

/** "What leaves this device": the short list from docs/TRANSPARENCY.md (Android app). */
internal val LEAVES: List<Triple<Int, String, String>> = listOf(
    Triple(R.drawable.ic_pc, "Your own devices",
        "Notifications, texts, calls, files, clipboard, battery and (if you allow it) location go only to the PCs and " +
            "phones you paired: over your home Wi-Fi (TLS with a key pinned at pairing), Tailscale if you use it away " +
            "from home (encrypted by WireGuard) or Bluetooth between them. On your home Wi-Fi, Orbit announces itself so your devices find each other. " +
            "Orbit has no servers, no analytics, no ads and no tracking."),
    Triple(R.drawable.ic_globe, "Tailscale (optional)",
        "Only if you add it for away from home: Tailscale's service connects your devices and relays traffic it can't send directly. That traffic stays " +
            "end-to-end encrypted: Tailscale can't read it. Tailscale's own privacy policy applies to your account."),
    Triple(R.drawable.ic_map_pin, "Location",
        "Locate and left-behind alerts ask Android for this phone's location. On phones with Google services, Android's " +
            "location service is Google's and follows Google's own terms. Orbit sends nothing to Google itself, and " +
            "the QR scanner works on this phone alone."),
    Triple(R.drawable.ic_sparkles, "AI agents on your PC",
        "Answers and messages you send to an AI agent on your PC (Claude Code, Codex …) go to that agent, which may " +
            "send them to its provider (for Claude, Anthropic). Without an agent, nothing goes anywhere."),
    Triple(R.drawable.ic_pc, "Control from your PC",
        "Only if you turn it on, and only while a PC you paired controls this phone (a notification names it, with " +
            "Stop): text you copy there goes to that PC, and this screen only after Android's own prompt. Nothing else " +
            "on the screen is read, and nothing is recorded."),
    Triple(R.drawable.ic_alert, "Crash reports",
        "Orbit has none of its own. If you let Android share usage & diagnostics, Android reports any app's crashes " +
            "to Google, and for the Google Play version Google shows the developer the crash (where in the code, " +
            "phone model, Android version), not your data."),
    Triple(R.drawable.ic_external, "Links you open",
        "The Play Store, Tailscale's download page, a map of a location or Find Hub open in their own app or your " +
            "browser, only when you tap them."),
    Triple(R.drawable.ic_refresh, "Updates",
        "Orbit never checks for updates and downloads nothing from the internet. Google Play updates the Play " +
            "version; the GitHub version you update by hand."),
)

/** The full-screen details behind "What leaves this device". */
@Composable
private fun LeavesScreen(onClose: () -> Unit) {
    Dialog(onClose, DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        val c = Orbit.colors
        BackHandler(onBack = onClose)
        Column(Modifier.fillMaxSize().background(c.bg).statusBarsPadding().navigationBarsPadding()) {
            Column(Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 20.dp, vertical = 24.dp)) {
                Text("What leaves this device", style = MaterialTheme.typography.headlineSmall, color = c.text, modifier = Modifier.semantics { heading() })
                Spacer(Modifier.height(8.dp))
                Text(PRIVACY_LINE, style = MaterialTheme.typography.bodyMedium, color = c.muted)
                Spacer(Modifier.height(20.dp))
                Panel {
                    LEAVES.forEachIndexed { i, (icon, title, text) ->
                        if (i > 0) Divider()
                        Fact(icon, title, text)
                    }
                }
                Spacer(Modifier.height(12.dp))
                Text(
                    "The full list, for Orbit on every device: docs/TRANSPARENCY.md in Orbit's source code.",
                    style = MaterialTheme.typography.bodySmall, color = c.faint, modifier = Modifier.padding(horizontal = 4.dp),
                )
            }
            Row(Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 16.dp)) {
                PrimaryButton("Done", onClose, Modifier.fillMaxWidth())
            }
        }
    }
}

/**
 * "PC and phone permissions": per paired PC what it lets this phone do there (PROTOCOL 19.5 `mic`, `listen`, `media`:
 * allow / ask / deny, read from `GET /api/phone/link`, changed in Orbit on that PC) and the mic / camera "Always allow"
 * this phone gave it (revocable); per paired phone its trust level here.
 */
@Composable
private fun DevicePermissions(vm: MainViewModel) {
    val c = Orbit.colors
    val context = LocalContext.current
    val settings by remember { OrbitSettings.get(context).data }.collectAsStateWithLifecycle(null)
    val phones by vm.phoneStore.data.collectAsStateWithLifecycle()
    val state by vm.state.collectAsStateWithLifecycle()
    val repo = remember { OrbitRepository.get(context) }
    val caps = remember { mutableStateMapOf<String, PhoneLinkCaps?>() }
    // PCs whose answer failed (an older agent without the endpoint, or gone offline mid-call): said, not "Checking…".
    val failed = remember { mutableStateMapOf<String, Boolean>() }
    val scope = androidx.compose.runtime.rememberCoroutineScope()
    val s = settings ?: return
    if (s.agents.isEmpty() && phones.phones.isEmpty()) return
    val online = s.agents.filter { state.device(it.id)?.online == true }.map { it.id }
    LaunchedEffect(online) {
        online.forEach { id ->
            if (caps[id] != null) return@forEach
            when (val r = repo.callAgentById(id, 4000) { phoneLink() }) {
                is ApiResult.Ok -> { caps[id] = r.value; failed.remove(id) }
                is ApiResult.Err -> failed[id] = true
            }
        }
    }
    Column {
        SectionLabel("PC and phone permissions")
        Panel {
            s.agents.forEachIndexed { i, a ->
                if (i > 0) Divider()
                val k = caps[a.id]
                val there = if (k == null) {
                    when {
                        a.id !in online -> "Offline · open it to see what ${a.name} allows"
                        failed[a.id] == true -> "Couldn't read · ${a.name} may need an Orbit update"
                        else -> "Checking…"
                    }
                } else listOf("mic" to "Microphone", "listen" to "Listen", "media" to "Media & speakers")
                    .joinToString(" · ") { (p, label) -> "$label: " + PermPlan.pcPermLabel(k.perms[p]).lowercase() }
                SettingRow(a.name, "On ${a.name}: $there", icon = R.drawable.ic_pc)
                listOf(MediaLinks.MIC, MediaLinks.CAMERA).forEach { kind ->
                    val key = MediaLinks.allowKey(a.id, kind)
                    if (key in s.mediaAllow) {
                        SettingRow("Your ${MediaLinks.label(kind)} · always allowed", "${a.name} starts it without asking while Orbit is open",
                            icon = if (kind == MediaLinks.CAMERA) R.drawable.ic_camera else R.drawable.ic_mic) {
                            TextBtn("Revoke", { scope.launch { OrbitSettings.get(context).setMediaAllow(key, false) } })
                        }
                    }
                }
            }
            if (s.agents.isNotEmpty()) Hint("What a PC allows this phone is set on that PC: Orbit → Settings → Paired devices → this phone. Each PC asks before starting your mic or camera unless you chose Always allow.")
            phones.phones.forEachIndexed { i, p ->
                if (i > 0 || s.agents.isNotEmpty()) Divider()
                SettingRow(p.name, "What ${p.name} may do on this phone", icon = R.drawable.ic_phone)
                Row(Modifier.fillMaxWidth().padding(start = 12.dp, end = 12.dp, bottom = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    PhoneTrust.LEVELS.forEach { t -> Box(Modifier.weight(1f)) { TextChip(trustLabel(t), selected = p.trust == t) { vm.setPhoneTrust(p.id, t) } } }
                }
            }
        }
    }
}
