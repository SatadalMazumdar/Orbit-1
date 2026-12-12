// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import java.time.Duration
import java.time.Instant
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.temporal.ChronoUnit

// Checklists in Orbit Notes (docs/NOTES.md, Checklists): a note an AI agent (or the person) made to follow step by
// step, kept for a few days. It is an ordinary note, so sync, Obsidian and the note tools keep working:
//
//   ---
//   type: checklist
//   made: 2026-12-12T13:40:00Z   (RFC 3339, when it was made)
//   by: Claude Code              (who made it: an agent's name, or "You")
//   keep: 7                      (days it is kept after `made`; 0 = until deleted)
//   ---
//   An optional intro.
//
//   - [ ] First step
//     A line indented under a step is that step's note.
//   - [x] Second step
//
// The same rules as the PC (agent/internal/vault/checklist.go, web/ui/src/lib/checklist.ts); the cases every reader
// must agree on are in agent/web/ui/src/lib/shared/checklist-cases.json:
//   - A step is a task line with no indent (`-`, `*` or `+`, then `[ ]`, `[x]` or `[X]`), outside a code fence.
//   - Its note: the lines after it indented by 2 spaces (or a tab) or more, blank lines included, up to a line that is
//     neither indented nor blank. An indented task line is note text. The note loses its common indent.
//   - Anything else is text, shown in its place; a leading `# heading` of the intro is not shown (the title is).
//   - `made`: RFC 3339; a bare date or a time without a zone is UTC.
//
// Pure logic: reading one, when it goes, and the three edits the phone makes (tick a step, add a step, change `keep`),
// each changing only what it means to change. The view is app/ui/ChecklistPage.kt.

/**
 * One step: [index] = its place among the steps (0 = the first); [line] = its line in the whole note (front matter
 * included), which [Checklists.setStep] edits. [note]: its indented lines, without their common indent.
 */
data class ChecklistStep(val index: Int, val text: String, val done: Boolean, val note: String = "", val line: Int = -1)

/** The body after the intro, in order: steps, and any other text between them (shown as it is). */
sealed interface ChecklistPart {
    data class Text(val markdown: String) : ChecklistPart
    data class Step(val step: ChecklistStep) : ChecklistPart
}

data class Checklist(
    /** When it was made; null = missing or unreadable (then it is kept: never removed by guesswork). */
    val made: Instant?,
    /** Who made it ("Claude Code", "You"); "" = not said. */
    val by: String,
    /** Days it is kept after [made]; 0 = until deleted; null = missing or unreadable (kept). */
    val keep: Int?,
    /** Markdown before the first step ("" = none). */
    val intro: String,
    val parts: List<ChecklistPart>,
) {
    val steps: List<ChecklistStep> = parts.mapNotNull { (it as? ChecklistPart.Step)?.step }
    val done: Int get() = steps.count { it.done }
    val total: Int get() = steps.size
    val allDone: Boolean get() = total > 0 && done == total

    /** When it goes; null = it is kept until deleted (keep 0, or `made` / `keep` missing or unreadable). */
    val expires: Instant? get() {
        val k = keep ?: return null
        val m = made ?: return null
        return if (k <= 0) null else m.plus(Duration.ofDays(k.toLong()))
    }

    /** Whether it has gone at [at]: never shown again, and removed (to the vault's trash) by any device. */
    fun expired(at: Instant): Boolean = expires?.let { !at.isBefore(it) } ?: false
}

object Checklists {
    const val FOLDER = "Checklists"
    const val TYPE = "checklist"
    /** "Keep longer": this many more days. */
    const val MORE_DAYS = 7

    /** Whether [content] (a whole note, or its start) is a checklist: front matter `type: checklist`. */
    fun isChecklist(content: String): Boolean = props(content)["type"]?.equals(TYPE, ignoreCase = true) == true

    /** [content] read as a checklist; null when it isn't one. */
    fun parse(content: String): Checklist? {
        val p = props(content)
        if (p["type"]?.equals(TYPE, ignoreCase = true) != true) return null
        val made = parseMade(p["made"])
        val keep = p["keep"]?.toIntOrNull()?.takeIf { it >= 0 }
        val lines = scan(content)
        val intro = StringBuilder()
        val parts = mutableListOf<ChecklistPart>()
        val text = StringBuilder()
        fun flush() {
            val t = text.toString().trim('\n')
            if (t.isNotBlank()) parts += ChecklistPart.Text(t)
            text.clear()
        }
        for (l in lines) {
            when (l) {
                is Line.Text -> (if (l.beforeSteps) intro else text).append(l.text).append('\n')
                is Line.Step -> { flush(); parts += ChecklistPart.Step(ChecklistStep(l.index, l.text, l.done, l.note, l.at)) }
            }
        }
        flush()
        // A first `# heading` is the note's title, shown above already.
        val shown = intro.toString().trim('\n').replace(introHeading, "").trim('\n')
        return Checklist(made, p["by"].orEmpty(), keep, shown.takeIf { it.isNotBlank() }.orEmpty(), parts)
    }

