// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertSame
import kotlin.test.assertTrue

class AgentCallTest {
    private val now = Instant.parse("2026-11-14T10:00:00Z")
    private fun call(id: String = "q1", priority: Boolean = false, expires: String? = "2026-11-14T10:10:00Z") =
        AgentCallBody(id, "pc-desk", "Desk", "Claude", "Deploy to prod?", "**Details**", "No answer for 5 minutes", listOf("Yes", "No"), false, priority, expires)
    private fun step(cur: AgentCalls.Active?, e: AgentCalls.Event, at: Instant = now) = AgentCalls.next(cur, e, at)
    private val incoming = AgentCalls.Event.Incoming(call())

    @Test fun decodesThePcsMessages() {
        val c = decodeJsonOrNull<AgentCallBody>(
            """{"id":"a1","pc":"pc-desk","pcName":"Desk","agent":"Claude","title":"Deploy?","body":"- [ ] check","reason":"Waiting 5 min",
               "options":["Yes","No"],"allowText":true,"priority":true,"expires":"2026-11-14T15:40:00+05:30","speech":true,"later":1}""",
        )!!
        assertTrue(c.priority && c.allowText && c.speech && c.question().speech)
        assertFalse(decodeJsonOrNull<AgentCallBody>("""{"id":"old"}""")!!.speech) // an older PC: no spoken answers
        assertEquals(Instant.parse("2026-11-14T10:10:00Z"), c.expiresAt)
        assertEquals(AgentCallEndBody("a1", "answered"), decodeJsonOrNull<AgentCallEndBody>("""{"id":"a1","state":"answered"}"""))
        // As a question for the inbox: open, with its options; no options means free text.
        val q = c.question()
        assertTrue(AgentMsgs.isOpen(q, now))
        assertNull(AgentMsgs.answerProblem(q, "Yes", now))
        assertTrue(decodeJsonOrNull<AgentCallBody>("""{"id":"b"}""")!!.question().allowText)
        assertEquals("Claude on Desk", AgentCalls.caller(c))
        assertEquals("An agent on your PC", AgentCalls.caller(AgentCallBody("x")))
    }

    @Test fun alertingRespectsThePhoneUnlessPriority() {
        // call × ringer mode × Do Not Disturb
        val ring = AgentCalls.alert(false, RingerMode.Normal, dnd = false)
        assertEquals(CallAlert(CallChannel.Call, CallSound.Ringtone, vibrate = true, fullScreen = true, quiet = false), ring)
        assertFalse(ring.ownSound) // the channel rings: the system keeps applying the phone's modes
        assertEquals(CallAlert(CallChannel.Call, CallSound.None, vibrate = true, fullScreen = true, quiet = false), AgentCalls.alert(false, RingerMode.Vibrate, false))
        val quiet = CallAlert(CallChannel.Call, CallSound.None, vibrate = false, fullScreen = false, quiet = true)
        assertEquals(quiet, AgentCalls.alert(false, RingerMode.Silent, false))
        for (mode in RingerMode.entries) assertEquals(quiet, AgentCalls.alert(false, mode, dnd = true), "DND, $mode")

        // priority: the same everywhere — alarm sound Orbit plays itself, vibration, full screen, its own channel
        val loud = CallAlert(CallChannel.Priority, CallSound.Alarm, vibrate = true, fullScreen = true, quiet = false)
        for (mode in RingerMode.entries) for (dnd in listOf(false, true)) assertEquals(loud, AgentCalls.alert(true, mode, dnd), "$mode dnd=$dnd")
        assertTrue(loud.ownSound)
    }

    @Test fun surfaceFallsBackToHeadsUp() {
        val ring = AgentCalls.alert(false, RingerMode.Normal, false)
        assertEquals(CallSurface.FullScreen, AgentCalls.surface(ring, fullScreenAllowed = true))
        assertEquals(CallSurface.HeadsUp, AgentCalls.surface(ring, fullScreenAllowed = false))
        assertEquals(CallSurface.HeadsUp, AgentCalls.surface(AgentCalls.alert(true, RingerMode.Silent, true), fullScreenAllowed = false))
        assertEquals(CallSurface.Quiet, AgentCalls.surface(AgentCalls.alert(false, RingerMode.Silent, false), fullScreenAllowed = true))
    }

