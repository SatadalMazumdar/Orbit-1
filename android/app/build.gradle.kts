// SPDX-License-Identifier: GPL-3.0-or-later
import java.util.Properties

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

// Release signing, never from the repo (no keystore or password is checked in). First match wins:
//   1. environment: ORBIT_KEYSTORE (path), ORBIT_KEYSTORE_PASSWORD, ORBIT_KEY_ALIAS, ORBIT_KEY_PASSWORD
//   2. Gradle properties (-P or ~/.gradle/gradle.properties): orbitKeystore, orbitKeystorePassword, orbitKeyAlias,
//      orbitKeyPassword
//   3. ~/.orbit-signing/keystore.properties (storeFile, storePassword, keyAlias, keyPassword), outside the repo
// The Play bundle may use its own upload key: ORBIT_PLAY_KEYSTORE… / orbitPlayKeystore… (same names with PLAY / Play),
// else the same key as the GitHub build. Without a complete key the release builds unsigned (sign it later, e.g.
// apksigner / jarsigner); build.sh refuses to publish an unsigned GitHub APK.
fun signingValues(prefix: String, propPrefix: String): Map<String, String?> {
    fun pick(env: String, prop: String) = System.getenv(env)?.takeIf { it.isNotBlank() } ?: (findProperty(prop) as String?)?.takeIf { it.isNotBlank() }
    return mapOf(
        "storeFile" to pick("${prefix}KEYSTORE", "${propPrefix}Keystore"),
        "storePassword" to pick("${prefix}KEYSTORE_PASSWORD", "${propPrefix}KeystorePassword"),
        "keyAlias" to pick("${prefix}KEY_ALIAS", "${propPrefix}KeyAlias"),
        "keyPassword" to pick("${prefix}KEY_PASSWORD", "${propPrefix}KeyPassword"),
    )
}
val homeSigning: Map<String, String?> = Properties().run {
    val f = File(System.getProperty("user.home"), ".orbit-signing/keystore.properties")
    if (f.isFile) f.inputStream().use { load(it) }
    listOf("storeFile", "storePassword", "keyAlias", "keyPassword").associateWith { getProperty(it) }
}
fun Map<String, String?>.complete() = values.all { !it.isNullOrBlank() } && file(this["storeFile"]!!).isFile
val githubSigning = listOf(signingValues("ORBIT_", "orbit"), homeSigning).firstOrNull { it.complete() }
val playSigning = signingValues("ORBIT_PLAY_", "orbitPlay").takeIf { it.complete() } ?: githubSigning

android {
    namespace = "dev.orbit.app"
    compileSdk = 36
    defaultConfig {
        applicationId = "dev.orbit"
        minSdk = 26
        targetSdk = 35
        versionCode = rootProject.extra["orbitVersionCode"] as Int
        versionName = rootProject.extra["orbitVersionName"] as String
    }
    signingConfigs {
        fun make(name: String, v: Map<String, String?>?) {
            if (v == null) return
            create(name) {
                storeFile = file(v["storeFile"]!!)
                storePassword = v["storePassword"]
                keyAlias = v["keyAlias"]
                keyPassword = v["keyPassword"]
            }
        }
        make("github", githubSigning)
        make("play", playSigning)
    }
    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = null // set per flavor below; unsigned when no key is configured
        }
    }
    // Two distributions, one applicationId (one Orbit per phone: both run the same phone host, port and background
    // service, so two installs side by side would fight; moving between them is an uninstall + install).
    //   github: the APK attached to GitHub releases, installed by hand (Orbit doesn't update itself).
    //   play:   the Google Play bundle (src/play/AndroidManifest.xml keeps REQUEST_INSTALL_PACKAGES out even if a
    //           library brings it in).
    flavorDimensions += "distribution"
    productFlavors {
        create("github") {
            dimension = "distribution"
        }
        create("play") {
            dimension = "distribution"
        }
    }
    productFlavors.configureEach {
        val cfg = signingConfigs.findByName(name)
        if (cfg != null) signingConfig = cfg
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    // Size: the app is English-only, so libraries' other translations are dropped (resources.arsc), and so are
    // license / version / Kotlin-builtins files nothing reads at runtime and the Play-only dependency metadata block.
    androidResources { localeFilters += listOf("en") }
    packaging {
        resources.excludes += listOf("META-INF/*.version", "META-INF/**/LICENSE*", "META-INF/**/NOTICE*", "kotlin/**", "DebugProbesKt.bin")
    }
    dependenciesInfo { includeInApk = false; includeInBundle = false }
    // What's new: one releases.json shared with the PC dashboard (agent/web/ui/src/lib/guide.ts).
    sourceSets["main"].assets.srcDir("../../agent/web/ui/src/lib/shared")
    buildFeatures {
        compose = true
        buildConfig = true // BuildConfig.DEBUG gates the debug-only demo hook (src/debug), dead code in release
    }
}

