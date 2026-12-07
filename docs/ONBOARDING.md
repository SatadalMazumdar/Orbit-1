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
5. **Your phone** — two ways, side by side: **Scan the QR** (the existing PairCode) and **Send to my phone**: the
   tailnet's phones (`GET /api/pair/tailnet`), each with **Send** — the phone shows “Pair with <PC>?”. Paired →
   next slide by itself. **Later** skips.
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
| `lan` (optional) | home network transport on and listening | `lan.on` → turns it on (`lan.enabled`) |
| `os.<id>` | that OS permission granted | `os.<id>` → its System Settings page (existing `OpenOSPerm`) |
| `autostart` | Orbit starts with the computer | `autostart.on` |
| `phone.paired` | at least one phone paired | — (the slide pairs) |

## 3. Pairing a phone from the PC over Tailscale

The PC already knows the tailnet's phones (`tailscale status --json`, `OS` = `android`/`iOS`). Instead of the user
scanning a QR, the PC **offers** pairing to the phone; the user only taps **Pair** on the phone.

PC (local dashboard session):

| Method | Path | Body → Result |
|---|---|---|
| GET | `/api/pair/tailnet` | → `{"phones":[{name, host, ip, os, online, paired}]}` — tailnet peers with OS android/iOS (not this PC), `paired` when an already paired phone has that address |
| POST | `/api/pair/tailnet` | `{ip}` (must be one of those peers' 100.x addresses, else 400) → `{"ok":true}` once the phone took the offer, `502 {"error":"Orbit isn't open on that phone"}` (no answer in 4 s), `409 {"error":"busy"}` |

On POST the agent makes a one-time pair code exactly as `POST /api/pair/code` does (5 min, `src` = `tailnet`), builds
the same `orbit://pair?...` URI the QR carries (`PairURI`, host = this PC's Tailscale address) and sends it:

```
POST http://<phone 100.x>:17801/orbit/pair-offer
Content-Type: application/json
{"v":1, "uri":"orbit://pair?...", "name":"DESK", "kind":"pc"}
→ 202 {"ok":true}        (the phone shows the question; the answer comes back as the normal POST /api/pair)
→ 409 {"error":"busy"}   (another offer is showing)
→ 429                    (this sender was ignored less than 60 s ago)
```

Plain HTTP is fine here: the hop is inside Tailscale's WireGuard tunnel, the code is single-use and 5 minutes, and
the phone still does the full pairing (its own key, pinned identity) exactly like after a QR scan.

Phone:

- Listens on **its Tailscale IPv4 address only** (the `100.64.0.0/10` address of the VPN interface), TCP 17801,
  while the app is in the foreground on onboarding's pair slide or the Add sheet, and — setting **Pairing requests
  from PCs** (Settings → Connections, default on) — whenever the Orbit service runs. No Tailscale address → no
  listener.
- Accepts only: source in `100.64.0.0/10`; path `/orbit/pair-offer`; body ≤ 4 KB; `uri` parses as a pair URI whose
  host equals the request's source address (a node can only offer itself). Anything else → 400/403 and nothing shown.
- Shows **“Pair with DESK?”** — a dialog when the app is open, else a high-priority notification with **Pair** /
  **Ignore**. The name shown is the one in the code (`uri`), never the body's `name`. Pair in the dialog → the same
  code path as a scanned QR, with that tap as the confirmation. Pair on the notification → opens Orbit on the
  "Pair with DESK (address)?" confirmation of a scanned QR (one tap in the notification shade never pairs). Ignore →
  that address is ignored for 60 s. One offer at a time (409).

## 4. Android onboarding

1. **Welcome + permissions** — the first page asks for everything at once, so no tab has to ask later: “Welcome to
   Orbit”, then the **Permissions page** (the same page as Settings → Permissions, `ui/Permissions.kt`):
   - on top, the privacy line, the same words on Android, iPhone and Mac: “Your data stays on your own devices,
     inside your Tailscale network or home Wi-Fi (or over Bluetooth between them). Nothing is sent to us or shared
     with anyone else.” and one sentence naming the exceptions (Google Play services for the QR scanner and location,
     Android's crash reports if the user allowed them, what the user sends to an AI agent on their PC), with **What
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
3. **Pair** — **Scan QR** (existing) and, while Tailscale is up, “Waiting for your PC… In Orbit on your PC choose
   *Send to my phone*”, with this phone's name and address; an offer that arrives shows the Pair question right
   there.
4. **Connection test** — the paired PC(s) reached over the transport in use, time in ms, **Test again**.
5. **Done** — **Review permissions**, the tour.

After first run nothing asks for a permission by itself. A feature opened without its permission shows one
dismissible notice whose button opens the Permissions page at that row (Home: “Allow Nearby devices to show earbud
and watch battery.”). Asked in context, because the feature is useless without it or Android requires it then:
turning on a module (Calls & SMS, Notifications), *Show Wi-Fi name*, the calendar, screenshot and photo switches,
starting the microphone link, adding a Bluetooth device, a PC asking for the camera, *Play on PC speakers* (Android's
screen-capture consent, every time) and picking a Bluetooth tag (Android's companion-device chooser).
