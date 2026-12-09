// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import android.content.Intent
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.orbit.app.BuildConfig
import dev.orbit.app.R
import dev.orbit.app.data.OrbitState
import dev.orbit.app.data.SettingsData
import dev.orbit.app.find.Locator
import dev.orbit.app.medialink.PhonePhotos
import dev.orbit.app.medialink.ScreenshotWatcher
import dev.orbit.app.phonelink.PhoneTls
import dev.orbit.shared.Device
import dev.orbit.shared.Format
import dev.orbit.shared.Kinds
import dev.orbit.shared.Releases
import java.time.Instant

/**
 * Settings, the same layout as the desktop's narrow window (PR #3): a search field, then the categories in grouped
 * cards (icon, label, a current value, chevron). A category opens on its own page; Back returns to the list. Search:
 * every typed word must start a word of a setting's name or keywords ([SettingsCats.ITEMS]); a result opens its
 * category, scrolls to the row and tints it. [focus] (palette, deep links) opens a category once.
 * Simple / Advanced (SettingsView.kt): the switch on top picks the view this phone remembers; search always finds
 * everything, and a result or jump to a row only Advanced shows opens that category in Advanced for the visit.
 * Features: each feature has a page (its switch, its line, then its settings: SettingsBlocks.kt), opened from its row
 * in Features, from search and from every old route into the sections its settings left.
 */
