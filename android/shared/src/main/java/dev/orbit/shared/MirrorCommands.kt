// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import android.view.KeyEvent

/**
 * The injector's line protocol (PROTOCOL 24): parsing of the commands the agent writes on its stdin and formatting of
 * the lines it writes back. Pure logic (the KeyEvent codes are compile-time constants), so it runs in JVM unit tests;
 * the injection itself lives in `dev.orbit.app.mirror.Injector`.
 */
object MirrorCommands {
    /** Decoded text longer than this is refused (the agent caps `{"t":"text"}` at 4 KB). */
    const val MAX_TEXT = 4096

    /**
     * Lines longer than this are refused before parsing. Room for `clip set` with [MAX_CLIP] characters each written
     * as a `\uXXXX` escape (6 × 16384 = 98304).
     */
    const val MAX_LINE = 128 * 1024

    /** `clip get` / `clip set` carry at most this many characters (Unicode code points). */
    const val MAX_CLIP = 16384

    /**
     * Highest key code `keydown` / `keyup` accept when the caller doesn't say ([parse]'s `maxKeyCode`): the injector
     * passes `KeyEvent.getMaxKeyCode()` of the phone it runs on; this is only a ceiling for anything else.
     */
    const val KEY_CODE_CEILING = 1000

    /** The mouse buttons `pointer` carries: 1 = left, 2 = right, 4 = middle (MotionEvent.BUTTON_PRIMARY …). */
    const val BUTTONS_MASK = 7

    sealed interface Command
    enum class TouchAction { DOWN, MOVE, UP }
    /** One finger at ([x], [y]), both 0..1 of the screen. */
    data class Touch(val action: TouchAction, val x: Float, val y: Float) : Command
    /** Wheel notches at ([x], [y]); + = up / right. */
    data class Scroll(val x: Float, val y: Float, val dx: Float, val dy: Float) : Command
    data class Key(val name: String, val code: Int) : Command
    data class Text(val text: String) : Command
    data object Rotate : Command
    data object Ping : Command
    /** Prints the current `size` line again (a debugging aid, not sent by the agent). */
    data object Size : Command
    /** Lists the launchable apps: `app <package> <JSON label>` lines, then `apps end`. */
    data object Apps : Command
    /** Starts [pkg]'s launch activity on the default display: `launched <package>` or `launch-failed <package> <JSON why>`. */
    data class Launch(val pkg: String) : Command
    /** [pkg]'s icon, 48 px: `icon <package> <base64 PNG>`, or `icon <package> -` when there's none. */
    data class Icon(val pkg: String) : Command
    /** Whether [path] (directly in the Download folder) is taken: `exists yes|no <JSON path>`. */
    data class Exists(val path: String) : Command
    /** Asks the media scanner to index [path] (directly in the Download folder): `scanned <JSON path>`. */
    data class Scan(val path: String) : Command
    /**
     * Passed on to Orbit's screen capture (`dev.orbit.app.mirror.Capture`, framed) over its control socket: [line] is
     * `kbps N` (100–100000), `key` (a key frame now) or, for an app window, `size W H DPI` (its display's new size and
     * density). No answer; the capture's info packets show what it does.
     */
    data class Capture(val line: String) : Command
    /** What this injector can do: answered with [CAPS]. */
    data object Caps : Command
    /**
     * Shared mouse: the mouse is at ([x], [y]) (0..1 of the screen as it is turned now) with [buttons] held (bits of
     * [BUTTONS_MASK]). The injector works out hover, press, drag and release from the previous line.
     */
    data class Pointer(val x: Float, val y: Float, val buttons: Int) : Command
    /** Shared keyboard: Android key [code] went down ([down]) or up. */
    data class KeyChange(val code: Int, val down: Boolean) : Command
    /** The phone's clipboard text: answered with [clipReply]. */
    data object ClipGet : Command
    /** Put [text] on the phone's clipboard: answered with [CLIP_OK] or `error …`. */
    data class ClipSet(val text: String) : Command
    /** Empty line: ignored. */
    data object Blank : Command
    data class Bad(val message: String) : Command

