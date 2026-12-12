// SPDX-License-Identifier: GPL-3.0-or-later

package dev.orbit.shared

import java.text.Normalizer
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

/**
 * The answer to a PC's admin password challenge (PROTOCOL 48.4): the PC's screen helper sends a salt, an iteration
 * count and a nonce; the proof is HMAC-SHA256(key, "orbit-admin-v1" || nonce) with key = PBKDF2-HMAC-SHA256(the
 * password in Unicode NFC as UTF-8, salt, iter, 32 bytes). The password and the key never leave the phone, and a
 * proof is good for its one nonce only. PBKDF2 is computed here on javax.crypto's HmacSHA256 (the same function as
 * PBKDF2WithHmacSHA256, with the password's bytes fixed to UTF-8 on every Android version). With 600000 iterations it
 * takes about a second: call it off the main thread.
 */
object AdminProof {
    private const val LABEL = "orbit-admin-v1"

    /** Iteration counts this phone computes (the PC uses 600000); outside, the challenge isn't answered. */
    const val MIN_ITER = 100_000
    const val MAX_ITER = 2_000_000

    /** [challenge] can be answered here: an iteration count in range and salt and nonce in base64. */
    fun answerable(challenge: AdminChallenge): Boolean = challenge.iter in MIN_ITER..MAX_ITER &&
        runCatching { challenge.saltBytes().isNotEmpty() && challenge.nonceBytes().isNotEmpty() }.getOrDefault(false)

    /** PBKDF2-HMAC-SHA256(NFC(password), salt, iter) → 32 bytes. */
    fun key(password: String, salt: ByteArray, iter: Int): ByteArray {
        require(password.isNotEmpty() && iter in 1..10_000_000) { "bad password or iteration count" }
        val pw = Normalizer.normalize(password, Normalizer.Form.NFC).encodeToByteArray()
        val mac = Mac.getInstance("HmacSHA256").apply { init(SecretKeySpec(pw, "HmacSHA256")) }
        pw.fill(0)
        // One block (32 bytes is SHA-256's size): U1 = HMAC(salt || INT(1)), Ui = HMAC(Ui-1), key = U1 ^ … ^ Uiter.
        mac.update(salt)
        mac.update(byteArrayOf(0, 0, 0, 1))
        val u = mac.doFinal()
        val out = u.copyOf()
        repeat(iter - 1) {
            mac.update(u)
            mac.doFinal(u, 0)
            for (i in out.indices) out[i] = (out[i].toInt() xor u[i].toInt()).toByte()
        }
        return out
    }

    /** HMAC-SHA256(key, "orbit-admin-v1" || nonce). */
    fun proof(key: ByteArray, nonce: ByteArray): ByteArray =
        Mac.getInstance("HmacSHA256").run {
            init(SecretKeySpec(key, "HmacSHA256"))
            update(LABEL.encodeToByteArray())
            update(nonce)
            doFinal()
        }

    /** The proof for [challenge] with [password]. */
    fun prove(password: String, challenge: AdminChallenge): ByteArray =
        key(password, challenge.saltBytes(), challenge.iter).let { k -> proof(k, challenge.nonceBytes()).also { k.fill(0) } }
}
