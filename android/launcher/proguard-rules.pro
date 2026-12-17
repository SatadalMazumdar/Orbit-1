# The deck contract (shared/Deck.kt) travels as JSON: keep its generated serializers, as :app does.
-keepattributes *Annotation*, InnerClasses
-keep,includedescriptorclasses class dev.orbit.**$$serializer { *; }
-keepclassmembers class dev.orbit.** { *** Companion; }
-keepclasseswithmembers class dev.orbit.** { kotlinx.serialization.KSerializer serializer(...); }
