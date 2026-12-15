# Building Orbit

Every app builds with one command from the repository root, into `dist/`:

| Command | Output | Builds on | Needs |
|---|---|---|---|
| `./build.sh mac` | `Orbit.dmg`, `Orbit-mac.zip` (universal Apple silicon + Intel) | macOS, Linux, WSL | Go; on Linux also `genisoimage` and `unzip` |
| `./build.sh ios` | `Orbit-iOS.ipa` | macOS | Xcode 16+ (XcodeGen is installed with Homebrew if missing) |
| `./build.sh ios-sim` | `Orbit-iOS-simulator.zip` | macOS | Xcode 16+ |
| `./build.sh windows` | `Orbit.exe`, `Orbit-arm64.exe` (+ the Mac files) | Linux, WSL, macOS | Go, `go-winres`; on Linux `genisoimage`, `unzip` |
| `./build.sh windows-store` | `Orbit-<ver>-x64.msix`, `-arm64.msix`, `Orbit-<ver>.msixbundle` (Microsoft Store, unsigned; no self-install) | WSL, Windows (Git Bash) | Go, `go-winres`, Windows SDK (`makeappx`, `makepri`); see [WINDOWS-STORE.md](WINDOWS-STORE.md) |
| `./build.sh android` | `Orbit-phone.apk` (GitHub build) and `Orbit-launcher.apk` (Orbit Launcher), signed with one key; `Orbit-phone-unsigned.apk` and `Orbit-launcher-unsigned.apk` without a key | any | JDK 17, Android SDK |
| `./build.sh android-play` | `Orbit-phone-play.aab` (Google Play bundle) | any | JDK 17, Android SDK |
| `./build.sh linux` | `orbit_<ver>_amd64.deb`, `_arm64.deb` (+ AppImages with `APPIMAGETOOL`) for Ubuntu 22.04/24.04 | Linux, WSL | Go, `dpkg-deb`; see [packaging/linux/README.md](../packaging/linux/README.md) |
| `./build.sh` (= `release`) | everything except iOS, `windows-store`, `android-play` and `linux`, plus `SHA256SUMS`, `LICENSE` and `THIRD_PARTY_NOTICES.md` | Linux, WSL | all of the above |

The version comes from the `VERSION` file at the repo root, for every platform (the Windows, Mac and Linux builds, the Android app, the iPhone app); `VERSION=5.0.1 ./build.sh mac` overrides it for one build. `./build.sh help` lists everything.

The Android app has two flavors (`android/app/build.gradle.kts`): `github` (`:app:assembleGithubRelease`, the APK on
GitHub releases, installed by hand) and `play` (`:app:bundlePlayRelease`, the Google Play bundle). Neither updates
itself: a new version comes from the release page or from Google Play. Release signing comes from `ORBIT_KEYSTORE`,
`ORBIT_KEYSTORE_PASSWORD`, `ORBIT_KEY_ALIAS`, `ORBIT_KEY_PASSWORD` (or `ORBIT_PLAY_*` for a separate Play upload
key), the matching Gradle properties, or `~/.orbit-signing/keystore.properties`; without one the release is unsigned.

Orbit Launcher (`android/launcher`, `:launcher:assembleRelease`) is a second app built by the same `./build.sh android`
with the same version and the same key (`orbitSigning` in `android/build.gradle.kts`). It must be signed like the
Orbit app it is installed next to: the deck link between them (PROTOCOL.md 56) is open only to that signature.

## Quick start

```sh
git clone https://github.com/pyANSH/Orbit.git
cd orbit

# Mac app, unsigned — open dist/Orbit.dmg, drag Orbit to Applications, right-click → Open the first time
brew install go            # macOS (Linux: your package manager, plus genisoimage)
./build.sh mac

# iPhone app — on a Mac with Xcode
./build.sh ios-sim         # try it in the Simulator: unzip, then drag Orbit.app onto a booted Simulator
./build.sh ios             # dist/Orbit-iOS.ipa for a real iPhone (unsigned)
```

To run the iPhone app on your own iPhone with a free Apple ID, open it in Xcode instead:

```sh
ios/build.sh project       # generates ios/Orbit.xcodeproj
open ios/Orbit.xcodeproj   # Signing & Capabilities → Team: your Apple ID; change the bundle id if Xcode asks → Run
```

## Unsigned builds (the default)

Nothing asks for a certificate, password or key. That is deliberate: anyone can build and check Orbit without an
Apple account.

- **Mac**: unsigned `Orbit.app` runs after right-click → **Open** (or *System Settings → Privacy & Security → Open
  Anyway*). macOS only asks once.
