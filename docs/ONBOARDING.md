# First-run setup (v4.2)

A new install walks the user through everything Orbit needs, one slide at a time, each slide a checklist whose rows
turn green from real checks, with a **Fix** button per row. Windows and macOS get it in the dashboard; Android in
the app. Existing installs don't see it again (it rides on the existing "onboarded" flag); it can be run again from
Settings → About → **Run setup again**.

## 1. Desktop slides (Windows, macOS)

Linux / `--demo`: the old three-step welcome stays (the checks answer `unknown` there anyway).

1. **Welcome** — the rings animation, “Let’s get this PC ready. About two minutes.”, then every OS permission at
   once (`setup/FirstPerms.svelte`, `GET /api/os/perms`): what each is for, its state and **Allow** (the OS prompt,
   or its settings page) or **Check** where the OS can't say, and the privacy line; **Start** never waits for them.
2. **Tailscale** — rows `tailscale.installed`, `tailscale.running`, `tailscale.login`, `tailscale.address`.
3. **Network & firewall** — `firewall`, `listen.tailscale`, `lan` (optional).
4. **Permissions** — one row per OS permission (`os.<id>`, from PROTOCOL `GET /api/os/perms`), then `autostart`.
5. **Your phone** — the existing PairCode: scan the QR with Orbit on the phone (iPhone: the Camera app), or type
   the PC's address and code there. Paired → next slide by itself. **Later** skips.
6. **Connection test** — `POST /api/setup/test`: each paired device and each tailnet phone, live rows (“Pixel 9 ·
   direct · 12 ms”, “via relay · 84 ms”, “not reachable”), **Test again**.
7. **Done** — the summary (n of m ready, the rows still red with their Fix), **Open Orbit**, **See what Orbit can
   do** (the existing tour → Quick start).

Every slide: dots on top, **Back**, **Skip** (never blocks), **Check again**; checks re-run every 3 s while a slide
with a red row is open and when the window regains focus (the user comes back from System Settings). A row: status
icon (ok green check, warn amber, bad red, unknown grey, checking spinner), title, one line of detail, and its
**Fix** button when it has one. Optional rows say “optional”.

## 2. Setup API (local dashboard session)

| Method | Path | Body → Result |
|---|---|---|
| GET | `/api/setup` | → `{"platform":"windows"\|"darwin"\|"linux", "checks":[Check…]}` (≤ 4 s; slow parts cached 5 s) |
| POST | `/api/setup/fix/{fix}` | → `{"ok":true, "checks":[Check…]}` or `{"ok":false,"error":"…"}` |
| POST | `/api/setup/test` | `{}` → `{"results":[{id?, name, ip, kind:"pc"\|"phone", paired, ok, ms?, via?:"direct"\|"relay"\|"lan", error?}]}` (≤ 8 s, in parallel) |

`Check` = `{id, group:"tailscale"|"network"|"permissions"|"phone", title, detail, state:"ok"|"warn"|"bad"|"unknown",
optional?:bool, fix?:{id, label}}`.

| id | ok when | Fixes |
|---|---|---|
| `tailscale.installed` | the CLI is found (`platform.TailscaleCLI`) | `tailscale.install` → opens https://tailscale.com/download |
| `tailscale.running` | `status --json` answers, `BackendState` = `Running` | `tailscale.open` → starts the Tailscale app (Windows `tailscale-ipn.exe`, macOS `open -a Tailscale`) |
| `tailscale.login` | logged in; detail “you@example.com · tailnet name” | `tailscale.open` (`NeedsLogin`: `tailscale.login` → `tailscale login` without a console, opens the browser) |
| `tailscale.address` | this PC has a 100.x address; detail “100.101.102.103 · desk.tailnet.ts.net” | — |
| `firewall` | Windows: Orbit's inbound rule exists and is enabled (allow TCP <port> for Orbit.exe; private + Tailscale's profile); macOS: application firewall off, or on and Orbit not blocked | Windows `firewall.allow` → adds the rule (one UAC prompt, the same helper the home-network transport uses); macOS `firewall.open` → System Settings → Network → Firewall |
| `listen.tailscale` | Orbit answers `GET http://<100.x>:<port>/health` from itself | `listen.restart` → re-binds the listeners |
| `lan` (optional) | home network transport on and listening; with no Tailscale and an untrusted current network it asks “Is “<network>” your home network?” (5.0) | `lan.on` → turns it on (`lan.enabled`); `lan.trust.<tag>` → “Yes, it’s my home network”: trusts that network, only while the PC is still on it, and turns it on |
| `os.<id>` | that OS permission granted | `os.<id>` → its System Settings page (existing `OpenOSPerm`) |
| `autostart` | Orbit starts with the computer | `autostart.on` |
| `phone.paired` | at least one phone paired | — (the slide pairs) |