@Composable
fun SettingsScreen(
    vm: MainViewModel, state: OrbitState, settings: SettingsData, onShowSsid: (Boolean) -> Unit,
    onBack: () -> Unit, onScan: () -> Unit, onAdd: () -> Unit, onRunSetup: () -> Unit, onPermissions: () -> Unit,
    focus: String? = null, onFocused: () -> Unit = {}, onTurnOff: () -> Unit = {},
) {
    val c = Orbit.colors
    val context = LocalContext.current
    val focusManager = LocalFocusManager.current
    var dialog by rememberSaveable { mutableStateOf<String?>(null) }
    var cat by rememberSaveable { mutableStateOf<String?>(null) }
    var query by rememberSaveable { mutableStateOf("") }
    var target by remember { mutableStateOf<SettingTarget?>(null) }
    val list = rememberLazyListState()
    val toast by vm.toast.collectAsStateWithLifecycle()
    val reduced = Orbit.reducedMotion
    val uiPrefs = remember { UiPrefs.get(context) }
    val savedSimple by uiPrefs.settingsSimple.collectAsStateWithLifecycle()
    // Advanced for this visit to a category: a search result or a jump to a row Simple hides. Ends with the category.
    var visit by rememberSaveable { mutableStateOf(false) }
    val simple = savedSimple && !visit
    // How-tos (HowToCard.kt): howto.json's phone half, read once; the card is open on this category page only.
    val howTos = remember { loadHowTos(context) }
    var howOpen by rememberSaveable { mutableStateOf(false) }
    // Features (FeaturesPage.kt): what is off hides its rows here, in both views, and in search.
    val off = rememberFeaturesOff(settings)
    // One setter for the Features list and the pages, here so a setup it starts (a disclosure, Android's permission
    // prompt) outlives going from the list to the page.
    val setFeature = rememberFeatureSetter(vm)
    val features = remember { loadFeatures(context) }
    // Where Back from a feature's page goes: Features when it was opened there, else where it came from.
    var back by rememberSaveable { mutableStateOf<String?>(null) }

    val open: (String, String?, Boolean) -> Unit = { id, row, advanced ->
        focusManager.clearFocus()
        if (id == SettingsCats.PERMS) onPermissions()
        else if (id == SettingsCats.FEATURES) { visit = false; target = null; back = null; howOpen = false; cat = id }
        // Turn Orbit off has no page: its result asks the question (or, while off, turns it on).
        else if (id == SettingsCats.ORBIT_OFF) { if (vm.orbitOff.value) vm.setOrbitOff(false) else onTurnOff() }
        else {
            visit = advanced || SettingsCats.needsAdvanced(id, row)
            target = row?.let { SettingTarget(it, (target?.seq ?: 0) + 1) }
            back = if (cat == SettingsCats.FEATURES && SettingsCats.isPage(id)) SettingsCats.FEATURES else null
            howOpen = false
            cat = id
        }
    }
    val close = { cat = back; back = null; target = null; visit = false; howOpen = false }
    // The switch: remembered on this phone; the same category stays open while it still has rows to show.
    val pick: (Boolean) -> Unit = { want ->
        uiPrefs.setSettingsSimple(want)
        visit = false
        if (want && cat != SettingsCats.FEATURES && cat?.let { SettingsCats.onlyAdvanced(it, off) } == true) close()
    }
    // A jump from elsewhere (the palette's keywords, Home's connection card) names a category, not its row: it opens
    // in Advanced for the visit, so whatever led there is on the page.
    LaunchedEffect(focus) {
        val f = focus ?: return@LaunchedEffect
        SettingsCats.catOf(f)?.let { query = ""; open(it, SettingsCats.rowOf(f), true) }
        onFocused()
    }
    // Registered after the app's own Back handler, so they win: Back closes the category, then clears the search.
    BackHandler(enabled = cat == null && query.isNotEmpty()) { query = "" }
    BackHandler(enabled = cat != null) { close() }

    Box(Modifier.fillMaxSize().background(c.bg)) {
        AnimatedContent(
            targetState = cat,
            label = "settings",
            transitionSpec = {
                when {
                    reduced -> fadeIn(tween(120)) togetherWith fadeOut(tween(120))
                    targetState != null -> slideInHorizontally(OrbitSprings.smooth()) { it / 4 } + fadeIn() togetherWith fadeOut(tween(160))
                    else -> fadeIn(tween(200)) togetherWith slideOutHorizontally(tween(220)) { it / 4 } + fadeOut(tween(180))
                }
            },
        ) { shown ->
            val k = SettingsCats.cat(shown)
            if (shown == SettingsCats.FEATURES) {
                // Features: the same page in Simple and Advanced.
                Column(Modifier.fillMaxSize()) {
                    ScreenHeader("Features", onBack = close)
                    Column(
                        Modifier.fillMaxSize().verticalScroll(rememberScrollState())
                            .padding(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 48.dp),
                    ) {
                        FeaturesList(vm, settings, setFeature) { id -> open(SettingsCats.page(id), null, false) }
                        Spacer(Modifier.navigationBarsPadding())
                    }
                }
            } else if (k == null) {
                CategoryList(vm, settings, list, query, { query = it }, open, onBack, simple, pick, howTos, onTurnOff, off)
            } else {
                // A category with nothing Simple (Connections) always draws as Advanced; a feature's page never does.
                val pageSimple = simple && !SettingsCats.onlyAdvanced(k.id, off)
                // A feature's page: while the feature is off, only its switch and one line.
                val feature = SettingsCats.featureOf(k.id)
                val featureOn = feature == null || feature !in off
                // Anything to set besides the page's own switch (Clipboard sync has only its switch).
                val anything = SettingsCats.ITEMS.any { it.cat == k.id && !SettingsCats.isSwitch(it) }
                CompositionLocalProvider(LocalSettingTarget provides target, LocalSettingsView provides SettingsView(k.id, pageSimple, off)) {
                Column(Modifier.fillMaxSize()) {
                    ScreenHeader(k.label, onBack = close)
                    if (featureOn && anything) SettingsViewSwitch(pageSimple, pick)
                    Column(
                        Modifier.fillMaxSize().verticalScroll(rememberScrollState())
                            .padding(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 48.dp),
                    ) {
                        if (feature != null) {
                            val f = features.firstOrNull { it.id == feature }
                            FeatureTop(feature, k, f?.line, featureOn) { setFeature(feature, it) }
                        }
                        if (featureOn) {
                            // "How to": the settings this page shows now, each with what it does and one to try.
                            val howRows = remember(k.id, pageSimple, howTos, off) { SettingsCats.howToRows(k.id, pageSimple, howTos, off) }
                            if (howRows.isNotEmpty()) {
                                HowToButton(howOpen) { howOpen = !howOpen }
                                if (howOpen) HowToCard(howRows) { item -> target = SettingTarget(item.target, (target?.seq ?: 0) + 1) }
                            }
                            CategoryPage(k.id, vm, state, settings, onShowSsid, onScan, onAdd, onRunSetup, onPermissions) { dialog = it }
                            if (feature != null && !anything && SettingsBlocks.of(k.id).isEmpty()) FeatureNote(FeatureText.NOTHING_TO_SET)
                            if (pageSimple) MoreInAdvanced(SettingsCats.advancedCount(k.id, off)) { pick(false) }
                        } else FeatureNote(FeatureText.TURN_ON)
                        Spacer(Modifier.navigationBarsPadding())
                    }
                }
                }
            }
        }
        ToastHost(toast, Modifier.align(Alignment.BottomCenter).navigationBarsPadding())
    }

    when (dialog) {
        "excluded" -> ExcludedAppsDialog(vm, settings) { dialog = null }
        "popupapps" -> PopupAppsDialog(vm, settings) { dialog = null } // PROTOCOL 33
        "othernotifs" -> OtherNotificationsSheet(vm, settings) { dialog = null }
        "whatsnew" -> WhatsNewSheet(appVersion(context)) { dialog = null }
        "licences" -> LicencesSheet { dialog = null }
        "pairphone" -> PairPhoneDialog(vm, onScan = { dialog = null; onScan() }) { dialog = null }
        "guide" -> {
            val news = remember { Releases.upTo(loadReleases(context), appVersion(context)).take(1) }
            GuideDialog(news, { dialog = null }, onPermissions = { dialog = null; onPermissions() }, onPractice = { dialog = "practice" })
        }
        "practice" -> PracticeDialog(onSettings = { id -> dialog = null; query = ""; open(id, null, true) }) { dialog = null }
        "name" -> TextDialog(
            "Phone name", "Name", settings.phoneName, "Save",
            onConfirm = { vm.setPhoneName(it); dialog = null }, onDismiss = { dialog = null },
            keyboard = KeyboardOptions(capitalization = KeyboardCapitalization.Words),
        )
        else -> dialog?.takeIf { it.startsWith("unpair:") }?.let { d -> settings.agent(d.removePrefix("unpair:")) }?.let { a ->
            ConfirmDialog(
                "Unpair ${a.name}?", "Unpair", onConfirm = { vm.removeAgent(a.id, a.name); dialog = null }, onDismiss = { dialog = null },
                text = "This phone forgets its pairing with ${a.name}. To use it again, pair it from the PC's “Pair a device”.",
            )
        }
    }
}