    @Test fun callRingsThirtySecondsThenIsMissedForGood() {
        assertEquals(30L, AgentCalls.RING_SECONDS)
        var a = step(null, incoming)!!
        assertTrue(a.ringing && !a.missed && !a.over)
        a = step(a, AgentCalls.Event.Tick, now.plusSeconds(29))!!
        assertTrue(a.ringing)
        a = step(a, AgentCalls.Event.Tick, now.plusSeconds(30))!!
        // rang out: over on this phone (nothing rings, the screen closes); the missed note opens the still open question
        assertTrue(!a.ringing && a.missed && a.over)
        assertEquals(AgentCalls.MISSED, a.end)
        assertTrue(AgentCalls.leavesMissed(a))
        // nothing brings it back: time, its expiry, the same call delivered again, the end the PC sends later
        assertSame(a, step(a, AgentCalls.Event.Tick, now.plusSeconds(120)))
        assertSame(a, step(a, AgentCalls.Event.Tick, now.plusSeconds(700)))
        assertSame(a, step(a, incoming, now.plusSeconds(200)))
        assertSame(a, step(a, AgentCalls.Event.Ended("q1", "expired"), now.plusSeconds(600)))
        assertSame(a, step(a, AgentCalls.Event.Silence))
    }

    @Test fun androidTakingTheRingAwayIsMissed() {
        // The ringing notification's own timeout (Android keeps it even with Orbit's process frozen) or a swipe.
        val a = step(null, incoming)!!
        assertSame(a, step(a, AgentCalls.Event.RangOut("pc-desk", "other"), now.plusSeconds(3))) // not this call
        assertSame(a, step(a, AgentCalls.Event.RangOut("pc-other", "q1"), now.plusSeconds(3)))
        val out = step(a, AgentCalls.Event.RangOut("pc-desk", "q1"), now.plusSeconds(3))!! // the phone's clock stood still
        assertTrue(out.over && out.missed && AgentCalls.leavesMissed(out))
        // picked up (silenced) first: the call stays for its answer
        val picked = step(a, AgentCalls.Event.Silence)!!
        assertSame(picked, step(picked, AgentCalls.Event.RangOut("pc-desk", "q1"), now.plusSeconds(31)))
        // what is left of the ring is the notification's timeout
        assertEquals(30_000L, AgentCalls.ringLeftMs(a, now))
        assertEquals(12_000L, AgentCalls.ringLeftMs(a, now.plusSeconds(18)))
        assertEquals(1_000L, AgentCalls.ringLeftMs(a, now.plusSeconds(40)))
    }

    @Test fun aCallThatExpiresWhileRinging() {
        val short = step(null, AgentCalls.Event.Incoming(call(expires = "2026-11-14T10:00:20Z")))!!
        val a = step(short, AgentCalls.Event.Tick, now.plusSeconds(20))!!
        assertEquals(AgentCalls.EXPIRED, a.end)
        assertTrue(a.over && AgentCalls.leavesMissed(a))
    }

    @Test fun callEndsWhenAnyDeviceAnswers() {
        val a = step(null, incoming)!!
        assertSame(a, step(a, AgentCalls.Event.Ended("other", "answered"))) // not this call
        val answered = step(a, AgentCalls.Event.Ended("q1", "answered"), now.plusSeconds(5))!!
        assertTrue(answered.over && !answered.ringing)
        assertEquals("answered", answered.end)
        assertFalse(AgentCalls.leavesMissed(answered))
        // Picked up, then answered on the PC: the call ends, no "missed" note.
        val picked = step(step(a, AgentCalls.Event.Silence), AgentCalls.Event.Ended("q1", "dismissed"), now.plusSeconds(90))!!
        assertTrue(picked.over && !picked.missed && !AgentCalls.leavesMissed(picked))
        assertEquals("dismissed", step(a, AgentCalls.Event.Ended("q1", ""))!!.end)
        assertNull(step(null, AgentCalls.Event.Ended("q1", "answered")))
        assertSame(answered, step(answered, AgentCalls.Event.Ended("q1", "expired"))) // over stays over
    }

    @Test fun silenceKeepsTheCall() {
        val a = step(step(null, incoming), AgentCalls.Event.Silence)!!
        assertTrue(!a.ringing && !a.missed && !a.over)
        assertFalse(AgentCalls.leavesMissed(a))
        assertSame(a, step(a, AgentCalls.Event.Tick, now.plusSeconds(120))) // silenced isn't missed
        assertNull(step(null, AgentCalls.Event.Silence))
    }

