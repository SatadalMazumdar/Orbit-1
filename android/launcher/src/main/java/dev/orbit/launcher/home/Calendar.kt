// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.home

import android.Manifest
import android.content.ContentUris
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.provider.CalendarContract
import android.provider.CalendarContract.Instances
import java.time.Instant
import java.time.LocalDateTime
import java.time.ZoneId

/**
 * The phone's calendar, read only while home is on screen and only with READ_CALENDAR, which is asked for only when
 * the meeting line is tapped. Nothing read is kept or sent anywhere (the launcher has no internet).
 */
object PhoneCalendar {
    fun granted(context: Context): Boolean =
        context.checkSelfPermission(Manifest.permission.READ_CALENDAR) == PackageManager.PERMISSION_GRANTED

    /** Event instances from a little before [now] to [NextMeeting.HORIZON_H] after it; empty without the permission. */
    fun events(context: Context, now: LocalDateTime = LocalDateTime.now()): List<CalendarEvent> {
        if (!granted(context)) return emptyList()
        val zone = ZoneId.systemDefault()
        val from = now.minusHours(12).atZone(zone).toInstant().toEpochMilli()
        val to = now.plusHours(NextMeeting.HORIZON_H).atZone(zone).toInstant().toEpochMilli()
        val uri = Instances.CONTENT_URI.buildUpon().also { ContentUris.appendId(it, from); ContentUris.appendId(it, to) }.build()
        val cols = arrayOf(Instances.EVENT_ID, Instances.TITLE, Instances.BEGIN, Instances.END, Instances.ALL_DAY, Instances.SELF_ATTENDEE_STATUS)
        return runCatching {
            context.contentResolver.query(uri, cols, "${Instances.VISIBLE} = 1", null, "${Instances.BEGIN} ASC")?.use { c ->
                val out = ArrayList<CalendarEvent>()
                while (c.moveToNext() && out.size < 200) {
                    fun time(i: Int) = LocalDateTime.ofInstant(Instant.ofEpochMilli(c.getLong(i)), zone)
                    out += CalendarEvent(
                        id = c.getLong(0), title = c.getString(1).orEmpty(), begin = time(2), end = time(3), allDay = c.getInt(4) == 1,
                        declined = c.getInt(5) == CalendarContract.Attendees.ATTENDEE_STATUS_DECLINED,
                    )
                }
                out
            }
        }.getOrNull().orEmpty()
    }

    /** The calendar app on the event; the calendar itself when there is none. */
    fun open(context: Context, event: CalendarEvent?) {
        val flags = Intent.FLAG_ACTIVITY_NEW_TASK
        if (event != null) {
            val view = Intent(Intent.ACTION_VIEW, ContentUris.withAppendedId(CalendarContract.Events.CONTENT_URI, event.id)).addFlags(flags)
            if (runCatching { context.startActivity(view) }.isSuccess) return
        }
        val time = CalendarContract.CONTENT_URI.buildUpon().appendPath("time").also { ContentUris.appendId(it, System.currentTimeMillis()) }.build()
        runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, time).addFlags(flags)) }
    }
}