    /** Key names of PROTOCOL 24 → Android key codes. */
    val KEYS: Map<String, Int> = mapOf(
        "back" to KeyEvent.KEYCODE_BACK,
        "home" to KeyEvent.KEYCODE_HOME,
        "recents" to KeyEvent.KEYCODE_APP_SWITCH,
        "power" to KeyEvent.KEYCODE_POWER,
        "volume_up" to KeyEvent.KEYCODE_VOLUME_UP,
        "volume_down" to KeyEvent.KEYCODE_VOLUME_DOWN,
        "enter" to KeyEvent.KEYCODE_ENTER,
        "del" to KeyEvent.KEYCODE_DEL,
        "tab" to KeyEvent.KEYCODE_TAB,
        "esc" to KeyEvent.KEYCODE_ESCAPE,
        "left" to KeyEvent.KEYCODE_DPAD_LEFT,
        "right" to KeyEvent.KEYCODE_DPAD_RIGHT,
        "up" to KeyEvent.KEYCODE_DPAD_UP,
        "down" to KeyEvent.KEYCODE_DPAD_DOWN,
        "menu" to KeyEvent.KEYCODE_MENU,
        "notifications" to KeyEvent.KEYCODE_NOTIFICATION,
    )

    /** One line of stdin; `keydown` / `keyup` take key codes 1 … [maxKeyCode]. */
    fun parse(line: String, maxKeyCode: Int = KEY_CODE_CEILING): Command {
        if (line.length > MAX_LINE) return Bad("line too long")
        val trimmed = line.trim()
        if (trimmed.isEmpty()) return Blank
        val verb = trimmed.takeWhile { !it.isWhitespace() }
        val rest = trimmed.substring(verb.length).trimStart()
        val args = if (rest.isEmpty()) emptyList() else rest.split(WS)
        return when (verb) {
            "down", "move", "up" -> {
                if (args.size != 2) return Bad("usage: $verb X Y")
                val x = unit(args[0]) ?: return Bad("bad coordinate: ${args[0].clip()}")
                val y = unit(args[1]) ?: return Bad("bad coordinate: ${args[1].clip()}")
                Touch(TouchAction.valueOf(verb.uppercase()), x, y)
            }
            "scroll" -> {
                if (args.size != 4) return Bad("usage: scroll X Y DX DY")
                val x = unit(args[0]) ?: return Bad("bad coordinate: ${args[0].clip()}")
                val y = unit(args[1]) ?: return Bad("bad coordinate: ${args[1].clip()}")
                val dx = notches(args[2]) ?: return Bad("bad scroll amount: ${args[2].clip()}")
                val dy = notches(args[3]) ?: return Bad("bad scroll amount: ${args[3].clip()}")
                Scroll(x, y, dx, dy)
            }
            "key" -> {
                if (args.size != 1) return Bad("usage: key NAME")
                val name = args[0].lowercase()
                KEYS[name]?.let { Key(name, it) } ?: Bad("unknown key: ${args[0].clip()}")
            }
            "text" -> {
                if (rest.isEmpty()) return Bad("usage: text \"…\"")
                val s = decodeJsonString(rest) ?: return Bad("bad text: expected a JSON string")
                if (s.length > MAX_TEXT) Bad("text too long") else Text(s)
            }
            "rotate", "ping", "size", "apps", "caps" -> if (args.isNotEmpty()) Bad("usage: $verb") else when (verb) {
                "rotate" -> Rotate
                "ping" -> Ping
                "apps" -> Apps
                "caps" -> Caps
                else -> Size
            }
            "pointer" -> {
                if (args.size != 3) return Bad("usage: pointer X Y B")
                val x = unit(args[0]) ?: return Bad("bad coordinate: ${args[0].clip()}")
                val y = unit(args[1]) ?: return Bad("bad coordinate: ${args[1].clip()}")
                val b = args[2].toIntOrNull()?.takeIf { it in 0..BUTTONS_MASK } ?: return Bad("bad buttons: ${args[2].clip()} (0–7)")
                Pointer(x, y, b)
            }
            "keydown", "keyup" -> {
                if (args.size != 1) return Bad("usage: $verb N")
                val code = args[0].toIntOrNull()?.takeIf { it in 1..maxKeyCode.coerceIn(1, KEY_CODE_CEILING) }
                    ?: return Bad("bad key code: ${args[0].clip()}")
                KeyChange(code, verb == "keydown")
            }
            "clip" -> when {
                args.size == 1 && args[0] == "get" -> ClipGet
                args.isNotEmpty() && args[0] == "set" -> {
                    val json = rest.substring(3).trimStart()
                    val s = decodeJsonString(json) ?: return Bad("usage: clip set <JSON string>")
                    if (s.codePointCount(0, s.length) > MAX_CLIP) Bad("clip too long (at most $MAX_CLIP characters)") else ClipSet(s)
                }
                else -> Bad("usage: clip get | clip set <JSON string>")
            }
            "launch", "icon" -> {
                if (args.size != 1) return Bad("usage: $verb PACKAGE")
                if (!validPackage(args[0])) return Bad("bad package: ${args[0].clip()}")
                if (verb == "launch") Launch(args[0]) else Icon(args[0])
            }
            "exists", "scan" -> {
                val path = decodeJsonString(rest) ?: return Bad("usage: $verb <JSON path>")
                if (!validDownloadPath(path)) return Bad("bad path: only a file directly in $DOWNLOAD_DIR")
                if (verb == "exists") Exists(path) else Scan(path)
            }
            "capture" -> when {
                args.size == 1 && args[0] == "key" -> Capture("key")
                args.size == 2 && args[0] == "kbps" && args[1].toIntOrNull()?.let { it in 100..100_000 } == true -> Capture("kbps ${args[1].toInt()}")
                args.size == 4 && args[0] == "size" && windowSize(args[1], args[2], args[3]) ->
                    Capture("size ${args[1].toInt()} ${args[2].toInt()} ${args[3].toInt()}")
                else -> Bad("usage: capture kbps N | capture key | capture size W H DPI")
            }
            else -> Bad("unknown command: ${verb.clip()}")
        }
    }