// Open-source licences (Settings → About, ui/Licences.kt): the repo's THIRD_PARTY_NOTICES.md, LICENSE and
// docs/DEPENDENCY_LICENSES.md, copied into the assets (licences/) at build time so the app always carries the current
// text. The META-INF excludes above stay: this replaces the libraries' scattered licence files with one readable copy.
abstract class LicenceAssets : DefaultTask() {
    @get:InputFiles @get:PathSensitive(PathSensitivity.NAME_ONLY) abstract val texts: ConfigurableFileCollection
    @get:OutputDirectory abstract val out: DirectoryProperty

    @TaskAction fun copy() {
        val dir = out.get().asFile.resolve("licences")
        dir.deleteRecursively()
        dir.mkdirs()
        texts.forEach { it.copyTo(dir.resolve(it.name)) }
    }
}
val licenceAssets = tasks.register<LicenceAssets>("licenceAssets") {
    val repo = rootProject.projectDir.parentFile
    texts.from(repo.resolve("THIRD_PARTY_NOTICES.md"), repo.resolve("LICENSE"), repo.resolve("docs/DEPENDENCY_LICENSES.md"))
    out.set(layout.buildDirectory.dir("generated/licences"))
}
androidComponents {
    onVariants { it.sources.assets?.addGeneratedSourceDirectory(licenceAssets, LicenceAssets::out) }
}

// Free software only: Orbit is GPL-3.0-or-later, so Google's closed-source Play services, ML Kit and Firebase client
// libraries (and the logging stack they bring) must never be compiled into the APK. Each variant's build fails when
// anything from those groups is on its runtime classpath, however it got there (docs/DEPENDENCY_LICENSES.md item 1).
abstract class FreeDependencies : DefaultTask() {
    @get:Input abstract val modules: ListProperty<String>

    @TaskAction fun check() {
        val closed = listOf("com.google.android.gms", "com.google.mlkit", "com.google.android.odml", "com.google.firebase",
            "com.google.android.datatransport")
        val found = modules.get().filter { m -> closed.any { m.startsWith("$it:") } }
        if (found.isNotEmpty()) throw GradleException(
            "Closed-source Google libraries on the runtime classpath: ${found.joinToString()}. Orbit ships only free " +
                "software; see docs/DEPENDENCY_LICENSES.md (item 1) for why and for the free replacements.",
        )
    }
}
androidComponents {
    onVariants { v ->
        val name = v.name.replaceFirstChar { it.uppercase() }
        val check = tasks.register<FreeDependencies>("check${name}FreeDependencies") {
            modules.set(v.runtimeConfiguration.incoming.resolutionResult.rootComponent.map { root ->
                val seen = mutableSetOf<String>()
                fun walk(c: org.gradle.api.artifacts.result.ResolvedComponentResult) {
                    c.dependencies.filterIsInstance<org.gradle.api.artifacts.result.ResolvedDependencyResult>().forEach { d ->
                        val id = d.selected.moduleVersion?.let { "${it.group}:${it.name}:${it.version}" } ?: return@forEach
                        if (seen.add(id)) walk(d.selected)
                    }
                }
                walk(root)
                seen.sorted()
            })
        }
        tasks.matching { it.name == "pre${name}Build" }.configureEach { dependsOn(check) }
    }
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
    implementation(libs.lifecycle.viewmodel.compose)
    implementation(libs.lifecycle.process)
    implementation(libs.glance.appwidget)
    implementation(libs.glance.material3)
    implementation(libs.work.runtime.ktx)
    implementation(libs.datastore.preferences)
    // QR pairing scan (ui/QrScanner.kt): CameraX for the preview and frames, ZXing for decoding (both Apache-2.0)
    implementation(libs.camera.camera2)
    implementation(libs.camera.lifecycle)
    implementation(libs.camera.view)
    implementation(libs.zxing.core)
    implementation(libs.biometric)
    implementation(libs.fragment.ktx)
    testImplementation(kotlin("test"))
}