- **iPhone**: an unsigned `.ipa` can't be installed directly. Sideloading tools (AltStore, Sideloadly) sign it with
  your Apple ID when they install it; or run it from Xcode as above.

`--skip-tests` skips the unit tests that `./build.sh ios` runs first (they take about a minute on a Simulator).

## Signed builds (`--sign`)

### Mac: Developer ID + notarization (on a Mac)

1. In Keychain Access you need a **Developer ID Application** certificate (Apple Developer Program, *Certificates →
   +* → *Developer ID Application*).
2. Once, store notarization credentials:
   `xcrun notarytool store-credentials orbit-notary --apple-id you@example.com --team-id TEAMID1234`
3. Build:
   ```sh
   ORBIT_NOTARY_PROFILE=orbit-notary ./build.sh mac --sign
   ```
   Without `ORBIT_NOTARY_PROFILE` the app is signed but not notarized. `ORBIT_MAC_IDENTITY` picks a certificate when
   you have more than one. Details: `agent/mac/sign.sh --help`.

### Mac: App Store / TestFlight, the sandboxed build (on a Mac)

The Mac App Store and TestFlight only take sandboxed apps, so this is a separate variant of `Orbit.app`
(`packaging/mac/store/`): built with `-tags store`, run in the App Sandbox, with your own bundle id. Xcode signs,
packages and uploads it with the account it is signed in to (*Xcode → Settings → Accounts*); it makes the App Store
certificates and the provisioning profile itself.

```sh
export ORBIT_MAC_STORE_BUNDLE_ID=com.yourname.orbit                # a bundle id registered to your team
packaging/mac/store/build.sh app                                   # dist/Orbit-mac-store/Orbit.app, ad hoc: try it on this Mac
ORBIT_MAC_TEAM_ID=TEAMID1234 packaging/mac/store/build.sh pkg      # dist/Orbit-mac-store.pkg, nothing is uploaded
ORBIT_MAC_TEAM_ID=TEAMID1234 packaging/mac/store/build.sh upload   # App Store Connect → TestFlight (macOS)
```

The build number comes from the version (5.0.1 → 50001; `ORBIT_MAC_STORE_BUILD` overrides it): App Store Connect
takes each one once. All options: `packaging/mac/store/build.sh --help`.

