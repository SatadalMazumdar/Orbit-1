// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import com.google.zxing.BarcodeFormat
import com.google.zxing.EncodeHintType
import com.google.zxing.qrcode.QRCodeWriter
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import kotlin.random.Random

/** The pairing scanner's decoder (QrDecode) on luminance planes shaped like the camera's. */
class QrDecodeTest {
    private val text = "orbit://pair?v=3&id=a1b2c3d4e5f60718&name=Desk%20PC&host=100.64.100.16&port=17800&code=ABCD-EFGH" +
        "&lan=192.168.1.20&pin=Zm9vYmFyYmF6cXV4Zm9vYmFyYmF6cXV4Zm9vYmFy"

    /** A camera-like frame: the code drawn at [scale] px per module on a grey background, light pixels 200, dark 30. */
    private class Frame(val width: Int, val height: Int, val stride: Int, val data: ByteArray)

    private fun frame(content: String, width: Int = 640, height: Int = 480, scale: Int = 4, stride: Int = width, inverted: Boolean = false): Frame {
        val m = QRCodeWriter().encode(content, BarcodeFormat.QR_CODE, 0, 0, mapOf(EncodeHintType.MARGIN to 4))
        val dark: Byte = if (inverted) 200.toByte() else 30
        val light: Byte = if (inverted) 30 else 200.toByte()
        val data = ByteArray(stride * height) { 120 } // padding and background
        val size = m.width * scale
        val left = (width - size) / 2
        val top = (height - size) / 2
        for (y in 0 until height) for (x in 0 until width) {
            val mx = (x - left) / scale
            val my = (y - top) / scale
            if (x < left || y < top || mx >= m.width || my >= m.height) continue
            data[y * stride + x] = if (m[mx, my]) dark else light
        }
        // Row padding the camera leaves after each row: noise that must not be read as pixels.
        val rnd = Random(7)
        for (y in 0 until height) for (x in width until stride) data[y * stride + x] = rnd.nextInt(256).toByte()
        return Frame(width, height, stride, data)
    }

    /** [f] turned 90° clockwise (the sensor's landscape frame on a phone held upright). */
    private fun rotated(f: Frame): Frame {
        val w = f.height
        val h = f.width
        val out = ByteArray(w * h)
        for (y in 0 until f.height) for (x in 0 until f.width) out[x * w + (f.height - 1 - y)] = f.data[y * f.stride + x]
        return Frame(w, h, w, out)
    }

    private fun decode(f: Frame) = QrDecode.decode(f.data, f.width, f.height, f.stride)

    @Test fun plainFrame() = assertEquals(text, decode(frame(text)))

    @Test fun rowStrideWiderThanTheImage() = assertEquals(text, decode(frame(text, stride = 704)))

    @Test fun rotatedFrame() = assertEquals(text, decode(rotated(frame(text, stride = 672))))

    @Test fun lightCodeOnDark() = assertEquals(text, decode(frame(text, inverted = true)))

    @Test fun lastRowShorterThanTheStride() {
        // Some cameras' Y buffers end right after the last row's pixels.
        val f = frame(text, stride = 704)
        val cut = f.data.copyOf(f.stride * (f.height - 1) + f.width)
        assertEquals(text, QrDecode.decode(cut, f.width, f.height, f.stride))
    }

    @Test fun nothingToRead() {
        val rnd = Random(1)
        assertNull(QrDecode.decode(ByteArray(640 * 480) { rnd.nextInt(256).toByte() }, 640, 480))
        assertNull(QrDecode.decode(ByteArray(640 * 480) { 120 }, 640, 480))
    }

    @Test fun badShapesAreRefused() {
        assertNull(QrDecode.decode(ByteArray(10), 640, 480))
        assertNull(QrDecode.decode(ByteArray(640 * 480), 640, 480, rowStride = 600))
        assertNull(QrDecode.decode(ByteArray(0), 0, 0))
    }
}