    /** An app window's size: width and height 16–8192 px (the PC fits them within its largest side), density 72–640 dpi. */
    private fun windowSize(w: String, h: String, dpi: String): Boolean =
        w.toIntOrNull() in 16..8192 && h.toIntOrNull() in 16..8192 && dpi.toIntOrNull() in 72..640

    /**
     * The injector's arguments: none = the phone's screen (0), `display=N` = an app window's display N (1–1000000);
     * null for anything else.
     */
    fun displayArg(args: Array<String>): Int? = when {
        args.isEmpty() -> 0
        args.size == 1 && args[0].startsWith("display=") -> args[0].removePrefix("display=").toIntOrNull()?.takeIf { it in 1..1_000_000 }
        else -> null
    }

    /** The only folder `exists` and `scan` look at (where the PC pushes dropped files). */
    const val DOWNLOAD_DIR = "/sdcard/Download/"

    /** A pushed file's name is at most this many UTF-8 bytes (the agent's adb.MaxNameBytes). */
    const val MAX_NAME_BYTES = 200

    private const val FORBIDDEN = "<>:\"/\\|?*"

    /** An application id: two or more parts of ASCII letters, digits and _, each starting with a letter; ≤ 255. */
    fun validPackage(p: String): Boolean {
        if (p.length < 3 || p.length > 255) return false
        val parts = p.split('.')
        if (parts.size < 2) return false
        return parts.all { part ->
            part.isNotEmpty() && part[0].isAsciiLetter() && part.all { it.isAsciiLetter() || it in '0'..'9' || it == '_' }
        }
    }

