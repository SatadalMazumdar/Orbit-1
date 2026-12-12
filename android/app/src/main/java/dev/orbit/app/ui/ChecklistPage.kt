// SPDX-License-Identifier: GPL-3.0-or-later
@file:OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)

package dev.orbit.app.ui

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import dev.orbit.app.R
import dev.orbit.shared.Checklist
import dev.orbit.shared.ChecklistPart
import dev.orbit.shared.ChecklistStep
import dev.orbit.shared.Checklists
import dev.orbit.shared.Markdown
import dev.orbit.shared.MdTarget
import java.time.Instant

// Checklists in Orbit Notes (docs/NOTES.md, Checklists; shared/Checklist.kt): the full page a checklist note opens in.

/** What the checklist page can do; every change is an ordinary edit of the note (saved here, queued for the PCs). */
internal class ChecklistActions(
    /** Tick ([done] true) or untick [step]. */
    val step: (step: ChecklistStep, done: Boolean) -> Unit,
    val add: (String) -> Unit,
    /** "Remove now" when all is done: to the vault's trash at once. */
    val removeNow: () -> Unit,
    /** "Remove": asks first. */
    val remove: () -> Unit,
    /** "Keep" when all is done: kept until deleted (`keep: 0`). */
    val keep: () -> Unit,
    /** "Keep longer": 7 more days, or until deleted. */
    val keepLonger: () -> Unit,
    val editAsNote: () -> Unit,
)

/**
 * The page: title; who made it · progress · when it goes; a progress bar; the intro; the steps in their order (the
 * whole row ticks a step, done ones stay in place struck through); "Add a step"; "All done" with Remove now and Keep;
 * then Edit as note, Keep longer, Remove. [waiting]: the note's edit hasn't reached a PC yet (said after the summary).
 */