/** The first page: search, then the categories in their groups, or the search results. */
@Composable
private fun CategoryList(
    vm: MainViewModel, settings: SettingsData, list: LazyListState, query: String, onQuery: (String) -> Unit,
    open: (String, String?, Boolean) -> Unit, onBack: () -> Unit, simple: Boolean, onPick: (Boolean) -> Unit,
    howTos: Map<String, dev.orbit.shared.HowToText>, onTurnOff: () -> Unit, off: Set<String> = emptySet(),
) {
    val c = Orbit.colors
    val context = LocalContext.current
    val results = remember(query) { SettingsCats.search(query) }
    val orbitOff by vm.orbitOff.collectAsStateWithLifecycle()
    val powerBusy by vm.powerBusy.collectAsStateWithLifecycle()
    val values = rememberCatValues(vm, settings)
    // Search finds every setting; one only Advanced shows says so quietly and opens there.
    val inAdvanced = "In Advanced" to c.faint
    // A setting of a feature turned off is still found: it says so and opens Features.
    val turnedOff = dev.orbit.shared.Features.TURNED_OFF to c.faint
    val featureOff = { i: dev.orbit.shared.SettingsSearch.Item -> !SettingsCats.itemOn(i, off) }
    Column(Modifier.fillMaxSize().imePadding()) {
        ScreenHeader("Settings", "Orbit ${remember { appVersion(context) }}", onBack = onBack)
        SettingsViewSwitch(simple, onPick)
        SearchField(query, onQuery) {
            results.firstOrNull()?.let { (k, items) ->
                val first = items.firstOrNull()
                // A setting of a feature turned off opens its page, which shows the switch.
                if (first != null && featureOff(first)) open(k.id, null, false)
                else open(k.id, first?.target, if (first != null) !first.simple else SettingsCats.onlyAdvanced(k.id, off))
            }
        }
        LazyColumn(
            Modifier.fillMaxSize(), state = list,
            contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 0.dp, bottom = 48.dp),
        ) {
            if (query.isBlank()) {
                // Turn Orbit off / on: the first thing here, in Simple and Advanced (not a feature, always there).
                item(key = "power") {
                    Column(Modifier.padding(top = 12.dp)) {
                        OrbitPowerPanel(orbitOff, powerBusy, onTurnOff, onTurnOn = { vm.setOrbitOff(false) }, Modifier)
                    }
                }
                // Features: right below, in Simple and Advanced (not a category: it has no settings of its own).
                item(key = "features") {
                    Column {
                        Spacer(Modifier.height(16.dp))
                        Panel {
                            val count = remember(off) { loadFeatures(context).count { it.id !in off } to loadFeatures(context).size }
                            CatRow("Features", R.drawable.ic_sparkles, "${count.first} of ${count.second} on" to c.muted) {
                                open(SettingsCats.FEATURES, null, false)
                            }
                        }
                    }
                }
                // The feature pages aren't listed here: Features lists them.
                SettingsCats.GROUPS.filter { it != SettingsCats.PAGES }.forEach { g ->
                    // Simple leaves out a category with nothing Simple, and a heading with no category left.
                    val cats = SettingsCats.ALL.filter { it.id !in SettingsCats.TOP && it.group == g && SettingsCats.catShown(it.id, off) && (!simple || SettingsCats.hasSimple(it.id, off)) }
                    if (cats.isNotEmpty()) item(key = "group:$g") {
                        Column {
                            if (g.isEmpty() || g == "end") Spacer(Modifier.height(16.dp)) else SectionLabel(g)
                            Panel {
                                cats.forEachIndexed { i, k ->
                                    if (i > 0) Divider()
                                    CatRow(k.label, k.icon, values[k.id]) { open(k.id, null, false) }
                                }
                            }
                        }
                    }
                }
            } else if (results.isEmpty()) {
                item(key = "none") {
                    Text("No settings match “${query.trim()}”.", style = MaterialTheme.typography.bodyMedium, color = c.muted,
                        modifier = Modifier.padding(horizontal = 4.dp, vertical = 16.dp))
                }
            } else results.forEach { (k, items) ->
                item(key = "hit:${k.id}") {
                    Column {
                        SectionLabel(if (k.id == SettingsCats.ORBIT_OFF && orbitOff) "Turn Orbit on" else k.label)
                        Panel {
                            if (items.isEmpty()) {
                                if (!SettingsCats.catShown(k.id, off)) {
                                    CatRow(k.label, k.icon, turnedOff) { open(if (SettingsCats.isPage(k.id)) k.id else SettingsCats.FEATURES, null, false) }
                                } else {
                                    val advanced = SettingsCats.onlyAdvanced(k.id, off)
                                    CatRow(k.label, k.icon, if (advanced && simple) inAdvanced else values[k.id]) { open(k.id, null, advanced) }
                                }
                            }
                            items.forEachIndexed { i, it ->
                                if (i > 0) Divider()
                                // The how line under each result (HowToCard.kt), in the small text style.
                                // While Orbit is off, its row is found as what it does now.
                                val label = if (it.id == "orbit-off" && orbitOff) "Turn Orbit on" else it.label
                                if (featureOff(it)) CatRow(label, k.icon, turnedOff, howTos[it.id]?.how) { open(k.id, null, false) }
                                else CatRow(label, k.icon, if (!it.simple && simple) inAdvanced else null, howTos[it.id]?.how) { open(k.id, it.target, !it.simple) }
                            }
                        }
                    }
                }
            }
            item(key = "end") { Spacer(Modifier.navigationBarsPadding()) }
        }
    }
}

