// SPDX-License-Identifier: GPL-3.0-or-later

package dev.orbit.shared

import java.util.Base64
import javax.crypto.SecretKeyFactory
import javax.crypto.spec.PBEKeySpec
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Test

class AdminProofTest {
    // The shared test vector: the same values are in the PC's Go test (agent/internal/screenhelper/password_test.go),
    // so both sides are proven to compute the same key and proof. 1000 iterations keep the test fast; real records on
    // the PC use 600000.
    private val password = "orbit admin password"
    private val salt = "AAECAwQFBgcICQoLDA0ODw=="
    private val iter = 1000
    private val nonce = "ICEiIyQlJicoKSorLC0uLzAxMjM0NTY3ODk6Ozw9Pj8="
    private val keyHex = "c0a72925968f91f52e60ca67901730693c8f82655e41560f64c548942fea908f"
    private val proof = "etoM65kBVvCwKIWMawOs42qdXKhtTEmdIVwxSG9zlqM="

    private fun b64(s: String) = Base64.getDecoder().decode(s)
    private fun hex(b: ByteArray) = b.joinToString("") { "%02x".format(it) }

    @Test fun sharedVector() {
        val key = AdminProof.key(password, b64(salt), iter)
        assertEquals(keyHex, hex(key))
        assertEquals(proof, Base64.getEncoder().encodeToString(AdminProof.proof(key, b64(nonce))))
        val ch = OrbitJson.decodeFromString(AdminChallenge.serializer(), """{"salt":"$salt","iter":$iter,"nonce":"$nonce"}""")
        assertEquals(proof, Base64.getEncoder().encodeToString(AdminProof.prove(password, ch)))
    }

    @Test fun sameAsThePlatformsPbkdf2() {
        for (pw in listOf(password, "pässwörd 🔑 ok")) {
            val spec = PBEKeySpec(pw.toCharArray(), b64(salt), 2, 256)
            val want = SecretKeyFactory.getInstance("PBKDF2WithHmacSHA256").generateSecret(spec).encoded
            assertArrayEquals(want, AdminProof.key(pw, b64(salt), 2))
        }
    }

    /** Review of 5.1.1: a PC's challenge can't crash the app or keep the phone busy for long. */
    @Test fun answerableOnlyInRange() {
        fun ch(iter: Int, salt: String = this.salt, nonce: String = this.nonce) = AdminChallenge(salt, iter, nonce)
        assertEquals(true, AdminProof.answerable(ch(600_000)))
        assertEquals(true, AdminProof.answerable(ch(AdminProof.MIN_ITER)))
        assertEquals(true, AdminProof.answerable(ch(AdminProof.MAX_ITER)))
        assertEquals(false, AdminProof.answerable(ch(AdminProof.MIN_ITER - 1)))
        assertEquals(false, AdminProof.answerable(ch(AdminProof.MAX_ITER + 1)))
        assertEquals(false, AdminProof.answerable(ch(10_000_000)))
        assertEquals(false, AdminProof.answerable(ch(600_000, salt = "not base64!")))
        assertEquals(false, AdminProof.answerable(ch(600_000, nonce = "")))
    }

    @Test fun passwordInNfc() {
        // "é" typed as e + combining acute is the same password as the precomposed é
        assertArrayEquals(AdminProof.key("café admin", b64(salt), 3), AdminProof.key("café admin", b64(salt), 3))
    }
}