    private fun Char.isAsciiLetter() = this in 'a'..'z' || this in 'A'..'Z'

    /**
     * [DOWNLOAD_DIR] + one file name, by the agent's rules (adb.ValidName): not empty, ≤ [MAX_NAME_BYTES] bytes, no
     * control or format characters, none of [FORBIDDEN] (so no folders), not starting with "." or "-", not ending
     * with " " or ".".
     */
    fun validDownloadPath(p: String): Boolean {
        if (!p.startsWith(DOWNLOAD_DIR)) return false
        val n = p.substring(DOWNLOAD_DIR.length)
        if (n.isEmpty() || n.toByteArray(Charsets.UTF_8).size > MAX_NAME_BYTES) return false
        if (n[0] == '.' || n[0] == '-' || n.endsWith(" ") || n.endsWith(".")) return false
        var i = 0
        while (i < n.length) {
            val cp = n.codePointAt(i)
            if (Character.isSurrogate(n[i]) && Character.charCount(cp) == 1) return false // a lone surrogate
            if (cp < 0x20 || cp == 0x7f || cp == 0xfffd || Character.isISOControl(cp) || Character.getType(cp) == Character.FORMAT.toInt()) return false
            if (cp < 0x80 && FORBIDDEN.indexOf(cp.toChar()) >= 0) return false
            i += Character.charCount(cp)
        }
        return true
    }

    /** A 0..1 coordinate; slightly out of range is clamped (a drag past the edge), NaN/∞/garbage is refused. */
    private fun unit(s: String): Float? {
        val v = s.toFloatOrNull()?.takeIf { it.isFinite() } ?: return null
        if (v < -0.5f || v > 1.5f) return null
        return v.coerceIn(0f, 1f)
    }

    private fun notches(s: String): Float? = s.toFloatOrNull()?.takeIf { it.isFinite() }?.coerceIn(-MAX_NOTCHES, MAX_NOTCHES)

    private const val MAX_NOTCHES = 50f

    /** [v] (0..1) of a [size] px edge → a pixel coordinate inside the screen. */
    fun scale(v: Float, size: Int): Float {
        if (size <= 0) return 0f
        return (v.coerceIn(0f, 1f) * size).coerceAtMost((size - 1).toFloat())
    }

    /**
     * A complete JSON string literal (quotes included, nothing after it but spaces) → its value; null when malformed.
     * Surrogate pairs come through as the two UTF-16 units `😀` encode.
     */
    fun decodeJsonString(s: String): String? {
        val t = s.trim()
        if (t.length < 2 || t[0] != '"') return null
        val out = StringBuilder(t.length)
        var i = 1
        while (i < t.length) {
            val ch = t[i]
            when {
                ch == '"' -> return if (i == t.length - 1) out.toString() else null
                ch == '\\' -> {
                    if (i + 1 >= t.length) return null
                    when (val e = t[i + 1]) {
                        '"', '\\', '/' -> out.append(e)
                        'b' -> out.append('\b')
                        'f' -> out.append('\u000C')
                        'n' -> out.append('\n')
                        'r' -> out.append('\r')
                        't' -> out.append('\t')
                        'u' -> {
                            if (i + 6 > t.length) return null
                            val hex = t.substring(i + 2, i + 6)
                            if (!hex.all { it.isDigit() || it.lowercaseChar() in 'a'..'f' }) return null
                            out.append(hex.toInt(16).toChar())
                            i += 4
                        }
                        else -> return null
                    }
                    i += 2
                    continue
                }
                ch < ' ' -> return null // raw control characters are not valid JSON
                else -> out.append(ch)
            }
            i++
        }
        return null // no closing quote
    }

    // ---- output lines ----

    const val READY = "ready"
    const val PONG = "pong"

    /** The answer to `caps`: what this injector can do, words separated by spaces. */
    const val CAPS = "caps pointer keys clip"

    const val CLIP_OK = "clip ok"

