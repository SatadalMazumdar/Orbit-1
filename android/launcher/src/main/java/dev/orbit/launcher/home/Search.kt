// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.home

import android.app.SearchManager
import android.content.Context
import android.content.Intent
import android.net.Uri

/** Runs [SearchTargets.plan]: the first way that Android starts wins. False when none did. */
object SearchOpener {
    fun open(context: Context, target: SearchTarget, query: String, installed: Set<String>): Boolean =
        SearchTargets.plan(target, query, installed).any { start(context, it) }

    private fun start(context: Context, l: SearchLaunch): Boolean {
        val intent = when (l) {
            is SearchLaunch.WebSearch -> Intent(Intent.ACTION_WEB_SEARCH).putExtra(SearchManager.QUERY, l.query)
            SearchLaunch.Assist -> Intent(Intent.ACTION_ASSIST)
            SearchLaunch.Voice -> Intent(Intent.ACTION_VOICE_COMMAND)
            is SearchLaunch.OpenApp -> context.packageManager.getLaunchIntentForPackage(l.pkg) ?: return false
            is SearchLaunch.Share -> Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, l.text).setPackage(l.pkg)
            is SearchLaunch.Browse -> Intent(Intent.ACTION_VIEW, Uri.parse(l.url)).addCategory(Intent.CATEGORY_BROWSABLE)
        }
        return runCatching { context.startActivity(intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }.isSuccess
    }
}