It does less than the Developer ID build, and little of it is tried yet. Known: the sandbox keeps it from starting
the `tailscale` program, so it finds devices on the home network only, and the control socket's path is too long
inside the container, so a second launch can't reach the running copy. Not tried: voice commands (the downloaded
speech runtime needs library validation off, which this build leaves on), *Open at Login* (a LaunchAgent, which the
sandbox doesn't allow), screen control and media control. Don't run it next to the Developer ID build: both serve
port 17800.

The App Store permission in [LICENSE-APPSTORE.md](../LICENSE-APPSTORE.md) covers the iPhone app only. Use this
build yourself and inside your organisation (TestFlight's internal testers); giving it to outside testers or
publishing it needs the copyright holders' permission, and its own name and logo ([TRADEMARK.md](../TRADEMARK.md)).

### iPhone: your team (on a Mac)

```sh
ORBIT_IOS_TEAM_ID=TEAMID1234 ./build.sh ios --sign                                  # development .ipa
ORBIT_IOS_TEAM_ID=TEAMID1234 ORBIT_IOS_EXPORT=release-testing ./build.sh ios --sign  # ad hoc .ipa
ORBIT_IOS_TEAM_ID=TEAMID1234 ORBIT_IOS_EXPORT=app-store-connect ORBIT_IOS_UPLOAD=1 ./build.sh ios --sign  # TestFlight
```

Signing is automatic: Xcode needs to be signed in to the team (*Xcode → Settings → Accounts*), or set an App Store
Connect API key (`ASC_KEY_ID`, `ASC_ISSUER_ID`, `ASC_KEY_PATH` to the `.p8`). The bundle id `dev.orbit.ios` belongs
to one team; set `ORBIT_IOS_BUNDLE_ID=com.yourname.orbit` for yours. All options: `ios/build.sh --help`.

## Without a Mac: GitHub Actions

`.github/workflows/apple.yml` builds the iPhone app (tests first) and the Mac app on GitHub's macOS runners on every
push to `main` that touches `ios/`, `agent/` or `build.sh`, on pull requests, on demand (*Actions → Apple builds → Run
workflow*), and for every published release, where it attaches `Orbit-iOS.ipa` and `Orbit-iOS-simulator.zip`.
Download a build from the run's **Artifacts**.

### Signing in GitHub Actions

Unsigned until you add these in *Settings → Secrets and variables → Actions*. Each group switches on by itself.

| Secret | What |
|---|---|
| `MAC_CERT_P12` | Developer ID Application certificate + key, exported from Keychain Access as `.p12`, then `base64 -i cert.p12 \| pbcopy` |
| `MAC_CERT_PASSWORD` | the `.p12` export password |
| `ASC_KEY_P8` | App Store Connect API key (*Users and Access → Integrations → Keys*), the `.p8` file's text; notarizes the Mac app and signs the iPhone app |
| `ASC_KEY_ID`, `ASC_ISSUER_ID` | that key's id and issuer id |
| `ORBIT_IOS_TEAM_ID` | your team id: turns on iPhone signing |

| Variable | What |
|---|---|
| `ORBIT_IOS_BUNDLE_ID` | bundle id for your team (default `dev.orbit.ios`) |
| `ORBIT_IOS_EXPORT` | `development` (default), `release-testing` or `app-store-connect` |
| `ORBIT_IOS_UPLOAD` | `1`: with `app-store-connect`, upload to TestFlight |

## Releasing (maintainer)

```sh
echo 5.0.0 > VERSION                           # and the same number in ios/project.yml (for builds straight from Xcode); commit
./build.sh                                     # Linux/WSL with the Android keystore: dist/ has every file + SHA256SUMS
git tag -a v5.0.0 -m "Orbit 5.0.0" && git push origin v5.0.0
gh release create v5.0.0 dist/Orbit.exe dist/Orbit-arm64.exe dist/Orbit-mac.zip dist/Orbit.dmg \
  dist/Orbit-phone.apk dist/Orbit-launcher.apk dist/SHA256SUMS dist/LICENSE dist/THIRD_PARTY_NOTICES.md --title "Orbit 5.0.0" --notes-file NOTES.md  # NOTES.md: that version's section of CHANGELOG.md
```

Publishing the release starts *Apple builds*, which attaches the iPhone app (and, with Mac signing secrets, a signed
`Orbit-mac-signed.zip` / `Orbit-signed.dmg` beside the reproducible unsigned ones).

## Publishing to Homebrew and winget

Templates for both live in `packaging/`. They point at the GitHub release files, so publish the release first. Each
one needs `OWNER` replaced with the repository's GitHub owner (as in `ORBIT_URL` in `build.sh`), the version (no
`v`; the tag is `v<version>`), and the SHA-256 of the file from that release's `SHA256SUMS`:

```sh
grep -E ' (Orbit\.dmg|Orbit\.exe|Orbit-arm64\.exe)$' dist/SHA256SUMS
```

**Homebrew** (`packaging/homebrew/orbit.rb`, a cask for `Orbit.dmg`; it also links `orbit` for `orbit mcp`): set
`version` and `sha256`, then copy it to `Casks/orbit.rb` in a tap repository named `OWNER/homebrew-orbit`. Users
run `brew install --cask OWNER/orbit/orbit`. The main `homebrew/cask` repository only accepts apps that pass
Gatekeeper, so the unsigned DMG stays in your own tap until releases are signed and notarized (`--sign` above).

**winget** (`packaging/winget/`, manifest schema 1.6: `OWNER.Orbit.yaml` (version), `.installer.yaml`,
`.locale.en-US.yaml`): rename the files and `PackageIdentifier` to your identifier, set `PackageVersion` and both
`InstallerUrl`s, and put each exe's hash in upper case in `InstallerSha256` (`winget hash Orbit.exe` gives it too).
winget runs `Orbit.exe install --quiet`: a per-user install with one UAC prompt for the firewall rule. Check and
submit from Windows:

```powershell
winget validate --manifest packaging\winget
winget install --manifest packaging\winget          # needs: winget settings --enable LocalManifestFiles
wingetcreate submit --token <github-token> packaging\winget   # opens a pull request on microsoft/winget-pkgs
```

In `microsoft/winget-pkgs` the files go under `manifests/<first letter>/<Publisher>/Orbit/<version>/`. The
Microsoft Store build is already installable with `winget install --source msstore`; these manifests are for the
GitHub download. Update both templates (or let `wingetcreate update` do winget) for every release.

## Tests

```sh
(cd agent && go test ./...)                     # Go agent (Linux runs the stub platform code)
(cd agent/web/ui && npm ci && npm test)         # dashboard
(cd android && ./gradlew :shared:testDebugUnitTest)
ios/build.sh test                               # iPhone app (Mac)
(cd ios && swift test)                          # iPhone app's logic (ios/Orbit/Core), also on Linux
```
