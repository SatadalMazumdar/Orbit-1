// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.app.find

import android.Manifest
import android.annotation.SuppressLint
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.hardware.GeomagneticField
import android.hardware.Sensor
import android.hardware.SensorEvent
import android.hardware.SensorEventListener
import android.hardware.SensorManager
import android.location.LocationManager
import android.os.Build
import android.view.Surface
import android.view.WindowManager
import androidx.compose.runtime.Composable
import androidx.compose.runtime.State
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.core.content.ContextCompat
import androidx.core.location.LocationListenerCompat
import androidx.core.location.LocationManagerCompat
import androidx.core.location.LocationRequestCompat
import androidx.core.net.toUri
import androidx.lifecycle.compose.LifecycleResumeEffect
import dev.orbit.shared.Device
import dev.orbit.shared.FindMath
import dev.orbit.shared.FindSnapshot
import dev.orbit.shared.Location
import dev.orbit.shared.Times
import dev.orbit.shared.decodeJsonOrNull
import dev.orbit.shared.encodeJson
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File

// Find my devices (docs/PROTOCOL.md 12): the phone side's moving parts. FindStore keeps the last positions so the
// screen opens with them while no PC can be reached; rememberPhoneFix follows this phone's position and
// rememberHeading its compass heading, both only while the screen is on show; Navigate hands a spot to a maps app.

/** The last list Find my devices showed: in memory, and in a small file in the app's no-backup folder. */
object FindStore {
    private const val FILE = "find-devices.json"
    private const val MAX_DEVICES = 200
    @Volatile private var mem: FindSnapshot? = null

    private fun file(context: Context) = File(context.noBackupFilesDir, FILE)

    suspend fun last(context: Context): FindSnapshot = mem ?: withContext(Dispatchers.IO) {
        (decodeJsonOrNull<FindSnapshot>(runCatching { file(context).readText() }.getOrNull()) ?: FindSnapshot()).also { mem = it }
    }

    /**
     * After a refresh: [current] (the phone's merged list) and each PC's own list ([perPc]). A PC answered
     * ([reached]) → that is the list, stamped now. None did → the same, filled in from the last kept list (devices
     * no PC lists now, and newer positions), keeping its time ("showing positions from …").
     */
    suspend fun update(context: Context, current: List<Device>, perPc: List<List<Device>>, selfId: String, reached: Boolean): FindSnapshot {
        val prev = last(context)
        val lists = listOf(current) + perPc + if (reached) emptyList() else listOf(prev.devices)
        val merged = FindMath.merge(lists).filter { it.id != selfId }.take(MAX_DEVICES)
            .map { it.copy(media = null, customActions = emptyList()) } // only what the screen needs is kept
        val snap = FindSnapshot(merged, if (reached) Times.now() else prev.at)
        mem = snap
        withContext(Dispatchers.IO) {
            runCatching {
                val tmp = File(context.noBackupFilesDir, "$FILE.tmp")
                tmp.writeText(encodeJson(snap))
                tmp.renameTo(file(context))
            }
        }
        return snap
    }
}

