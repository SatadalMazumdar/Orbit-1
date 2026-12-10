-keepattributes *Annotation*, InnerClasses
-keep,includedescriptorclasses class dev.orbit.**$$serializer { *; }
-keepclassmembers class dev.orbit.** { *** Companion; }
-keepclasseswithmembers class dev.orbit.** { kotlinx.serialization.KSerializer serializer(...); }
-keep class android.bluetooth.BluetoothDevice { int getBatteryLevel(); boolean isConnected(); }
# PROTOCOL 24: the screen-mirror injector is started by adb (`app_process / dev.orbit.app.mirror.Injector`), never from
# app code, so R8 sees no entry point. Its reflection targets are framework classes (not in the APK).
-keep class dev.orbit.app.mirror.** { *; }
# PROTOCOL 24, shared mouse: the receiver a PC's adb names (`am broadcast -n dev.orbit/dev.orbit.app.pointer.PointerWake`)
# keeps its name (the manifest keeps it too; this says why).
-keep class dev.orbit.app.pointer.PointerWake { <init>(); }
