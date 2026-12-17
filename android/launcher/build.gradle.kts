// SPDX-License-Identifier: GPL-3.0-or-later
plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.compose)
}

// Orbit Launcher: a home screen that is also a deck for Orbit. Its own APK next to the Orbit app, with the same
// version and the same signature (the deck link between them is open only to apps signed with one key, PROTOCOL 56).
// It holds no secrets and has no INTERNET permission: everything it knows about your PCs it is handed, on the phone,
// by the Orbit app. The key lookup and the free-dependencies check are the root build's (../build.gradle.kts).
@Suppress("UNCHECKED_CAST")
val orbitSigning = rootProject.extra["orbitSigning"] as (Project, Boolean) -> Map<String, String?>?
val releaseSigning = orbitSigning(project, false)

android {
    namespace = "dev.orbit.launcher"
    compileSdk = 36
    defaultConfig {
        applicationId = "dev.orbit.launcher"
        minSdk = 26
        targetSdk = 35
        versionCode = rootProject.extra["orbitVersionCode"] as Int
        versionName = rootProject.extra["orbitVersionName"] as String
    }
    signingConfigs {
        releaseSigning?.let { v ->
            create("release") {
                storeFile = file(v["storeFile"]!!)
                storePassword = v["storePassword"]
                keyAlias = v["keyAlias"]
                keyPassword = v["keyPassword"]
            }
        }
    }
    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.findByName("release") // unsigned when no key is configured
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    // Size: English only, and none of the licence / version files nothing reads at runtime (as in :app).
    androidResources { localeFilters += listOf("en") }
    packaging {
        resources.excludes += listOf("META-INF/*.version", "META-INF/**/LICENSE*", "META-INF/**/NOTICE*", "kotlin/**", "DebugProbesKt.bin")
    }
    dependenciesInfo { includeInApk = false; includeInBundle = false }
    buildFeatures { compose = true }
}

kotlin { jvmToolchain(17) }

dependencies {
    implementation(project(":shared"))
    implementation(project(":ui"))
    implementation(libs.core.ktx)
    implementation(libs.activity.compose)
    implementation(platform(libs.compose.bom))
    implementation(libs.compose.ui)
    implementation(libs.compose.ui.graphics)
    implementation(libs.compose.foundation)
    implementation(libs.compose.material3)
    implementation(libs.compose.ui.tooling.preview)
    debugImplementation(libs.compose.ui.tooling)
    implementation(libs.lifecycle.runtime.compose)
    implementation(libs.datastore.preferences)
    // Play / pause that morphs between its two shapes (deck/NowPlaying.kt); Apache-2.0
    implementation(libs.graphics.shapes)
    // The now-playing card takes its tint from the album art (deck/NowPlaying.kt); Apache-2.0
    implementation(libs.palette)
    testImplementation(kotlin("test"))
}