@Composable
internal fun ChecklistPage(
    title: String, list: Checklist, now: Instant, waiting: String?, listState: LazyListState, actions: ChecklistActions,
    picture: @Composable (MdTarget.Picture) -> Unit, onLink: (MdTarget) -> Unit,
) {
    val c = Orbit.colors
    val reduced = Orbit.reducedMotion
    // "Keep" on the All done card: kept until deleted, and the card goes at once (before the edit is read back).
    var kept by rememberSaveable(title) { mutableStateOf(false) }
    var adding by rememberSaveable(title) { mutableStateOf("") }
    // The intro comes without its first "# heading" (Checklists.parse): the title is shown above.
    val intro = remember(list.intro) { Markdown.parse(list.intro) }
    val texts = remember(list.parts) { list.parts.map { (it as? ChecklistPart.Text)?.let { t -> Markdown.parse(t.markdown) } } }
    val total = list.total
    val share by animateFloatAsState(if (total == 0) 0f else list.done.toFloat() / total, tween(if (reduced) 0 else 260), label = "progress")

    LazyColumn(Modifier.fillMaxSize(), state = listState, contentPadding = PaddingValues(start = 20.dp, end = 20.dp, top = 4.dp, bottom = 96.dp)) {
        item("title") {
            Text(title, style = MaterialTheme.typography.headlineMedium, color = c.text, modifier = Modifier.semantics { heading() })
        }
        item("summary") {
            Text(
                listOfNotNull(Checklists.summary(list, now), waiting).joinToString(" · "),
                style = MaterialTheme.typography.bodySmall, color = if (waiting != null) c.warn else c.muted,
                modifier = Modifier.padding(top = 4.dp, bottom = 12.dp).semantics { liveRegion = LiveRegionMode.Polite },
            )
        }
        if (total > 0) item("bar") {
            LinearProgressIndicator(
                { share }, Modifier.fillMaxWidth().padding(bottom = 16.dp).height(6.dp).clearAndSetSemantics {},
                color = if (list.allDone) c.live else c.text, trackColor = c.line, strokeCap = StrokeCap.Round, gapSize = 0.dp, drawStopIndicator = {},
            )
        }
        if (intro.isNotEmpty()) {
            markdownItems(intro, emptyList(), picture = picture, key = "intro", onLink = onLink)
            item("intro-gap") { Spacer(Modifier.height(16.dp)) }
        }
        list.parts.forEachIndexed { i, part ->
            when (part) {
                is ChecklistPart.Step -> item("s${part.step.index}") {
                    Box(Modifier.padding(bottom = 8.dp)) { StepRow(part.step, total, actions.step, onLink) }
                }
                is ChecklistPart.Text -> {
                    markdownItems(texts[i].orEmpty(), emptyList(), picture = picture, key = "t$i-", onLink = onLink)
                    item("t$i-gap") { Spacer(Modifier.height(12.dp)) }
                }
            }
        }
        if (total == 0) item("none") {
            Text("No steps yet. Add the first one below.", style = readingStyle(), color = c.faint, modifier = Modifier.padding(bottom = 12.dp))
        }
        if (list.allDone && !kept && list.keep != 0) item("done") {
            Column(
                Modifier.fillMaxWidth().padding(top = 8.dp, bottom = 12.dp).clip(CardShape).background(c.surface).padding(16.dp)
                    .semantics(mergeDescendants = false) { liveRegion = LiveRegionMode.Polite },
            ) {
                Text("All done", style = MaterialTheme.typography.titleMedium, color = c.text, modifier = Modifier.semantics { heading() })
                Spacer(Modifier.height(4.dp))
                Text("Remove it now, or keep it until you delete it.", style = MaterialTheme.typography.bodyMedium, color = c.muted)
                Spacer(Modifier.height(12.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    PrimaryButton("Remove now", actions.removeNow, icon = R.drawable.ic_trash)
                    GhostButton("Keep", { kept = true; actions.keep() })
                }
            }
        }
        item("add") {
            fun add() {
                val t = adding.trim()
                if (t.isEmpty()) return
                adding = ""
                actions.add(t)
            }
            Box(Modifier.padding(top = 4.dp)) {
                NotesInput(
                    adding, { adding = it }, "Add a step", R.drawable.ic_plus, action = ImeAction.Done, onAction = ::add,
                    trailing = { IconBtn(R.drawable.ic_send, "Add the step", ::add, tint = c.text, enabled = adding.isNotBlank()) },
                )
            }
        }
        item("more") {
            FlowRow(Modifier.fillMaxWidth().padding(top = 12.dp), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                TextBtn("Edit as note", actions.editAsNote, c.muted)
                if (list.expires != null) TextBtn("Keep longer", actions.keepLonger, c.muted)
                TextBtn("Remove", actions.remove, c.danger)
            }
        }
    }
}

/** One step: at least 56 dp, the whole row ticks it; TalkBack reads "Step 3 of 7, Pair the phone", "done" / "not done". */
@Composable
private fun StepRow(step: ChecklistStep, total: Int, onStep: (ChecklistStep, Boolean) -> Unit, onLink: (MdTarget) -> Unit) {
    val c = Orbit.colors
    val body = readingStyle()
    val text = inlineMarkdown(step.text, onLink)
    val said = "Step ${step.index + 1} of $total, ${step.text}" + if (step.note.isNotBlank()) ". ${step.note.replace('\n', ' ')}" else ""
    Row(
        Modifier.fillMaxWidth().heightIn(min = 56.dp).clip(TileShape).background(c.surface)
            .toggleable(step.done, role = Role.Checkbox) { onStep(step, it) }
            .semantics { contentDescription = said; stateDescription = if (step.done) "done" else "not done" }
            .padding(horizontal = 14.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier.size(24.dp).clip(RoundedCornerShape(7.dp))
                .then(if (step.done) Modifier.background(c.live) else Modifier.border(1.5.dp, c.muted, RoundedCornerShape(7.dp))),
            contentAlignment = Alignment.Center,
        ) { if (step.done) Glyph(R.drawable.ic_check, c.bg, 16.dp) }
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f).clearAndSetSemantics {}) {
            Text(text, style = if (step.done) body.copy(color = c.muted, textDecoration = TextDecoration.LineThrough) else body)
            if (step.note.isNotBlank()) {
                Spacer(Modifier.height(2.dp))
                Text(step.note, style = MaterialTheme.typography.bodySmall, color = if (step.done) c.faint else c.muted)
            }
        }
    }
}