    @Test fun whichCallShows() {
        val a = step(null, incoming)!!
        // Delivered twice (two transports): one call, it doesn't start ringing again, not even after it ended here.
        assertSame(a, step(a, incoming, now.plusSeconds(20)))
        val answered = step(a, AgentCalls.Event.Ended("q1", "answered"))!!
        assertSame(answered, step(answered, incoming, now.plusSeconds(25)))
        // Already expired when it arrives (the phone was offline): it never rings.
        assertNull(step(null, AgentCalls.Event.Incoming(call(expires = "2026-11-14T09:59:59Z"))))
        assertNull(step(null, AgentCalls.Event.Incoming(call(expires = "2026-11-14T10:00:00Z"))))
        // No expiry given: it rings (and is missed after 30 s).
        assertTrue(step(null, AgentCalls.Event.Incoming(call(expires = null)))!!.ringing)
        // Another call takes over, a priority one too; but an ordinary one never pushes a priority call aside.
        assertEquals("q2", step(a, AgentCalls.Event.Incoming(call("q2")), now.plusSeconds(10))!!.call.id)
        val p = step(a, AgentCalls.Event.Incoming(call("p", priority = true)), now.plusSeconds(10))!!
        assertTrue(p.call.priority && p.ringing && p.since == now.plusSeconds(10))
        assertSame(p, step(p, AgentCalls.Event.Incoming(call("q3")), now.plusSeconds(20)))
        assertEquals("p2", step(p, AgentCalls.Event.Incoming(call("p2", priority = true)), now.plusSeconds(20))!!.call.id)
        // After a call ended, the next one starts fresh.
        val over = step(p, AgentCalls.Event.Ended("p", "answered"))
        assertEquals("q4", step(over, AgentCalls.Event.Incoming(call("q4")))!!.call.id)
        assertEquals("Priority call", AgentCalls.label(p.call))
        assertEquals("Missed priority call", AgentCalls.missedTitle(p.call))
        assertEquals("Missed call", AgentCalls.missedTitle(a.call))
    }

    @Test fun theSameQuestionRingsAgain() {
        val a = step(null, incoming)!!
        val missed = step(a, AgentCalls.Event.Tick, now.plusSeconds(AgentCalls.RING_SECONDS))!!
        assertTrue(missed.missed && !missed.ringing && missed.over)
        // ring 2 (alarm mode on the PC): rings again, through Silent / DND
        val again = step(missed, AgentCalls.Event.Incoming(call().copy(ring = 2, alarm = true)), now.plusSeconds(120))!!
        assertTrue(again.ringing && !again.missed && !again.over && again.call.breaksThrough && again.since == now.plusSeconds(120))
        // … and each ring lasts 30 s too
        assertTrue(step(again, AgentCalls.Event.Tick, now.plusSeconds(150))!!.let { it.over && it.missed })
        assertEquals("Alarm call", AgentCalls.label(again.call))
        // the same ring delivered twice doesn't
        assertSame(again, step(again, AgentCalls.Event.Incoming(call().copy(ring = 2, alarm = true)), now.plusSeconds(125)))
        // escalated to a priority call: rings again even over an ordinary call of the same question
        val p = step(again, AgentCalls.Event.Incoming(call(priority = true).copy(ring = 3)), now.plusSeconds(130))!!
        assertTrue(p.call.priority && p.ringing)
        val alarm = AgentCalls.alert(again.call.breaksThrough, RingerMode.Silent, dnd = true)
        assertEquals(CallSound.Alarm, alarm.sound)
    }

    /** The context card: folder · branch · app in one line; a locked phone keeps the folder and the app, not the branch or the command. */
    @Test fun theContextCardAndTheLockScreen() {
        val c = call().copy(project = "api", branch = "feat/billing", app = "T3 Code", summary = "Adds a column", command = "npm run db:migrate",
            fallback = "skip the migration")
        assertEquals("api · feat/billing · T3 Code", c.where)
        assertEquals("api", call().copy(project = "api").where)
        val locked = AgentCalls.onLockScreen(c)
        assertEquals("api · T3 Code", locked.where)
        assertEquals("", locked.command)
        assertEquals("", locked.summary)
        assertEquals("", locked.fallback)
    }

    /** Audit 5.1.0 mobile 2: a securely locked phone shows who asks and the question, not the details; answers wait for the unlock. */
    @Test fun theLockScreenShowsOnlyWhoAsksAndTheQuestion() {
        val c = call()
        val shown = AgentCalls.onLockScreen(c)
        assertEquals("", shown.body)
        assertEquals("", shown.reason)
        assertEquals(c.title, shown.title)
        assertEquals(c.agent, shown.agent)
        assertEquals(c.pcName, shown.pcName)
        assertEquals(c.options, shown.options)
        assertEquals("Claude is asking you something", AgentCalls.lockScreenText(c))
        assertEquals("An agent is asking you something", AgentCalls.lockScreenText(c.copy(agent = "")))
        assertFalse(AgentCalls.lockScreenText(c).contains(c.title))
        assertTrue(AgentCalls.needsUnlock(keyguardLocked = true, deviceSecure = true))
        assertFalse(AgentCalls.needsUnlock(keyguardLocked = true, deviceSecure = false)) // a swipe lock: as before
        assertFalse(AgentCalls.needsUnlock(keyguardLocked = false, deviceSecure = true))
    }
}