/** Opens turn-by-turn directions to [l]: Google Maps, else any maps app (`geo:`), else Google Maps in the browser. */
object Navigate {
    fun open(context: Context, l: Location, name: String) {
        val tries = listOf(
            Intent(Intent.ACTION_VIEW, FindMath.googleNavUri(l).toUri()).setPackage("com.google.android.apps.maps"),
            Intent(Intent.ACTION_VIEW, FindMath.geoUri(l, name).toUri()),
            Intent(Intent.ACTION_VIEW, FindMath.webDirectionsUrl(l).toUri()),
        )
        for (i in tries) {
            try {
                context.startActivity(i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                return
            } catch (_: ActivityNotFoundException) {
            } catch (_: SecurityException) {
            }
        }
    }
}

/**
 * This phone's position while the calling screen is resumed: [Locator.current] at once, then updates every few
 * seconds (high accuracy: the user may be walking to the device). Nothing without the location permission; nothing
 * once the screen is left. [permissionTick] re-runs it after the permission was granted.
 */
@SuppressLint("MissingPermission") // checked by Locator.hasPermission
@Composable
fun rememberPhoneFix(permissionTick: Int): State<Location?> {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val fix = remember { mutableStateOf<Location?>(Locator.last(context)) }
    LifecycleResumeEffect(permissionTick) {
        if (!Locator.hasPermission(context)) return@LifecycleResumeEffect onPauseOrDispose { }
        val job = scope.launch { Locator.current(context)?.let { if (fix.value == null || newer(it, fix.value)) fix.value = it } }
        val lm = context.getSystemService(LocationManager::class.java)
        val listener = LocationListenerCompat { l -> fix.value = Locator.from(l, null) }
        val provider = lm?.let { updatesProvider(context, it) }
        if (lm != null && provider != null) runCatching {
            val req = LocationRequestCompat.Builder(3_000L).setMinUpdateIntervalMillis(1_000L)
                .setQuality(LocationRequestCompat.QUALITY_HIGH_ACCURACY).build()
            LocationManagerCompat.requestLocationUpdates(lm, provider, req, ContextCompat.getMainExecutor(context), listener)
        }
        onPauseOrDispose {
            job.cancel()
            if (lm != null) runCatching { LocationManagerCompat.removeUpdates(lm, listener) }
        }
    }
    return fix
}

private fun newer(a: Location, b: Location?): Boolean =
    (Times.parse(a.time) ?: java.time.Instant.MIN) >= (Times.parse(b?.time) ?: java.time.Instant.MIN)

/** Android 12+: the fused provider; before, GPS when precise location is allowed and GPS is on, else network. */
private fun updatesProvider(context: Context, lm: LocationManager): String? {
    val on = { p: String -> LocationManagerCompat.hasProvider(lm, p) && runCatching { lm.isProviderEnabled(p) }.getOrDefault(false) }
    if (Build.VERSION.SDK_INT >= 31 && on(LocationManager.FUSED_PROVIDER)) return LocationManager.FUSED_PROVIDER
    val fine = ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED
    if (fine && on(LocationManager.GPS_PROVIDER)) return LocationManager.GPS_PROVIDER
    return Locator.providers(lm, gpsLast = fine).firstOrNull()
}

/** The phone's compass: [available] false when it has no sensor for it; [degrees] from true north, low-pass filtered. */
class Heading(val available: Boolean, degrees: Double?) {
    var degrees: Double? by mutableStateOf(degrees)
}

/**
 * The phone's heading while the calling screen is resumed: TYPE_ROTATION_VECTOR, else accelerometer + magnetometer;
 * corrected for the screen's rotation and, with [at] known, for magnetic declination (true north, like the bearing).
 * The sensors are registered only while resumed.
 */
@Composable
fun rememberHeading(at: Location?): Heading {
    val context = LocalContext.current
    val sm = remember { context.getSystemService(SensorManager::class.java) }
    val rotation = remember { sm?.getDefaultSensor(Sensor.TYPE_ROTATION_VECTOR) }
    val accel = remember { sm?.getDefaultSensor(Sensor.TYPE_ACCELEROMETER) }
    val magnet = remember { sm?.getDefaultSensor(Sensor.TYPE_MAGNETIC_FIELD) }
    val heading = remember { Heading(rotation != null || (accel != null && magnet != null), null) }
    val declination = remember(at?.lat?.toInt(), at?.lon?.toInt()) {
        at?.let { GeomagneticField(it.lat.toFloat(), it.lon.toFloat(), 0f, System.currentTimeMillis()).declination.toDouble() } ?: 0.0
    }
    LifecycleResumeEffect(declination) {
        if (sm == null || !heading.available) return@LifecycleResumeEffect onPauseOrDispose { }
        val r = FloatArray(9); val remapped = FloatArray(9); val orientation = FloatArray(3)
        val gravity = FloatArray(3); val geomagnetic = FloatArray(3)
        var haveG = false; var haveM = false
        fun publish() {
            val (ax, ay) = when (displayRotation(context)) {
                Surface.ROTATION_90 -> SensorManager.AXIS_Y to SensorManager.AXIS_MINUS_X
                Surface.ROTATION_180 -> SensorManager.AXIS_MINUS_X to SensorManager.AXIS_MINUS_Y
                Surface.ROTATION_270 -> SensorManager.AXIS_MINUS_Y to SensorManager.AXIS_X
                else -> SensorManager.AXIS_X to SensorManager.AXIS_Y
            }
            SensorManager.remapCoordinateSystem(r, ax, ay, remapped)
            SensorManager.getOrientation(remapped, orientation)
            val deg = Math.toDegrees(orientation[0].toDouble()) + declination
            heading.degrees = FindMath.smoothAngle(heading.degrees, deg, 0.15)
        }
        val listener = object : SensorEventListener {
            override fun onSensorChanged(e: SensorEvent) {
                when (e.sensor.type) {
                    Sensor.TYPE_ROTATION_VECTOR -> {
                        runCatching { SensorManager.getRotationMatrixFromVector(r, e.values) }.onSuccess { publish() }
                    }
                    Sensor.TYPE_ACCELEROMETER -> { lowPass(e.values, gravity, haveG); haveG = true }
                    Sensor.TYPE_MAGNETIC_FIELD -> { lowPass(e.values, geomagnetic, haveM); haveM = true }
                }
                if (rotation == null && haveG && haveM && e.sensor.type != Sensor.TYPE_ROTATION_VECTOR &&
                    SensorManager.getRotationMatrix(r, null, gravity, geomagnetic)) publish()
            }
            override fun onAccuracyChanged(sensor: Sensor?, accuracy: Int) {}
        }
        if (rotation != null) sm.registerListener(listener, rotation, SensorManager.SENSOR_DELAY_UI)
        else {
            sm.registerListener(listener, accel, SensorManager.SENSOR_DELAY_UI)
            sm.registerListener(listener, magnet, SensorManager.SENSOR_DELAY_UI)
        }
        onPauseOrDispose { sm.unregisterListener(listener) }
    }
    return heading
}

private fun lowPass(input: FloatArray, out: FloatArray, primed: Boolean) {
    for (i in 0..2) out[i] = if (primed) out[i] + 0.2f * (input[i] - out[i]) else input[i]
}

@Suppress("DEPRECATION")
private fun displayRotation(context: Context): Int =
    if (Build.VERSION.SDK_INT >= 30) runCatching { context.display?.rotation }.getOrNull() ?: Surface.ROTATION_0
    else context.getSystemService(WindowManager::class.java)?.defaultDisplay?.rotation ?: Surface.ROTATION_0