/** A category (or search result) row: icon, label, [sub] (a result's how line), current value, chevron. */
@Composable
private fun CatRow(label: String, icon: Int, value: Pair<String, Color>?, sub: String? = null, onClick: () -> Unit) {
    val c = Orbit.colors
    SettingRow(label, sub, onClick, icon = icon, trailing = {
        Row(verticalAlignment = Alignment.CenterVertically) {
            value?.let { (text, color) ->
                Text(text, style = MaterialTheme.typography.bodySmall, color = color, maxLines = 1, overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.widthIn(max = 140.dp))
                Spacer(Modifier.width(6.dp))
            }
            Glyph(R.drawable.ic_chevron_right, c.muted, 16.dp)
        }
    })
}

/** "Search settings": the palette's pill field. Enter opens the first match. */
@Composable
private fun SearchField(query: String, onQuery: (String) -> Unit, onGo: () -> Unit) {
    val c = Orbit.colors
    Row(
        Modifier.padding(horizontal = 16.dp, vertical = 4.dp).fillMaxWidth().heightIn(min = 48.dp).clip(PillShape).background(c.surface)
            .padding(start = 16.dp, end = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Glyph(R.drawable.ic_search, c.muted, 18.dp)
        Spacer(Modifier.width(12.dp))
        Box(Modifier.weight(1f)) {
            if (query.isEmpty()) Text("Search settings", style = MaterialTheme.typography.bodyLarge, color = c.faint, maxLines = 1)
            BasicTextField(
                query, onQuery, Modifier.fillMaxWidth().semantics { contentDescription = "Search settings" },
                singleLine = true, textStyle = MaterialTheme.typography.bodyLarge.copy(color = c.text), cursorBrush = SolidColor(c.text),
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search, autoCorrectEnabled = false),
                keyboardActions = KeyboardActions(onSearch = { onGo() }),
            )
        }
        if (query.isNotEmpty()) IconBtn(R.drawable.ic_close, "Clear search", { onQuery("") })
        else Spacer(Modifier.size(48.dp))
    }
}

