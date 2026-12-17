// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class RunCommandsTest {
    private val now = Instant.parse("2026-12-16T10:00:00Z")

    @Test fun readsWhatThePcSends() {
        val list = decodeJsonOrNull<PhoneCommandList>(
            """{"commands":[{"id":"d3pl0y","name":"Deploy the site","icon":"globe","running":true,
               "last":{"id":"ab12","state":"running","exit":0,"ms":1200,"startedAt":"2026-12-16T09:59:58Z","mine":true}},
               {"id":"fr33","name":"Free disk space","oneTap":true,"text":"never sent, and ignored if it were"}],"ask":true}""",
        )!!
        assertTrue(list.ask)
        assertEquals(listOf("d3pl0y", "fr33"), list.commands.map { it.id })
        assertTrue(list.commands[0].running && list.commands[0].last!!.mine)
        assertTrue(list.commands[1].oneTap)
        assertNull(list.commands[1].last)
        val run = decodeJsonOrNull<CommandRun>("""{"id":"ab12","command":"d3pl0y","name":"Deploy the site","state":"failed","exit":3,"ms":2100,"by":"Pixel","output":"boom\n","cut":true}""")!!
        assertEquals(listOf("failed", "boom\n"), listOf(run.state, run.output))
        assertTrue(run.cut)
    }

    @Test fun statesMapToTonesAndWords() {
        assertEquals(
            listOf(RunTone.None, RunTone.None, RunTone.Running, RunTone.Ok, RunTone.Failed, RunTone.Warn, RunTone.Warn, RunTone.Warn),
            listOf(null, "", "running", "done", "failed", "timeout", "stopped", "something-new").map(RunCommands::tone),
        )
        assertEquals("", RunCommands.word(null))
        assertEquals("Running", RunCommands.word("running"))
        assertEquals("Worked", RunCommands.word("done"))
        assertEquals("Failed, exit 3", RunCommands.word("failed", 3))
        assertEquals("Failed", RunCommands.word("failed", -1)) // it ended without an exit code
        assertEquals("Ran out of time", RunCommands.word("timeout", -1))
        assertEquals("Stopped", RunCommands.word("stopped", -1))
        assertEquals("Paused", RunCommands.word("paused")) // a state a newer PC might add still reads
    }

    @Test fun durations() {
        assertEquals(listOf("0.1 s", "0.4 s", "1 s", "48 s", "1 min", "3 min 5 s", "1 h", "1 h 2 min"),
            listOf(0L, 420, 960, 48_300, 60_000, 185_000, 3_600_000, 3_725_000).map(RunCommands::took))
    }

    @Test fun lastRunInOneLine() {
        fun run(state: String, exit: Int = 0, ms: Long = 48_000, at: String = "2026-12-16T09:57:00Z") = PhoneRun("r", state, exit, ms, at)
        assertEquals("Not run yet", RunCommands.line(null, now))
        assertEquals("Running for 12 s", RunCommands.line(run("running", ms = 12_000), now))
        assertTrue(RunCommands.line(run("done"), now).startsWith("Worked in 48 s · "))
        assertTrue(RunCommands.line(run("failed", 3, 2_000), now).startsWith("Failed, exit 3 after 2 s · "))
        assertTrue(RunCommands.line(run("timeout", -1, 60_000), now).startsWith("Ran out of time after 1 min · "))
        assertTrue(RunCommands.line(run("stopped", -1), now).startsWith("Stopped · "))
        assertEquals("Worked in 48 s", RunCommands.line(run("done", at = ""), now)) // no time, no "ago"
        assertEquals("Failed, exit 3 after 2 s", RunCommands.line(CommandRun("r", state = "failed", exit = 3, ms = 2_000)))
        assertEquals("Running for 5 s", RunCommands.line(CommandRun("r", state = "running", ms = 5_000)))
    }

    @Test fun refusalsInWords() {
        assertEquals("Desk PC isn't reachable right now.", RunCommands.explain(0, "timeout", "Desk PC"))
        assertEquals("${OrbitOff.MESSAGE}.", RunCommands.explain(0, OrbitOff.MESSAGE, "Desk PC"))
        assertEquals("Commands is turned off on Desk PC.", RunCommands.explain(403, "module off", "Desk PC"))
        assertEquals("It wasn't allowed on Desk PC.", RunCommands.explain(403, "It wasn't allowed on Desk PC.", "Desk PC"))
        assertTrue(RunCommands.explain(403, "not allowed", "Desk PC").contains("“Run saved commands”"))
        assertEquals("That command isn't on Desk PC any more.", RunCommands.explain(404, "that command isn't on Desk PC any more", "Desk PC"))
        assertEquals("Desk PC no longer keeps that run.", RunCommands.explain(404, "that run isn't kept any more", "Desk PC"))
        assertEquals("It is already running on Desk PC.", RunCommands.explain(409, "", "Desk PC"))
        assertTrue(RunCommands.explain(429, "", null).startsWith("The PC is running as many commands"))
        assertEquals("The PC refused (500).", RunCommands.explain(500, "", ""))
        assertEquals("disk full", RunCommands.explain(500, "disk full", "Desk PC"))
    }

    @Test fun idsAndPaths() {
        assertTrue(RunCommands.validId("d3pl0y"))
        listOf("", "abc", "UPPER", "has space", "a/b/c/d", "a".repeat(17), "x;y;z").forEach { assertFalse(RunCommands.validId(it), it) }
        assertEquals("/api/run/commands/d3pl0y", RunCommands.runPath("d3pl0y"))
        assertEquals("/api/run/runs/ab12/stop", RunCommands.stopPath("ab12"))
        assertEquals("/api/run/runs/..%2Fx", RunCommands.statePath("../x")) // never a path of its own
    }

    @Test fun offeredOnlyWhenThePcSaysSo() {
        assertFalse(RunCommands.offered(null)) // not heard yet
        assertFalse(RunCommands.offered(setOf("commands", "home")))
        assertTrue(RunCommands.offered(setOf("home")))
        val all = RunCommands.with(emptyMap(), "a1", listOf(PhoneCommand("d3pl0y")))
        assertEquals(setOf("a1"), all.keys)
        assertTrue(RunCommands.with(all, "a1", null).isEmpty())
    }

    @Test fun everyIconThePcOffersHasAGlyph() {
        // the dashboard's picker (agent/web/ui/src/lib/commands.ts ICONS)
        val names = listOf("terminal", "play", "refresh", "power", "download", "upload", "folder", "database", "globe", "server", "package", "sparkles", "moon", "coffee", "music", "lock")
        names.forEach { assertTrue(RunCommands.iconRes(it) != 0, it) }
        assertEquals(R.drawable.ic_terminal, RunCommands.iconRes(null))
        assertEquals(R.drawable.ic_terminal, RunCommands.iconRes("unknown"))
    }

    @Test fun listsKeptBetweenStartsHoldNamesOnly() {
        val run = PhoneRun("run-1", RunCommands.FAILED, exit = 3, ms = 2100, mine = true)
        val all = mapOf("a1" to listOf(PhoneCommand("d3pl0y", "Deploy the site", "globe", oneTap = true, running = true, last = run)), "a2" to emptyList())
        val kept = RunCommands.pack(all)
        assertFalse("run-1" in kept || "last" in kept && "failed" in kept, kept)
        assertEquals(mapOf("a1" to listOf(PhoneCommand("d3pl0y", "Deploy the site", "globe", oneTap = true)), "a2" to emptyList()), RunCommands.unpack(kept))
        listOf(null, "", "{", "[]", "{\"a1\":3}").forEach { assertTrue(RunCommands.unpack(it).isEmpty(), it) }
    }
}