## 3. Pairing a phone from the PC over Tailscale (removed in 5.0.0)

Removed in 5.0.0: the PC no longer offers pairing to a phone. **Send to my phone** on the dashboard's *Your phone*
slide, `GET`/`POST /api/pair/tailnet`, the phone's listener on TCP 17801 of its Tailscale address, its “Pair with
<PC>?” dialog and notification, and Settings → Connections → *Pairing requests from PCs* are gone. A phone pairs by
scanning the PC's QR code, or by typing the PC's address and code in Orbit on the phone (PROTOCOL 19.2). Mixed
versions: PROTOCOL 37.

## 4. Android onboarding

1. **Welcome + permissions** — the first page asks for everything at once, so no tab has to ask later: “Welcome to
   Orbit”, then the **Permissions page** (the same page as Settings → Permissions, `ui/Permissions.kt`):
   - on top, the privacy line, the same words on Android, iPhone and Mac: “Your data stays on your own devices,
     inside your Tailscale network or home Wi-Fi (or over Bluetooth between them). Nothing is sent to us or shared
     with anyone else.” and one sentence naming the exceptions (the phone's location comes from Android's location
     service, Google's on phones with Google services; Android's crash reports if the user allowed them; what the user
     sends to an AI agent on their PC), with **What
     leaves this device** (the short list of docs/TRANSPARENCY.md *Android app*);
   - **Allow all**: every runtime permission in one request (Android shows its dialogs one after another; location,
     SMS and calls show Orbit's prominent disclosure first), background location on its own once location is
     allowed, then each special access (unrestricted battery, notification access, full-screen alerts on 14+, Do Not
     Disturb access) one at a time as “Next: …” with **Open Settings** / **Skip** / **Stop**; coming back moves on.
     Nothing is asked twice in one run, and a permission Android stopped prompting for is left to its row;
   - one row per permission and special access this Android version has (8–12: notifications are a settings page;
     10+: location all the time; 12+: nearby devices; 13+: notifications prompt, videos; 14+: full-screen alerts;
     Calls & SMS rows only with phone service): what Orbit uses it for and what stops working without it, its state
     (**Allowed** / **Not allowed** / **Not asked yet**, re-read when the user comes back from Settings) and one
     button: **Allow** (Android's prompt or battery dialog, after the disclosure where Play requires one), **Open
     Settings** (the exact system page; for a runtime permission Android no longer prompts for, Orbit's notification
     settings or App info);
   - every row is optional: pairing and the device list need none of them; notifications and unrestricted battery
     are only *Recommended*. **Continue** / **Skip for now** is always there.
   Allowing SMS or Phone here turns on Calls & SMS, allowing notification access turns on Notifications (with a toast
   saying where to turn them off); a module turned off later stays off.
2. **Tailscale** — rows: Tailscale app installed (`com.tailscale.ipn`), VPN connected (an active VPN network with a
   100.64/10 address), this phone's address. Fixes: **Get Tailscale** (Play Store), **Open Tailscale**.
3. **Pair** — **Scan QR** (existing) or **Enter address and code**.
4. **Connection test** — the paired PC(s) reached over the transport in use, time in ms, **Test again**.
5. **Done** — **Review permissions**, the tour.

After first run nothing asks for a permission by itself. A feature opened without its permission shows one
dismissible notice whose button opens the Permissions page at that row (Home: “Allow Nearby devices to show earbud
and watch battery.”). Asked in context, because the feature is useless without it or Android requires it then:
turning on a module (Calls & SMS, Notifications), *Show Wi-Fi name*, the calendar, screenshot and photo switches,
starting the microphone link, adding a Bluetooth device, **Scan QR** (the camera, when missing; refused: “Scanning
needs the camera. Or pair with Enter address and code.”), a PC asking for the camera, *Play on PC speakers* (Android's
screen-capture consent, every time) and picking a Bluetooth tag (Android's companion-device chooser).