/** The few current values the list shows next to a category (theme, paired count, lock…), like the desktop. */
@Composable
private fun rememberCatValues(vm: MainViewModel, settings: SettingsData): Map<String, Pair<String, Color>> {
    val c = Orbit.colors
    val context = LocalContext.current
    val prefs = remember { UiPrefs.get(context) }
    val theme by prefs.theme.collectAsStateWithLifecycle()
    val phones by vm.phoneStore.data.collectAsStateWithLifecycle()
    val (allowed, total) = rememberPermissionSummary()
    val muted = c.muted
    val paired = settings.agents.size + phones.phones.size
    return mapOf(
        SettingsCats.GENERAL to (settings.phoneName to muted),
        SettingsCats.LOOK to (when (theme) { UiPrefs.THEME_DARK -> "Dark"; UiPrefs.THEME_LIGHT -> "Light"; else -> "System" } to muted),
        SettingsCats.PAIRED to ((if (paired == 0) "None" else "$paired paired") to muted),
        SettingsCats.PERMS to (if (allowed >= total) "All allowed" to muted else "$allowed of $total" to c.warn),
        SettingsCats.LOCK to ((if (!settings.appLock) "Off" else if (settings.lockActions) "On · actions too" else "On") to muted),
        SettingsCats.ABOUT to (remember { appVersion(context) } to muted),
    )
}

/** One category's or feature page's settings: its blocks (SettingsBlocks.kt), the section composables they always were. */
@Composable
private fun CategoryPage(
    id: String, vm: MainViewModel, state: OrbitState, settings: SettingsData, onShowSsid: (Boolean) -> Unit,
    onScan: () -> Unit, onAdd: () -> Unit, onRunSetup: () -> Unit, onPermissions: () -> Unit, dialog: (String) -> Unit,
) {
    if (id == SettingsCats.PERMS) LaunchedEffect(Unit) { onPermissions() } // its own screen; the list opens it directly
    SettingsBlocks.of(id).forEach { b -> BlockView(b, vm, state, settings, onShowSsid, onScan, onAdd, onRunSetup, dialog) }
}

