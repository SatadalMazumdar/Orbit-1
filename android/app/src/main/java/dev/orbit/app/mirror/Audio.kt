// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.mirror

import android.annotation.SuppressLint
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaRecorder
import android.os.Build
import java.io.FileDescriptor
import java.io.FileOutputStream
import java.lang.reflect.InvocationTargetException

/**
 * The phone's sound for the PC (PROTOCOL 24, phone audio). Started by the PC's adb as the shell user:
 * `exec-out CLASSPATH=<this apk> app_process / dev.orbit.app.mirror.Audio`. Records the phone's playback from the
 * remote submix (Android 11+, as scrcpy does), which also takes it off the phone's speaker until this stops: the
 * phone goes quiet while the PC plays it.
 *
 * stdout: the 6 bytes `ORBA1\n`, then raw PCM, 48 kHz, stereo, signed 16-bit little-endian. Anything else on
 * stdout (it shares exec-out's stream with stderr) is an error message, never sound.
 */
@SuppressLint("MissingPermission", "WrongConstant")
object Audio {
    private const val RATE = 48_000
    private val MAGIC = "ORBA1\n".toByteArray()

    @JvmStatic
    fun main(args: Array<String>) {
        val code = try {
            run()
            0
        } catch (t: Throwable) {
            System.err.println("audio stopped: " + describe(t))
            System.err.flush()
            1
        }
        System.exit(code)
    }

    private fun run() {
        if (Build.VERSION.SDK_INT < 30) error("phone audio needs Android 11 or newer")
        val format = AudioFormat.Builder().setEncoding(AudioFormat.ENCODING_PCM_16BIT).setSampleRate(RATE)
            .setChannelMask(AudioFormat.CHANNEL_IN_STEREO).build()
        val min = AudioRecord.getMinBufferSize(RATE, AudioFormat.CHANNEL_IN_STEREO, AudioFormat.ENCODING_PCM_16BIT)
        val builder = AudioRecord.Builder().setAudioSource(MediaRecorder.AudioSource.REMOTE_SUBMIX).setAudioFormat(format)
            .setBufferSizeInBytes(maxOf(min, RATE / 10 * 4) * 2)
        if (Build.VERSION.SDK_INT >= 31) ShellContext.shell?.let { builder.setContext(it) }
        val rec = builder.build()
        if (rec.state != AudioRecord.STATE_INITIALIZED) error("the phone didn't open its sound for recording")
        try {
            rec.startRecording()
            if (rec.recordingState != AudioRecord.RECORDSTATE_RECORDING) error("the phone didn't start recording its sound")
            val out = FileOutputStream(FileDescriptor.out)
            out.write(MAGIC)
            val buf = ByteArray(RATE / 50 * 4) // 20 ms
            while (true) {
                val n = rec.read(buf, 0, buf.size)
                if (n < 0) error("recording failed ($n)")
                if (n > 0) out.write(buf, 0, n) // an IOException here = the PC went away: done
            }
        } finally {
            runCatching { rec.stop() }
            rec.release()
        }
    }

    private fun describe(t: Throwable): String {
        val c = if (t is InvocationTargetException && t.targetException != null) t.targetException else t
        return c.javaClass.simpleName + (c.message?.let { ": $it" } ?: "")
    }
}