    /** `made`: RFC 3339 (any offset); a bare date or a time without a zone counts as UTC. Null when unreadable. */
    internal fun parseMade(s: String?): Instant? {
        val t = s?.trim().orEmpty()
        if (t.isEmpty()) return null
        return runCatching { OffsetDateTime.parse(t).toInstant() }.getOrNull()
            ?: runCatching { LocalDateTime.parse(t.replaceFirst(' ', 'T')).toInstant(ZoneOffset.UTC) }.getOrNull()
            ?: runCatching { LocalDate.parse(t).atStartOfDay(ZoneOffset.UTC).toInstant() }.getOrNull()
    }

    /** [content] read as a checklist that is still live at [at]; null when it isn't a checklist or has gone. */
    fun live(content: String, at: Instant): Checklist? = parse(content)?.takeUnless { it.expired(at) }

    // ---- words ----

    /** "3 of 7 done"; "No steps yet". */
    fun progress(c: Checklist): String = if (c.total == 0) "No steps yet" else "${c.done} of ${c.total} done"

    /** For a list row: "3 of 7"; "No steps yet". */
    fun shortProgress(c: Checklist): String = if (c.total == 0) "No steps yet" else "${c.done} of ${c.total}"

    /** "From Claude Code", "Made by you"; null when nobody is named. */
    fun madeBy(c: Checklist): String? = when {
        c.by.isBlank() -> null
        c.by.equals("you", ignoreCase = true) -> "Made by you"
        else -> "From ${c.by}"
    }

    /** "Removed later today", "Removed tomorrow", "Removed in 5 days", "Kept until you delete it". */
    fun goes(c: Checklist, now: Instant, zone: ZoneId = ZoneId.systemDefault()): String {
        val end = c.expires ?: return "Kept until you delete it"
        val days = ChronoUnit.DAYS.between(now.atZone(zone).toLocalDate(), end.atZone(zone).toLocalDate())
        return when {
            days <= 0 -> "Removed later today"
            days == 1L -> "Removed tomorrow"
            else -> "Removed in $days days"
        }
    }

    /** The line under the title: "From Claude Code · 3 of 7 done · Removed in 5 days". */
    fun summary(c: Checklist, now: Instant, zone: ZoneId = ZoneId.systemDefault()): String =
        listOfNotNull(madeBy(c), progress(c), goes(c, now, zone)).joinToString(" · ")

    // ---- edits (everything else of the text stays as it is, byte for byte) ----

    /**
     * [content] with the step on [line] ([ChecklistStep.line]) done or not: only the character between its brackets
     * changes. The same text when it already is so; null when that line is no step (or, with [text], not that step
     * any more: the note changed meanwhile).
     */
    fun setStep(content: String, line: Int, done: Boolean, text: String? = null): String? {
        val step = scan(content).filterIsInstance<Line.Step>().firstOrNull { it.at == line } ?: return null
        if (text != null && step.text != text) return null
        if (step.done == done) return content
        val all = content.split("\n").toMutableList()
        val line = all[step.at]
        all[step.at] = line.substring(0, step.box) + (if (done) 'x' else ' ') + line.substring(step.box + 1)
        return all.joinToString("\n")
    }

    /**
     * [content] with a new step `- [ ] text` after the last step and its note (with that step's bullet), or after the
     * last text, a blank line between, when there is none yet. [text] becomes one line; null when nothing is left.
     */
    fun addStep(content: String, text: String): String? {
        val clean = text.replace(Regex("\\s+"), " ").trim()
        if (clean.isEmpty()) return null
        val all = content.split("\n").toMutableList()
        val last = scan(content).filterIsInstance<Line.Step>().lastOrNull()
        if (last != null) {
            val cr = if (all[last.end].endsWith("\r")) "\r" else ""
            all.add(last.end + 1, "${last.bullet} [ ] $clean$cr")
            return all.joinToString("\n")
        }
        // No step yet: after the last line that has something (never inside the front matter), a blank line between.
        val start = frontMatterLines(content)
        var at = all.size - 1
        while (at >= start && all[at].isBlank()) at--
        val cr = if (all.any { it.endsWith("\r") }) "\r" else ""
        val add = mutableListOf<String>()
        if (at >= start) add += cr
        add += "- [ ] $clean$cr"
        if (at < 0) return add.joinToString("\n") + "\n" + content
        all.addAll(at + 1, add)
        return all.joinToString("\n")
    }

