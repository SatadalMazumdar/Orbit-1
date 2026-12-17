// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.launcher.home

import java.net.URLEncoder

/**
 * Where the search bar sends what isn't an app on this phone: Google, the phone's own assistant, or an assistant app
 * the user picked (Claude, ChatGPT, Gemini, Perplexity, Copilot, …). Stored as [id]: "google", "assistant" or
 * "app:<package>".
 */
sealed class SearchTarget(val id: String) {
    data object Google : SearchTarget("google")
    data object Assistant : SearchTarget("assistant")
    data class App(val pkg: String) : SearchTarget("app:$pkg")

    companion object {
        /** Stored value to a target; nothing stored, or anything unreadable, is Google. */
        fun of(raw: String?): SearchTarget = when {
            raw == "assistant" -> Assistant
            raw != null && raw.startsWith("app:") && SearchTargets.validPackage(raw.removePrefix("app:")) -> App(raw.removePrefix("app:"))
            else -> Google
        }
    }
}

/** One known assistant app: its package, its name, and the web page that stands in for it when it isn't installed. */
data class KnownAssistant(val pkg: String, val name: String, val web: String, val webQuery: String? = null)

/** One way to open a target, tried in order until one starts ([SearchTargets.plan]). */
sealed interface SearchLaunch {
    /** Android's web search (the Google app answers it), with [query] (may be empty). */
    data class WebSearch(val query: String) : SearchLaunch
    /** Android's assistant (ACTION_ASSIST, the long press on Home): what the user chose in Android as the assistant. */
    data object Assist : SearchLaunch
    /** Voice command, where ACTION_ASSIST isn't answered. */
    data object Voice : SearchLaunch
    /** The app's own front door. */
    data class OpenApp(val pkg: String) : SearchLaunch
    /** [text] handed to [pkg] as shared text: it opens a new chat with it. */
    data class Share(val pkg: String, val text: String) : SearchLaunch
    /** A web page in the browser. */
    data class Browse(val url: String) : SearchLaunch
}

object SearchTargets {
    val KNOWN = listOf(
        KnownAssistant("com.anthropic.claude", "Claude", "https://claude.ai/new", "https://claude.ai/new?q="),
        KnownAssistant("com.openai.chatgpt", "ChatGPT", "https://chatgpt.com/", "https://chatgpt.com/?q="),
        KnownAssistant("com.google.android.apps.bard", "Gemini", "https://gemini.google.com/app"),
        KnownAssistant("ai.perplexity.app.android", "Perplexity", "https://www.perplexity.ai/", "https://www.perplexity.ai/search?q="),
        KnownAssistant("com.microsoft.copilot", "Copilot", "https://copilot.microsoft.com/", "https://copilot.microsoft.com/?q="),
        KnownAssistant("com.deepseek.chat", "DeepSeek", "https://chat.deepseek.com/"),
        KnownAssistant("ai.x.grok", "Grok", "https://grok.com/", "https://grok.com/?q="),
        KnownAssistant("com.mistral.lechat", "Le Chat", "https://chat.mistral.ai/chat", "https://chat.mistral.ai/chat?q="),
    )
    const val GOOGLE_PKG = "com.google.android.googlequicksearchbox"
    private const val GOOGLE_WEB = "https://www.google.com/search?q="

    fun validPackage(p: String): Boolean = p.length in 3..200 && Regex("[A-Za-z][A-Za-z0-9_]*(\\.[A-Za-z0-9_]+)+").matches(p)

    fun known(pkg: String): KnownAssistant? = KNOWN.firstOrNull { it.pkg == pkg }

    /** The assistant apps on this phone ([installed] packages), in [KNOWN]'s order: what settings offers besides Google and the phone's assistant. */
    fun installed(installed: Set<String>): List<KnownAssistant> = KNOWN.filter { it.pkg in installed }

    /** The target's name for a button: "Google", "Assistant", "Claude"; an unknown app by its [label] if one is given. */
    fun name(t: SearchTarget, label: (String) -> String? = { null }): String = when (t) {
        SearchTarget.Google -> "Google"
        SearchTarget.Assistant -> "Assistant"
        is SearchTarget.App -> known(t.pkg)?.name ?: label(t.pkg) ?: "Assistant"
    }

    /** What a search row says: "Search Google for “x”", "Ask Claude “x”", or without a query "Search Google" / "Open Claude". */
    fun action(t: SearchTarget, query: String, label: (String) -> String? = { null }): String {
        val q = query.trim()
        val n = name(t, label)
        return when {
            t == SearchTarget.Google -> if (q.isEmpty()) "Search Google" else "Search Google for “$q”"
            q.isEmpty() -> if (t == SearchTarget.Assistant) "Open the assistant" else "Open $n"
            else -> "Ask $n “$q”"
        }
    }

    /**
     * How to open [t] with [query] (may be blank), the first that starts wins. An assistant app that isn't
     * [installed] falls back to its web page; one Orbit doesn't know falls back to Google. Google is the Google app's
     * web search, then google.com. The phone's assistant takes no text: a query goes to Google instead.
     */
    fun plan(t: SearchTarget, query: String, installed: Set<String>): List<SearchLaunch> {
        val q = query.trim()
        val google = listOf(SearchLaunch.WebSearch(q), SearchLaunch.Browse(GOOGLE_WEB + enc(q)))
        return when (t) {
            SearchTarget.Google -> if (q.isEmpty() && GOOGLE_PKG in installed) listOf(SearchLaunch.OpenApp(GOOGLE_PKG)) + google else google
            SearchTarget.Assistant -> if (q.isEmpty()) listOf(SearchLaunch.Assist, SearchLaunch.Voice) + google else google
            is SearchTarget.App -> {
                val k = known(t.pkg)
                val web = when {
                    k == null -> null
                    q.isNotEmpty() && k.webQuery != null -> SearchLaunch.Browse(k.webQuery + enc(q))
                    else -> SearchLaunch.Browse(k.web)
                }
                val app = when {
                    t.pkg !in installed -> emptyList()
                    q.isEmpty() -> listOf(SearchLaunch.OpenApp(t.pkg))
                    else -> listOf(SearchLaunch.Share(t.pkg, q), SearchLaunch.OpenApp(t.pkg))
                }
                app + listOfNotNull(web) + if (k == null) google else emptyList()
            }
        }
    }

    private fun enc(s: String): String = URLEncoder.encode(s, "UTF-8")
}
