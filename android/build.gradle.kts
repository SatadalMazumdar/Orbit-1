// SPDX-License-Identifier: GPL-3.0-or-later
plugins {
    alias(libs.plugins.android.application) apply false
    alias(libs.plugins.android.library) apply false
    alias(libs.plugins.kotlin.android) apply false
    alias(libs.plugins.kotlin.compose) apply false
    alias(libs.plugins.kotlin.serialization) apply false
}

// Release identity, used by :app and :launcher. `-PorbitVersion=2.4.0` sets versionName and
// versionCode = major·10000 + minor·100 + patch. Without it: the version in the repo's VERSION file (the one place
// the current version is written; ../build.sh and the iPhone and Mac builds read the same file).
val orbitVersion = (findProperty("orbitVersion") as String?)?.trim().orEmpty()
    .ifEmpty { rootDir.resolve("../VERSION").readText().trim() }
extra["orbitVersionName"] = orbitVersion
extra["orbitVersionCode"] = run {
    val p = Regex("""(\d{1,3})\.(\d{1,2})\.(\d{1,2})""").matchEntire(orbitVersion)?.groupValues
        ?: throw GradleException("orbitVersion must be major.minor.patch (minor, patch < 100): $orbitVersion")
    p[1].toInt() * 10000 + p[2].toInt() * 100 + p[3].toInt()
}

// Release signing for every app here (:app, :launcher), never from the repo (no keystore or password is checked in).
// First match wins:
//   1. environment: ORBIT_KEYSTORE (path), ORBIT_KEYSTORE_PASSWORD, ORBIT_KEY_ALIAS, ORBIT_KEY_PASSWORD
//   2. Gradle properties (-P or ~/.gradle/gradle.properties): orbitKeystore, orbitKeystorePassword, orbitKeyAlias,
//      orbitKeyPassword
//   3. ~/.orbit-signing/keystore.properties (storeFile, storePassword, keyAlias, keyPassword), outside the repo
// The Play bundle may use its own upload key: ORBIT_PLAY_KEYSTORE… / orbitPlayKeystore… (same names with PLAY / Play),
// else the same key as the GitHub build. Without a complete key the release builds unsigned (sign it later, e.g.
// apksigner / jarsigner); build.sh refuses to publish an unsigned GitHub APK. Orbit and Orbit Launcher must carry the
// same signature: the deck link between them is open only to that (docs/PROTOCOL.md 55).
//
// `orbitSigning(project, play)`: the key for [project]'s release as storeFile / storePassword / keyAlias / keyPassword,
// or null when none is complete. `play` asks for the Play upload key first.
fun signingValues(p: Project, prefix: String, propPrefix: String): Map<String, String?> {
    fun pick(env: String, prop: String) = System.getenv(env)?.takeIf { it.isNotBlank() } ?: (p.findProperty(prop) as String?)?.takeIf { it.isNotBlank() }
    return mapOf(
        "storeFile" to pick("${prefix}KEYSTORE", "${propPrefix}Keystore"),
        "storePassword" to pick("${prefix}KEYSTORE_PASSWORD", "${propPrefix}KeystorePassword"),
        "keyAlias" to pick("${prefix}KEY_ALIAS", "${propPrefix}KeyAlias"),
        "keyPassword" to pick("${prefix}KEY_PASSWORD", "${propPrefix}KeyPassword"),
    )
}
val homeSigning: Map<String, String?> = java.util.Properties().run {
    val f = File(System.getProperty("user.home"), ".orbit-signing/keystore.properties")
    if (f.isFile) f.inputStream().use { load(it) }
    listOf("storeFile", "storePassword", "keyAlias", "keyPassword").associateWith { getProperty(it) }
}
extra["orbitSigning"] = fun(p: Project, play: Boolean): Map<String, String?>? {
    fun Map<String, String?>.complete() = values.all { !it.isNullOrBlank() } && p.file(this["storeFile"]!!).isFile
    val github = listOf(signingValues(p, "ORBIT_", "orbit"), homeSigning).firstOrNull { it.complete() }
    return if (play) signingValues(p, "ORBIT_PLAY_", "orbitPlay").takeIf { it.complete() } ?: github else github
}

// Free software only: Orbit is GPL-3.0-or-later, so Google's closed-source Play services, ML Kit and Firebase client
// libraries (and the logging stack they bring) must never be compiled into an APK. Each variant's build of every app
// module fails when anything from those groups is on its runtime classpath, however it got there
// (docs/DEPENDENCY_LICENSES.md item 1).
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
subprojects {
    plugins.withId("com.android.application") {
        extensions.configure<com.android.build.api.variant.ApplicationAndroidComponentsExtension> {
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
    }
}