/** One block, drawn as its section drew it before features had pages. */
@Composable
private fun BlockView(
    b: Block, vm: MainViewModel, state: OrbitState, settings: SettingsData, onShowSsid: (Boolean) -> Unit,
    onScan: () -> Unit, onAdd: () -> Unit, onRunSetup: () -> Unit, dialog: (String) -> Unit,
) {
    val c = Orbit.colors
    val context = LocalContext.current
    val chevron: @Composable () -> Unit = { Glyph(R.drawable.ic_chevron_right, c.muted, 16.dp) }
    when (b) {
        Block.GENERAL -> {
            Panel {
                SettingRow("Name", settings.phoneName, { dialog("name") }, icon = R.drawable.ic_phone,
                    trailing = { Glyph(R.drawable.ic_edit, c.muted, 16.dp) })
                IndexedRow("Share battery and network") {
                Divider()
                SettingRow("Share battery and network", "Your other devices see this phone's battery and network",
                    { vm.setReportEnabled(!settings.reportEnabled) }) { OrbitSwitch(settings.reportEnabled, vm::setReportEnabled) }
                }
                IndexedRow("Show Wi-Fi name") {
                Divider()
                SettingRow("Show Wi-Fi name", "Shows which Wi-Fi this phone is on. Needs location access", { onShowSsid(!settings.showSsid) }) {
                    OrbitSwitch(settings.showSsid, onShowSsid)
                }
                }
            }
            SectionLabel("Background & battery")
            Panel { BackgroundPanel(vm, settings) }
            IndexedRow("Widget devices") {
            SectionLabel("Widget devices")
            Panel { WidgetDevices(vm, state, settings) }
            }
        }
        Block.LOOK -> {
            val prefs = remember { UiPrefs.get(context) }
            val theme by prefs.theme.collectAsStateWithLifecycle()
            val reduce by prefs.reduceMotion.collectAsStateWithLifecycle()
            Panel {
                Row(Modifier.then(settingHighlight("Theme")).fillMaxWidth().padding(12.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    listOf(UiPrefs.THEME_SYSTEM to "System", UiPrefs.THEME_DARK to "Dark", UiPrefs.THEME_LIGHT to "Light").forEach { (tid, label) ->
                        Box(Modifier.weight(1f)) { TextChip(label, selected = theme == tid) { prefs.setTheme(tid) } }
                    }
                }
                IndexedRow("Reduce motion") {
                Divider()
                SettingRow("Reduce motion", "Fades instead of moving animations. Also follows Android's Remove animations",
                    { prefs.setReduceMotion(!reduce) }) { OrbitSwitch(reduce) { prefs.setReduceMotion(it) } }
                }
                Divider()
                HomeLookRow(prefs)
            }
        }
        Block.PAIR -> {
            Panel {
                SettingRow("Scan a pairing code", "A PC's or your other phone's QR code", onScan, icon = R.drawable.ic_scan, trailing = chevron)
                Divider()
                SettingRow(
                    "Show this phone's code", if (PhoneTls.supported) "Pair your other phone with this one" else "Needs Android 10 or newer on both phones",
                    if (PhoneTls.supported) ({ dialog("pairphone") }) else null, icon = R.drawable.ic_qr, trailing = chevron,
                )
                IndexedRow("Add a device") {
                Divider()
                SettingRow("Add a device", "Bluetooth, a tag, or any device by its address", onAdd, icon = R.drawable.ic_plus, trailing = chevron)
                }
            }
            Hint("On a PC: open Orbit → Pair a device, then scan its code here.")
        }
        Block.PAIRED -> {
            SectionLabel("Paired PCs")
            Panel {
                if (settings.agents.isEmpty()) SettingRow("No PCs paired", "Open Orbit on your PC → Pair a device")
                settings.agents.forEachIndexed { i, a ->
                    if (i > 0) Divider()
                    val d = state.device(a.id)
                    val err = state.agentErrors[a.id]
                    Row(Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(start = 12.dp, end = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                        if (d != null) OrbitRing(d, 40.dp) else Glyph(R.drawable.ic_pc, c.muted, 20.dp)
                        Spacer(Modifier.width(12.dp))
                        Column(Modifier.weight(1f)) {
                            Text(a.name, style = MaterialTheme.typography.titleSmall, color = c.text)
                            Text(
                                listOfNotNull(
                                    err ?: if (d?.online == true) "Online" else "Offline",
                                    d?.trust?.let { "Trust: " + trustLabel(it) },
                                ).joinToString(" · "),
                                style = MaterialTheme.typography.bodySmall, color = if (err != null) c.bad else c.muted,
                            )
                        }
                        IconBtn(R.drawable.ic_trash, "Unpair ${a.name}", { dialog("unpair:${a.id}") })
                    }
                }
                Divider()
                Row(Modifier.fillMaxWidth().padding(12.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    PrimaryButton("Pair a PC", onScan, Modifier.weight(1f), icon = R.drawable.ic_qr)
                    GhostButton("Add device", onAdd, Modifier.weight(1f), icon = R.drawable.ic_plus)
                }
            }
            PhoneLinkSection(vm, state, onScan) // PHONE-LINK 2–4
            if (state.hiddenDevices.isNotEmpty() && settingShown("Hidden devices")) {
                SectionLabel("Hidden devices")
                Panel {
                    state.hiddenDevices.forEachIndexed { i, d ->
                        if (i > 0) Divider()
                        SettingRow(d.name, Kinds.label(d.kind), icon = Kinds.icon(d.kind)) { TextBtn("Show", { vm.setHidden(d, false) }) }
                    }
                }
            }
        }
        // Calls & notifications' module rows: each module's switch is its page's switch now; its details are here.
        Block.TELEPHONY -> Panel { TelephonyPanel(vm, settings) }
        Block.PAUSE_ON_CALL -> IndexedRow("Pause PC media on incoming call") { Panel { PauseOnCallRow(vm, settings) } }
        Block.NOTIFICATION_SYNC -> Panel { NotificationSyncPanel(vm, settings) { dialog("excluded") } }
        Block.REMOTE_HINT -> Hint("Open a PC and tap Remote. The PC asks before the first session unless you allowed it there.")
        Block.OTHER_NOTIFICATIONS -> {
            // PROTOCOL 33: what other devices send, whatever this phone sends
            IndexedRow("Notifications from other devices", "Notifications in Orbit") {
            SectionLabel("From your other devices")
            Panel { OtherNotificationsPanel(vm, settings, onAllowed = { dialog("popupapps") }, onList = { dialog("othernotifs") }) }
            }
        }
        Block.SYNC -> SyncSection(vm, settings, label = false) // docs/SYNC.md §1
        Block.HOME_WIFI -> {
            // ---- Smart triggers (PROTOCOL 26) ----
            IndexedRow("Home Wi-Fi") {
            SectionLabel("Automation")
            Panel { HomeWifiRow(settings) }
            }
            // ---- end Smart triggers ----
        }
        Block.PC_MEDIA -> {
            // Simple shows it too while a screenshot or photo choice still waits for its permission.
            val tick = rememberResumeTick()
            val waiting = remember(tick, settings.shotTargets, settings.photoPcs) {
                (settings.shotTargets.isNotEmpty() && !ScreenshotWatcher.hasPermission(context)) ||
                    (settings.photoPcs.isNotEmpty() && !PhonePhotos.hasPermission(context))
            }
            // Two pages share it: the screenshot rows' attention counts only where they are drawn.
            val shotsHere = LocalSettingsView.current?.let { !SettingsCats.elsewhere(it.cat, "Send new screenshots to") } ?: true
            IndexedRow("Send new screenshots to", "Receive screenshots", "Share photos with", "Always allowed", attention = waiting && shotsHere) {
            PcMediaSection(settings) // PROTOCOL 29.5: screenshots, "Always allow"; each page draws its own rows
            }
        }
        Block.ALERTS -> Panel {
            AlertsPanel(vm, state, settings)
            // Location matters here for left-behind alerts: Simple shows it while they are on without it.
            val tick = rememberResumeTick()
            val noLocation = remember(tick) { !Locator.hasPermission(context) }
            IndexedRow("Location", attention = settings.leftBehindAll && noLocation) {
            Divider()
            LocationPanel()
            }
        }
        Block.CALENDAR -> CalendarSection(settings, label = false, switch = false) // PROTOCOL 25.1
        Block.AGENT_CALLS -> AgentCallsSection(label = false) // docs/NOTES.md 6 "calls"
        Block.CONNECTIONS -> Panel { ConnectionsPanel(vm, state, settings) }
        Block.LOCK -> Panel { LockPanel(vm, settings) }
        Block.SCREEN_VIEW -> {
            val labs by vm.labsScreen.collectAsStateWithLifecycle()
            IndexedRow("Screen view & control") { Panel {
                SettingRow(
                    "Screen view & control", if (labs) "On for a paired PC · open that PC here to see its screen" else "Off · turn it on in Orbit on your PC (Settings → Screen sharing)",
                    icon = R.drawable.ic_pc,
                ) { Tag(if (labs) "On" else "Off", if (labs) c.live else c.muted) }
                Hint("Experimental. Each session still asks on the PC unless you chose “Always allow” there.")
            } }
        }
        Block.ADB -> {
            IndexedRow("Use this phone from your PC") {
            SectionLabel("Use this phone from your PC")
            Panel { AdbHelpPanel(state) }
            }
        }
        Block.ABOUT -> {
            Panel {
                SettingRow("Orbit ${remember { appVersion(context) }}", settings.phoneId.ifEmpty { null }, icon = R.drawable.ic_orbit)
                Divider()
                SettingRow("Tour and what's new", "This version's news, a short tour and Quick start", { dialog("guide") }, icon = R.drawable.tour_sparkles)
                Divider()
                // Practice.kt: a few real things to try, each one put back after. An action, not a setting: not indexed.
                SettingRow("Practice", "Get to know Orbit: a few real things to try, each one put back after", { dialog("practice") },
                    icon = R.drawable.tour_list_checks)
                IndexedRow("All release notes") {
                Divider()
                SettingRow("All release notes", "Every version's changes", { dialog("whatsnew") }, icon = R.drawable.ic_orbit)
                }
                IndexedRow("Open-source licences") {
                Divider()
                SettingRow("Open-source licences", "Orbit's licence, its source code and third-party notices", { dialog("licences") }, icon = R.drawable.ic_file)
                }
                IndexedRow("Privacy") {
                Divider()
                SettingRow("Privacy", "What Orbit keeps, where, and what leaves your devices", { openPrivacy(context) }, icon = R.drawable.tour_shield)
                }
                IndexedRow("Run setup again") {
                Divider()
                SettingRow("Run setup again", "Go through welcome and pairing again", onRunSetup, icon = R.drawable.ic_restart)
                }
            }
        }
    }
}

/** Checkbox list; order = widget order (checked first, movable). Empty selection = every visible device. */
@Composable
private fun WidgetDevices(vm: MainViewModel, state: OrbitState, settings: SettingsData) {
    val c = Orbit.colors
    val visible = state.visible
    val selected = settings.widgetDeviceIds.filter { id -> visible.any { it.id == id } }
    val explicit = selected.isNotEmpty()
    val effective = if (explicit) selected else visible.map { it.id }
    val rows: List<Device> = effective.mapNotNull { state.device(it) } + visible.filter { it.id !in effective }
    Text(
        if (explicit) "The widget (the first one when it's small) shows these, in this order."
        else "Showing every device. Uncheck some to choose and order them.",
        style = MaterialTheme.typography.bodySmall, color = c.muted, modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 12.dp, bottom = 4.dp),
    )
    rows.forEach { d ->
        val idx = effective.indexOf(d.id)
        val checked = idx >= 0
        val toggle: (Boolean) -> Unit = { on -> vm.setWidgetDeviceIds(if (on) effective + d.id else effective - d.id) }
        Row(
            Modifier.fillMaxWidth().heightIn(min = 48.dp).toggleable(checked, role = Role.Checkbox, onValueChange = toggle).padding(horizontal = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(Modifier.size(48.dp), contentAlignment = Alignment.Center) { OrbitCheckbox(checked, null) }
            Text(d.name, style = MaterialTheme.typography.bodyMedium, color = if (checked) c.text else c.muted, maxLines = 1, modifier = Modifier.weight(1f))
            if (checked) {
                IconBtn(R.drawable.ic_chevron_right, "Move ${d.name} up", { vm.setWidgetDeviceIds(effective.move(idx, -1)) }, Modifier.rotate(-90f), enabled = idx > 0)
                IconBtn(R.drawable.ic_chevron_right, "Move ${d.name} down", { vm.setWidgetDeviceIds(effective.move(idx, 1)) }, Modifier.rotate(90f), enabled = idx < effective.lastIndex)
            }
        }
    }
    if (explicit) Row(Modifier.padding(start = 6.dp, bottom = 4.dp)) { TextBtn("Show all devices", { vm.setWidgetDeviceIds(emptyList()) }, c.muted) }
}

/**
 * Turns module [id] on or off the one way there is: on shows its prominent disclosure (Disclosure.kt) and asks for what
 * it's missing, then notification access when it needs it; off just turns it off. ModuleRow and the Features page
 * (FeaturesPage.kt) both use it, so a feature turned on leads into the flow it always had.
 */
@Composable
fun rememberModuleSetter(vm: MainViewModel, id: String, title: String): (Boolean) -> Unit {
    // SMS, calls and notification access show their prominent disclosure (Disclosure.kt) before Android asks.
    val disclose = rememberDisclosureGate()
    var skipped by remember { mutableStateOf(false) }
    // Mirroring needs notification access: a system settings screen, not a runtime permission.
    val listenerPage: () -> Unit = {
        if (id == ModuleIds.NOTIFICATIONS && !vm.repo.notificationAccessGranted()) disclose.openNotificationAccess()
    }
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { res ->
        vm.setModule(id, true)
        if (skipped || res.values.any { !it }) vm.toast("$title is on · some permissions were not allowed", false) else vm.toast("$title is on")
        listenerPage()
    }
    val set: (Boolean) -> Unit = { want ->
        if (!want) vm.setModule(id, false)
        else {
            val missing = vm.repo.missingPermissionsFor(id)
            if (missing.isEmpty()) { vm.setModule(id, true); listenerPage() }
            else disclose.request(missing.toTypedArray()) { ok ->
                skipped = ok.size < missing.size
                launcher.launch(ok)
            }
        }
    }
    return set
}