    /** `clip <JSON string>`; `clip -` when there's no text or it is longer than [MAX_CLIP] characters. */
    fun clipReply(text: String?): String =
        if (text == null || text.codePointCount(0, text.length) > MAX_CLIP) "clip -" else "clip " + encodeJsonString(text)

    fun size(width: Int, height: Int, rotation: Int): String = "size $width $height $rotation"

    /** Whether the phone's screen shows anything (off and the always-on display = off). */
    fun screen(on: Boolean): String = if (on) "screen on" else "screen off"

    const val APPS_END = "apps end"

    /** One launchable app; a missing label is the package name. */
    fun app(pkg: String, label: String?): String =
        "app $pkg " + encodeJsonString(label?.trim()?.takeIf { it.isNotEmpty() }?.take(200) ?: pkg)

    fun launched(pkg: String): String = "launched $pkg"

    fun launchFailed(pkg: String, why: String): String = "launch-failed $pkg " + encodeJsonString(why.trim().take(300).ifEmpty { "unknown" })

    /** `icon <package> <base64>`; null or empty = none (`-`). */
    fun icon(pkg: String, base64Png: String?): String = "icon $pkg " + (base64Png?.takeIf { it.isNotEmpty() } ?: "-")

    fun exists(path: String, taken: Boolean): String = "exists " + (if (taken) "yes " else "no ") + encodeJsonString(path)

    fun scanned(path: String): String = "scanned " + encodeJsonString(path)

    /** [s] as a JSON string literal on one line (control characters escaped, everything else as it is). */
    fun encodeJsonString(s: String): String {
        val out = StringBuilder(s.length + 2).append('"')
        for ((i, ch) in s.withIndex()) {
            when {
                // a surrogate without its other half can't be written as UTF-8: escaped, so it isn't lost as '?'
                ch.isHighSurrogate() && (i + 1 >= s.length || !s[i + 1].isLowSurrogate()) ||
                    ch.isLowSurrogate() && (i == 0 || !s[i - 1].isHighSurrogate()) ->
                    out.append("\\u").append(Integer.toHexString(ch.code).padStart(4, '0'))
                ch == '"' -> out.append("\\\"")
                ch == '\\' -> out.append("\\\\")
                ch == '\n' -> out.append("\\n")
                ch == '\r' -> out.append("\\r")
                ch == '\t' -> out.append("\\t")
                ch < ' ' || ch == ' ' || ch == ' ' -> out.append("\\u").append(Integer.toHexString(ch.code).padStart(4, '0'))
                else -> out.append(ch)
            }
        }
        return out.append('"').toString()
    }

    /** `error <message>`, always one line. */
    fun error(message: String): String = "error " + message.replace(Regex("[\\r\\n]+"), " ").trim().ifEmpty { "unknown" }

    /** The once-per-command report of characters [text] injection skipped, in order, each once. */
    fun cannotType(skipped: List<String>): String? {
        val unique = skipped.distinct()
        if (unique.isEmpty()) return null
        return error("cannot type: " + unique.joinToString(" ") { show(it) })
    }

    /** A skipped character as the user would recognise it; invisible ones as U+XXXX. */
    private fun show(cp: String): String {
        val code = cp.codePointAt(0)
        val type = Character.getType(code)
        val invisible = Character.isISOControl(code) || Character.isWhitespace(code) ||
            type == Character.FORMAT.toInt() || type == Character.SURROGATE.toInt()
        return if (invisible) "U+" + Integer.toHexString(code).uppercase().padStart(4, '0') else cp
    }

    /** [text] split into code points (a surrogate pair stays together). */
    fun codePoints(text: String): List<String> {
        val out = ArrayList<String>(text.length)
        var i = 0
        while (i < text.length) {
            val n = Character.charCount(text.codePointAt(i))
            out += text.substring(i, i + n)
            i += n
        }
        return out
    }

    private fun String.clip(): String = if (length > 40) take(40) + "…" else this

    private val WS = Regex("\\s+")
}