    /**
     * [content] with `keep` set to [days] (0 = until deleted) in its front matter: the value of the `keep:` line
     * changes (a comment after it stays), or a `keep:` line is added at its end. Null when it has no front matter.
     */
    fun setKeep(content: String, days: Int): String? {
        require(days >= 0)
        val end = frontMatterLines(content) - 1 // the closing line
        if (end <= 0) return null
        val all = content.split("\n").toMutableList()
        for (i in 1 until end) {
            val m = keepLine.find(all[i]) ?: continue
            val key = m.groupValues[1].let { if (it.last().isWhitespace()) it else "$it " }
            all[i] = key + days + m.groupValues[3] + m.groupValues[4]
            return all.joinToString("\n")
        }
        val cr = if (all[end].endsWith("\r")) "\r" else ""
        all.add(end, "keep: $days$cr")
        return all.joinToString("\n")
    }

    /** "Keep longer · 7 more days": `keep` grows by [more]; null when it is kept anyway (or isn't a checklist). */
    fun keepLonger(content: String, more: Int = MORE_DAYS): String? {
        val c = parse(content) ?: return null
        if (c.expires == null) return null
        return setKeep(content, c.keep!! + more)
    }

    // ---- reading ----

    private val keepLine = Regex("""^(keep\s*:[ \t]*)(.*?)((?:[ \t]+#.*)?)(\r?)$""")

    /** Front matter keys → values (as [VaultLocal.props] reads them), a `# comment` after a value left out. */
    internal fun props(content: String): Map<String, String> =
        VaultLocal.props(content).associate { (k, v) -> k to v.replace(Regex("""\s+#.*$"""), "").trim().removeSurrounding("\"").removeSurrounding("'") }

    /** How many lines the front matter takes (0 = none): the body starts at that line. */
    private fun frontMatterLines(content: String): Int =
        content.split("\n").size - Markdown.body(content).split("\n").size

    private sealed interface Line {
        /** [beforeSteps]: no step came before it. */
        data class Text(val text: String, val beforeSteps: Boolean) : Line
        /**
         * At line [at] (its note runs to line [end], its last non-blank one); [box] = the index of the character
         * between the brackets; [bullet] = `-`, `*` or `+`.
         */
        data class Step(val index: Int, val text: String, val done: Boolean, val note: String, val at: Int, val end: Int, val box: Int, val bullet: String) : Line
    }

    /** A step: a task line with no indent. */
    private val stepLine = Regex("""^([-*+])[ \t]+\[([ xX])](?:[ \t]+(.*))?$""")
    private val introHeading = Regex("""^#[ \t]+[^\n]*(\n|$)""")

    /** How far [s] is indented: a space counts 1, a tab 2 (so a tab alone indents a note). */
    private fun indent(s: String): Int = s.takeWhile { it == ' ' || it == '\t' }.fold(0) { a, c -> a + if (c == '\t') 2 else 1 }

    /** The body line by line: steps (with their notes) and text; a code fence and all inside it are text. */
    private fun scan(content: String): List<Line> {
        val all = content.split("\n")
        val out = mutableListOf<Line>()
        var n = 0
        var i = frontMatterLines(content).coerceAtLeast(0)
        fun text(s: String) { out += Line.Text(s, n == 0) }
        while (i < all.size) {
            val line = all[i].trimEnd('\r')
            val fence = Markdown.fenceOf(line.trim())
            if (fence != null) {
                text(line)
                i++
                while (i < all.size && !Markdown.closes(all[i].trimEnd('\r'), fence)) text(all[i++].trimEnd('\r'))
                if (i < all.size) text(all[i].trimEnd('\r'))
                i++
                continue
            }
            val m = stepLine.find(line)
            if (m == null) { text(line); i++; continue }
            // Its note: the lines indented 2 or more after it, blank ones included, up to one that is neither.
            var end = i
            var j = i + 1
            while (j < all.size) {
                val next = all[j].trimEnd('\r')
                if (next.isBlank()) { j++; continue }
                if (indent(next) < 2) break
                end = j++
            }
            // blank lines before the note's first line are not part of what is shown (its end is already non-blank)
            val lines = (i + 1..end).map { all[it].trimEnd('\r') }.dropWhile { it.isBlank() }
            val cut = lines.filter { it.isNotBlank() }.minOfOrNull { l -> l.takeWhile { it == ' ' || it == '\t' }.length } ?: 0
            val note = lines.joinToString("\n") { if (it.isBlank()) "" else it.substring(cut).trimEnd() }
            out += Line.Step(n++, m.groupValues[3].trim(), m.groupValues[2] != " ", note, i, end, m.groups[2]!!.range.first, m.groupValues[1])
            i = end + 1
        }
        return out
    }
}
