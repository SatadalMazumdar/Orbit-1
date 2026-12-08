// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.ui

import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.InvertedLuminanceSource
import com.google.zxing.LuminanceSource
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.ReaderException
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.qrcode.QRCodeReader

/**
 * QR decoding for the pairing scanner (QrScanner.kt), with ZXing and nothing Android-specific so a JVM test can feed
 * it the same buffers the camera does. QR codes only. A QR code is found in any orientation, so frames are decoded as
 * the camera delivers them (no rotation copy).
 */
object QrDecode {
    private val hints = mapOf(
        DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE),
        DecodeHintType.CHARACTER_SET to "UTF-8",
    )

    /**
     * The text of a QR code in a luminance (Y) plane, or null. [data] holds [height] rows of [rowStride] bytes, each
     * starting with [width] pixels (camera planes often pad their rows). The inverted image is tried too: a dark-mode
     * dashboard may show a light code on a dark background.
     */
    fun decode(data: ByteArray, width: Int, height: Int, rowStride: Int = width): String? {
        if (width <= 0 || height <= 0 || rowStride < width || data.size < rowStride * (height - 1) + width) return null
        val source = PlanarYUVLuminanceSource(data, rowStride, height, 0, 0, width, height, false)
        return read(source) ?: read(InvertedLuminanceSource(source))
    }

    private fun read(source: LuminanceSource): String? = try {
        QRCodeReader().decode(BinaryBitmap(HybridBinarizer(source)), hints).text
    } catch (_: ReaderException) {
        null
    }
}
